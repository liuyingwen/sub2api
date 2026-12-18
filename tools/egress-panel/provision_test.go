package main

import (
	"encoding/json"
	"regexp"
	"strings"
	"testing"
)

func TestRandomUUIDv4(t *testing.T) {
	id, err := randomUUIDv4()
	if err != nil {
		t.Fatal(err)
	}
	re := regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)
	if !re.MatchString(id) {
		t.Fatalf("bad uuid: %s", id)
	}
}

func TestBuildExitRealityServerConfig(t *testing.T) {
	raw, err := buildExitRealityServerConfig(443, "11111111-2222-4333-8444-555555555555", "xtls-rprx-vision", "www.apple.com", "private-key", "0123456789abcdef")
	if err != nil {
		t.Fatal(err)
	}
	var cfg map[string]any
	if err := json.Unmarshal(raw, &cfg); err != nil {
		t.Fatal(err)
	}
	inbounds := cfg["inbounds"].([]any)
	in := inbounds[0].(map[string]any)
	if in["port"].(float64) != 443 || in["protocol"] != "vless" {
		t.Fatalf("inbound = %v", in)
	}
	stream := in["streamSettings"].(map[string]any)
	reality := stream["realitySettings"].(map[string]any)
	if reality["dest"] != "www.apple.com:443" || reality["privateKey"] != "private-key" {
		t.Fatalf("reality = %v", reality)
	}
	names := reality["serverNames"].([]any)
	if names[0] != "www.apple.com" {
		t.Fatalf("serverNames = %v", names)
	}
}

func TestSSHProvisionNormalize(t *testing.T) {
	req := &sshProvisionRequest{
		Name: "新机器", SSHHost: " 1.2.3.4 ", SSHPort: 0, SSHUser: "", SSHKey: "-----BEGIN OPENSSH PRIVATE KEY-----\nabc\n-----END OPENSSH PRIVATE KEY-----",
		ExitPort: 0, SNI: "",
	}
	if err := req.normalize(); err != nil {
		t.Fatalf("normalize: %v", err)
	}
	if req.SSHPort != 22 || req.SSHUser != "root" || req.ExitPort != 443 || req.ConnectAddress != "1.2.3.4" || req.SNI != "www.apple.com" {
		t.Fatalf("normalized = %+v", req)
	}
	bad := []*sshProvisionRequest{
		{SSHHost: "-oProxyCommand=evil", SSHKey: "PRIVATE KEY"},
		{SSHHost: "1.2.3.4", SSHUser: "root; rm -rf /", SSHKey: "PRIVATE KEY"},
		{SSHHost: "1.2.3.4", SSHKey: ""},
		{SSHHost: "1.2.3.4", SSHKey: "PRIVATE KEY", ExitPort: 70000},
		{SSHHost: "1.2.3.4", SSHKey: "PRIVATE KEY", SNI: "bad domain"},
	}
	for i, r := range bad {
		if err := r.normalize(); err == nil {
			t.Fatalf("bad case %d accepted", i)
		}
	}
}

func TestPreflightScriptHasPort(t *testing.T) {
	script := preflightScript(24443)
	if !strings.Contains(script, "24443") || !strings.Contains(script, "systemctl") || !strings.Contains(script, "CONFLICT") {
		t.Fatalf("unexpected preflight script")
	}
}

func TestParseX25519Output(t *testing.T) {
	cases := []string{
		"PrivateKey: AAA\nPublicKey: BBB\n",
		"Private key: AAA\nPublic key: BBB\n",
		"Private key: AAA\nPublic key: BBB\nMldsa65Seed: CCC\n",
		"PrivateKey: AAA\nPassword (PublicKey): BBB\nHash32: CCC\n",
	}
	for _, c := range cases {
		priv, pub, err := parseX25519Output(c)
		if err != nil {
			t.Fatalf("parse %q: %v", c, err)
		}
		if priv != "AAA" || pub != "BBB" {
			t.Fatalf("got %s %s", priv, pub)
		}
	}
	if _, _, err := parseX25519Output("garbage"); err == nil {
		t.Fatal("expected error")
	}
}
