package awg

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/netip"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/amnezia-vpn/amneziawg-go/v3/device"
	"github.com/amnezia-vpn/amneziawg-go/v3/tun/netstack"
	"github.com/sagernet/sing/common/auth"
	sb "github.com/sagernet/sing/common/bufio"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
	"github.com/sagernet/sing/protocol/socks"

	"github.com/ArghTeam/razdacha/internal/store"
)

type exit struct {
	source   string
	port     uint16
	local    netip.Addr
	dev      *device.Device
	stack    *netstack.Net
	listener net.Listener
	password string
	cancel   context.CancelFunc
}

func (x *exit) close() { x.cancel(); _ = x.listener.Close(); x.dev.Close() }

func start(ctx context.Context, t store.Tunnel) (*exit, error) {
	p, err := Decode(t)
	if err != nil {
		return nil, err
	}
	lines, err := p.uapi(ctx)
	if err != nil {
		return nil, err
	}
	source := netip.IPv4Unspecified()
	if t.SourceIP != "" {
		source, err = netip.ParseAddr(t.SourceIP)
		if err != nil || !source.Is4() || !source.IsGlobalUnicast() {
			return nil, errors.New("invalid source IPv4")
		}
	}
	var addrs []netip.Addr
	for _, a := range p.Address {
		if a.Addr().Is4() {
			addrs = append(addrs, a.Addr())
		}
	}
	if len(p.DNS) == 0 {
		p.DNS = []netip.Addr{netip.MustParseAddr("1.1.1.1")}
	}
	if p.MTU == 0 {
		p.MTU = 1280
	}
	port, password := Handoff(t)
	l, err := (&net.ListenConfig{}).Listen(ctx, "tcp4", fmt.Sprintf("127.0.0.1:%d", port))
	if err != nil {
		return nil, fmt.Errorf("open AWG handoff: %w", err)
	}
	tun, stack, err := netstack.CreateNetTUN(addrs, p.DNS, int(p.MTU))
	if err != nil {
		_ = l.Close()
		return nil, err
	}
	// Consume the startup event so IpcSet finishes before the first socket opens.
	<-tun.Events()
	d := device.NewDevice(tun, &bind{source: source}, device.NewLogger(device.LogLevelSilent, ""))
	if e := d.IpcSet(lines); e != nil {
		_ = l.Close()
		d.Close()
		return nil, errors.New("AmneziaWG rejected the configuration")
	}
	if err = d.Up(); err != nil {
		_ = l.Close()
		d.Close()
		return nil, fmt.Errorf("start AmneziaWG: %w", err)
	}
	lifetime, cancel := context.WithCancel(context.Background())
	x := &exit{source: t.SourceIP, port: p.ListenPort, local: addrs[0], dev: d, stack: stack, listener: l, password: password, cancel: cancel}
	go x.serve(lifetime)
	return x, nil
}

// A SOCKS UDP association lives exactly as long as its TCP control channel.
type control struct{ net.Conn }

func (c control) ListenPacket(lc net.ListenConfig, ctx context.Context, network, addr string) (net.PacketConn, error) {
	p, err := lc.ListenPacket(ctx, network, addr)
	if err != nil {
		return nil, err
	}
	_ = c.SetDeadline(time.Time{})
	go func() { _, _ = io.Copy(io.Discard, c); _ = p.Close() }()
	return p, nil
}

func (x *exit) serve(ctx context.Context) {
	users := auth.NewAuthenticator([]auth.User{{Username: "gateway", Password: x.password}})
	for {
		c, e := x.listener.Accept()
		if e != nil {
			return
		}
		go func() {
			defer func() { _ = c.Close() }()
			stop := context.AfterFunc(ctx, func() { _ = c.Close() })
			defer stop()
			_ = c.SetDeadline(time.Now().Add(15 * time.Second))
			// Upstream errors can contain submitted passwords. Never log them.
			_ = socks.HandleConnectionEx(ctx, c, bufio.NewReader(c), users, x, control{c}, M.SocksaddrFromNet(c.RemoteAddr()), nil)
		}()
	}
}

func (x *exit) NewConnectionEx(ctx context.Context, c net.Conn, _, dst M.Socksaddr, _ N.CloseHandlerFunc) {
	dial, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	remote, e := x.stack.DialContext(dial, "tcp4", dst.String())
	if e != nil {
		_ = N.ReportHandshakeFailure(c, e)
		return
	}
	defer func() { _ = remote.Close() }()
	_ = c.SetDeadline(time.Time{})
	if N.ReportConnHandshakeSuccess(c, remote) != nil {
		return
	}
	_ = sb.CopyConn(ctx, c, remote)
}

func (x *exit) NewPacketConnectionEx(ctx context.Context, c N.PacketConn, _, _ M.Socksaddr, _ N.CloseHandlerFunc) {
	defer func() { _ = c.Close() }()
	remote, e := x.stack.ListenUDPAddrPort(netip.AddrPortFrom(x.local, 0))
	if e != nil {
		return
	}
	defer func() { _ = remote.Close() }()
	_ = sb.CopyPacketConn(ctx, c, sb.NewPacketConn(remote))
}

// Manager is reconciled exclusively with guarded generation publication.
type Manager struct {
	mu   sync.RWMutex
	live map[string]*exit
}

func (m *Manager) Reconcile(ctx context.Context, ts []store.Tunnel) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	want := map[string]store.Tunnel{}
	for _, t := range ts {
		if t.Enabled && t.Type == store.TunnelAmneziaWG {
			want[t.ID] = t
		}
	}
	if m.live == nil {
		m.live = map[string]*exit{}
	}
	for id, x := range m.live {
		t, ok := want[id]
		_, password := Handoff(t)
		if ok && password == x.password {
			delete(want, id)
			continue
		}
		x.close()
		delete(m.live, id)
	}
	for id, t := range want {
		x, err := start(ctx, t)
		if err != nil {
			return fmt.Errorf("AWG tunnel %s: %w", id, err)
		}
		m.live[id] = x
	}
	return nil
}
func (m *Manager) Close() { _ = m.Reconcile(context.Background(), nil) }
func (m *Manager) Handshake(t store.Tunnel) *time.Time {
	m.mu.RLock()
	defer m.mu.RUnlock()
	x := m.live[t.ID]
	_, password := Handoff(t)
	if x == nil || x.password != password || !t.Enabled {
		return nil
	}
	lines, err := x.dev.IpcGet()
	if err != nil {
		return nil
	}
	for _, line := range strings.Split(lines, "\n") {
		if v, ok := strings.CutPrefix(line, "last_handshake_time_sec="); ok {
			if seconds, e := strconv.ParseInt(v, 10, 64); e == nil && seconds > 0 {
				stamp := time.Unix(seconds, 0).UTC()
				return &stamp
			}
		}
	}
	return nil
}

// Preflight catches known conflicts before closing ingress. Reconciliation
// still checks the real binds under the guard to handle concurrent changes.
func (m *Manager) Preflight(ctx context.Context, ts []store.Tunnel) error {
	m.mu.RLock()
	defer m.mu.RUnlock()
	ports := map[uint16]bool{}
	sockets := map[uint16][]string{}
	for _, t := range ts {
		if !t.Enabled || t.Type != store.TunnelAmneziaWG {
			continue
		}
		p, err := Decode(t)
		if err != nil {
			return err
		}
		port, pass := Handoff(t)
		if ports[port] {
			return fmt.Errorf("duplicate AmneziaWG handoff port %d", port)
		}
		ports[port] = true
		if p.ListenPort != 0 {
			for _, ip := range sockets[p.ListenPort] {
				if ip == "" || t.SourceIP == "" || ip == t.SourceIP {
					return fmt.Errorf("duplicate AmneziaWG listen port %d", p.ListenPort)
				}
			}
			sockets[p.ListenPort] = append(sockets[p.ListenPort], t.SourceIP)
		}
		if active := m.live[t.ID]; active != nil && active.password == pass {
			continue
		}
		if _, err := p.uapi(ctx); err != nil {
			return err
		}
		if m.live[t.ID] == nil {
			l, err := (&net.ListenConfig{}).Listen(ctx, "tcp4", fmt.Sprintf("127.0.0.1:%d", port))
			if err != nil {
				return fmt.Errorf("AmneziaWG handoff conflict: %w", err)
			}
			_ = l.Close()
		}
		if p.ListenPort != 0 {
			held := false
			for _, x := range m.live {
				if x.port == p.ListenPort && (x.source == "" || t.SourceIP == "" || x.source == t.SourceIP) {
					held = true
				}
			}
			if !held {
				c, e := net.ListenUDP("udp4", &net.UDPAddr{IP: net.ParseIP(t.SourceIP), Port: int(p.ListenPort)})
				if e != nil {
					return fmt.Errorf("AmneziaWG UDP bind: %w", e)
				}
				_ = c.Close()
			}
		}
	}
	return nil
}
