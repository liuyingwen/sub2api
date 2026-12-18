package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

type profileView struct {
	ID          string            `json:"id"`
	Name        string            `json:"name"`
	Port        int               `json:"port"`
	Username    string            `json:"username"`
	Password    string            `json:"password"`
	ProxyHost   string            `json:"proxy_host"`
	ProxyID     int64             `json:"proxy_id"`
	ProxyError  string            `json:"proxy_error,omitempty"`
	HopsSummary []string          `json:"hops_summary"`
	Hops        []json.RawMessage `json:"hops,omitempty"`
	Health      *Health           `json:"health,omitempty"`
	Generation  int               `json:"generation"`
	CreatedAt   time.Time         `json:"created_at"`
	UpdatedAt   time.Time         `json:"updated_at"`
}

type profileBrief struct {
	ID      string  `json:"id"`
	Name    string  `json:"name"`
	ProxyID int64   `json:"proxy_id"`
	Health  *Health `json:"health,omitempty"`
}

func (s *Server) viewProfile(p *Profile, withHops bool) profileView {
	v := profileView{
		ID:          p.ID,
		Name:        p.Name,
		Port:        p.Port,
		Username:    p.Username,
		Password:    p.Password,
		ProxyHost:   s.cfg.ProxyHost,
		ProxyID:     p.ProxyID,
		ProxyError:  p.ProxyError,
		HopsSummary: make([]string, 0, len(p.Hops)),
		Health:      p.Health,
		Generation:  p.Generation,
		CreatedAt:   p.CreatedAt,
		UpdatedAt:   p.UpdatedAt,
	}
	for _, h := range p.Hops {
		v.HopsSummary = append(v.HopsSummary, hopSummary(h))
	}
	if withHops {
		v.Hops = p.Hops
	}
	return v
}

func (s *Server) snapshotProfiles() []*Profile {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return cloneProfiles(s.state.Profiles)
}

func (s *Server) getProfileByID(id string) *Profile {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, p := range s.state.Profiles {
		if p != nil && p.ID == id {
			return cloneProfile(p)
		}
	}
	return nil
}

func findProfileByID(profiles []*Profile, id string) *Profile {
	for _, p := range profiles {
		if p != nil && p.ID == id {
			return p
		}
	}
	return nil
}

func removeProfileByIDLocked(state *State, id string) *Profile {
	for i, p := range state.Profiles {
		if p != nil && p.ID == id {
			state.Profiles = append(state.Profiles[:i], state.Profiles[i+1:]...)
			return p
		}
	}
	return nil
}

func normalizeProfileName(name string) (string, error) {
	n := strings.TrimSpace(name)
	if n == "" {
		return "", badRequest("名称不能为空")
	}
	if utf8.RuneCountInString(n) > 60 {
		return "", badRequest("名称不能超过 60 个字符")
	}
	return n, nil
}

func allocatePort(profiles []*Profile, cfg *Config) (int, error) {
	used := map[int]bool{}
	for _, p := range profiles {
		if p != nil {
			used[p.Port] = true
		}
	}
	for port := cfg.PortBase; port < cfg.PortBase+cfg.PortLimit; port++ {
		if !used[port] {
			return port, nil
		}
	}
	return 0, badRequest("本地端口池已用尽，请调整 PORT_BASE/PORT_LIMIT")
}

func generateProfileID(profiles []*Profile) (string, error) {
	exists := map[string]bool{}
	for _, p := range profiles {
		if p != nil {
			exists[p.ID] = true
		}
	}
	for i := 0; i < 10; i++ {
		id, err := randomHex(4)
		if err != nil {
			return "", err
		}
		if !exists[id] {
			return id, nil
		}
	}
	return "", errors.New("无法生成唯一出口 ID")
}

func restoreConfigFile(path string, old []byte, oldErr error) {
	if oldErr != nil {
		return
	}
	_ = writeFileAtomic(path, old, 0o600)
}

func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) error {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return badRequest("请求体格式错误")
	}
	if err := dec.Decode(&struct{}{}); err != io.EOF {
		return badRequest("请求体只能包含一个 JSON 对象")
	}
	return nil
}

func writeProfileError(w http.ResponseWriter, err error) {
	var ue *userError
	if errors.As(err, &ue) {
		status := ue.status
		if status == 0 {
			status = http.StatusBadRequest
		}
		writeErr(w, status, "%s", ue.msg)
		return
	}
	var ce *configError
	if errors.As(err, &ce) {
		writeErr(w, http.StatusBadRequest, "%s", ce.Error())
		return
	}
	writeErr(w, http.StatusBadGateway, "%s", err.Error())
}

func (s *Server) handleListProfiles(w http.ResponseWriter, r *http.Request) {
	profiles := s.snapshotProfiles()
	views := make([]profileView, 0, len(profiles))
	for _, p := range profiles {
		views = append(views, s.viewProfile(p, false))
	}
	writeJSON(w, http.StatusOK, map[string]any{"profiles": views})
}

func (s *Server) handleGetProfile(w http.ResponseWriter, r *http.Request) {
	p := s.getProfileByID(r.PathValue("id"))
	if p == nil {
		writeErr(w, http.StatusNotFound, "出口不存在")
		return
	}
	writeJSON(w, http.StatusOK, s.viewProfile(p, true))
}

type profileRequest struct {
	Name    string          `json:"name"`
	Hops    json.RawMessage `json:"hops,omitempty"`
	Machine *machineRequest `json:"machine,omitempty"`
}

// createProfileLocked performs the full creation transaction: validate Xray,
// hot-add live objects, persist state/config, provision the sub2api proxy and
// start a health probe. The caller must hold s.opMu.
func (s *Server) createProfileLocked(ctx context.Context, name string, hops []json.RawMessage) (*Profile, error) {
	profiles := s.snapshotProfiles()
	for _, p := range profiles {
		if strings.EqualFold(p.Name, name) {
			return nil, conflict("已存在同名出口")
		}
	}
	id, err := generateProfileID(profiles)
	if err != nil {
		return nil, err
	}
	port, err := allocatePort(profiles, s.cfg)
	if err != nil {
		return nil, err
	}
	uname, err := randomHex(4)
	if err != nil {
		return nil, errors.New("生成凭据失败")
	}
	pass, err := randomHex(16)
	if err != nil {
		return nil, errors.New("生成凭据失败")
	}
	now := time.Now()
	p := &Profile{
		ID:         id,
		Name:       name,
		Port:       port,
		Username:   "u" + uname,
		Password:   pass,
		Hops:       hops,
		Generation: 1,
		CreatedAt:  now,
		UpdatedAt:  now,
	}
	candidates := append(profiles, cloneProfile(p))
	data, err := s.xray.renderAndValidate(ctx, candidates)
	if err != nil {
		return nil, err
	}
	oldData, oldErr := os.ReadFile(s.cfg.XrayConfig)
	if err := s.xray.writeConfig(data); err != nil {
		return nil, fmt.Errorf("写入 Xray 配置失败: %w", err)
	}
	if err := s.xray.applyProfileAdd(ctx, p); err != nil {
		restoreConfigFile(s.cfg.XrayConfig, oldData, oldErr)
		return nil, err
	}
	s.mu.Lock()
	s.state.Profiles = append(s.state.Profiles, p)
	saveErr := s.saveStateLocked()
	if saveErr != nil {
		s.state.Profiles = s.state.Profiles[:len(s.state.Profiles)-1]
	}
	s.mu.Unlock()
	if saveErr != nil {
		_ = s.xray.removeProfileLive(context.Background(), p)
		restoreConfigFile(s.cfg.XrayConfig, oldData, oldErr)
		return nil, fmt.Errorf("保存状态失败: %w", saveErr)
	}
	if err := s.ensureProfileProxy(context.WithoutCancel(ctx), p.ID); err != nil {
		log.Printf("出口 %s 同步 sub2api 代理失败: %v", p.ID, err)
	}
	go s.probeProfileByID(p.ID)
	out := s.getProfileByID(p.ID)
	if out == nil {
		out = cloneProfile(p)
	}
	log.Printf("出口已创建: id=%s name=%q port=%d", out.ID, out.Name, out.Port)
	return out, nil
}

func (s *Server) handleCreateProfile(w http.ResponseWriter, r *http.Request) {
	var req profileRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeProfileError(w, err)
		return
	}
	s.opMu.Lock()
	defer s.opMu.Unlock()
	name, err := normalizeProfileName(req.Name)
	if err != nil {
		writeProfileError(w, err)
		return
	}
	trimmedHops := strings.TrimSpace(string(req.Hops))
	hasHops := trimmedHops != "" && trimmedHops != "null"
	var rawHops []byte
	if req.Machine != nil {
		if hasHops {
			writeErr(w, http.StatusBadRequest, "machine 与 hops 只能提供一个")
			return
		}
		rawHops, err = req.Machine.Hops()
		if err != nil {
			writeErr(w, http.StatusBadRequest, "%s", err.Error())
			return
		}
	} else {
		if !hasHops {
			writeErr(w, http.StatusBadRequest, "缺少 hops 或 machine")
			return
		}
		rawHops = req.Hops
	}
	hops, err := normalizeHops(rawHops)
	if err != nil {
		writeProfileError(w, badRequest(err.Error()))
		return
	}
	p, err := s.createProfileLocked(r.Context(), name, hops)
	if err != nil {
		writeProfileError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, s.viewProfile(p, false))
}

func (s *Server) handleUpdateProfile(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var req profileRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeProfileError(w, err)
		return
	}
	if req.Machine != nil {
		writeErr(w, http.StatusBadRequest, "编辑出口请提交 hops（高级 JSON），不支持 machine 参数")
		return
	}
	s.opMu.Lock()
	defer s.opMu.Unlock()
	name, err := normalizeProfileName(req.Name)
	if err != nil {
		writeProfileError(w, err)
		return
	}
	hops, err := normalizeHops(req.Hops)
	if err != nil {
		writeProfileError(w, badRequest(err.Error()))
		return
	}
	profiles := s.snapshotProfiles()
	idx := -1
	for i, p := range profiles {
		if p.ID == id {
			idx = i
			break
		}
	}
	if idx < 0 {
		writeErr(w, http.StatusNotFound, "出口不存在")
		return
	}
	old := profiles[idx]
	for _, p := range profiles {
		if p.ID != id && strings.EqualFold(p.Name, name) {
			writeErr(w, http.StatusConflict, "已存在同名出口")
			return
		}
	}
	changed := !hopsEqual(old.Hops, hops)
	candidate := cloneProfile(old)
	candidate.Name = name
	candidate.Hops = hops
	candidate.UpdatedAt = time.Now()
	if changed {
		candidate.Generation = old.Generation + 1
		candidate.Health = nil
		profiles[idx] = candidate
		data, err := s.xray.renderAndValidate(r.Context(), profiles)
		if err != nil {
			writeProfileError(w, err)
			return
		}
		oldData, oldErr := os.ReadFile(s.cfg.XrayConfig)
		if err := s.xray.writeConfig(data); err != nil {
			writeErr(w, http.StatusInternalServerError, "写入 Xray 配置失败: %s", err.Error())
			return
		}
		if err := s.xray.applyProfileUpdateHops(r.Context(), old, candidate); err != nil {
			restoreConfigFile(s.cfg.XrayConfig, oldData, oldErr)
			writeErr(w, http.StatusBadGateway, "%s", err.Error())
			return
		}
		s.mu.Lock()
		if p := findProfileByID(s.state.Profiles, id); p != nil {
			*p = *candidate
		}
		saveErr := s.saveStateLocked()
		s.mu.Unlock()
		if saveErr != nil {
			writeErr(w, http.StatusInternalServerError, "保存状态失败: %s", saveErr.Error())
			return
		}
		go s.probeProfileByID(id)
	} else {
		s.mu.Lock()
		if p := findProfileByID(s.state.Profiles, id); p != nil {
			p.Name = name
			p.UpdatedAt = candidate.UpdatedAt
		}
		saveErr := s.saveStateLocked()
		s.mu.Unlock()
		if saveErr != nil {
			writeErr(w, http.StatusInternalServerError, "保存状态失败: %s", saveErr.Error())
			return
		}
	}
	if out := s.getProfileByID(id); out != nil {
		if out.ProxyID == 0 {
			if err := s.ensureProfileProxy(context.WithoutCancel(r.Context()), id); err != nil {
				log.Printf("出口 %s 同步 sub2api 代理失败: %v", id, err)
			}
		}
		log.Printf("出口已更新: id=%s name=%q hops_changed=%v", id, name, changed)
		writeJSON(w, http.StatusOK, s.viewProfile(s.getProfileByID(id), false))
		return
	}
	writeErr(w, http.StatusInternalServerError, "出口更新后读取失败")
}

func (s *Server) ensureProfileProxy(ctx context.Context, id string) error {
	s.mu.RLock()
	var prof *Profile
	for _, p := range s.state.Profiles {
		if p != nil && p.ID == id {
			prof = cloneProfile(p)
			break
		}
	}
	s.mu.RUnlock()
	if prof == nil {
		return notFound("出口不存在")
	}
	if prof.ProxyID != 0 {
		return nil
	}
	in := proxyInput{
		Name:         "Egress Panel · " + prof.Name,
		Protocol:     "socks5h",
		Host:         s.cfg.ProxyHost,
		Port:         prof.Port,
		Username:     prof.Username,
		Password:     prof.Password,
		FallbackMode: "none",
	}
	// 不随请求取消（客户端断开也要把代理记录建完），但保留请求带来的 sub2api 凭据
	cctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 45*time.Second)
	defer cancel()
	pid, err := s.sub.CreateProxy(cctx, in)
	if err != nil {
		s.mu.Lock()
		if p := findProfileByID(s.state.Profiles, id); p != nil {
			p.ProxyError = truncateString(err.Error(), 400)
			_ = s.saveStateLocked()
		}
		s.mu.Unlock()
		return err
	}
	s.mu.Lock()
	if p := findProfileByID(s.state.Profiles, id); p != nil {
		p.ProxyID = pid
		p.ProxyError = ""
		_ = s.saveStateLocked()
	}
	s.mu.Unlock()
	s.invalidateAccountsCache()
	log.Printf("出口 %s 已同步 sub2api 代理: proxy_id=%d", id, pid)
	return nil
}

func (s *Server) handleSyncProfile(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	s.opMu.Lock()
	defer s.opMu.Unlock()
	if s.getProfileByID(id) == nil {
		writeErr(w, http.StatusNotFound, "出口不存在")
		return
	}
	if err := s.ensureProfileProxy(r.Context(), id); err != nil {
		writeErr(w, http.StatusBadGateway, "%s", err.Error())
		return
	}
	p := s.getProfileByID(id)
	if p == nil {
		writeErr(w, http.StatusNotFound, "出口不存在")
		return
	}
	writeJSON(w, http.StatusOK, s.viewProfile(p, false))
}

func (s *Server) handleProbeProfile(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	p := s.getProfileByID(id)
	if p == nil {
		writeErr(w, http.StatusNotFound, "出口不存在")
		return
	}
	h := s.probeProfile(r.Context(), p)
	s.setHealth(id, h)
	out := s.getProfileByID(id)
	if out == nil {
		writeErr(w, http.StatusNotFound, "出口不存在")
		return
	}
	writeJSON(w, http.StatusOK, s.viewProfile(out, false))
}

func (s *Server) handleDeleteProfile(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	s.opMu.Lock()
	defer s.opMu.Unlock()
	profiles := s.snapshotProfiles()
	idx := -1
	for i, p := range profiles {
		if p.ID == id {
			idx = i
			break
		}
	}
	if idx < 0 {
		writeErr(w, http.StatusNotFound, "出口不存在")
		return
	}
	p := profiles[idx]
	if p.ProxyID != 0 {
		cctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 60*time.Second)
		accounts, err := s.sub.ListAccounts(cctx)
		cancel()
		if err != nil {
			writeErr(w, http.StatusBadGateway, "检查账号绑定失败: %s", err.Error())
			return
		}
		var bound []int64
		for _, a := range accounts {
			if a.ProxyID != nil && *a.ProxyID == p.ProxyID {
				bound = append(bound, a.ID)
			}
		}
		if len(bound) > 0 {
			writeErr(w, http.StatusConflict, "仍有 %d 个账号绑定在该出口上，请先改绑或设为直连", len(bound))
			return
		}
	}
	remaining := make([]*Profile, 0, len(profiles)-1)
	for i, q := range profiles {
		if i != idx {
			remaining = append(remaining, q)
		}
	}
	data, err := s.xray.renderAndValidate(r.Context(), remaining)
	if err != nil {
		writeProfileError(w, err)
		return
	}
	oldData, oldErr := os.ReadFile(s.cfg.XrayConfig)
	if err := s.xray.removeProfileLive(r.Context(), p); err != nil {
		writeErr(w, http.StatusBadGateway, "移除 Xray 出口失败: %s", err.Error())
		return
	}
	if err := s.xray.writeConfig(data); err != nil {
		restoreConfigFile(s.cfg.XrayConfig, oldData, oldErr)
		if addErr := s.xray.applyProfileAdd(context.Background(), p); addErr != nil {
			log.Printf("删除回滚失败（恢复 Xray 出口）: %v", addErr)
		}
		writeErr(w, http.StatusInternalServerError, "写入 Xray 配置失败: %s", err.Error())
		return
	}
	s.mu.Lock()
	removed := removeProfileByIDLocked(s.state, id)
	saveErr := s.saveStateLocked()
	if saveErr != nil && removed != nil {
		s.state.Profiles = append(s.state.Profiles, removed)
	}
	s.mu.Unlock()
	if saveErr != nil {
		restoreConfigFile(s.cfg.XrayConfig, oldData, oldErr)
		if addErr := s.xray.applyProfileAdd(context.Background(), p); addErr != nil {
			log.Printf("删除回滚失败（恢复 Xray 出口）: %v", addErr)
		}
		writeErr(w, http.StatusInternalServerError, "保存状态失败: %s", saveErr.Error())
		return
	}
	warning := ""
	if p.ProxyID != 0 {
		cctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 30*time.Second)
		derr := s.sub.DeleteProxy(cctx, p.ProxyID)
		cancel()
		if derr != nil {
			warning = fmt.Sprintf("出口已删除，但 sub2api 代理 #%d 删除失败: %s", p.ProxyID, derr.Error())
		}
	}
	s.invalidateAccountsCache()
	log.Printf("出口已删除: id=%s name=%q", p.ID, p.Name)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "warning": warning})
}

type accountsResponse struct {
	Accounts   []accountView  `json:"accounts"`
	Profiles   []profileBrief `json:"profiles"`
	Proxies    []sub2Proxy    `json:"proxies"`
	Summary    accountSummary `json:"summary"`
	FetchedAt  time.Time      `json:"fetched_at"`
	Warnings   []string       `json:"warnings,omitempty"`
	DirectIP   string         `json:"direct_ip,omitempty"`
	ProxyHost  string         `json:"proxy_host"`
	Sub2APIURL string         `json:"sub2api_url"`
}

type accountSummary struct {
	Total             int `json:"total"`
	OpenAIOAuthTotal  int `json:"openai_oauth_total"`
	OpenAIOAuthActive int `json:"openai_oauth_active"`
	PanelBound        int `json:"panel_bound"`
	Direct            int `json:"direct"`
	Other             int `json:"other"`
	MissingProxy      int `json:"missing_proxy"`
}

type accountView struct {
	ID           int64    `json:"id"`
	Name         string   `json:"name"`
	Platform     string   `json:"platform"`
	Type         string   `json:"type"`
	Status       string   `json:"status"`
	Schedulable  bool     `json:"schedulable"`
	ProxyID      *int64   `json:"proxy_id"`
	Binding      string   `json:"binding"`
	ProfileID    string   `json:"profile_id,omitempty"`
	ProfileName  string   `json:"profile_name,omitempty"`
	ProxyName    string   `json:"proxy_name,omitempty"`
	ProxyVisible bool     `json:"proxy_visible"`
	Groups       []string `json:"groups,omitempty"`
	Concurrency  int      `json:"concurrency"`
	UpdatedAt    string   `json:"updated_at,omitempty"`
	LastUsedAt   *string  `json:"last_used_at,omitempty"`
}

const accountsCacheTTL = 12 * time.Second

func (s *Server) asyncAccountsData(ctx context.Context, force bool) (accounts []sub2Account, proxies []sub2Proxy, fetched time.Time, warn string, err error) {
	s.cacheMu.Lock()
	defer s.cacheMu.Unlock()
	if !force && !s.cacheAt.IsZero() && time.Since(s.cacheAt) < accountsCacheTTL {
		return append([]sub2Account(nil), s.cacheAccounts...), append([]sub2Proxy(nil), s.cacheProxies...), s.cacheAt, s.cacheWarn, nil
	}
	cctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 60*time.Second)
	defer cancel()
	accs, aerr := s.sub.ListAccounts(cctx)
	if aerr != nil {
		return nil, nil, time.Time{}, "", aerr
	}
	proxies, perr := s.sub.ListProxies(cctx)
	if perr != nil {
		warn = "代理列表读取失败: " + perr.Error()
		proxies = []sub2Proxy{}
	}
	s.cacheAccounts = accs
	s.cacheProxies = proxies
	s.cacheAt = time.Now()
	s.cacheWarn = warn
	return append([]sub2Account(nil), accs...), append([]sub2Proxy(nil), proxies...), s.cacheAt, warn, nil
}

func (s *Server) invalidateAccountsCache() {
	s.cacheMu.Lock()
	s.cacheAt = time.Time{}
	s.cacheMu.Unlock()
}

func (s *Server) handleAccounts(w http.ResponseWriter, r *http.Request) {
	force := r.URL.Query().Get("refresh") == "1" || r.URL.Query().Get("refresh") == "true"
	accounts, proxies, fetched, warn, err := s.asyncAccountsData(r.Context(), force)
	if err != nil {
		writeErr(w, http.StatusBadGateway, "读取 sub2api 账号失败: %s", err.Error())
		return
	}
	profiles := s.snapshotProfiles()
	profileByProxy := map[int64]*Profile{}
	briefs := make([]profileBrief, 0, len(profiles))
	for _, p := range profiles {
		if p.ProxyID != 0 {
			profileByProxy[p.ProxyID] = p
		}
		briefs = append(briefs, profileBrief{ID: p.ID, Name: p.Name, ProxyID: p.ProxyID, Health: p.Health})
	}
	proxyByID := map[int64]sub2Proxy{}
	for _, pr := range proxies {
		proxyByID[pr.ID] = pr
	}
	views := make([]accountView, 0, len(accounts))
	var sum accountSummary
	for _, a := range accounts {
		sum.Total++
		av := accountView{
			ID: a.ID, Name: a.Name, Platform: a.Platform, Type: a.Type,
			Status: a.Status, Schedulable: a.Schedulable, ProxyID: a.ProxyID,
			Binding: "direct", Concurrency: a.Concurrency, UpdatedAt: a.UpdatedAt, LastUsedAt: a.LastUsedAt,
		}
		for _, g := range a.Groups {
			av.Groups = append(av.Groups, g.Name)
		}
		if a.Platform == "openai" && a.Type == "oauth" {
			sum.OpenAIOAuthTotal++
			if a.Status == "active" {
				sum.OpenAIOAuthActive++
			}
		}
		if a.ProxyID == nil {
			sum.Direct++
		} else if p := profileByProxy[*a.ProxyID]; p != nil {
			av.Binding = "panel"
			av.ProfileID = p.ID
			av.ProfileName = p.Name
			av.ProxyVisible = true
			sum.PanelBound++
		} else if pr, ok := proxyByID[*a.ProxyID]; ok {
			av.Binding = "other"
			av.ProxyName = pr.Name
			av.ProxyVisible = true
			sum.Other++
		} else {
			av.Binding = "missing"
			av.ProxyVisible = false
			sum.MissingProxy++
		}
		views = append(views, av)
	}
	warnings := []string{}
	if warn != "" {
		warnings = append(warnings, warn)
	}
	if sum.MissingProxy > 0 {
		warnings = append(warnings, fmt.Sprintf("有 %d 个账号绑定的代理未出现在 sub2api 代理列表中（可能已删除）", sum.MissingProxy))
	}
	writeJSON(w, http.StatusOK, accountsResponse{
		Accounts: views, Profiles: briefs, Proxies: proxies, Summary: sum,
		FetchedAt: fetched, Warnings: warnings, DirectIP: s.direct, ProxyHost: s.cfg.ProxyHost, Sub2APIURL: s.cfg.Sub2APIURL,
	})
}

type assignRequest struct {
	AccountIDs []int64 `json:"account_ids"`
	ProfileID  string  `json:"profile_id"`
}

type assignItem struct {
	AccountID int64  `json:"account_id"`
	OK        bool   `json:"ok"`
	Error     string `json:"error,omitempty"`
}

type assignResponse struct {
	Success int          `json:"success"`
	Failed  int          `json:"failed"`
	Results []assignItem `json:"results"`
}

func cleanAccountIDs(ids []int64) ([]int64, error) {
	if len(ids) == 0 {
		return nil, badRequest("未选择账号")
	}
	out := make([]int64, 0, len(ids))
	seen := map[int64]bool{}
	for _, id := range ids {
		if id <= 0 {
			return nil, badRequest("账号 ID 无效")
		}
		if !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	if len(out) > 2000 {
		return nil, badRequest("一次最多操作 2000 个账号")
	}
	return out, nil
}

func accountProxyMatches(a *sub2Account, want int64) bool {
	if a == nil {
		return false
	}
	if want == 0 {
		return a.ProxyID == nil || *a.ProxyID == 0
	}
	return a.ProxyID != nil && *a.ProxyID == want
}

func (s *Server) handleAssign(w http.ResponseWriter, r *http.Request) {
	var req assignRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeProfileError(w, err)
		return
	}
	ids, err := cleanAccountIDs(req.AccountIDs)
	if err != nil {
		writeProfileError(w, err)
		return
	}
	p := s.getProfileByID(strings.TrimSpace(req.ProfileID))
	if p == nil {
		writeErr(w, http.StatusNotFound, "目标出口不存在")
		return
	}
	if p.ProxyID == 0 {
		writeErr(w, http.StatusBadRequest, "目标出口尚未同步 sub2api 代理，请先在出口页点“同步代理”")
		return
	}
	proxyID := p.ProxyID
	cctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 5*time.Minute)
	defer cancel()
	results := make([]assignItem, len(ids))
	sem := make(chan struct{}, 4)
	var wg sync.WaitGroup
	for i, aid := range ids {
		wg.Add(1)
		go func(i int, aid int64) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			if cctx.Err() != nil {
				results[i] = assignItem{AccountID: aid, OK: false, Error: "操作超时"}
				return
			}
			acct, err := s.sub.UpdateAccountProxy(cctx, aid, proxyID)
			if err == nil && !accountProxyMatches(acct, proxyID) {
				verify, verr := s.sub.GetAccount(cctx, aid)
				if verr != nil || !accountProxyMatches(verify, proxyID) {
					err = errors.New("更新后校验 proxy_id 失败")
				}
			}
			if err != nil {
				results[i] = assignItem{AccountID: aid, OK: false, Error: truncateString(err.Error(), 300)}
				return
			}
			results[i] = assignItem{AccountID: aid, OK: true}
		}(i, aid)
	}
	wg.Wait()
	resp := assignResponse{Results: results}
	for _, it := range results {
		if it.OK {
			resp.Success++
		} else {
			resp.Failed++
		}
	}
	s.invalidateAccountsCache()
	log.Printf("账号出口分配: profile=%s proxy_id=%d success=%d failed=%d", p.ID, proxyID, resp.Success, resp.Failed)
	writeJSON(w, http.StatusOK, resp)
}

type unassignRequest struct {
	AccountIDs []int64 `json:"account_ids"`
}

func (s *Server) handleUnassign(w http.ResponseWriter, r *http.Request) {
	var req unassignRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeProfileError(w, err)
		return
	}
	ids, err := cleanAccountIDs(req.AccountIDs)
	if err != nil {
		writeProfileError(w, err)
		return
	}
	profiles := s.snapshotProfiles()
	managed := map[int64]string{}
	for _, p := range profiles {
		if p.ProxyID != 0 {
			managed[p.ProxyID] = p.Name
		}
	}
	cctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 5*time.Minute)
	defer cancel()
	results := make([]assignItem, len(ids))
	sem := make(chan struct{}, 4)
	var wg sync.WaitGroup
	for i, aid := range ids {
		wg.Add(1)
		go func(i int, aid int64) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			if cctx.Err() != nil {
				results[i] = assignItem{AccountID: aid, OK: false, Error: "操作超时"}
				return
			}
			cur, err := s.sub.GetAccount(cctx, aid)
			if err != nil {
				results[i] = assignItem{AccountID: aid, OK: false, Error: truncateString(err.Error(), 300)}
				return
			}
			if cur.ProxyID == nil {
				results[i] = assignItem{AccountID: aid, OK: true}
				return
			}
			if _, ok := managed[*cur.ProxyID]; !ok {
				results[i] = assignItem{AccountID: aid, OK: false, Error: "账号当前代理不是本面板管理的出口，已跳过"}
				return
			}
			acct, err := s.sub.UpdateAccountProxy(cctx, aid, 0)
			if err == nil && !accountProxyMatches(acct, 0) {
				verify, verr := s.sub.GetAccount(cctx, aid)
				if verr != nil || !accountProxyMatches(verify, 0) {
					err = errors.New("解除绑定后校验失败")
				}
			}
			if err != nil {
				results[i] = assignItem{AccountID: aid, OK: false, Error: truncateString(err.Error(), 300)}
				return
			}
			results[i] = assignItem{AccountID: aid, OK: true}
		}(i, aid)
	}
	wg.Wait()
	resp := assignResponse{Results: results}
	for _, it := range results {
		if it.OK {
			resp.Success++
		} else {
			resp.Failed++
		}
	}
	s.invalidateAccountsCache()
	log.Printf("账号出口解绑: success=%d failed=%d", resp.Success, resp.Failed)
	writeJSON(w, http.StatusOK, resp)
}
