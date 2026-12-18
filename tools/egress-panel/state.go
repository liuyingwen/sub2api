package main

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"reflect"
	"strings"
	"time"
)

type State struct {
	Profiles []*Profile `json:"profiles"`
}

type Profile struct {
	ID         string            `json:"id"`
	Name       string            `json:"name"`
	Port       int               `json:"port"`
	Username   string            `json:"username"`
	Password   string            `json:"password"`
	Hops       []json.RawMessage `json:"hops"`
	Generation int               `json:"generation"`
	ProxyID    int64             `json:"sub2api_proxy_id,omitempty"`
	ProxyError string            `json:"proxy_error,omitempty"`
	Health     *Health           `json:"health,omitempty"`
	CreatedAt  time.Time         `json:"created_at"`
	UpdatedAt  time.Time         `json:"updated_at"`
}

type Health struct {
	OK         bool       `json:"ok"`
	ExitIP     string     `json:"exit_ip,omitempty"`
	PreviousIP string     `json:"previous_ip,omitempty"`
	Drifted    bool       `json:"drifted,omitempty"`
	LatencyMS  int64      `json:"latency_ms,omitempty"`
	Error      string     `json:"error,omitempty"`
	CheckedAt  *time.Time `json:"checked_at,omitempty"`
}

func loadState(path string) (*State, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return &State{Profiles: []*Profile{}}, nil
		}
		return nil, err
	}
	var st State
	if err := json.Unmarshal(b, &st); err != nil {
		return nil, fmt.Errorf("解析状态文件失败: %w", err)
	}
	if st.Profiles == nil {
		st.Profiles = []*Profile{}
	}
	for _, p := range st.Profiles {
		if p == nil {
			continue
		}
		if p.Generation < 1 {
			p.Generation = 1
		}
	}
	return &st, nil
}

func cloneProfile(p *Profile) *Profile {
	if p == nil {
		return nil
	}
	cp := *p
	if p.Hops != nil {
		cp.Hops = make([]json.RawMessage, len(p.Hops))
		for i := range p.Hops {
			cp.Hops[i] = append(json.RawMessage(nil), p.Hops[i]...)
		}
	}
	if p.Health != nil {
		h := *p.Health
		cp.Health = &h
	}
	return &cp
}

func cloneProfiles(profiles []*Profile) []*Profile {
	out := make([]*Profile, 0, len(profiles))
	for _, p := range profiles {
		if p != nil {
			out = append(out, cloneProfile(p))
		}
	}
	return out
}

func (s *Server) saveStateLocked() error {
	if s.state.Profiles == nil {
		s.state.Profiles = []*Profile{}
	}
	b, err := json.MarshalIndent(s.state, "", "  ")
	if err != nil {
		return err
	}
	b = append(b, '\n')
	return writeFileAtomic(s.cfg.StateFile, b, 0o600)
}

func randomHex(nBytes int) (string, error) {
	b := make([]byte, nBytes)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

func hopsEqual(a, b []json.RawMessage) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		var av, bv any
		if err := json.Unmarshal(a[i], &av); err != nil {
			return false
		}
		if err := json.Unmarshal(b[i], &bv); err != nil {
			return false
		}
		if !reflect.DeepEqual(av, bv) {
			return false
		}
	}
	return true
}

// normalizeHops validates the shape of the hop list and returns compact JSON
// elements. It deliberately does not echo hop content in error messages because
// hops can contain proxy credentials.
func normalizeHops(raw []byte) ([]json.RawMessage, error) {
	var arr []json.RawMessage
	if err := json.Unmarshal(raw, &arr); err != nil {
		return nil, errors.New("hops 必须是 JSON 数组")
	}
	if len(arr) == 0 {
		return nil, errors.New("至少需要 1 跳出站链路")
	}
	if len(arr) > 8 {
		return nil, errors.New("最多支持 8 跳出站链路")
	}
	out := make([]json.RawMessage, 0, len(arr))
	for i, item := range arr {
		trimmed := bytes.TrimSpace(item)
		if len(trimmed) == 0 {
			return nil, fmt.Errorf("第 %d 跳为空", i+1)
		}
		if len(trimmed) > 32*1024 {
			return nil, fmt.Errorf("第 %d 跳配置过大", i+1)
		}
		if trimmed[0] == '"' {
			var s string
			if err := json.Unmarshal(trimmed, &s); err != nil {
				return nil, fmt.Errorf("第 %d 跳 URL 格式错误", i+1)
			}
			if _, err := parseHopURL(s); err != nil {
				return nil, fmt.Errorf("第 %d 跳: %w", i+1, err)
			}
			b, _ := json.Marshal(s)
			out = append(out, b)
			continue
		}
		if trimmed[0] == '{' {
			var obj map[string]any
			if err := json.Unmarshal(trimmed, &obj); err != nil || obj == nil {
				return nil, fmt.Errorf("第 %d 跳必须是 URL 字符串或 Xray outbound JSON 对象", i+1)
			}
			proto, _ := obj["protocol"].(string)
			if strings.TrimSpace(proto) == "" {
				return nil, fmt.Errorf("第 %d 跳缺少 protocol", i+1)
			}
			b, err := json.Marshal(obj)
			if err != nil {
				return nil, fmt.Errorf("第 %d 跳 JSON 无法序列化", i+1)
			}
			out = append(out, b)
			continue
		}
		return nil, fmt.Errorf("第 %d 跳必须是 URL 字符串或 Xray outbound JSON 对象", i+1)
	}
	return out, nil
}

func truncateRunes(s string, max int) string {
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return string(r[:max])
}

func truncateString(s string, max int) string {
	if len(s) <= max {
		return s
	}
	return s[:max] + "..."
}
