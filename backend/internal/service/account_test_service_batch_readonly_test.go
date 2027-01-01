package service

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/pkg/tlsfingerprint"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func batchReadOnlyTestConfig() *config.Config {
	return &config.Config{
		Security: config.SecurityConfig{
			URLAllowlist: config.URLAllowlistConfig{
				AllowInsecureHTTP: true,
				AllowPrivateHosts: true,
			},
		},
	}
}

type batchReadOnlyAccountRepoStub struct {
	AccountRepository
	account        *Account
	setErrorCalls  int
	updateExtraCnt int
	rateLimitCalls int
	tempUnschedCnt int
}

func (r *batchReadOnlyAccountRepoStub) GetByID(_ context.Context, _ int64) (*Account, error) {
	return r.account, nil
}

func (r *batchReadOnlyAccountRepoStub) SetError(_ context.Context, _ int64, _ string) error {
	r.setErrorCalls++
	return nil
}

func (r *batchReadOnlyAccountRepoStub) UpdateExtra(_ context.Context, _ int64, _ map[string]any) error {
	r.updateExtraCnt++
	return nil
}

func (r *batchReadOnlyAccountRepoStub) SetRateLimited(_ context.Context, _ int64, _ time.Time) error {
	r.rateLimitCalls++
	return nil
}

func (r *batchReadOnlyAccountRepoStub) SetTempUnschedulable(_ context.Context, _ int64, _ time.Time, _ string) error {
	r.tempUnschedCnt++
	return nil
}

type batchReadOnlyUpstreamStub struct {
	statusCode int
	respBody   string
	respHeader http.Header
	delay      time.Duration
	lastBody   []byte
	callCount  int
}

func (u *batchReadOnlyUpstreamStub) Do(req *http.Request, _ string, _ int64, _ int) (*http.Response, error) {
	return u.DoWithTLS(req, "", 0, 0, nil)
}

func (u *batchReadOnlyUpstreamStub) DoWithTLS(req *http.Request, _ string, _ int64, _ int, _ *tlsfingerprint.Profile) (*http.Response, error) {
	u.callCount++
	if req.Body != nil {
		u.lastBody, _ = io.ReadAll(req.Body)
	}
	if u.delay > 0 {
		select {
		case <-time.After(u.delay):
		case <-req.Context().Done():
			return nil, req.Context().Err()
		}
	}
	hdr := u.respHeader
	if hdr == nil {
		hdr = http.Header{"Content-Type": []string{"text/event-stream"}}
	}
	return &http.Response{
		StatusCode: u.statusCode,
		Header:     hdr,
		Body:       io.NopCloser(strings.NewReader(u.respBody)),
	}, nil
}

func TestAccountTestReadOnlyClaudeForwardsCustomPromptAndSkipsSetError(t *testing.T) {
	gin.SetMode(gin.TestMode)

	account := &Account{
		ID:          11,
		Name:        "claude-key",
		Platform:    PlatformAnthropic,
		Type:        AccountTypeAPIKey,
		Status:      StatusActive,
		Credentials: map[string]any{"api_key": "sk-ant-test"},
	}
	repo := &batchReadOnlyAccountRepoStub{account: account}
	upstream := &batchReadOnlyUpstreamStub{
		statusCode: http.StatusForbidden,
		respBody:   `{"error":{"message":"forbidden"}}`,
	}
	svc := &AccountTestService{accountRepo: repo, httpUpstream: upstream, cfg: batchReadOnlyTestConfig()}

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/admin/accounts/11/test", bytes.NewReader(nil))

	err := svc.TestAccountConnection(c, 11, "claude-sonnet-4-6", "生成鹈鹕SVG HTML", "", AccountTestOptions{
		ReadOnly:        true,
		MaxTokens:       16384,
		ReasoningEffort: "max",
	})
	require.Error(t, err)
	require.Equal(t, 0, repo.setErrorCalls, "read-only test must not mutate account error state on 403")

	var sent map[string]any
	require.NoError(t, json.Unmarshal(upstream.lastBody, &sent))
	require.EqualValues(t, 16384, sent["max_tokens"])
	require.Equal(t, map[string]any{"type": "adaptive"}, sent["thinking"])
	require.Equal(t, map[string]any{"effort": "max"}, sent["output_config"])
	msgs, ok := sent["messages"].([]any)
	require.True(t, ok)
	require.Len(t, msgs, 1)
	require.Equal(t, "生成鹈鹕SVG HTML", msgs[0].(map[string]any)["content"])
}

func TestAccountTestReadOnlyOpenAIResponsesForwardsPromptAndSkipsMutations(t *testing.T) {
	gin.SetMode(gin.TestMode)

	account := &Account{
		ID:          22,
		Name:        "openai-key",
		Platform:    PlatformOpenAI,
		Type:        AccountTypeAPIKey,
		Status:      StatusActive,
		Credentials: map[string]any{"api_key": "sk-openai-test", "base_url": "https://amr-link.open-design.ai"},
		Extra:       map[string]any{"openai_responses_supported": true},
	}
	repo := &batchReadOnlyAccountRepoStub{account: account}
	upstream := &batchReadOnlyUpstreamStub{
		statusCode: http.StatusUnauthorized,
		respBody:   `{"error":{"message":"bad key"}}`,
	}
	svc := &AccountTestService{accountRepo: repo, httpUpstream: upstream, cfg: batchReadOnlyTestConfig()}

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/admin/accounts/22/test", bytes.NewReader(nil))

	err := svc.TestAccountConnection(c, 22, "deepseek-v4.1-flash", "画一只骑自行车的鹈鹕", "", AccountTestOptions{
		ReadOnly:        true,
		MaxTokens:       16384,
		ReasoningEffort: "max",
	})
	require.Error(t, err)
	require.Equal(t, 0, repo.setErrorCalls)
	require.Equal(t, 0, repo.updateExtraCnt)
	require.Equal(t, 0, repo.rateLimitCalls)
	var sent map[string]any
	require.NoError(t, json.Unmarshal(upstream.lastBody, &sent))
	_, hasInstructions := sent["instructions"]
	require.False(t, hasInstructions, "read-only batch prompt on third-party API key must not inject Codex CLI instructions")
	require.Equal(t, map[string]any{"effort": "max"}, sent["reasoning"])
	require.Contains(t, string(upstream.lastBody), "画一只骑自行车的鹈鹕")
	require.Equal(t, "xhigh", resolveOpenAITestReasoningEffort("max", "gpt-5.2"))
}

func TestAccountTestReadOnlyGrokSkipsObserveAndForwardsPrompt(t *testing.T) {
	gin.SetMode(gin.TestMode)

	account := &Account{
		ID:          33,
		Name:        "grok-key",
		Platform:    PlatformGrok,
		Type:        AccountTypeAPIKey,
		Status:      StatusActive,
		Credentials: map[string]any{"api_key": "xai-test-key"},
	}
	repo := &batchReadOnlyAccountRepoStub{account: account}
	upstream := &batchReadOnlyUpstreamStub{
		statusCode: http.StatusPaymentRequired,
		respBody:   `{"error":{"message":"payment required"}}`,
	}
	svc := &AccountTestService{accountRepo: repo, httpUpstream: upstream, cfg: batchReadOnlyTestConfig()}

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/admin/accounts/33/test", bytes.NewReader(nil))

	err := svc.TestAccountConnection(c, 33, "grok-4", "pelican html prompt", "", AccountTestOptions{
		ReadOnly: true,
	})
	require.Error(t, err)
	require.Equal(t, 0, repo.tempUnschedCnt, "read-only Grok probe must not mark account temp_unschedulable")
	require.Equal(t, 0, repo.updateExtraCnt)
	require.Contains(t, string(upstream.lastBody), "pelican html prompt")
}

func TestAccountTestCNAdaptiveCustomPromptRunsSingleChannel(t *testing.T) {
	gin.SetMode(gin.TestMode)

	account := &Account{
		ID:          44,
		Name:        "deepseek-adaptive",
		Platform:    PlatformDeepseek,
		Type:        AccountTypeAPIKey,
		Status:      StatusActive,
		Credentials: map[string]any{"api_key": "sk-ds-test", "base_url": "https://api.deepseek.com"},
	}
	repo := &batchReadOnlyAccountRepoStub{account: account}
	upstream := &batchReadOnlyUpstreamStub{
		statusCode: http.StatusOK,
		respBody:   "data: {\"choices\":[{\"delta\":{\"content\":\"<svg></svg>\"}}]}\n\ndata: [DONE]\n\n",
	}
	svc := &AccountTestService{accountRepo: repo, httpUpstream: upstream, cfg: batchReadOnlyTestConfig()}

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/admin/accounts/44/test", bytes.NewReader(nil))

	err := svc.TestAccountConnection(c, 44, "deepseek-chat", "生成鹈鹕SVG HTML", "", AccountTestOptions{
		ReadOnly: true,
	})
	require.NoError(t, err)
	require.Equal(t, 1, upstream.callCount, "custom prompt should probe only the primary endpoint instead of concatenating 3 protocol probes")
	require.Contains(t, w.Body.String(), `\u003csvg\u003e\u003c/svg\u003e`)
}

func TestAccountTestSSEKeepaliveFlushesDuringSilentWait(t *testing.T) {
	gin.SetMode(gin.TestMode)

	prevInterval := accountTestSSEKeepaliveInterval
	accountTestSSEKeepaliveInterval = 20 * time.Millisecond
	t.Cleanup(func() { accountTestSSEKeepaliveInterval = prevInterval })

	account := &Account{
		ID:       66,
		Name:     "slow-openai-oauth",
		Platform: PlatformOpenAI,
		Type:     AccountTypeOAuth,
		Status:   StatusActive,
		Credentials: map[string]any{
			"access_token": "oauth-test-token",
		},
	}
	repo := &batchReadOnlyAccountRepoStub{account: account}
	upstream := &batchReadOnlyUpstreamStub{
		statusCode: http.StatusOK,
		delay:      95 * time.Millisecond,
		respBody:   "data: {\"type\":\"response.output_text.delta\",\"delta\":\"<html>ok</html>\"}\n\ndata: {\"type\":\"response.completed\",\"response\":{\"status\":\"completed\"}}\n\n",
	}
	svc := &AccountTestService{accountRepo: repo, httpUpstream: upstream, cfg: batchReadOnlyTestConfig()}

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/admin/accounts/66/test", bytes.NewReader(nil))

	err := svc.TestAccountConnection(c, 66, "gpt-6.3-astra", "pelican html", "", AccountTestOptions{
		ReadOnly: true,
	})
	require.NoError(t, err)
	body := w.Body.String()
	require.Contains(t, body, ": keepalive\n\n")
	require.Contains(t, body, `"type":"test_complete"`)
}

func TestAccountTestReadOnlyAllowsInactiveAndUnschedulableAccounts(t *testing.T) {
	gin.SetMode(gin.TestMode)

	for _, tc := range []struct {
		name        string
		status      string
		schedulable bool
	}{
		{name: "inactive account", status: "inactive", schedulable: false},
		{name: "paused unschedulable account", status: StatusActive, schedulable: false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			account := &Account{
				ID:          77,
				Name:        tc.name,
				Platform:    PlatformOpenAI,
				Type:        AccountTypeAPIKey,
				Status:      tc.status,
				Schedulable: tc.schedulable,
				Credentials: map[string]any{"api_key": "sk-openai-test", "base_url": "https://api.openai.com"},
				Extra:       map[string]any{"openai_responses_supported": true},
			}
			repo := &batchReadOnlyAccountRepoStub{account: account}
			upstream := &batchReadOnlyUpstreamStub{
				statusCode: http.StatusOK,
				respBody:   "data: {\"type\":\"response.output_text.delta\",\"delta\":\"<html>ok</html>\"}\n\ndata: {\"type\":\"response.completed\",\"response\":{\"status\":\"completed\"}}\n\n",
			}
			svc := &AccountTestService{accountRepo: repo, httpUpstream: upstream, cfg: batchReadOnlyTestConfig()}

			w := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(w)
			c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/admin/accounts/77/test", bytes.NewReader(nil))

			err := svc.TestAccountConnection(c, 77, "gpt-5.4", "pelican html", "", AccountTestOptions{
				ReadOnly: true,
			})
			require.NoError(t, err)
			require.Contains(t, w.Body.String(), `"type":"test_complete"`)
			require.Equal(t, tc.status, account.Status)
			require.Equal(t, tc.schedulable, account.Schedulable)
			require.Equal(t, 0, repo.setErrorCalls)
			require.Equal(t, 0, repo.updateExtraCnt)
		})
	}
}
