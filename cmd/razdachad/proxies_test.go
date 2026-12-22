package main

import (
	"context"
	"net"
	"testing"

	"github.com/ArghTeam/razdacha/internal/store"
)

func TestProxyPublicationDependencies(t *testing.T) {
	p := store.Proxy{ID: "browser", TunnelID: "exit", PeerIDs: []string{"client"}, Enabled: true}
	base := store.Snapshot{Settings: store.DefaultSettings(), Proxies: []store.Proxy{p}, Tunnels: []store.Tunnel{{ID: "exit", Enabled: true, Parsed: []byte(`{"server":"before"}`)}}, Peers: []store.Peer{{ID: "client", Enabled: true}}}
	gate := applyGate{base: base, network: &networkPublication{initialized: true}}
	if !gate.WithAppliedProxy(base, p, nil) {
		t.Fatal("matching proxy pending")
	}
	edited := base
	edited.Tunnels = []store.Tunnel{{ID: "exit", Enabled: true, Parsed: []byte(`{"server":"after"}`)}}
	if gate.WithAppliedProxy(edited, p, nil) {
		t.Fatal("edited exit admitted before Apply")
	}
	edited = base
	edited.Peers = nil
	if gate.WithAppliedProxy(edited, p, nil) {
		t.Fatal("removed scope still applied")
	}
}

func TestProxyPreflightBusyPort(t *testing.T) {
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	var next store.Snapshot
	next.Settings.WGServerAddress = "127.0.0.1"
	next.Proxies = []store.Proxy{{Enabled: true, Port: l.Addr().(*net.TCPAddr).Port}}
	if checkProxyPorts(context.Background(), store.Snapshot{}, next) == nil {
		t.Fatal("busy port admitted")
	}
	old := next
	old.Settings.WGServerAddress = "127.0.0.2"
	if checkProxyPorts(context.Background(), old, next) == nil {
		t.Fatal("busy port on new host admitted")
	}
	if err := checkProxyPorts(context.Background(), next, next); err != nil {
		t.Fatal(err)
	}
}
