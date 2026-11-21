package service

import (
	"context"
	"fmt"
	"strings"
	"sync"

	"github.com/Wei-Shaw/sub2api/internal/pkg/pagination"
)

// DefaultEnsuredAPIKeyName 管理员代建 Key 未指定名称时使用的名称（dev-forge Hub 优先选用同名 Key）。
const DefaultEnsuredAPIKeyName = "dev-forge"

// ensureUserGroupKeyLocks 让同一用户 + 分组的代建串行执行：并发调用只会建出一把。
// 进程内锁，适用于单实例部署。
var ensureUserGroupKeyLocks sync.Map // "userID:groupID" -> *sync.Mutex

// EnsureUserGroupKey 管理员为用户在指定分组准备一把可用 Key（幂等）。
//
//   - 用户不存在 404；用户已停用 403；分组不存在 404、已停用 403；
//   - 用户无权使用该分组（订阅分组无有效订阅，或标准分组不在允许范围）→ 403，不建 Key；
//   - 用户在该分组已有 active 且未过期的 Key → 返回那一把（优先同名），created=false；
//   - 否则按与用户自建 Key（POST /api/v1/keys）相同的规则新建，created=true。
func (s *APIKeyService) EnsureUserGroupKey(ctx context.Context, userID, groupID int64, name string) (*APIKey, bool, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		name = DefaultEnsuredAPIKeyName
	}
	lockValue, _ := ensureUserGroupKeyLocks.LoadOrStore(fmt.Sprintf("%d:%d", userID, groupID), &sync.Mutex{})
	lock := lockValue.(*sync.Mutex)
	lock.Lock()
	defer lock.Unlock()

	user, err := s.userRepo.GetByID(ctx, userID)
	if err != nil {
		return nil, false, err
	}
	if !user.IsActive() {
		return nil, false, ErrUserNotActive
	}
	group, err := s.groupRepo.GetByID(ctx, groupID)
	if err != nil {
		return nil, false, err
	}
	if !group.IsActive() || !s.canUserBindGroup(ctx, user, group) {
		return nil, false, ErrGroupNotAllowed
	}

	if existing, err := s.findUsableGroupKey(ctx, userID, groupID, name); err != nil {
		return nil, false, err
	} else if existing != nil {
		return existing, false, nil
	}

	created, err := s.Create(ctx, userID, CreateAPIKeyRequest{Name: name, GroupID: &groupID})
	if err != nil {
		return nil, false, err
	}
	return created, true, nil
}

func (s *APIKeyService) findUsableGroupKey(ctx context.Context, userID, groupID int64, name string) (*APIKey, error) {
	var fallback *APIKey
	for page := 1; page <= 20; page++ {
		keys, result, err := s.apiKeyRepo.ListByUserID(ctx, userID,
			pagination.PaginationParams{Page: page, PageSize: 100, SortBy: "created_at", SortOrder: "desc"},
			APIKeyListFilters{GroupID: &groupID, Status: StatusActive})
		if err != nil {
			return nil, fmt.Errorf("list api keys: %w", err)
		}
		for i := range keys {
			k := keys[i]
			if !k.IsActive() || k.IsExpired() || k.GroupID == nil || *k.GroupID != groupID {
				continue
			}
			if k.Name == name {
				return &k, nil
			}
			if fallback == nil {
				fallback = &k
			}
		}
		if result == nil || int64(page*100) >= result.Total || len(keys) == 0 {
			break
		}
	}
	return fallback, nil
}
