package main

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

//go:embed web/index.html
var webFS embed.FS

type Config struct {
	Sub2APIURL     string
	Sub2APIKey     string
	XrayBin        string
	XrayAPI        string
	XrayAPIPort    int
	XrayConfig     string
	StateFile      string
	ListenAddr     string
	InboundBind    string
	ProxyHost      string
	PortBase       int
	PortLimit      int
	HealthInterval time.Duration
	ProbeTimeout   time.Duration
	HealthURL      string
}

type Server struct {
	cfg    *Config
	sub    *Sub2APIClient
	xray   *XrayManager
	mu     sync.RWMutex
	state  *State
	opMu   sync.Mutex
	direct string

	cacheMu       sync.Mutex
	cacheAccounts []sub2Account
	cacheProxies  []sub2Proxy
	cacheAt       time.Time
	cacheWarn     string
}

type userError struct {
	status int
	msg    string
}

func (e *userError) Error() string { return e.msg }

func badRequest(msg string) error {
	return &userError{status: http.StatusBadRequest, msg: msg}
}

func notFound(msg string) error {
	return &userError{status: http.StatusNotFound, msg: msg}
}

func conflict(msg string) error {
	return &userError{status: http.StatusConflict, msg: msg}
}

func envOr(key, def string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return def
}

func envInt(key string, def int) int {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return def
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		log.Fatalf("环境变量 %s 必须是整数", key)
	}
	return n
}

func envDuration(key string, def time.Duration) time.Duration {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return def
	}
	d, err := time.ParseDuration(v)
	if err != nil {
		log.Fatalf("环境变量 %s 不是合法时长（如 30m、15s）", key)
	}
	return d
}

func loadConfig() (*Config, error) {
	// 可选：不配置时，面板只能经 sub2api 管理后台访问，用 sub2api 附带的委托令牌回调管理接口
	key := strings.TrimSpace(os.Getenv("SUB2API_ADMIN_KEY"))
	cfg := &Config{
		Sub2APIURL:     envOr("SUB2API_URL", "http://sub2api:8080"),
		Sub2APIKey:     key,
		XrayBin:        envOr("XRAY_BIN", "/usr/bin/xray"),
		XrayAPI:        envOr("XRAY_API", "xray:10085"),
		XrayAPIPort:    envInt("XRAY_API_PORT", 10085),
		XrayConfig:     envOr("XRAY_CONFIG", "/data/xray/config.json"),
		StateFile:      envOr("STATE_FILE", "/data/state.json"),
		ListenAddr:     envOr("LISTEN_ADDR", ":18080"),
		InboundBind:    envOr("INBOUND_BIND", "0.0.0.0"),
		ProxyHost:      envOr("SUB2API_PROXY_HOST", "xray"),
		PortBase:       envInt("PORT_BASE", 21001),
		PortLimit:      envInt("PORT_LIMIT", 500),
		HealthInterval: envDuration("HEALTH_INTERVAL", 30*time.Minute),
		ProbeTimeout:   envDuration("PROBE_TIMEOUT", 15*time.Second),
		HealthURL:      envOr("HEALTH_URL", "https://api.ipify.org"),
	}
	if cfg.PortBase < 1 || cfg.PortLimit < 1 || cfg.PortBase+cfg.PortLimit > 65536 {
		return nil, errors.New("PORT_BASE/PORT_LIMIT 配置无效")
	}
	return cfg, nil
}

func writeFileAtomic(path string, data []byte, perm os.FileMode) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".tmp-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpName)
		}
	}()
	if err := tmp.Chmod(perm); err != nil {
		tmp.Close()
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		return err
	}
	cleanup = false
	return nil
}

func detectDirectIP(ctx context.Context, url string) string {
	cctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	client := &http.Client{Timeout: 8 * time.Second}
	req, err := http.NewRequestWithContext(cctx, http.MethodGet, url, nil)
	if err != nil {
		return ""
	}
	req.Header.Set("User-Agent", "egress-panel/1.0")
	resp, err := client.Do(req)
	if err != nil {
		return ""
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 256))
	if err != nil {
		return ""
	}
	ip := strings.TrimSpace(string(body))
	if net.ParseIP(ip) == nil {
		return ""
	}
	return ip
}

func main() {
	log.SetFlags(log.LstdFlags)
	cfg, err := loadConfig()
	if err != nil {
		log.Fatalf("配置错误: %v", err)
	}
	if err := os.MkdirAll(filepath.Dir(cfg.StateFile), 0o700); err != nil {
		log.Fatalf("创建数据目录失败: %v", err)
	}
	if err := os.MkdirAll(filepath.Dir(cfg.XrayConfig), 0o755); err != nil {
		log.Fatalf("创建 Xray 配置目录失败: %v", err)
	}
	st, err := loadState(cfg.StateFile)
	if err != nil {
		log.Fatalf("加载状态失败: %v", err)
	}
	xm := &XrayManager{
		bin:         cfg.XrayBin,
		apiAddr:     cfg.XrayAPI,
		configPath:  cfg.XrayConfig,
		inboundBind: cfg.InboundBind,
		apiPort:     cfg.XrayAPIPort,
	}
	s := &Server{
		cfg:   cfg,
		sub:   NewSub2APIClient(cfg.Sub2APIURL, cfg.Sub2APIKey),
		xray:  xm,
		state: st,
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	if err := xm.startup(ctx, cloneProfiles(st.Profiles)); err != nil {
		log.Fatalf("初始化 Xray 配置失败: %v", err)
	}
	s.direct = detectDirectIP(ctx, cfg.HealthURL)

	mux := http.NewServeMux()
	s.routes(mux)
	httpSrv := &http.Server{
		Addr:              cfg.ListenAddr,
		Handler:           delegationMiddleware(mux),
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	ln, err := net.Listen("tcp", cfg.ListenAddr)
	if err != nil {
		log.Fatalf("监听 %s 失败: %v", cfg.ListenAddr, err)
	}
	s.startHealthLoop(ctx)

	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		_ = httpSrv.Shutdown(shutdownCtx)
	}()

	log.Printf("egress-panel 已启动: listen=%s sub2api=%s xray_api=%s profiles=%d proxy_host=%s",
		cfg.ListenAddr, cfg.Sub2APIURL, cfg.XrayAPI, len(st.Profiles), cfg.ProxyHost)
	if err := httpSrv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatalf("HTTP 服务异常: %v", err)
	}
	log.Printf("egress-panel 已停止")
}

// delegationMiddleware 把 sub2api 附带的委托令牌放进请求 context（见 sub2api.go）。
func delegationMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if token := r.Header.Get(delegationHeader); token != "" {
			r = r.WithContext(withDelegation(r.Context(), token))
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) routes(mux *http.ServeMux) {
	mux.HandleFunc("GET /{$}", s.handleIndex)
	mux.HandleFunc("GET /api/status", s.handleStatus)
	mux.HandleFunc("GET /api/profiles", s.handleListProfiles)
	mux.HandleFunc("POST /api/profiles", s.handleCreateProfile)
	mux.HandleFunc("GET /api/profiles/{id}", s.handleGetProfile)
	mux.HandleFunc("PUT /api/profiles/{id}", s.handleUpdateProfile)
	mux.HandleFunc("DELETE /api/profiles/{id}", s.handleDeleteProfile)
	mux.HandleFunc("POST /api/profiles/{id}/probe", s.handleProbeProfile)
	mux.HandleFunc("POST /api/profiles/{id}/sync", s.handleSyncProfile)
	mux.HandleFunc("GET /api/accounts", s.handleAccounts)
	mux.HandleFunc("POST /api/assign", s.handleAssign)
	mux.HandleFunc("POST /api/unassign", s.handleUnassign)
	mux.HandleFunc("POST /api/subscription/parse", s.handleParseSubscription)
	mux.HandleFunc("POST /api/subscription/import", s.handleImportSubscription)
	mux.HandleFunc("POST /api/machines/provision", s.handleProvisionMachine)
}

func (s *Server) handleIndex(w http.ResponseWriter, r *http.Request) {
	data, err := webFS.ReadFile("web/index.html")
	if err != nil {
		http.Error(w, "index not found", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(data)
}

func (s *Server) handleStatus(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 6*time.Second)
	defer cancel()
	version, pingErr := s.sub.Ping(ctx)
	xrayOK := false
	conn, err := net.DialTimeout("tcp", s.cfg.XrayAPI, 800*time.Millisecond)
	if err == nil {
		xrayOK = true
		_ = conn.Close()
	}
	s.mu.RLock()
	profileCount := len(s.state.Profiles)
	s.mu.RUnlock()
	resp := map[string]any{
		"ok":         true,
		"time":       time.Now(),
		"sub2api":    map[string]any{"ok": pingErr == nil, "url": s.cfg.Sub2APIURL, "version": version, "error": errString(pingErr)},
		"xray":       map[string]any{"ok": xrayOK, "api": s.cfg.XrayAPI, "error": errorStringIf(!xrayOK, "Xray API 不可达")},
		"direct_ip":  s.direct,
		"profiles":   profileCount,
		"proxy_host": s.cfg.ProxyHost,
		"port_base":  s.cfg.PortBase,
	}
	writeJSON(w, http.StatusOK, resp)
}

func errString(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

func errorStringIf(cond bool, msg string) string {
	if cond {
		return msg
	}
	return ""
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, status int, format string, args ...any) {
	writeJSON(w, status, map[string]string{"error": fmt.Sprintf(format, args...)})
}
