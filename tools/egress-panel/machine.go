package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"regexp"
	"strings"
)

// machineRequest describes one upstream machine/node in structured form. The
// handler turns it into the same single Xray outbound object that the advanced
// JSON editor accepts.
type machineRequest struct {
	Kind string `json:"kind"`
	// Common
	Address string `json:"address"`
	Port    int    `json:"port"`
	// HTTP/HTTPS/SOCKS proxies
	Username string `json:"username,omitempty"`
	Password string `json:"password,omitempty"`
	SNI      string `json:"sni,omitempty"`
	Insecure bool   `json:"insecure,omitempty"`
	// VLESS Reality
	UUID        string `json:"uuid,omitempty"`
	Flow        string `json:"flow,omitempty"`
	ServerName  string `json:"server_name,omitempty"`
	PublicKey   string `json:"public_key,omitempty"`
	ShortID     string `json:"short_id,omitempty"`
	Fingerprint string `json:"fingerprint,omitempty"`
}

var hostnameRe = regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9.-]*[A-Za-z0-9])?$`)

func validHostArg(s string) bool {
	s = strings.TrimSpace(s)
	if s == "" || len(s) > 255 || strings.HasPrefix(s, "-") {
		return false
	}
	for _, r := range s {
		if r <= 0x20 || r == 0x7f {
			return false
		}
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9',
			r == '.', r == '-', r == '_', r == ':', r == '[', r == ']':
		default:
			return false
		}
	}
	return true
}

func validSNI(s string) bool {
	s = strings.TrimSpace(s)
	return len(s) > 0 && len(s) <= 253 && hostnameRe.MatchString(s)
}

func validPort(p int) bool { return p >= 1 && p <= 65535 }

func (m *machineRequest) BuildOutbound() (json.RawMessage, error) {
	kind := strings.ToLower(strings.TrimSpace(m.Kind))
	address := strings.TrimSpace(m.Address)
	if !validHostArg(address) {
		return nil, errors.New("机器地址无效")
	}
	if !validPort(m.Port) {
		return nil, errors.New("机器端口无效")
	}
	switch kind {
	case "http-proxy", "https-proxy", "socks5-proxy":
		if strings.TrimSpace(m.Password) != "" && strings.TrimSpace(m.Username) == "" {
			return nil, errors.New("填写密码时必须同时填写用户名")
		}
		server := map[string]any{"address": address, "port": m.Port}
		if m.Username != "" {
			server["users"] = []any{map[string]any{"user": m.Username, "pass": m.Password}}
		}
		var out map[string]any
		if kind == "socks5-proxy" {
			out = map[string]any{
				"protocol": "socks",
				"settings": map[string]any{"servers": []any{server}},
			}
		} else {
			out = map[string]any{
				"protocol": "http",
				"settings": map[string]any{"servers": []any{server}},
			}
			if kind == "https-proxy" {
				sni := strings.TrimSpace(m.SNI)
				if sni == "" && net.ParseIP(address) == nil {
					sni = address
				}
				tls := map[string]any{}
				if sni != "" {
					if !validSNI(sni) {
						return nil, errors.New("TLS SNI 域名无效")
					}
					tls["serverName"] = sni
				}
				if m.Insecure {
					tls["allowInsecure"] = true
				}
				out["streamSettings"] = map[string]any{
					"network":     "tcp",
					"security":    "tls",
					"tlsSettings": tls,
				}
			}
		}
		return json.Marshal(out)
	case "vless-reality":
		serverName := strings.TrimSpace(m.ServerName)
		if serverName == "" {
			serverName = strings.TrimSpace(m.SNI)
		}
		if !validSNI(serverName) {
			return nil, errors.New("Reality 伪装域名（serverName）无效")
		}
		if strings.TrimSpace(m.UUID) == "" {
			return nil, errors.New("缺少 UUID")
		}
		if strings.TrimSpace(m.PublicKey) == "" {
			return nil, errors.New("缺少 Reality Public Key")
		}
		flow := strings.TrimSpace(m.Flow)
		if flow == "" {
			flow = "xtls-rprx-vision"
		}
		fp := strings.TrimSpace(m.Fingerprint)
		if fp == "" {
			fp = "chrome"
		}
		out := map[string]any{
			"protocol": "vless",
			"settings": map[string]any{
				"vnext": []any{map[string]any{
					"address": address,
					"port":    m.Port,
					"users": []any{map[string]any{
						"id":         strings.TrimSpace(m.UUID),
						"flow":       flow,
						"encryption": "none",
					}},
				}},
			},
			"streamSettings": map[string]any{
				"network":  "tcp",
				"security": "reality",
				"realitySettings": map[string]any{
					"serverName":  serverName,
					"fingerprint": fp,
					"publicKey":   strings.TrimSpace(m.PublicKey),
					"shortId":     strings.TrimSpace(m.ShortID),
					"spiderX":     "",
				},
			},
		}
		return json.Marshal(out)
	default:
		return nil, fmt.Errorf("不支持的机器类型 %q", m.Kind)
	}
}

func (m *machineRequest) Hops() ([]byte, error) {
	outbound, err := m.BuildOutbound()
	if err != nil {
		return nil, err
	}
	return json.Marshal([]json.RawMessage{outbound})
}

// buildVLESSRealityOutbound builds a client outbound from concrete VLESS
// Reality parameters. It is shared by structured machine creation and SSH
// provisioning.
func buildVLESSRealityOutbound(address string, port int, uuid, flow, serverName, publicKey, shortID, fingerprint string) (json.RawMessage, error) {
	if flow == "" {
		flow = "xtls-rprx-vision"
	}
	if fingerprint == "" {
		fingerprint = "chrome"
	}
	m := &machineRequest{
		Kind:        "vless-reality",
		Address:     address,
		Port:        port,
		UUID:        uuid,
		Flow:        flow,
		ServerName:  serverName,
		PublicKey:   publicKey,
		ShortID:     shortID,
		Fingerprint: fingerprint,
	}
	return m.BuildOutbound()
}
