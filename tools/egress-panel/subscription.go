package main

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"

	"gopkg.in/yaml.v3"
)

type clashSubscription struct {
	Proxies []clashProxy `yaml:"proxies"`
}

type clashProxy struct {
	Name              string            `yaml:"name"`
	Type              string            `yaml:"type"`
	Server            string            `yaml:"server"`
	Port              int               `yaml:"port"`
	UUID              string            `yaml:"uuid"`
	Network           string            `yaml:"network"`
	TLS               bool              `yaml:"tls"`
	Flow              string            `yaml:"flow"`
	Servername        string            `yaml:"servername"`
	SNI               string            `yaml:"sni"`
	ClientFingerprint string            `yaml:"client-fingerprint"`
	RealityOpts       *clashRealityOpts `yaml:"reality-opts"`
}

type clashRealityOpts struct {
	PublicKey string `yaml:"public-key"`
	ShortID   string `yaml:"short-id"`
	SpiderX   string `yaml:"spider-x"`
}

func fetchClashSubscription(ctx context.Context, rawURL string) ([]clashProxy, error) {
	rawURL = strings.TrimSpace(rawURL)
	u, err := url.Parse(rawURL)
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return nil, badRequest("订阅 URL 必须是 http/https 地址")
	}
	cctx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(cctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, errors.New("订阅 URL 无效")
	}
	req.Header.Set("User-Agent", "clash.meta")
	client := &http.Client{Timeout: 25 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		// Do not include the request URL in errors: subscription URLs often
		// contain credentials/tokens.
		return nil, errors.New("订阅拉取失败（网络错误或超时）")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("订阅拉取失败: HTTP %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return nil, errors.New("读取订阅内容失败")
	}
	return parseClashSubscription(data)
}

func parseClashSubscription(data []byte) ([]clashProxy, error) {
	try := func(b []byte) ([]clashProxy, error) {
		var doc clashSubscription
		if err := yaml.Unmarshal(b, &doc); err != nil {
			return nil, err
		}
		if len(doc.Proxies) == 0 {
			return nil, errors.New("no proxies")
		}
		return doc.Proxies, nil
	}
	if proxies, err := try(data); err == nil {
		return proxies, nil
	}
	compact := strings.Map(func(r rune) rune {
		switch r {
		case ' ', '\n', '\r', '\t':
			return -1
		}
		return r
	}, string(data))
	for _, enc := range []*base64.Encoding{base64.StdEncoding, base64.RawStdEncoding, base64.URLEncoding, base64.RawURLEncoding} {
		if decoded, err := enc.DecodeString(compact); err == nil {
			if proxies, err := try(decoded); err == nil {
				return proxies, nil
			}
		}
	}
	return nil, errors.New("订阅内容无法解析（需要 Clash YAML）")
}

func clashNodeToMachine(p clashProxy) (*machineRequest, string, error) {
	typ := strings.ToLower(strings.TrimSpace(p.Type))
	if typ != "vless" {
		return nil, "", fmt.Errorf("暂不支持 %s 类型节点", typ)
	}
	if !p.TLS || p.RealityOpts == nil {
		return nil, "", errors.New("仅支持 VLESS Reality (TLS) 节点")
	}
	network := strings.ToLower(strings.TrimSpace(p.Network))
	if network != "" && network != "tcp" {
		return nil, "", fmt.Errorf("暂不支持 VLESS %s 传输", network)
	}
	serverName := strings.TrimSpace(p.Servername)
	if serverName == "" {
		serverName = strings.TrimSpace(p.SNI)
	}
	m := &machineRequest{
		Kind:        "vless-reality",
		Address:     strings.TrimSpace(p.Server),
		Port:        p.Port,
		UUID:        strings.TrimSpace(p.UUID),
		Flow:        strings.TrimSpace(p.Flow),
		ServerName:  serverName,
		PublicKey:   strings.TrimSpace(p.RealityOpts.PublicKey),
		ShortID:     strings.TrimSpace(p.RealityOpts.ShortID),
		Fingerprint: strings.TrimSpace(p.ClientFingerprint),
	}
	if _, err := m.BuildOutbound(); err != nil {
		return nil, "", err
	}
	summary := fmt.Sprintf("VLESS Reality · %s:%d", m.Address, m.Port)
	return m, summary, nil
}

type subscriptionNode struct {
	Index     int    `json:"index"`
	Name      string `json:"name"`
	Type      string `json:"type"`
	Server    string `json:"server"`
	Port      int    `json:"port"`
	Supported bool   `json:"supported"`
	Summary   string `json:"summary,omitempty"`
	Reason    string `json:"reason,omitempty"`
}

func summarizeSubscription(proxies []clashProxy) []subscriptionNode {
	nodes := make([]subscriptionNode, 0, len(proxies))
	for i, p := range proxies {
		name := strings.TrimSpace(p.Name)
		if name == "" {
			name = fmt.Sprintf("节点 %d", i+1)
		}
		n := subscriptionNode{
			Index:  i,
			Name:   name,
			Type:   p.Type,
			Server: strings.TrimSpace(p.Server),
			Port:   p.Port,
		}
		if _, summary, err := clashNodeToMachine(p); err == nil {
			n.Supported = true
			n.Summary = summary
		} else {
			n.Reason = err.Error()
		}
		nodes = append(nodes, n)
	}
	return nodes
}

type subscriptionParseRequest struct {
	URL string `json:"url"`
}

type subscriptionParseResponse struct {
	Nodes     []subscriptionNode `json:"nodes"`
	Total     int                `json:"total"`
	Supported int                `json:"supported"`
}

func (s *Server) handleParseSubscription(w http.ResponseWriter, r *http.Request) {
	var req subscriptionParseRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeProfileError(w, err)
		return
	}
	proxies, err := fetchClashSubscription(r.Context(), req.URL)
	if err != nil {
		writeProfileError(w, err)
		return
	}
	nodes := summarizeSubscription(proxies)
	resp := subscriptionParseResponse{Nodes: nodes, Total: len(nodes)}
	for _, n := range nodes {
		if n.Supported {
			resp.Supported++
		}
	}
	writeJSON(w, http.StatusOK, resp)
}

type subscriptionImportRequest struct {
	URL        string `json:"url"`
	Indices    []int  `json:"indices"`
	NamePrefix string `json:"name_prefix"`
}

type subscriptionImportItem struct {
	Index     int    `json:"index"`
	Name      string `json:"name"`
	OK        bool   `json:"ok"`
	Error     string `json:"error,omitempty"`
	ProfileID string `json:"profile_id,omitempty"`
	ProxyID   int64  `json:"proxy_id,omitempty"`
}

type subscriptionImportResponse struct {
	Success int                      `json:"success"`
	Failed  int                      `json:"failed"`
	Results []subscriptionImportItem `json:"results"`
}

func (s *Server) handleImportSubscription(w http.ResponseWriter, r *http.Request) {
	var req subscriptionImportRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeProfileError(w, err)
		return
	}
	if len(req.Indices) == 0 {
		writeErr(w, http.StatusBadRequest, "未选择节点")
		return
	}
	if len(req.Indices) > 30 {
		writeErr(w, http.StatusBadRequest, "一次最多导入 30 个节点")
		return
	}
	seen := map[int]bool{}
	for _, idx := range req.Indices {
		if idx < 0 || seen[idx] {
			writeErr(w, http.StatusBadRequest, "节点索引无效或重复")
			return
		}
		seen[idx] = true
	}
	prefix := strings.TrimSpace(req.NamePrefix)
	if utf8.RuneCountInString(prefix) > 30 {
		writeErr(w, http.StatusBadRequest, "名称前缀不能超过 30 个字符")
		return
	}
	proxies, err := fetchClashSubscription(r.Context(), req.URL)
	if err != nil {
		writeProfileError(w, err)
		return
	}
	s.opMu.Lock()
	defer s.opMu.Unlock()
	resp := subscriptionImportResponse{Results: make([]subscriptionImportItem, 0, len(req.Indices))}
	for _, idx := range req.Indices {
		item := subscriptionImportItem{Index: idx}
		if idx >= len(proxies) {
			item.Error = "节点索引超出范围"
			resp.Failed++
			resp.Results = append(resp.Results, item)
			continue
		}
		p := proxies[idx]
		nodeName := strings.TrimSpace(p.Name)
		if nodeName == "" {
			nodeName = fmt.Sprintf("节点-%d", idx+1)
		}
		name := nodeName
		if prefix != "" {
			name = prefix + "-" + nodeName
		}
		name = strings.TrimSpace(truncateRunes(name, 60))
		item.Name = name
		m, _, err := clashNodeToMachine(p)
		if err != nil {
			item.Error = err.Error()
			resp.Failed++
			resp.Results = append(resp.Results, item)
			continue
		}
		rawHops, err := m.Hops()
		if err != nil {
			item.Error = err.Error()
			resp.Failed++
			resp.Results = append(resp.Results, item)
			continue
		}
		hops, err := normalizeHops(rawHops)
		if err != nil {
			item.Error = err.Error()
			resp.Failed++
			resp.Results = append(resp.Results, item)
			continue
		}
		name, err = normalizeProfileName(name)
		if err != nil {
			item.Error = err.Error()
			resp.Failed++
			resp.Results = append(resp.Results, item)
			continue
		}
		item.Name = name
		profile, err := s.createProfileLocked(r.Context(), name, hops)
		if err != nil {
			item.Error = truncateString(err.Error(), 300)
			resp.Failed++
			resp.Results = append(resp.Results, item)
			continue
		}
		item.OK = true
		item.ProfileID = profile.ID
		item.ProxyID = profile.ProxyID
		resp.Success++
		resp.Results = append(resp.Results, item)
	}
	log.Printf("订阅导入完成: success=%d failed=%d", resp.Success, resp.Failed)
	writeJSON(w, http.StatusOK, resp)
}
