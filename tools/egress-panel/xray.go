package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

type configError struct {
	err error
}

func (e *configError) Error() string { return "Xray 配置校验失败: " + e.err.Error() }
func (e *configError) Unwrap() error { return e.err }

type XrayManager struct {
	bin         string
	apiAddr     string
	configPath  string
	inboundBind string
	apiPort     int
}

func profileInboundTag(id string) string { return "in-" + id }

func ruleTag(p *Profile) string {
	return fmt.Sprintf("rule-%s-g%d", p.ID, p.Generation)
}

func exitTag(p *Profile) string {
	return fmt.Sprintf("exit-%s-g%d", p.ID, p.Generation)
}

func hopTag(p *Profile, idx int) string {
	if idx == len(p.Hops)-1 {
		return exitTag(p)
	}
	return fmt.Sprintf("hop-%s-g%d-%d", p.ID, p.Generation, idx)
}

func profileRouteRule(p *Profile) map[string]any {
	return map[string]any{
		"type":        "field",
		"inboundTag":  []any{profileInboundTag(p.ID)},
		"outboundTag": exitTag(p),
		"ruleTag":     ruleTag(p),
	}
}

func profileInbound(bind string, p *Profile) map[string]any {
	return map[string]any{
		"tag":      profileInboundTag(p.ID),
		"listen":   bind,
		"port":     p.Port,
		"protocol": "socks",
		"settings": map[string]any{
			"auth": "password",
			"accounts": []any{
				map[string]any{"user": p.Username, "pass": p.Password},
			},
			"udp": false,
		},
	}
}

func parseHopURL(raw string) (map[string]any, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Scheme == "" || u.Host == "" {
		return nil, errors.New("无效的代理 URL")
	}
	scheme := strings.ToLower(u.Scheme)
	host := u.Hostname()
	if host == "" {
		return nil, errors.New("代理 URL 缺少主机")
	}
	portStr := u.Port()
	switch scheme {
	case "http":
		if portStr == "" {
			portStr = "80"
		}
	case "https":
		if portStr == "" {
			portStr = "443"
		}
	case "socks", "socks5", "socks5h":
		if portStr == "" {
			portStr = "1080"
		}
	default:
		return nil, fmt.Errorf("不支持的 URL 协议 %q（支持 http/https/socks5/socks5h，其他协议请用 Xray outbound JSON）", scheme)
	}
	port, err := strconv.Atoi(portStr)
	if err != nil || port < 1 || port > 65535 {
		return nil, errors.New("代理 URL 端口无效")
	}
	if u.Path != "" && u.Path != "/" {
		return nil, errors.New("代理 URL 不应包含路径")
	}
	insecure := false
	if q := u.Query(); len(q) > 0 {
		for k, vals := range q {
			if k == "insecure" && len(vals) == 1 && (vals[0] == "1" || strings.EqualFold(vals[0], "true")) {
				insecure = true
				continue
			}
			return nil, fmt.Errorf("代理 URL 含不支持的参数 %q", k)
		}
	}
	username, password := "", ""
	if u.User != nil {
		username = u.User.Username()
		if pw, ok := u.User.Password(); ok {
			password = pw
		}
	}
	if username == "" && password != "" {
		return nil, errors.New("代理 URL 缺少用户名")
	}
	server := map[string]any{"address": host, "port": port}
	if username != "" {
		server["users"] = []any{map[string]any{"user": username, "pass": password}}
	}
	if scheme == "http" || scheme == "https" {
		out := map[string]any{
			"protocol": "http",
			"settings": map[string]any{"servers": []any{server}},
		}
		if scheme == "https" {
			tls := map[string]any{"serverName": host}
			if insecure {
				tls["allowInsecure"] = true
			}
			out["streamSettings"] = map[string]any{
				"network":     "tcp",
				"security":    "tls",
				"tlsSettings": tls,
			}
		}
		return out, nil
	}
	return map[string]any{
		"protocol": "socks",
		"settings": map[string]any{"servers": []any{server}},
	}, nil
}

func buildHop(raw json.RawMessage, tag, prevTag string) (map[string]any, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return nil, errors.New("出站配置为空")
	}
	var out map[string]any
	if trimmed[0] == '"' {
		var s string
		if err := json.Unmarshal(trimmed, &s); err != nil {
			return nil, errors.New("URL 格式错误")
		}
		var err error
		out, err = parseHopURL(s)
		if err != nil {
			return nil, err
		}
	} else {
		if err := json.Unmarshal(trimmed, &out); err != nil || out == nil {
			return nil, errors.New("必须是 URL 字符串或 Xray outbound JSON 对象")
		}
		proto, _ := out["protocol"].(string)
		if strings.TrimSpace(proto) == "" {
			return nil, errors.New("缺少 protocol")
		}
	}
	out["tag"] = tag
	if prevTag != "" {
		out["proxySettings"] = map[string]any{"tag": prevTag}
	} else {
		delete(out, "proxySettings")
	}
	return out, nil
}

func hopOutbounds(p *Profile) ([]map[string]any, []string, error) {
	if len(p.Hops) == 0 {
		return nil, nil, errors.New("未配置出站链路")
	}
	outs := make([]map[string]any, 0, len(p.Hops))
	tags := make([]string, 0, len(p.Hops))
	for i, raw := range p.Hops {
		tag := hopTag(p, i)
		prev := ""
		if i > 0 {
			prev = tags[i-1]
		}
		out, err := buildHop(raw, tag, prev)
		if err != nil {
			return nil, nil, fmt.Errorf("第 %d 跳: %w", i+1, err)
		}
		outs = append(outs, out)
		tags = append(tags, tag)
	}
	return outs, tags, nil
}

func (x *XrayManager) buildConfig(profiles []*Profile) (map[string]any, error) {
	inbounds := []any{
		map[string]any{
			"tag":      "api",
			"listen":   "0.0.0.0",
			"port":     x.apiPort,
			"protocol": "dokodemo-door",
			"settings": map[string]any{"address": "127.0.0.1"},
		},
	}
	outbounds := []any{
		map[string]any{"tag": "blocked", "protocol": "blackhole"},
	}
	rules := []any{
		map[string]any{"type": "field", "inboundTag": []any{"api"}, "outboundTag": "api"},
	}
	seenPorts := map[int]bool{}
	seenIDs := map[string]bool{}
	for _, p := range profiles {
		if p == nil {
			continue
		}
		if p.ID == "" || p.Port < 1 || p.Port > 65535 || p.Username == "" || p.Password == "" {
			return nil, fmt.Errorf("出口配置数据不完整")
		}
		if seenIDs[p.ID] {
			return nil, fmt.Errorf("出口 ID 重复")
		}
		if seenPorts[p.Port] {
			return nil, fmt.Errorf("本地端口冲突: %d", p.Port)
		}
		seenIDs[p.ID] = true
		seenPorts[p.Port] = true
		outs, _, err := hopOutbounds(p)
		if err != nil {
			return nil, fmt.Errorf("出口 %q: %w", p.Name, err)
		}
		for _, o := range outs {
			outbounds = append(outbounds, o)
		}
		rules = append(rules, profileRouteRule(p))
		inbounds = append(inbounds, profileInbound(x.inboundBind, p))
	}
	return map[string]any{
		"log":       map[string]any{"loglevel": "warning"},
		"api":       map[string]any{"tag": "api", "services": []any{"HandlerService", "RoutingService"}},
		"inbounds":  inbounds,
		"outbounds": outbounds,
		"routing":   map[string]any{"domainStrategy": "AsIs", "rules": rules},
	}, nil
}

func (x *XrayManager) renderAndValidate(ctx context.Context, profiles []*Profile) ([]byte, error) {
	cfg, err := x.buildConfig(profiles)
	if err != nil {
		return nil, &configError{err: err}
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return nil, &configError{err: err}
	}
	data = append(data, '\n')
	dir, err := os.MkdirTemp("", "egress-xray-test-*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	testPath := filepath.Join(dir, "config.json")
	if err := os.WriteFile(testPath, data, 0o600); err != nil {
		return nil, err
	}
	vctx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	cmd := exec.CommandContext(vctx, x.bin, "run", "-test", "-c", testPath)
	out, err := cmd.CombinedOutput()
	if err != nil {
		msg := strings.TrimSpace(string(out))
		if msg == "" {
			msg = err.Error()
		}
		msg = strings.ReplaceAll(msg, "\n", " | ")
		return nil, &configError{err: errors.New(truncateString(msg, 700))}
	}
	return data, nil
}

// validateRawConfig runs `xray run -test` against an arbitrary config JSON.
func (x *XrayManager) validateRawConfig(ctx context.Context, data []byte) error {
	dir, err := os.MkdirTemp("", "egress-xray-validate-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	path := filepath.Join(dir, "config.json")
	if err := os.WriteFile(path, data, 0o600); err != nil {
		return err
	}
	cctx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	cmd := exec.CommandContext(cctx, x.bin, "run", "-test", "-c", path)
	out, err := cmd.CombinedOutput()
	if err != nil {
		msg := strings.TrimSpace(string(out))
		if msg == "" {
			msg = err.Error()
		}
		return errors.New(truncateString(strings.ReplaceAll(msg, "\n", " | "), 700))
	}
	return nil
}

// x25519 generates a Reality key pair using the bundled Xray binary.
func (x *XrayManager) x25519(ctx context.Context) (string, string, error) {
	cctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(cctx, x.bin, "x25519")
	out, err := cmd.CombinedOutput()
	if err != nil {
		return "", "", fmt.Errorf("生成 Reality 密钥失败")
	}
	return parseX25519Output(string(out))
}

func parseX25519Output(out string) (string, string, error) {
	var priv, pub string
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		idx := strings.Index(line, ":")
		if idx < 0 {
			continue
		}
		key := strings.ToLower(strings.TrimSpace(line[:idx]))
		key = strings.NewReplacer(" ", "", "_", "", "-", "").Replace(key)
		val := strings.TrimSpace(line[idx+1:])
		switch {
		case strings.Contains(key, "privatekey"), key == "privkey":
			priv = val
		case strings.Contains(key, "publickey"), key == "pubkey":
			pub = val
		}
	}
	if priv == "" || pub == "" {
		return "", "", errors.New("无法解析 xray x25519 输出")
	}
	return priv, pub, nil
}

func (x *XrayManager) writeConfig(data []byte) error {
	return writeFileAtomic(x.configPath, data, 0o600)
}

func (x *XrayManager) startup(ctx context.Context, profiles []*Profile) error {
	if err := os.MkdirAll(filepath.Dir(x.configPath), 0o755); err != nil {
		return err
	}
	data, err := x.renderAndValidate(ctx, profiles)
	if err != nil {
		return err
	}
	return x.writeConfig(data)
}

func (x *XrayManager) api(ctx context.Context, sub string, extra ...string) (string, error) {
	cctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	args := []string{"api", sub, "-s", x.apiAddr, "-t", "15"}
	args = append(args, extra...)
	cmd := exec.CommandContext(cctx, x.bin, args...)
	var buf bytes.Buffer
	cmd.Stdout = &buf
	cmd.Stderr = &buf
	err := cmd.Run()
	out := strings.TrimSpace(buf.String())
	if err != nil {
		msg := out
		if msg == "" {
			msg = err.Error()
		}
		return out, fmt.Errorf("xray api %s 失败: %s", sub, truncateString(strings.ReplaceAll(msg, "\n", " | "), 400))
	}
	return out, nil
}

func (x *XrayManager) apiWithJSON(ctx context.Context, sub string, payload any, opts ...string) error {
	b, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	f, err := os.CreateTemp("", "egress-xray-api-*.json")
	if err != nil {
		return err
	}
	name := f.Name()
	defer os.Remove(name)
	if err := f.Chmod(0o600); err != nil {
		f.Close()
		return err
	}
	if _, err := f.Write(b); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	args := append(append([]string{}, opts...), name)
	_, err = x.api(ctx, sub, args...)
	return err
}

func (x *XrayManager) addOutbounds(ctx context.Context, outs []map[string]any) error {
	return x.apiWithJSON(ctx, "ado", map[string]any{"outbounds": outs})
}

func (x *XrayManager) addInbound(ctx context.Context, p *Profile) error {
	return x.apiWithJSON(ctx, "adi", map[string]any{"inbounds": []any{profileInbound(x.inboundBind, p)}})
}

func (x *XrayManager) addRule(ctx context.Context, p *Profile) error {
	return x.apiWithJSON(ctx, "adrules", map[string]any{
		"routing": map[string]any{"rules": []any{profileRouteRule(p)}},
	}, "-append")
}

func (x *XrayManager) removeRule(ctx context.Context, p *Profile) error {
	_, err := x.api(ctx, "rmrules", ruleTag(p))
	return err
}

func (x *XrayManager) removeInbound(ctx context.Context, p *Profile) error {
	_, err := x.api(ctx, "rmi", profileInboundTag(p.ID))
	return err
}

func (x *XrayManager) removeOutbounds(ctx context.Context, tags []string) error {
	var firstErr error
	for i := len(tags) - 1; i >= 0; i-- {
		if _, err := x.api(ctx, "rmo", tags[i]); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}

func (x *XrayManager) applyProfileAdd(ctx context.Context, p *Profile) error {
	outs, tags, err := hopOutbounds(p)
	if err != nil {
		return err
	}
	if err := x.addOutbounds(ctx, outs); err != nil {
		return err
	}
	ruleAdded := false
	if err := x.addRule(ctx, p); err != nil {
		_ = x.removeOutbounds(context.Background(), tags)
		return err
	}
	ruleAdded = true
	if err := x.addInbound(ctx, p); err != nil {
		if ruleAdded {
			_ = x.removeRule(context.Background(), p)
		}
		_ = x.removeOutbounds(context.Background(), tags)
		return err
	}
	return nil
}

// removeProfileLive removes a profile's live Xray objects. It is used for
// rollback and cleanup.
func (x *XrayManager) removeProfileLive(ctx context.Context, p *Profile) error {
	cctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	var firstErr error
	if err := x.removeInbound(cctx, p); err != nil && !isNotFoundErr(err) && firstErr == nil {
		firstErr = err
	}
	if err := x.removeRule(cctx, p); err != nil && !isNotFoundErr(err) && firstErr == nil {
		firstErr = err
	}
	_, tags, err := hopOutbounds(p)
	if err == nil {
		if err := x.removeOutbounds(cctx, tags); err != nil && !isNotFoundErr(err) && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}

func isNotFoundErr(err error) bool {
	if err == nil {
		return false
	}
	s := strings.ToLower(err.Error())
	return strings.Contains(s, "not enough information") || strings.Contains(s, "not found")
}

// applyProfileUpdateHops switches an existing profile to a new hop chain. The
// caller must provide newP with Generation = oldP.Generation + 1. New outbounds
// and a new rule are added before the old rule is removed, so new connections
// stay on the old exit until the switchover and are never sent to a missing
// outbound.
func (x *XrayManager) applyProfileUpdateHops(ctx context.Context, oldP, newP *Profile) error {
	if oldP.Generation == newP.Generation {
		return errors.New("更新出口时必须递增 generation")
	}
	newOuts, newTags, err := hopOutbounds(newP)
	if err != nil {
		return err
	}
	_, oldTags, err := hopOutbounds(oldP)
	if err != nil {
		return err
	}
	if err := x.addOutbounds(ctx, newOuts); err != nil {
		return err
	}
	cleanupNew := func() {
		cctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		_ = x.removeRule(cctx, newP)
		_ = x.removeOutbounds(cctx, newTags)
	}
	if err := x.addRule(ctx, newP); err != nil {
		cleanupNew()
		return err
	}
	if err := x.removeRule(ctx, oldP); err != nil {
		// Old rule is still active (it appears first in the routing table), so
		// removing the new rule and outbounds restores the previous state.
		cleanupNew()
		return fmt.Errorf("切换路由失败: %w", err)
	}
	cctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	for i := len(oldTags) - 1; i >= 0; i-- {
		if _, err := x.api(cctx, "rmo", oldTags[i]); err != nil {
			log.Printf("清理旧出口 %s 失败: %v", oldTags[i], err)
		}
	}
	return nil
}

func hopSummary(raw json.RawMessage) string {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return "（空）"
	}
	if trimmed[0] == '"' {
		var s string
		if err := json.Unmarshal(trimmed, &s); err != nil {
			return "（无法解析）"
		}
		u, err := url.Parse(s)
		if err != nil || u.Host == "" {
			return "（无法解析）"
		}
		if u.User != nil {
			u.User = url.UserPassword(u.User.Username(), "***")
		}
		return u.String()
	}
	var obj map[string]any
	if err := json.Unmarshal(trimmed, &obj); err != nil {
		return "（无法解析）"
	}
	proto, _ := obj["protocol"].(string)
	if proto == "" {
		proto = "unknown"
	}
	addr := ""
	if settings, ok := obj["settings"].(map[string]any); ok {
		addr = firstServerAddress(settings["servers"])
		if addr == "" {
			addr = firstServerAddress(settings["vnext"])
		}
	}
	if addr != "" {
		return proto + " · " + addr
	}
	if proto == "freedom" {
		return "freedom（直连出站）"
	}
	return proto + " · 自定义出站"
}

func firstServerAddress(v any) string {
	arr, ok := v.([]any)
	if !ok || len(arr) == 0 {
		return ""
	}
	m, ok := arr[0].(map[string]any)
	if !ok {
		return ""
	}
	address := fmt.Sprintf("%v", m["address"])
	if address == "" || address == "<nil>" {
		return ""
	}
	if port, ok := m["port"]; ok {
		return address + ":" + fmt.Sprintf("%v", port)
	}
	return address
}
