package awg

import (
	"errors"
	"net"
	"net/netip"
	"sync/atomic"

	"github.com/amnezia-vpn/amneziawg-go/v3/conn"
)

// Use one IPv4 socket with an explicit local tuple. The default upstream
// listener always binds wildcard addresses, even for fixed listen ports.
type bind struct {
	source netip.Addr
	socket atomic.Pointer[net.UDPConn]
}

func (b *bind) Open(port uint16) ([]conn.ReceiveFunc, uint16, error) {
	c, err := net.ListenUDP("udp4", net.UDPAddrFromAddrPort(netip.AddrPortFrom(b.source, port)))
	if err != nil {
		return nil, 0, err
	}
	if !b.socket.CompareAndSwap(nil, c) {
		_ = c.Close()
		return nil, 0, conn.ErrBindAlreadyOpen
	}
	read := func(p [][]byte, sizes []int, eps []conn.Endpoint) (int, error) {
		n, addr, err := c.ReadFromUDPAddrPort(p[0])
		if err != nil {
			return 0, err
		}
		sizes[0] = n
		eps[0] = &conn.StdNetEndpoint{AddrPort: addr}
		return 1, nil
	}
	return []conn.ReceiveFunc{read}, uint16(c.LocalAddr().(*net.UDPAddr).Port), nil
}

func (b *bind) Close() error {
	if c := b.socket.Swap(nil); c != nil {
		return c.Close()
	}
	return nil
}

func (*bind) SetMark(mark uint32) error {
	if mark != 0 {
		return errors.New("AWG routing marks are unsupported")
	}
	return nil
}
func (*bind) BatchSize() int { return 1 }
func (*bind) ParseEndpoint(s string) (conn.Endpoint, error) {
	a, e := netip.ParseAddrPort(s)
	if e != nil {
		return nil, e
	}
	return &conn.StdNetEndpoint{AddrPort: a}, nil
}

func (b *bind) Send(bufs [][]byte, ep conn.Endpoint) error {
	c := b.socket.Load()
	if c == nil {
		return net.ErrClosed
	}
	dst, ok := ep.(*conn.StdNetEndpoint)
	if !ok {
		return conn.ErrWrongEndpointType
	}
	for _, buf := range bufs {
		if _, e := c.WriteToUDPAddrPort(buf, dst.AddrPort); e != nil {
			return e
		}
	}
	return nil
}
