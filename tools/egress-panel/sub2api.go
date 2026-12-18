package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

type Sub2APIClient struct {
	baseURL string
	apiKey  string
	http    *http.Client
}

// delegationHeader 与 sub2api 的 egresspanel.DelegationHeader 一致：sub2api 代理请求到面板时附带
// 一个短时委托令牌，面板调用 sub2api 管理接口时原样带回，因此可以不配置 SUB2API_ADMIN_KEY。
const delegationHeader = "X-Sub2API-Delegation"

type delegationCtxKey struct{}

// withDelegation 把请求带来的委托令牌放进 context，供本次请求触发的 sub2api 调用使用。
func withDelegation(ctx context.Context, token string) context.Context {
	token = strings.TrimSpace(token)
	if token == "" {
		return ctx
	}
	return context.WithValue(ctx, delegationCtxKey{}, token)
}

func delegationFrom(ctx context.Context) string {
	token, _ := ctx.Value(delegationCtxKey{}).(string)
	return token
}

// errNoCredential：既没配置管理员 Key，请求里也没有委托令牌（例如绕过 sub2api 直接访问面板）。
var errNoCredential = errors.New("缺少 sub2api 凭据：请从 sub2api 管理后台的「出口管理」进入，或配置 SUB2API_ADMIN_KEY")

// authorize 优先用配置的管理员 Key（兼容旧部署），否则用请求带来的委托令牌。
func (c *Sub2APIClient) authorize(ctx context.Context, req *http.Request) error {
	if c.apiKey != "" {
		req.Header.Set("x-api-key", c.apiKey)
		return nil
	}
	if token := delegationFrom(ctx); token != "" {
		req.Header.Set(delegationHeader, token)
		return nil
	}
	return errNoCredential
}

func NewSub2APIClient(baseURL, apiKey string) *Sub2APIClient {
	return &Sub2APIClient{
		baseURL: strings.TrimRight(baseURL, "/"),
		apiKey:  strings.TrimSpace(apiKey),
		http:    &http.Client{Timeout: 30 * time.Second},
	}
}

type sub2GroupBrief struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

type sub2Account struct {
	ID          int64            `json:"id"`
	Name        string           `json:"name"`
	Platform    string           `json:"platform"`
	Type        string           `json:"type"`
	Status      string           `json:"status"`
	Schedulable bool             `json:"schedulable"`
	ProxyID     *int64           `json:"proxy_id"`
	Concurrency int              `json:"concurrency"`
	Priority    int              `json:"priority"`
	GroupIDs    []int64          `json:"group_ids"`
	Groups      []sub2GroupBrief `json:"groups"`
	UpdatedAt   string           `json:"updated_at"`
	LastUsedAt  *string          `json:"last_used_at"`
}

type sub2Proxy struct {
	ID           int64   `json:"id"`
	Name         string  `json:"name"`
	Protocol     string  `json:"protocol"`
	Host         string  `json:"host"`
	Port         int     `json:"port"`
	Username     string  `json:"username"`
	Status       string  `json:"status"`
	ExpiresAt    *string `json:"expires_at"`
	FallbackMode string  `json:"fallback_mode"`
	AccountCount int     `json:"account_count"`
	LatencyMS    *int    `json:"latency_ms"`
	IPAddress    string  `json:"ip_address"`
}

type proxyInput struct {
	Name         string `json:"name"`
	Protocol     string `json:"protocol"`
	Host         string `json:"host"`
	Port         int    `json:"port"`
	Username     string `json:"username"`
	Password     string `json:"password"`
	FallbackMode string `json:"fallback_mode,omitempty"`
}

func (c *Sub2APIClient) do(ctx context.Context, method, path string, query url.Values, body any, out any) error {
	u := c.baseURL + path
	if len(query) > 0 {
		u += "?" + query.Encode()
	}
	var rdr io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		rdr = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, u, rdr)
	if err != nil {
		return err
	}
	if err := c.authorize(ctx, req); err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("请求 sub2api 失败: %w", err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 64<<20))
	if err != nil {
		return fmt.Errorf("读取 sub2api 响应失败: %w", err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("sub2api %s %s 返回 HTTP %d: %s", method, path, resp.StatusCode, extractAPIMessage(data))
	}
	var env struct {
		Code    json.RawMessage `json:"code"`
		Message string          `json:"message"`
		Data    json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(data, &env); err != nil {
		return fmt.Errorf("sub2api 响应解析失败: %w", err)
	}
	if len(env.Code) > 0 && !isSuccessCode(env.Code) {
		return fmt.Errorf("sub2api 返回错误: %s", env.Message)
	}
	if out != nil {
		if len(env.Data) == 0 || string(env.Data) == "null" {
			return fmt.Errorf("sub2api 未返回数据")
		}
		if err := json.Unmarshal(env.Data, out); err != nil {
			return fmt.Errorf("sub2api 数据解析失败: %w", err)
		}
	}
	return nil
}

func isSuccessCode(raw json.RawMessage) bool {
	s := strings.TrimSpace(string(raw))
	return s == "0" || s == `"0"` || strings.EqualFold(s, `"success"`) || s == "200"
}

func extractAPIMessage(data []byte) string {
	var e struct {
		Code    any    `json:"code"`
		Message string `json:"message"`
		Error   string `json:"error"`
	}
	if json.Unmarshal(data, &e) == nil {
		if e.Message != "" {
			return truncateString(e.Message, 300)
		}
		if e.Error != "" {
			return truncateString(e.Error, 300)
		}
	}
	return truncateString(strings.TrimSpace(string(data)), 300)
}

func (c *Sub2APIClient) Ping(ctx context.Context) (string, error) {
	var d struct {
		Version string `json:"version"`
	}
	if err := c.do(ctx, http.MethodGet, "/api/v1/admin/system/version", nil, nil, &d); err != nil {
		return "", err
	}
	return d.Version, nil
}

func (c *Sub2APIClient) ListAccounts(ctx context.Context) ([]sub2Account, error) {
	var all []sub2Account
	seen := map[int64]bool{}
	for page := 1; page <= 200; page++ {
		q := url.Values{}
		q.Set("page", strconv.Itoa(page))
		q.Set("page_size", "100")
		var d struct {
			Items []sub2Account `json:"items"`
			Total int           `json:"total"`
			Page  int           `json:"page"`
			Pages int           `json:"pages"`
		}
		if err := c.do(ctx, http.MethodGet, "/api/v1/admin/accounts", q, nil, &d); err != nil {
			return nil, err
		}
		for _, it := range d.Items {
			if !seen[it.ID] {
				seen[it.ID] = true
				all = append(all, it)
			}
		}
		if len(d.Items) == 0 {
			break
		}
		if d.Pages > 0 && page >= d.Pages {
			break
		}
		if d.Total > 0 && len(all) >= d.Total {
			break
		}
		if len(d.Items) < 100 {
			break
		}
	}
	return all, nil
}

func (c *Sub2APIClient) ListProxies(ctx context.Context) ([]sub2Proxy, error) {
	var all []sub2Proxy
	seen := map[int64]bool{}
	for page := 1; page <= 100; page++ {
		q := url.Values{}
		q.Set("page", strconv.Itoa(page))
		q.Set("page_size", "100")
		var d struct {
			Items []sub2Proxy `json:"items"`
			Total int         `json:"total"`
			Pages int         `json:"pages"`
		}
		if err := c.do(ctx, http.MethodGet, "/api/v1/admin/proxies", q, nil, &d); err != nil {
			return nil, err
		}
		for _, it := range d.Items {
			if !seen[it.ID] {
				seen[it.ID] = true
				all = append(all, it)
			}
		}
		if len(d.Items) == 0 {
			break
		}
		if d.Pages > 0 && page >= d.Pages {
			break
		}
		if d.Total > 0 && len(all) >= d.Total {
			break
		}
		if len(d.Items) < 100 {
			break
		}
	}
	return all, nil
}

func (c *Sub2APIClient) CreateProxy(ctx context.Context, in proxyInput) (int64, error) {
	var d struct {
		ID int64 `json:"id"`
	}
	if err := c.do(ctx, http.MethodPost, "/api/v1/admin/proxies", nil, in, &d); err != nil {
		return 0, err
	}
	if d.ID == 0 {
		return 0, fmt.Errorf("sub2api 创建代理后未返回代理 ID")
	}
	return d.ID, nil
}

func (c *Sub2APIClient) DeleteProxy(ctx context.Context, proxyID int64) error {
	u := fmt.Sprintf("%s/api/v1/admin/proxies/%d", c.baseURL, proxyID)
	req, err := http.NewRequestWithContext(ctx, http.MethodDelete, u, nil)
	if err != nil {
		return err
	}
	if err := c.authorize(ctx, req); err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("请求 sub2api 失败: %w", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return fmt.Errorf("读取 sub2api 响应失败: %w", err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("sub2api DELETE /api/v1/admin/proxies/%d 返回 HTTP %d: %s", proxyID, resp.StatusCode, extractAPIMessage(body))
	}
	return nil
}

func (c *Sub2APIClient) UpdateAccountProxy(ctx context.Context, accountID, proxyID int64) (*sub2Account, error) {
	body := map[string]any{"proxy_id": proxyID}
	var d sub2Account
	if err := c.do(ctx, http.MethodPut, fmt.Sprintf("/api/v1/admin/accounts/%d", accountID), nil, body, &d); err != nil {
		return nil, err
	}
	return &d, nil
}

func (c *Sub2APIClient) GetAccount(ctx context.Context, accountID int64) (*sub2Account, error) {
	var d sub2Account
	if err := c.do(ctx, http.MethodGet, fmt.Sprintf("/api/v1/admin/accounts/%d", accountID), nil, nil, &d); err != nil {
		return nil, err
	}
	return &d, nil
}
