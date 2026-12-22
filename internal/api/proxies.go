package api

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/ArghTeam/razdacha/internal/clash"
	"github.com/ArghTeam/razdacha/internal/store"
)

type proxyPublisher interface {
	WithAppliedProxy(store.Snapshot, store.Proxy, func()) bool
}

func (s *Server) handleProxies(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	ctx := r.Context()
	id := r.PathValue("id")
	switch r.Method {
	case http.MethodDelete:
		if err := s.store.DeleteProxy(ctx, id); err != nil {
			s.storeError(w, err, "Proxy not found")
			return
		}
		writeJSON(w, s.log, http.StatusOK, map[string]bool{"ok": true})
		return
	case http.MethodPut, http.MethodPost:
		if r.Method == http.MethodPut || id == "" {
			var p store.Proxy
			if !s.decodeBody(w, r, &p) {
				return
			}
			saved, err := s.store.SaveProxy(ctx, id, p)
			if err != nil {
				s.storeError(w, err, "Proxy not found")
				return
			}
			status := http.StatusOK
			if id == "" {
				status = http.StatusCreated
			}
			writeJSON(w, s.log, status, map[string]any{"id": saved.ID, "port": saved.Port})
			return
		}
	}
	snap, err := s.store.Snapshot(ctx)
	if err != nil {
		s.storeError(w, err, "Proxy inventory unavailable")
		return
	}
	host := snap.Settings.WGServerAddress
	gate, _ := s.applier.(proxyPublisher)
	var flows map[string]clash.RealityConnectionObservation
	if id == "" && len(snap.Proxies) > 0 && s.clash != nil {
		flows, _ = s.clash.ProxyConnections(ctx)
	}
	out := make([]map[string]any, 0, len(snap.Proxies))
	for _, p := range snap.Proxies {
		if id != "" {
			if id != p.ID {
				continue
			}
			if r.Method == http.MethodGet || r.Method == http.MethodHead {
				writeJSON(w, s.log, http.StatusOK, map[string]any{"protocol": p.Protocol, "host": host, "port": p.Port, "username": p.Username, "password": p.Password})
				return
			}
			s.checkProxy(w, r, gate, snap, p)
			return
		}
		applied := gate != nil && gate.WithAppliedProxy(snap, p, nil)
		item := map[string]any{"id": p.ID, "name": p.Name, "protocol": p.Protocol, "host": host, "port": p.Port, "username": p.Username, "enabled": p.Enabled, "tunnel_id": p.TunnelID, "peer_ids": p.PeerIDs, "applied": applied}
		if applied && p.Enabled && flows != nil {
			f := flows[p.ID]
			item["connections"] = f.OpenFlows
			item["upload_bytes"] = f.OpenUploadBytes
			item["download_bytes"] = f.OpenDownloadBytes
			if f.OpenFlows == 0 {
				item["upload_bytes"] = 0
				item["download_bytes"] = 0
			}
		}
		out = append(out, item)
	}
	if id != "" {
		s.storeError(w, store.ErrNotFound, "Proxy not found")
		return
	}
	writeJSON(w, s.log, http.StatusOK, out)
}

func (s *Server) checkProxy(w http.ResponseWriter, r *http.Request, gate proxyPublisher, snap store.Snapshot, p store.Proxy) {
	select {
	case s.exitEvidenceSlot <- struct{}{}:
		defer func() { <-s.exitEvidenceSlot }()
	default:
		writeError(w, s.log, http.StatusTooManyRequests, codeConflict, "Another exit check is running")
		return
	}
	var ip string
	start := time.Now()
	if !p.Enabled || gate == nil || !gate.WithAppliedProxy(snap, p, func() { ip = proxyExit(r.Context(), snap.Settings.WGServerAddress, p) }) {
		writeError(w, s.log, http.StatusConflict, codeConflict, "Enable and apply this proxy first")
		return
	}
	writeJSON(w, s.log, http.StatusOK, map[string]any{"ok": ip != "", "ip": ip, "latency_ms": time.Since(start).Milliseconds()})
}

// Never forward upstream response text or transport errors containing userinfo.
func proxyExit(ctx context.Context, host string, p store.Proxy) string {
	endpoint := &url.URL{Scheme: p.Protocol, Host: net.JoinHostPort(host, strconv.Itoa(p.Port)), User: url.UserPassword(p.Username, p.Password)}
	transport := &http.Transport{Proxy: http.ProxyURL(endpoint), DisableKeepAlives: true}
	defer transport.CloseIdleConnections()
	client := http.Client{Transport: transport, Timeout: 6 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://api.ipify.org", nil)
	if err != nil {
		return ""
	}
	res, err := client.Do(req)
	if err != nil {
		return ""
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != http.StatusOK {
		return ""
	}
	b, err := io.ReadAll(io.LimitReader(res.Body, 65))
	if err != nil || len(b) > 64 {
		return ""
	}
	ip, err := netip.ParseAddr(strings.TrimSpace(string(b)))
	if err != nil || !ip.Is4() || !ip.IsGlobalUnicast() || ip.IsPrivate() {
		return ""
	}
	return ip.String()
}
