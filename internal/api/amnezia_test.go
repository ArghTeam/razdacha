package api

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/ArghTeam/razdacha/internal/store"
)

func TestNativeTunnelProfile(t *testing.T) {
	draft := []store.Tunnel{{SourceIP: "127.0.0.1"}}
	if CheckTunnelSources(draft) != nil {
		t.Fatal("disabled tunnel blocked publication")
	}
	draft[0].Enabled = true
	if CheckTunnelSources(draft) == nil {
		t.Fatal("unavailable source accepted")
	}
	ts := newTestServer(t)
	c := ts.login(t)
	const raw = `[Interface]
Address = 10.10.20.2/32
PrivateKey = AQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQE=
RandomTrailers = true
[Peer]
PublicKey = AgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgI=
Endpoint = example.org:39444
AllowedIPs = 0.0.0.0/0`
	data, _ := json.Marshal(map[string]string{"name": "Native", "raw": raw})
	res := ts.auth(t, c, http.MethodPost, "/api/tunnels", string(data))
	requireCode(t, res, http.StatusCreated)
	var got tunnelResponse
	decodeJSONBody(t, res, &got)
	if got.Type != store.TunnelAmneziaWG || got.Host != "example.org" || got.Port != 39444 || got.Handshake != nil {
		t.Fatal("wrong native profile metadata")
	}
	requireCode(t, ts.auth(t, c, http.MethodPatch, "/api/tunnels/"+got.ID, `{"source_ip":"not-an-ip"}`), http.StatusBadRequest)
	res = ts.auth(t, c, http.MethodGet, "/api/tunnels/sources", "")
	requireCode(t, res, http.StatusOK)
	var ips []string
	decodeJSONBody(t, res, &ips)
	for _, ip := range ips {
		if !validSource(ip) {
			t.Fatal("unusable local IP")
		}
	}
	now := time.Now()
	stale := now.Add(-time.Hour)
	if awgTransport(&stale, now).Fresh || !awgTransport(&now, now).Fresh || awgTransport(nil, now).State != "unknown" {
		t.Fatal("incorrect handshake freshness")
	}
}
