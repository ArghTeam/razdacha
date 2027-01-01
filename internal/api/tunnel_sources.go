package api

import (
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"slices"

	"github.com/ArghTeam/razdacha/internal/store"
)

func tunnelSources() []string {
	out := []string{}
	interfaces, _ := net.Interfaces()
	for _, iface := range interfaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 || iface.Name == "wg0" {
			continue
		}
		addrs, _ := iface.Addrs()
		for _, a := range addrs {
			p, e := netip.ParsePrefix(a.String())
			if e == nil && p.Addr().Is4() && p.Addr().IsGlobalUnicast() {
				out = append(out, p.Addr().String())
			}
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// CheckTunnelSources rejects unavailable explicit binds before guarded publication.
func CheckTunnelSources(ts []store.Tunnel) error {
	var available []string
	for _, t := range ts {
		if !t.Enabled || t.SourceIP == "" {
			continue
		}
		if available == nil {
			available = tunnelSources()
		}
		if !slices.Contains(available, t.SourceIP) {
			return fmt.Errorf("tunnel %s: source IPv4 %s unavailable", t.ID, t.SourceIP)
		}
	}
	return nil
}

func validSource(ip string) bool { return ip == "" || slices.Contains(tunnelSources(), ip) }
func (s *Server) handleTunnelSources(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, s.log, http.StatusOK, tunnelSources())
}
