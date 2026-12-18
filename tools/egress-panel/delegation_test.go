package main

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestSub2APIClientCredential(t *testing.T) {
	var gotKey, gotDelegation string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotKey, gotDelegation = r.Header.Get("x-api-key"), r.Header.Get(delegationHeader)
		_, _ = w.Write([]byte(`{"code":0,"data":{"version":"v1"}}`))
	}))
	defer srv.Close()

	// 未配置 Key：用请求带来的委托令牌
	c := NewSub2APIClient(srv.URL, "")
	if _, err := c.Ping(withDelegation(context.Background(), "egp1.token")); err != nil {
		t.Fatal(err)
	}
	if gotKey != "" || gotDelegation != "egp1.token" {
		t.Fatalf("expected delegation header, got key=%q delegation=%q", gotKey, gotDelegation)
	}

	// 两者都没有：不发请求，直接报错
	gotDelegation = ""
	if _, err := c.Ping(context.Background()); !errors.Is(err, errNoCredential) {
		t.Fatalf("expected errNoCredential, got %v", err)
	}

	// 配置了 Key：保持旧行为
	c = NewSub2APIClient(srv.URL, "admin-key")
	if _, err := c.Ping(withDelegation(context.Background(), "egp1.token")); err != nil {
		t.Fatal(err)
	}
	if gotKey != "admin-key" || gotDelegation != "" {
		t.Fatalf("expected admin key, got key=%q delegation=%q", gotKey, gotDelegation)
	}
}

func TestDelegationMiddlewareStoresToken(t *testing.T) {
	var got string
	h := delegationMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = delegationFrom(context.WithoutCancel(r.Context()))
	}))
	req := httptest.NewRequest(http.MethodGet, "/api/status", nil)
	req.Header.Set(delegationHeader, "egp1.abc")
	h.ServeHTTP(httptest.NewRecorder(), req)
	if got != "egp1.abc" {
		t.Fatalf("token not propagated: %q", got)
	}
}
