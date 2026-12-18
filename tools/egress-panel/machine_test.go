package main

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestHTTPSProxyMachineBuildOutbound(t *testing.T) {
	m := &machineRequest{
		Kind:     "https-proxy",
		Address:  "64.83.58.134",
		Port:     28443,
		Username: "user",
		Password: "p@ss word",
		SNI:      "us-res.wtfai.net",
	}
	raw, err := m.BuildOutbound()
	if err != nil {
		t.Fatalf("BuildOutbound: %v", err)
	}
	var obj map[string]any
	if err := json.Unmarshal(raw, &obj); err != nil {
		t.Fatal(err)
	}
	if obj["protocol"] != "http" {
		t.Fatalf("protocol = %v", obj["protocol"])
	}
	stream, _ := obj["streamSettings"].(map[string]any)
	if stream["security"] != "tls" {
		t.Fatalf("security = %v", stream["security"])
	}
	tls, _ := stream["tlsSettings"].(map[string]any)
	if tls["serverName"] != "us-res.wtfai.net" {
		t.Fatalf("serverName = %v", tls["serverName"])
	}
	settings, _ := obj["settings"].(map[string]any)
	servers, _ := settings["servers"].([]any)
	server, _ := servers[0].(map[string]any)
	if server["address"] != "64.83.58.134" || server["port"].(float64) != 28443 {
		t.Fatalf("server = %v", server)
	}
	users, _ := server["users"].([]any)
	u, _ := users[0].(map[string]any)
	if u["user"] != "user" || u["pass"] != "p@ss word" {
		t.Fatalf("users = %v", u)
	}
}

func TestSOCKS5MachineBuildOutbound(t *testing.T) {
	m := &machineRequest{Kind: "socks5-proxy", Address: "192.53.65.92", Port: 5093, Username: "u", Password: "p"}
	raw, err := m.BuildOutbound()
	if err != nil {
		t.Fatalf("BuildOutbound: %v", err)
	}
	var obj map[string]any
	_ = json.Unmarshal(raw, &obj)
	if obj["protocol"] != "socks" {
		t.Fatalf("protocol = %v", obj["protocol"])
	}
	if _, ok := obj["streamSettings"]; ok {
		t.Fatalf("socks proxy should not have TLS streamSettings")
	}
}

func TestVLESSRealityMachineBuildOutbound(t *testing.T) {
	m := &machineRequest{
		Kind:        "vless-reality",
		Address:     "line2.openedchat.com",
		Port:        443,
		UUID:        "11111111-2222-4333-8444-555555555555",
		ServerName:  "www.apple.com",
		PublicKey:   "abc123",
		ShortID:     "0123456789abcdef",
		Fingerprint: "chrome",
	}
	raw, err := m.BuildOutbound()
	if err != nil {
		t.Fatalf("BuildOutbound: %v", err)
	}
	var obj map[string]any
	_ = json.Unmarshal(raw, &obj)
	if obj["protocol"] != "vless" {
		t.Fatalf("protocol = %v", obj["protocol"])
	}
	stream, _ := obj["streamSettings"].(map[string]any)
	if stream["security"] != "reality" {
		t.Fatalf("security = %v", stream["security"])
	}
	reality, _ := stream["realitySettings"].(map[string]any)
	if reality["serverName"] != "www.apple.com" || reality["publicKey"] != "abc123" || reality["shortId"] != "0123456789abcdef" {
		t.Fatalf("reality = %v", reality)
	}
	settings, _ := obj["settings"].(map[string]any)
	vnext, _ := settings["vnext"].([]any)
	v, _ := vnext[0].(map[string]any)
	users, _ := v["users"].([]any)
	u, _ := users[0].(map[string]any)
	if u["flow"] != "xtls-rprx-vision" || u["encryption"] != "none" {
		t.Fatalf("user = %v", u)
	}
}

func TestMachineInvalidInputs(t *testing.T) {
	cases := []*machineRequest{
		{Kind: "https-proxy", Address: "", Port: 443},
		{Kind: "https-proxy", Address: "a.example.com", Port: 0},
		{Kind: "https-proxy", Address: "a.example.com", Port: 443, Password: "p"},
		{Kind: "vless-reality", Address: "a.example.com", Port: 443, UUID: "x", ServerName: "www.apple.com"},
		{Kind: "unknown", Address: "a.example.com", Port: 443},
	}
	for i, m := range cases {
		if _, err := m.BuildOutbound(); err == nil {
			t.Fatalf("case %d: expected error", i)
		}
	}
}

func TestHTTPSProxyWithIPRequiresSNIForCert(t *testing.T) {
	m := &machineRequest{Kind: "https-proxy", Address: "64.83.58.134", Port: 28443, SNI: ""}
	raw, err := m.BuildOutbound()
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), `"serverName"`) {
		t.Fatalf("unexpected serverName without SNI: %s", raw)
	}
}
