package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

type sshProvisionRequest struct {
	Name           string `json:"name"`
	SSHHost        string `json:"ssh_host"`
	SSHPort        int    `json:"ssh_port"`
	SSHUser        string `json:"ssh_user"`
	SSHKey         string `json:"ssh_key"`
	ConnectAddress string `json:"connect_address"`
	ExitPort       int    `json:"exit_port"`
	SNI            string `json:"sni"`
}

type sshProvisionResponse struct {
	Profile profileView `json:"profile"`
	Warning string      `json:"warning,omitempty"`
}

var sshUserRe = regexp.MustCompile(`^[A-Za-z0-9._-]{1,64}$`)

func (r *sshProvisionRequest) normalize() error {
	r.SSHHost = strings.TrimSpace(r.SSHHost)
	r.SSHUser = strings.TrimSpace(r.SSHUser)
	r.ConnectAddress = strings.TrimSpace(r.ConnectAddress)
	r.SNI = strings.TrimSpace(r.SNI)
	if !validHostArg(r.SSHHost) {
		return badRequest("SSH 地址无效")
	}
	if r.SSHPort == 0 {
		r.SSHPort = 22
	}
	if !validPort(r.SSHPort) {
		return badRequest("SSH 端口无效")
	}
	if r.SSHUser == "" {
		r.SSHUser = "root"
	}
	if !sshUserRe.MatchString(r.SSHUser) {
		return badRequest("SSH 用户名无效")
	}
	if strings.TrimSpace(r.SSHKey) == "" {
		return badRequest("需要填写 SSH 私钥")
	}
	if len(r.SSHKey) > 64*1024 {
		return badRequest("SSH 私钥过大")
	}
	if !strings.Contains(r.SSHKey, "PRIVATE KEY") {
		return badRequest("SSH 私钥格式无效")
	}
	if r.ExitPort == 0 {
		r.ExitPort = 443
	}
	if !validPort(r.ExitPort) {
		return badRequest("出口端口无效")
	}
	if r.ConnectAddress == "" {
		r.ConnectAddress = r.SSHHost
	}
	if !validHostArg(r.ConnectAddress) {
		return badRequest("连接地址无效")
	}
	if r.SNI == "" {
		r.SNI = "www.apple.com"
	}
	if !validSNI(r.SNI) {
		return badRequest("伪装域名 SNI 无效")
	}
	return nil
}

func (s *Server) writeTempSSHKey(key string) (string, error) {
	key = strings.ReplaceAll(key, "\r\n", "\n")
	if !strings.HasSuffix(key, "\n") {
		key += "\n"
	}
	f, err := os.CreateTemp("", "egress-ssh-key-*")
	if err != nil {
		return "", err
	}
	name := f.Name()
	if err := f.Chmod(0o600); err != nil {
		f.Close()
		os.Remove(name)
		return "", err
	}
	if _, err := f.WriteString(key); err != nil {
		f.Close()
		os.Remove(name)
		return "", err
	}
	if err := f.Close(); err != nil {
		os.Remove(name)
		return "", err
	}
	return name, nil
}

func (s *Server) sshBaseArgs(req *sshProvisionRequest, keyPath string) []string {
	knownHosts := filepath.Join(filepath.Dir(s.cfg.StateFile), "ssh_known_hosts")
	_ = os.MkdirAll(filepath.Dir(knownHosts), 0o700)
	return []string{
		"-i", keyPath,
		"-p", strconv.Itoa(req.SSHPort),
		"-o", "IdentitiesOnly=yes",
		"-o", "IdentityAgent=none",
		"-o", "StrictHostKeyChecking=accept-new",
		"-o", "UserKnownHostsFile=" + knownHosts,
		"-o", "ConnectTimeout=10",
		"-o", "BatchMode=yes",
		"-o", "ServerAliveInterval=15",
		"-o", "ServerAliveCountMax=3",
		req.SSHUser + "@" + req.SSHHost,
	}
}

func sshRunError(out string, err error) error {
	msg := strings.TrimSpace(out)
	if msg == "" {
		msg = err.Error()
	}
	msg = strings.ReplaceAll(msg, "\n", " | ")
	return errors.New(truncateString(msg, 500))
}

func (s *Server) sshExecScript(ctx context.Context, keyPath string, req *sshProvisionRequest, script string, timeout time.Duration) (string, error) {
	cctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	args := append(s.sshBaseArgs(req, keyPath), "sh -s")
	cmd := exec.CommandContext(cctx, "ssh", args...)
	cmd.Stdin = strings.NewReader(script)
	var buf bytes.Buffer
	cmd.Stdout = &buf
	cmd.Stderr = &buf
	err := cmd.Run()
	if err != nil {
		if cctx.Err() == context.DeadlineExceeded {
			return buf.String(), errors.New("SSH 操作超时")
		}
		return buf.String(), sshRunError(buf.String(), err)
	}
	return buf.String(), nil
}

func (s *Server) sshExecStdin(ctx context.Context, keyPath string, req *sshProvisionRequest, command string, stdin io.Reader, timeout time.Duration) (string, error) {
	cctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	args := append(s.sshBaseArgs(req, keyPath), command)
	cmd := exec.CommandContext(cctx, "ssh", args...)
	cmd.Stdin = stdin
	var buf bytes.Buffer
	cmd.Stdout = &buf
	cmd.Stderr = &buf
	err := cmd.Run()
	if err != nil {
		if cctx.Err() == context.DeadlineExceeded {
			return buf.String(), errors.New("SSH 操作超时")
		}
		return buf.String(), sshRunError(buf.String(), err)
	}
	return buf.String(), nil
}

func parseKVOutput(out string) map[string]string {
	kv := map[string]string{}
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		idx := strings.IndexByte(line, '=')
		if idx <= 0 {
			continue
		}
		key := strings.TrimSpace(line[:idx])
		val := strings.TrimSpace(line[idx+1:])
		if key != "" {
			kv[key] = val
		}
	}
	return kv
}

func randomUUIDv4() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16]), nil
}

func buildExitRealityServerConfig(port int, uuid, flow, sni, privateKey, shortID string) ([]byte, error) {
	cfg := map[string]any{
		"log": map[string]any{"loglevel": "warning"},
		"inbounds": []any{map[string]any{
			"tag":      "vless-reality",
			"listen":   "0.0.0.0",
			"port":     port,
			"protocol": "vless",
			"settings": map[string]any{
				"clients":    []any{map[string]any{"id": uuid, "flow": flow}},
				"decryption": "none",
			},
			"streamSettings": map[string]any{
				"network":  "tcp",
				"security": "reality",
				"realitySettings": map[string]any{
					"show":        false,
					"dest":        sni + ":443",
					"xver":        0,
					"serverNames": []any{sni},
					"privateKey":  privateKey,
					"shortIds":    []any{shortID},
				},
			},
		}},
		"outbounds": []any{map[string]any{
			"tag":      "direct",
			"protocol": "freedom",
			"settings": map[string]any{},
		}},
	}
	return json.MarshalIndent(cfg, "", "  ")
}

func exitSystemdUnit() string {
	return `[Unit]
Description=Egress Panel Xray Exit
After=network-online.target
Wants=network-online.target

[Service]
Type=simple
ExecStart=/usr/local/bin/xray-egress run -c /etc/xray-egress/config.json
Restart=always
RestartSec=3
LimitNOFILE=65535

[Install]
WantedBy=multi-user.target
`
}

func preflightScript(port int) string {
	return fmt.Sprintf(`set -e
echo "UID=$(id -u)"
echo "ARCH=$(uname -m)"
if [ "$(id -u)" -ne 0 ]; then
  if sudo -n true 2>/dev/null; then echo "SUDO=yes"; else echo "SUDO=no"; fi
else
  echo "SUDO=root"
fi
if command -v systemctl >/dev/null 2>&1; then echo "SYSTEMD=yes"; else echo "SYSTEMD=no"; fi
if command -v base64 >/dev/null 2>&1; then echo "BASE64=yes"; else echo "BASE64=no"; fi
if [ -e /etc/systemd/system/xray-egress.service ] || [ -e /etc/xray-egress ] || [ -e /usr/local/bin/xray-egress ]; then
  echo "CONFLICT=yes"
else
  echo "CONFLICT=no"
fi
if command -v ss >/dev/null 2>&1; then
  if ss -ltn 2>/dev/null | awk 'NR>1 {print $4}' | grep -Eq '(^|:)%d$'; then echo "PORT=busy"; else echo "PORT=free"; fi
else
  echo "PORT=unknown"
fi
`, port)
}

func (s *Server) provisionMachine(ctx context.Context, name string, req *sshProvisionRequest) (*Profile, string, error) {
	keyPath, err := s.writeTempSSHKey(req.SSHKey)
	if err != nil {
		return nil, "", fmt.Errorf("创建临时 SSH 密钥失败")
	}
	defer os.Remove(keyPath)

	preflight, err := s.sshExecScript(ctx, keyPath, req, preflightScript(req.ExitPort), 20*time.Second)
	if err != nil {
		return nil, "", fmt.Errorf("SSH 预检失败: %w", err)
	}
	kv := parseKVOutput(preflight)
	var sudoPrefix string
	switch {
	case kv["SUDO"] == "root":
	case kv["SUDO"] == "yes":
		sudoPrefix = "sudo -n "
	default:
		return nil, "", errors.New("目标机器需要 root 或免密 sudo")
	}
	arch := strings.ToLower(kv["ARCH"])
	if arch != "x86_64" && arch != "amd64" {
		return nil, "", fmt.Errorf("暂只支持 x86_64 目标机器，当前为 %s", arch)
	}
	if kv["SYSTEMD"] != "yes" {
		return nil, "", errors.New("目标机器缺少 systemd")
	}
	if kv["BASE64"] != "yes" {
		return nil, "", errors.New("目标机器缺少 base64 命令")
	}
	if kv["CONFLICT"] == "yes" {
		return nil, "", errors.New("目标机器已存在 xray-egress 服务或文件，请先清理")
	}
	if kv["PORT"] == "busy" {
		return nil, "", fmt.Errorf("目标机器端口 %d 已被占用", req.ExitPort)
	}

	privateKey, publicKey, err := s.xray.x25519(ctx)
	if err != nil {
		return nil, "", err
	}
	uuid, err := randomUUIDv4()
	if err != nil {
		return nil, "", errors.New("生成 UUID 失败")
	}
	shortID, err := randomHex(8)
	if err != nil {
		return nil, "", errors.New("生成 shortId 失败")
	}
	flow := "xtls-rprx-vision"
	serverCfg, err := buildExitRealityServerConfig(req.ExitPort, uuid, flow, req.SNI, privateKey, shortID)
	if err != nil {
		return nil, "", err
	}
	if err := s.xray.validateRawConfig(ctx, serverCfg); err != nil {
		return nil, "", fmt.Errorf("Reality 服务端配置校验失败: %w", err)
	}
	clientOutbound, err := buildVLESSRealityOutbound(req.ConnectAddress, req.ExitPort, uuid, flow, req.SNI, publicKey, shortID, "chrome")
	if err != nil {
		return nil, "", err
	}

	binPath := s.cfg.XrayBin
	st, err := os.Stat(binPath)
	if err != nil || st.Size() < 1<<20 {
		return nil, "", errors.New("面板内部缺少可上传的 Xray 可执行文件")
	}
	binFile, err := os.Open(binPath)
	if err != nil {
		return nil, "", errors.New("无法读取面板内的 Xray 文件")
	}
	defer binFile.Close()

	touched := true
	cleanup := func() {
		if !touched {
			return
		}
		script := "set +e\n" +
			sudoPrefix + "systemctl disable --now xray-egress >/dev/null 2>&1\n" +
			sudoPrefix + "rm -f /etc/systemd/system/xray-egress.service /usr/local/bin/xray-egress\n" +
			sudoPrefix + "rm -rf /etc/xray-egress\n" +
			sudoPrefix + "systemctl daemon-reload >/dev/null 2>&1\n"
		_, _ = s.sshExecScript(context.Background(), keyPath, req, script, 25*time.Second)
	}

	uploadCmd := sudoPrefix + "tee /usr/local/bin/xray-egress >/dev/null && " +
		sudoPrefix + "chmod 0755 /usr/local/bin/xray-egress"
	if _, err := s.sshExecStdin(ctx, keyPath, req, uploadCmd, binFile, 150*time.Second); err != nil {
		cleanup()
		return nil, "", fmt.Errorf("上传 Xray 失败: %w", err)
	}
	configB64 := base64.StdEncoding.EncodeToString(serverCfg)
	unitB64 := base64.StdEncoding.EncodeToString([]byte(exitSystemdUnit()))
	installScript := "set -e\n" +
		sudoPrefix + "mkdir -p /etc/xray-egress\n" +
		"printf '%s' '" + configB64 + "' | base64 -d | " + sudoPrefix + "tee /etc/xray-egress/config.json >/dev/null\n" +
		sudoPrefix + "chmod 600 /etc/xray-egress/config.json\n" +
		"printf '%s' '" + unitB64 + "' | base64 -d | " + sudoPrefix + "tee /etc/systemd/system/xray-egress.service >/dev/null\n" +
		sudoPrefix + "chmod 644 /etc/systemd/system/xray-egress.service\n" +
		sudoPrefix + "systemctl daemon-reload\n" +
		sudoPrefix + "systemctl enable --now xray-egress\n" +
		sudoPrefix + "systemctl is-active --quiet xray-egress\n"
	if _, err := s.sshExecScript(ctx, keyPath, req, installScript, 45*time.Second); err != nil {
		diag := ""
		if d, derr := s.sshExecScript(ctx, keyPath, req, "set +e\n"+sudoPrefix+"journalctl -u xray-egress -n 20 --no-pager 2>&1 | tail -20\n"+sudoPrefix+"systemctl status xray-egress --no-pager -l 2>&1 | tail -20\n", 20*time.Second); derr == nil {
			diag = truncateString(strings.ReplaceAll(strings.TrimSpace(d), "\n", " | "), 500)
		}
		cleanup()
		if diag != "" {
			return nil, "", fmt.Errorf("启动 Xray 服务失败: %w（%s）", err, diag)
		}
		return nil, "", fmt.Errorf("启动 Xray 服务失败: %w", err)
	}

	warning := ""
	conn, derr := net.DialTimeout("tcp", net.JoinHostPort(strings.Trim(req.ConnectAddress, "[]"), strconv.Itoa(req.ExitPort)), 8*time.Second)
	if derr != nil {
		warning = fmt.Sprintf("服务已启动，但面板暂时连不上 %s:%d，请检查目标机器防火墙/云安全组是否放行该端口", req.ConnectAddress, req.ExitPort)
	} else {
		_ = conn.Close()
	}

	rawHops, _ := json.Marshal([]json.RawMessage{clientOutbound})
	hops, err := normalizeHops(rawHops)
	if err != nil {
		cleanup()
		return nil, "", err
	}
	s.opMu.Lock()
	profile, err := s.createProfileLocked(ctx, name, hops)
	s.opMu.Unlock()
	if err != nil {
		cleanup()
		return nil, "", err
	}
	// Wait briefly for the async health probe so the response can show the
	// actual exit IP when the path is already working.
	deadline := time.Now().Add(18 * time.Second)
	for time.Now().Before(deadline) {
		p := s.getProfileByID(profile.ID)
		if p == nil {
			break
		}
		if p.Health != nil && p.Health.CheckedAt != nil {
			profile = p
			break
		}
		time.Sleep(300 * time.Millisecond)
	}
	if p := s.getProfileByID(profile.ID); p != nil {
		profile = p
	}
	return profile, warning, nil
}

func (s *Server) handleProvisionMachine(w http.ResponseWriter, r *http.Request) {
	var req sshProvisionRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeProfileError(w, err)
		return
	}
	name, err := normalizeProfileName(req.Name)
	if err != nil {
		writeProfileError(w, err)
		return
	}
	if err := req.normalize(); err != nil {
		writeProfileError(w, err)
		return
	}
	for _, p := range s.snapshotProfiles() {
		if strings.EqualFold(p.Name, name) {
			writeErr(w, http.StatusConflict, "已存在同名出口")
			return
		}
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 4*time.Minute)
	defer cancel()
	profile, warning, err := s.provisionMachine(ctx, name, &req)
	if err != nil {
		writeProfileError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, sshProvisionResponse{
		Profile: s.viewProfile(profile, false),
		Warning: warning,
	})
}
