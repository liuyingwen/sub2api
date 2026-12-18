// Package egresspanel 把独立部署的出口管理面板（egress-panel）接进 sub2api 管理后台。
//
// 面板自身没有鉴权，只在内网监听。sub2api 在 /api/v1/egress-panel/ 下提供：
//   - 页面（GET /api/v1/egress-panel/）：从面板取 index.html，注入一段脚本，让面板发出的
//     相对路径 api/* 请求带上父页面（sub2api 管理后台）的管理员 JWT；页面本身不含数据，
//     不要求登录，但只允许同源 iframe 嵌入。
//   - 接口（/api/v1/egress-panel/api/*）：路由层先做管理员鉴权，再原样转发到面板的 /api/*。
//
// 转发时去掉 Authorization、Cookie、x-api-key，面板拿不到管理员凭据；改为附带一个只能访问
// 少数管理接口的短时委托令牌（见 delegation.go），面板用它回调 sub2api，因此面板不需要配置
// 管理员 Key。面板响应里的 Set-Cookie 会被丢弃。
package egresspanel

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"html"
	"io"
	"log"
	"net/http"
	"net/http/httputil"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

const (
	// RoutePrefix 是面板在 sub2api 中的挂载路径（相对 /api/v1）。
	RoutePrefix = "/egress-panel"

	indexFetchTimeout = 10 * time.Second
	maxIndexBytes     = 4 << 20
)

// Proxy 处理面板页面与接口转发。
type Proxy struct {
	target *url.URL
	client *http.Client
	api    *httputil.ReverseProxy
	// SubjectID 返回已通过管理员鉴权的用户 ID，用来签发委托令牌；由路由层注入（避免依赖 middleware 包）。
	SubjectID func(*gin.Context) (int64, bool)
}

// New 用面板的基础地址（如 http://egress-panel:18080）创建代理；地址为空返回 nil。
func New(rawURL string) (*Proxy, error) {
	rawURL = strings.TrimSpace(rawURL)
	if rawURL == "" {
		return nil, nil
	}
	target, err := url.Parse(rawURL)
	if err != nil {
		return nil, fmt.Errorf("egress panel url invalid: %w", err)
	}
	if (target.Scheme != "http" && target.Scheme != "https") || target.Host == "" {
		return nil, errors.New("egress panel url must be an absolute http(s) URL")
	}
	target.Path = strings.TrimRight(target.Path, "/")
	target.RawPath = ""

	p := &Proxy{
		target: target,
		client: &http.Client{Timeout: indexFetchTimeout},
	}
	p.api = &httputil.ReverseProxy{
		Rewrite: func(pr *httputil.ProxyRequest) {
			// 路由层已把面板路径写进 Out.URL.Path（见 ServeAPI），这里只换目标主机
			sub := pr.Out.URL.Path
			pr.SetURL(target)
			pr.Out.URL.Path = target.Path + sub
			pr.Out.URL.RawPath = ""
			pr.Out.Header.Del("Authorization")
			pr.Out.Header.Del("Cookie")
			pr.Out.Header.Del("X-Api-Key")
			pr.Out.Header.Del("Origin")
			pr.Out.Header.Del("Referer")
		},
		ModifyResponse: func(resp *http.Response) error {
			resp.Header.Del("Set-Cookie")
			return nil
		},
		ErrorHandler: func(w http.ResponseWriter, r *http.Request, err error) {
			if !errors.Is(err, context.Canceled) {
				log.Printf("[EgressPanel] proxy %s %s failed: %v", r.Method, r.URL.Path, err)
			}
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
			w.Header().Set("Cache-Control", "no-store")
			w.WriteHeader(http.StatusBadGateway)
			_, _ = w.Write([]byte(`{"error":"出口管理面板不可达"}`))
		},
	}
	return p, nil
}

// ServeAPI 把 /api/v1/egress-panel/api/<rest> 转发到面板的 /api/<rest>。调用前必须已完成管理员鉴权。
func (p *Proxy) ServeAPI(c *gin.Context) {
	rest := strings.TrimPrefix(c.Param("path"), "/")
	if rest == "" || strings.Contains(rest, "..") {
		c.JSON(http.StatusNotFound, gin.H{"error": "not found"})
		return
	}
	req := c.Request.Clone(c.Request.Context())
	req.URL.Path = "/api/" + rest
	req.URL.RawPath = ""
	// 浏览器带来的同名头一律丢弃，只放本次签发的令牌
	req.Header.Del(DelegationHeader)
	if p.SubjectID != nil {
		if uid, ok := p.SubjectID(c); ok {
			if token, err := MintDelegation(uid, time.Now()); err == nil {
				req.Header.Set(DelegationHeader, token)
			} else {
				log.Printf("[EgressPanel] mint delegation failed: %v", err)
			}
		}
	}
	p.api.ServeHTTP(c.Writer, req)
}

// ServeIndex 返回注入了鉴权脚本的面板页面。
func (p *Proxy) ServeIndex(c *gin.Context) {
	nonce, err := newNonce()
	if err != nil {
		c.String(http.StatusInternalServerError, "internal error")
		return
	}
	header := c.Writer.Header()
	header.Set("Cache-Control", "no-store")
	header.Set("X-Frame-Options", "SAMEORIGIN")
	header.Set("Content-Security-Policy", pageCSP(nonce))

	body, err := p.fetchIndex(c.Request.Context())
	if err != nil {
		log.Printf("[EgressPanel] fetch index failed: %v", err)
		c.Data(http.StatusBadGateway, "text/html; charset=utf-8", []byte(unavailablePage))
		return
	}
	c.Data(http.StatusOK, "text/html; charset=utf-8", InjectAuthShim(body, nonce))
}

func (p *Proxy) fetchIndex(ctx context.Context) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, indexFetchTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, p.target.String()+"/", nil)
	if err != nil {
		return nil, err
	}
	resp, err := p.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("unexpected status %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxIndexBytes+1))
	if err != nil {
		return nil, err
	}
	if len(body) > maxIndexBytes {
		return nil, errors.New("index too large")
	}
	return body, nil
}

// pageCSP 只放行带 nonce 的脚本；面板用 innerHTML 渲染，样式属性需要 'unsafe-inline'。
func pageCSP(nonce string) string {
	return "default-src 'none'; script-src 'nonce-" + nonce + "'; style-src 'self' 'unsafe-inline'; " +
		"img-src 'self' data:; font-src 'self' data:; connect-src 'self'; base-uri 'none'; " +
		"form-action 'none'; frame-ancestors 'self'"
}

var scriptOpenTag = regexp.MustCompile(`(?i)<script\b`)

// InjectAuthShim 给页面里的每个 <script> 加 nonce，并在第一个脚本之前插入鉴权脚本。
// 找不到 <script> 时插在 </head> 前；都没有时插在开头。
func InjectAuthShim(page []byte, nonce string) []byte {
	attr := ` nonce="` + html.EscapeString(nonce) + `"`
	page = scriptOpenTag.ReplaceAllFunc(page, func(tag []byte) []byte {
		return append(append([]byte{}, tag...), attr...)
	})
	shim := []byte("<script" + attr + ">" + authShimJS + "</script>\n")
	if loc := scriptOpenTag.FindIndex(page); loc != nil {
		return insertAt(page, loc[0], shim)
	}
	if idx := bytes.Index(bytes.ToLower(page), []byte("</head>")); idx >= 0 {
		return insertAt(page, idx, shim)
	}
	return append(shim, page...)
}

func insertAt(page []byte, idx int, chunk []byte) []byte {
	out := make([]byte, 0, len(page)+len(chunk))
	out = append(out, page[:idx]...)
	out = append(out, chunk...)
	return append(out, page[idx:]...)
}

func newNonce() (string, error) {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(buf), nil
}

// authShimJS 包装 window.fetch：面板只用相对路径 api/... 调接口，给这些请求带上
// sub2api 管理后台存在 localStorage 里的 JWT（同源 iframe 可读）；401 时请父页面刷新令牌后重试一次。
// 父页面不是 sub2api（例如直接在新标签页打开）时，仍能用当前登录态访问。
const authShimJS = `(function () {
  "use strict";
  var TOKEN_KEY = "auth_token";
  var nativeFetch = window.fetch.bind(window);
  function isPanelApi(input) {
    var raw = typeof input === "string" ? input : (input && input.url) || "";
    try {
      var u = new URL(raw, document.baseURI);
      return u.origin === location.origin && u.pathname.indexOf(location.pathname.replace(/[^/]*$/, "") + "api/") === 0;
    } catch (e) { return false; }
  }
  function withToken(init, token) {
    var next = Object.assign({}, init || {});
    var headers = new Headers(next.headers || {});
    if (token) headers.set("Authorization", "Bearer " + token);
    next.headers = headers;
    next.credentials = "omit";
    return next;
  }
  function bridge() {
    try { return window.parent && window.parent !== window ? window.parent.__SUB2API_EGRESS__ : null; } catch (e) { return null; }
  }
  window.fetch = function (input, init) {
    if (!isPanelApi(input)) return nativeFetch(input, init);
    var token = localStorage.getItem(TOKEN_KEY);
    return nativeFetch(input, withToken(init, token)).then(function (res) {
      var b = bridge();
      if (res.status !== 401 || !b || typeof b.refreshToken !== "function") return res;
      return Promise.resolve(b.refreshToken(token)).then(function (fresh) {
        return fresh ? nativeFetch(input, withToken(init, fresh)) : res;
      }, function () { return res; });
    });
  };
})();`

const unavailablePage = `<!DOCTYPE html><html lang="zh-CN"><head><meta charset="utf-8"><title>出口管理</title></head>` +
	`<body style="font-family:system-ui,sans-serif;padding:32px;color:#555">出口管理面板暂时不可达，请检查 egress-panel 容器是否运行。</body></html>`
