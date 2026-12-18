package main

import (
	"context"
	"crypto/tls"
	"fmt"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

func (s *Server) probeProfile(ctx context.Context, p *Profile) *Health {
	now := time.Now()
	timeout := s.cfg.ProbeTimeout
	if timeout <= 0 {
		timeout = 15 * time.Second
	}
	pctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	proxyAddr := net.JoinHostPort(s.cfg.ProxyHost, strconv.Itoa(p.Port))
	dialer := &socks5Dialer{addr: proxyAddr, user: p.Username, pass: p.Password, timeout: timeout}
	tr := &http.Transport{
		DialContext:           dialer.DialContext,
		TLSHandshakeTimeout:   timeout,
		ResponseHeaderTimeout: timeout,
		TLSClientConfig:       &tls.Config{MinVersion: tls.VersionTLS12},
		DisableKeepAlives:     true,
	}
	defer tr.CloseIdleConnections()
	client := &http.Client{Transport: tr, Timeout: timeout}

	start := time.Now()
	req, err := http.NewRequestWithContext(pctx, http.MethodGet, s.cfg.HealthURL, nil)
	if err != nil {
		return failedHealth(err, now)
	}
	req.Header.Set("User-Agent", "egress-panel/1.0")
	resp, err := client.Do(req)
	if err != nil {
		return failedHealth(err, now)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 512))
	if err != nil {
		return failedHealth(err, now)
	}
	if resp.StatusCode != http.StatusOK {
		return failedHealth(fmt.Errorf("探测接口返回 HTTP %d", resp.StatusCode), now)
	}
	ip := strings.TrimSpace(string(body))
	if net.ParseIP(ip) == nil {
		return failedHealth(fmt.Errorf("探测接口返回的不是 IP"), now)
	}
	return &Health{
		OK:        true,
		ExitIP:    ip,
		LatencyMS: time.Since(start).Milliseconds(),
		CheckedAt: &now,
	}
}

func failedHealth(err error, at time.Time) *Health {
	msg := err.Error()
	if len(msg) > 240 {
		msg = msg[:240]
	}
	return &Health{OK: false, Error: msg, CheckedAt: &at}
}

func mergeHealth(prev, next *Health) *Health {
	if next == nil {
		return prev
	}
	if next.OK && prev != nil && prev.OK && prev.ExitIP != "" && prev.ExitIP != next.ExitIP {
		next.Drifted = true
		next.PreviousIP = prev.ExitIP
	}
	return next
}

func (s *Server) setHealth(id string, h *Health) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, p := range s.state.Profiles {
		if p != nil && p.ID == id {
			p.Health = mergeHealth(p.Health, h)
			_ = s.saveStateLocked()
			return
		}
	}
}

func (s *Server) probeProfileByID(id string) *Health {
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
		return nil
	}
	h := s.probeProfile(context.Background(), prof)
	s.setHealth(id, h)
	return h
}

func (s *Server) startHealthLoop(ctx context.Context) {
	if s.cfg.HealthInterval <= 0 {
		return
	}
	go func() {
		ticker := time.NewTicker(s.cfg.HealthInterval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				s.probeAllProfiles(ctx)
			}
		}
	}()
}

func (s *Server) probeAllProfiles(ctx context.Context) {
	s.mu.RLock()
	profiles := cloneProfiles(s.state.Profiles)
	s.mu.RUnlock()
	if len(profiles) == 0 {
		return
	}
	sem := make(chan struct{}, 4)
	results := make(map[string]*Health)
	var mu sync.Mutex
	var wg sync.WaitGroup
	for _, p := range profiles {
		wg.Add(1)
		go func(p *Profile) {
			defer wg.Done()
			select {
			case sem <- struct{}{}:
			case <-ctx.Done():
				return
			}
			h := s.probeProfile(ctx, p)
			<-sem
			mu.Lock()
			results[p.ID] = h
			mu.Unlock()
		}(p)
	}
	wg.Wait()
	if ctx.Err() != nil {
		return
	}
	s.mu.Lock()
	for _, p := range s.state.Profiles {
		if p == nil {
			continue
		}
		if h, ok := results[p.ID]; ok {
			p.Health = mergeHealth(p.Health, h)
		}
	}
	_ = s.saveStateLocked()
	s.mu.Unlock()
}
