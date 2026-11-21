//go:build unit

package service

import (
	"context"
	"sync"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/pkg/pagination"
	"github.com/stretchr/testify/require"
)

type ensureKeyRepo struct {
	APIKeyRepository
	mu   sync.Mutex
	keys []APIKey
}

func (r *ensureKeyRepo) ListByUserID(_ context.Context, userID int64, _ pagination.PaginationParams, f APIKeyListFilters) ([]APIKey, *pagination.PaginationResult, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []APIKey
	for _, k := range r.keys {
		if k.UserID != userID || (f.Status != "" && k.Status != f.Status) {
			continue
		}
		if f.GroupID != nil && (k.GroupID == nil || *k.GroupID != *f.GroupID) {
			continue
		}
		out = append(out, k)
	}
	return out, &pagination.PaginationResult{Total: int64(len(out))}, nil
}

func (r *ensureKeyRepo) Create(_ context.Context, k *APIKey) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	k.ID = int64(len(r.keys) + 1)
	r.keys = append(r.keys, *k)
	return nil
}

func (r *ensureKeyRepo) CountByUserID(context.Context, int64) (int64, error) { return 0, nil }

type ensureGroupRepo struct {
	GroupRepository
	groups map[int64]*Group
}

func (r *ensureGroupRepo) GetByID(_ context.Context, id int64) (*Group, error) {
	if g, ok := r.groups[id]; ok {
		return g, nil
	}
	return nil, ErrGroupNotFound
}

type ensureSubRepo struct {
	UserSubscriptionRepository
	subscribed map[int64]bool // groupID -> 有有效订阅
}

func (r *ensureSubRepo) GetActiveByUserIDAndGroupID(_ context.Context, _ int64, groupID int64) (*UserSubscription, error) {
	if r.subscribed[groupID] {
		return &UserSubscription{GroupID: groupID, Status: SubscriptionStatusActive}, nil
	}
	return nil, ErrSubscriptionNotFound
}

func newEnsureService(user *User) (*APIKeyService, *ensureKeyRepo) {
	repo := &ensureKeyRepo{}
	return &APIKeyService{
		apiKeyRepo: repo,
		userRepo:   &userRepoStub{user: user},
		groupRepo: &ensureGroupRepo{groups: map[int64]*Group{
			2: {ID: 2, Status: StatusActive, SubscriptionType: SubscriptionTypeSubscription},
			3: {ID: 3, Status: StatusActive, SubscriptionType: SubscriptionTypeSubscription},
		}},
		userSubRepo: &ensureSubRepo{subscribed: map[int64]bool{2: true}},
		cfg:         &config.Config{},
	}, repo
}

func TestEnsureUserGroupKeyCreatesThenReuses(t *testing.T) {
	svc, repo := newEnsureService(&User{ID: 7, Status: StatusActive})

	first, created, err := svc.EnsureUserGroupKey(context.Background(), 7, 2, "dev-forge")
	require.NoError(t, err)
	require.True(t, created)
	require.NotEmpty(t, first.Key)
	require.Equal(t, int64(2), *first.GroupID)
	require.Equal(t, "dev-forge", first.Name)

	again, created, err := svc.EnsureUserGroupKey(context.Background(), 7, 2, "dev-forge")
	require.NoError(t, err)
	require.False(t, created)
	require.Equal(t, first.Key, again.Key)
	require.Len(t, repo.keys, 1)
}

func TestEnsureUserGroupKeyConcurrentCallsCreateOne(t *testing.T) {
	svc, repo := newEnsureService(&User{ID: 7, Status: StatusActive})
	var wg sync.WaitGroup
	keys := make([]string, 8)
	for i := range keys {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			k, _, err := svc.EnsureUserGroupKey(context.Background(), 7, 2, "")
			require.NoError(t, err)
			keys[i] = k.Key
		}(i)
	}
	wg.Wait()
	require.Len(t, repo.keys, 1)
	for _, k := range keys {
		require.Equal(t, keys[0], k)
	}
	require.Equal(t, DefaultEnsuredAPIKeyName, repo.keys[0].Name)
}

func TestEnsureUserGroupKeyRefusals(t *testing.T) {
	svc, repo := newEnsureService(&User{ID: 7, Status: StatusActive})
	_, _, err := svc.EnsureUserGroupKey(context.Background(), 7, 3, "dev-forge")
	require.ErrorIs(t, err, ErrGroupNotAllowed, "没有该分组的有效订阅")
	_, _, err = svc.EnsureUserGroupKey(context.Background(), 7, 99, "dev-forge")
	require.ErrorIs(t, err, ErrGroupNotFound)

	disabled, _ := newEnsureService(&User{ID: 7, Status: StatusDisabled})
	_, _, err = disabled.EnsureUserGroupKey(context.Background(), 7, 2, "dev-forge")
	require.ErrorIs(t, err, ErrUserNotActive)
	require.Empty(t, repo.keys)
}

func TestEnsureUserGroupKeySkipsInactiveKeys(t *testing.T) {
	svc, repo := newEnsureService(&User{ID: 7, Status: StatusActive})
	gid := int64(2)
	repo.keys = append(repo.keys, APIKey{ID: 1, UserID: 7, Key: "sk-disabled", GroupID: &gid, Status: StatusDisabled, Name: "dev-forge"})
	k, created, err := svc.EnsureUserGroupKey(context.Background(), 7, 2, "dev-forge")
	require.NoError(t, err)
	require.True(t, created)
	require.NotEqual(t, "sk-disabled", k.Key)
}
