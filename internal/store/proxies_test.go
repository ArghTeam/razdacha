package store

import (
	"context"
	"errors"
	"testing"
)

func TestProxyScopePortAndSecret(t *testing.T) {
	ctx := context.Background()
	s := open(t)
	exit, err := s.CreateTunnel(ctx, sampleTunnel("Exit"))
	if err != nil {
		t.Fatal(err)
	}
	c, err := s.CreatePeer(ctx, samplePeer("Client", "10.8.0.2"))
	if err != nil {
		t.Fatal(err)
	}
	req := Proxy{Name: "Browser", Protocol: "http", Enabled: true, TunnelID: exit.ID, PeerIDs: []string{c.ID}}
	first, err := s.SaveProxy(ctx, "", req)
	if err != nil || first.Port != 3128 || first.Username == "" || first.Password == "" {
		t.Fatal("automatic allocation failed", err)
	}
	second, err := s.SaveProxy(ctx, "", req)
	if err != nil || second.Port != 3129 || second.Password == first.Password {
		t.Fatal("independent allocation failed", err)
	}
	req.Port = first.Port
	if _, err := s.SaveProxy(ctx, "", req); !errors.Is(err, ErrInvalid) {
		t.Fatal("duplicate port accepted")
	}
	req.Protocol = "socks5"
	updated, err := s.SaveProxy(ctx, first.ID, req)
	if err != nil || updated.Password != first.Password || updated.Username != first.Username {
		t.Fatal("credentials changed", err)
	}
	for _, scope := range [][]string{nil, {"unknown"}} {
		req.PeerIDs = scope
		if _, err := s.SaveProxy(ctx, first.ID, req); !errors.Is(err, ErrInvalid) {
			t.Fatal("invalid scope accepted")
		}
	}
	if err := s.DeleteTunnel(ctx, exit.ID); !errors.Is(err, ErrInUse) {
		t.Fatal("lost tunnel reference", err)
	}
}
