package main

import (
	"encoding/base64"
	"strings"
	"testing"
)

const sampleSubscription = `
mixed-port: 7890
proxies:
  - name: "家宽2-线路机中继"
    type: vless
    server: line2.openedchat.com
    port: 443
    uuid: 11111111-2222-4333-8444-555555555555
    network: tcp
    tls: true
    udp: true
    flow: xtls-rprx-vision
    servername: www.apple.com
    client-fingerprint: chrome
    reality-opts:
      public-key: abc123
      short-id: 0123456789abcdef
  - name: "不支持节点"
    type: ss
    server: example.com
    port: 8388
    cipher: aes-128-gcm
    password: test
`

func TestParseClashSubscription(t *testing.T) {
	proxies, err := parseClashSubscription([]byte(sampleSubscription))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if len(proxies) != 2 {
		t.Fatalf("len = %d", len(proxies))
	}
	nodes := summarizeSubscription(proxies)
	if len(nodes) != 2 {
		t.Fatalf("nodes len = %d", len(nodes))
	}
	if !nodes[0].Supported || nodes[0].Index != 0 || nodes[0].Summary == "" {
		t.Fatalf("node0 = %+v", nodes[0])
	}
	if nodes[1].Supported || nodes[1].Reason == "" {
		t.Fatalf("node1 should be unsupported: %+v", nodes[1])
	}
	m, _, err := clashNodeToMachine(proxies[0])
	if err != nil {
		t.Fatalf("clashNodeToMachine: %v", err)
	}
	if m.Kind != "vless-reality" || m.Address != "line2.openedchat.com" || m.Port != 443 || m.ServerName != "www.apple.com" || m.PublicKey != "abc123" {
		t.Fatalf("machine = %+v", m)
	}
	if _, err := m.BuildOutbound(); err != nil {
		t.Fatalf("build outbound: %v", err)
	}
}

func TestParseBase64Subscription(t *testing.T) {
	encoded := base64.StdEncoding.EncodeToString([]byte(sampleSubscription))
	proxies, err := parseClashSubscription([]byte(encoded))
	if err != nil {
		t.Fatalf("parse base64: %v", err)
	}
	if len(proxies) != 2 {
		t.Fatalf("len = %d", len(proxies))
	}
}

func TestParseInvalidSubscription(t *testing.T) {
	if _, err := parseClashSubscription([]byte("not a subscription")); err == nil {
		t.Fatal("expected error")
	}
	if _, err := parseClashSubscription([]byte("proxies: []")); err == nil {
		t.Fatal("expected error")
	}
}

func TestSubscriptionCredentialsNotInSummary(t *testing.T) {
	proxies, err := parseClashSubscription([]byte(sampleSubscription))
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range summarizeSubscription(proxies) {
		joined := n.Name + n.Summary + n.Reason
		if strings.Contains(joined, "11111111-2222-4333-8444-555555555555") || strings.Contains(joined, "abc123") {
			t.Fatalf("summary leaked credentials: %+v", n)
		}
	}
}
