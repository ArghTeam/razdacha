package awg

import (
	"context"
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"io"
	"net"
	"net/netip"
	"testing"
	"time"

	"github.com/ArghTeam/razdacha/internal/store"
	"github.com/sagernet/sing-box/option"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
	"github.com/sagernet/sing/protocol/socks"
)

func TestNativeRoundTrip(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	gen := func() *ecdh.PrivateKey {
		k, err := ecdh.X25519().GenerateKey(rand.Reader)
		if err != nil {
			t.Fatal(err)
		}
		return k
	}
	a, b := gen(), gen()
	port := func() uint16 {
		c, err := net.ListenUDP("udp4", nil)
		if err != nil {
			t.Fatal(err)
		}
		defer c.Close()
		return uint16(c.LocalAddr().(*net.UDPAddr).Port)
	}
	left, right := port(), port()
	tunnel := func(id, ip string, priv, peer *ecdh.PrivateKey, local, remote uint16) store.Tunnel {
		p := Profile{Parameters: map[string]string{"random_trailers": "true", "s1": "24", "s2": "24", "s3": "24", "s4": "24", "h1": "145621", "h2": "245621", "h3": "345621", "h4": "445621"}}
		p.PrivateKey = base64.StdEncoding.EncodeToString(priv.Bytes())
		p.Address = []netip.Prefix{netip.MustParsePrefix(ip + "/32")}
		p.ListenPort = local
		p.Peers = []option.WireGuardPeer{{PublicKey: base64.StdEncoding.EncodeToString(peer.PublicKey().Bytes()), Address: "127.0.0.1", Port: remote, AllowedIPs: []netip.Prefix{netip.MustParsePrefix("0.0.0.0/0")}}}
		data, err := json.Marshal(p)
		if err != nil {
			t.Fatal(err)
		}
		return store.Tunnel{ID: id, Type: store.TunnelAmneziaWG, Enabled: true, Parsed: data, Raw: string(data)}
	}
	first := tunnel("first", "10.55.1.1", a, b, left, right)
	second := tunnel("second", "10.55.1.2", b, a, right, left)
	var m Manager
	defer m.Close()
	occupied, err := net.ListenUDP("udp4", &net.UDPAddr{Port: int(left)})
	if err != nil {
		t.Fatal(err)
	}
	err = m.Preflight(ctx, []store.Tunnel{first})
	occupied.Close()
	if err == nil {
		t.Fatal("occupied port accepted")
	}
	if err = m.Preflight(ctx, []store.Tunnel{first, first}); err == nil {
		t.Fatal("duplicate handoff accepted")
	}
	if err = m.Preflight(ctx, []store.Tunnel{first, second}); err != nil {
		t.Fatal(err)
	}
	if e := m.Reconcile(ctx, []store.Tunnel{first, second}); e != nil {
		t.Fatal(e)
	}
	if m.Handshake(first) != nil {
		t.Fatal("handshake reported before traffic")
	}
	server := m.live["second"].stack
	addr := netip.MustParseAddrPort("10.55.1.2:9090")
	tcp, e := server.ListenTCPAddrPort(addr)
	if e != nil {
		t.Fatal(e)
	}
	defer tcp.Close()
	udp, e := server.ListenUDPAddrPort(addr)
	if e != nil {
		t.Fatal(e)
	}
	defer udp.Close()
	go func() {
		c, e := tcp.Accept()
		if e == nil {
			defer c.Close()
			_, _ = io.Copy(c, c)
		}
	}()
	go func() {
		var b [64]byte
		n, src, e := udp.ReadFrom(b[:])
		if e == nil {
			_, _ = udp.WriteTo(b[:n], src)
		}
	}()
	local, password := Handoff(first)
	proxy := M.SocksaddrFrom(netip.MustParseAddr("127.0.0.1"), local)
	dst := M.SocksaddrFrom(addr.Addr(), addr.Port())
	if c, e := socks.NewClient(N.SystemDialer, proxy, socks.Version5, "gateway", "wrong").DialContext(ctx, "tcp", dst); e == nil {
		c.Close()
		t.Fatal("bad credentials accepted")
	}
	client := socks.NewClient(N.SystemDialer, proxy, socks.Version5, "gateway", password)
	for _, network := range []string{"tcp", "udp"} {
		c, e := client.DialContext(ctx, network, dst)
		if e != nil {
			t.Fatal(network, e)
		}
		_ = c.SetDeadline(time.Now().Add(4 * time.Second))
		if _, e = c.Write([]byte("hello")); e != nil {
			t.Fatal(network, e)
		}
		var buf [64]byte
		n, e := c.Read(buf[:])
		c.Close()
		if e != nil || string(buf[:n]) != "hello" {
			t.Fatal(network, n, e)
		}
	}
	if m.Handshake(first) == nil {
		t.Fatal("no handshake")
	}
	draft := first
	draft.SourceIP = "192.0.2.1"
	if m.Handshake(draft) != nil {
		t.Fatal("stale handshake")
	}
	if e := m.Reconcile(ctx, nil); e != nil {
		t.Fatal(e)
	}
	if m.Handshake(first) != nil {
		t.Fatal("removed exit still present")
	}
	if c, e := net.DialTimeout("tcp", proxy.String(), time.Second); e == nil {
		c.Close()
		t.Fatal("handoff survived removal")
	}
}
