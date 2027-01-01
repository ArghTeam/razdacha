package singbox

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/ArghTeam/razdacha/internal/awg"
	"github.com/ArghTeam/razdacha/internal/store"
)

const awgSample = `[Interface]
Address = 10.77.0.2/32
ListenPort = 39548
PrivateKey = AQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQE=
DNS = 1.1.1.1
S1 = 24
S2 = 24
S3 = 24
S4 = 24
H1 = 100-200
H2 = 300
H3 = 400
H4 = 500
RandomTrailers = true
I1 = <r 16><t>
[Peer]
PublicKey = AgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgI=
Endpoint = exit.example:39443
AllowedIPs = 0.0.0.0/0
PersistentKeepalive = 25`

func TestAWGProfileAndGeneration(t *testing.T) {
	r, err := Parse(awgSample)
	if err != nil {
		t.Fatal(err)
	}
	if r.Type != store.TunnelAmneziaWG || r.Source != store.SourceWGConf || r.Endpoint != nil {
		t.Fatal("incorrect tunnel classification")
	}
	v := store.Tunnel{ID: "awg", Name: "AWG", Enabled: true, Type: r.Type, Source: r.Source, Parsed: r.Parsed, Raw: awgSample, SourceIP: "192.0.2.10"}
	p, err := awg.Decode(v)
	if err != nil || p.ListenPort != 39548 || p.Parameters["random_trailers"] != "true" || p.Peers[0].Address != "exit.example" || p.Parameters["h1"] != "100-200" {
		t.Fatal("missing AWG settings", err)
	}
	o, err := Generate(store.Snapshot{Settings: store.DefaultSettings(), Tunnels: []store.Tunnel{v}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	b, err := Marshal(o)
	if err != nil {
		t.Fatal(err)
	}
	if len(o.Endpoints) != 0 || !strings.Contains(string(b), "tun-awg") || strings.Contains(string(b), p.PrivateKey) || strings.Contains(string(b), "exit.example") {
		t.Fatal("unexpected external runtime configuration")
	}
	for _, bad := range []string{"H2 = 150", "S4 = 99999", "RandomTrailers = invalid", "I1 = <r 999999>", "Unknown = 42", "Jc = 300"} {
		input := strings.Replace(awgSample, "[Peer]", bad+"\n[Peer]", 1)
		if _, e := Parse(input); e == nil {
			t.Fatalf("invalid field accepted: %s", bad)
		}
	}
}

func TestSourceIPv4Generation(t *testing.T) {
	for _, raw := range []string{"socks5://example.org:8080", "vless://b831381d-6324-4d53-ad4f-8cda48b30811@203.0.113.9:443?security=tls", "hysteria2://secret@example.org:443", "trojan://secret@example.org:443", `{"type":"wireguard","peers":[{"address":"192.0.2.1","port":51820}]}`} {
		r, e := Parse(raw)
		if e != nil {
			t.Fatal(e)
		}
		v := store.Tunnel{ID: "example", Enabled: true, Type: r.Type, Parsed: r.Parsed, SourceIP: "192.0.2.10"}
		opts, e := Generate(store.Snapshot{Settings: store.DefaultSettings(), Tunnels: []store.Tunnel{v}}, nil)
		if e != nil {
			t.Fatal(e)
		}
		b, e := Marshal(opts)
		if e != nil {
			t.Fatal(e)
		}
		if !strings.Contains(string(b), "192.0.2.10") {
			t.Fatalf("missing source for %s", r.Type)
		}
		if r.Type == store.TunnelWireGuard && !strings.Contains(string(b), "source-example") {
			t.Fatal("wildcard WireGuard socket")
		}
	}
	_, _, err := tunnelOptions(store.Tunnel{Type: store.TunnelSOCKS, SourceIP: "192.0.2.10", Parsed: json.RawMessage(`{"detour":"other"}`)})
	if err == nil {
		t.Fatal("conflicting source accepted")
	}
}
