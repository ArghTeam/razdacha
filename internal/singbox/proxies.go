package singbox

import (
	"fmt"
	"net/netip"
	"slices"

	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing/common/auth"

	"github.com/ArghTeam/razdacha/internal/ippolicy"
	"github.com/ArghTeam/razdacha/internal/store"
)

// Every proxy has a terminal reject before generic client and destination policy.
func proxyPolicy(snap store.Snapshot, dns *option.DNSOptions, tunnels map[string]store.Tunnel, skipped map[string]bool) ([]option.Inbound, []option.Rule, error) {
	var ins []option.Inbound
	var rules []option.Rule
	seen := map[string]bool{}
	ports := map[int]bool{}
	for _, p := range snap.Proxies {
		if !p.Enabled {
			continue
		}
		if err := p.Validate(snap.Settings); err != nil {
			return nil, nil, err
		}
		if ports[p.Port] {
			return nil, nil, fmt.Errorf("duplicate proxy port")
		}
		ports[p.Port] = true
		l, err := listen(snap.Settings.WGServerAddress, uint16(p.Port))
		if err != nil {
			return nil, nil, err
		}
		users := []auth.User{{Username: p.Username, Password: p.Password}}
		tag := "proxy-" + p.ID
		in := option.Inbound{Type: C.TypeHTTP, Tag: tag, Options: &option.HTTPMixedInboundOptions{ListenOptions: l, Users: users}}
		if p.Protocol == "socks5" {
			in.Type = C.TypeSOCKS
			in.Options = &option.SocksInboundOptions{ListenOptions: l, Users: users}
		}
		ins = append(ins, in)
		var allowed []string
		for _, peer := range snap.Peers {
			if !peer.Enabled || peer.WireGuardDisabled || !slices.Contains(p.PeerIDs, peer.ID) {
				continue
			}
			ip, err := netip.ParseAddr(peer.Address)
			if err != nil || !ip.Is4() {
				return nil, nil, fmt.Errorf("invalid proxy client address")
			}
			allowed = append(allowed, ip.String()+"/32")
		}
		add := func(raw option.RawDefaultRule, action option.RuleAction) {
			raw.Inbound = []string{tag}
			rules = append(rules, option.Rule{Type: C.RuleTypeDefault, DefaultOptions: option.DefaultRule{RawDefaultRule: raw, RuleAction: action}})
		}
		deny := option.RuleAction{Action: C.RuleActionTypeReject, RejectOptions: option.RejectActionOptions{Method: C.RuleActionRejectMethodDefault}}
		id := p.TunnelID
		if len(allowed) > 0 && tunnels[id].Enabled && !skipped[id] {
			// The gateway runs an authenticated check against this same listener.
			allowed = append(allowed, snap.Settings.WGServerAddress+"/32")
			resolver := "proxy-dns-" + id
			if !seen[id] {
				if err := addExitDNS(snap, dns, resolver, id); err != nil {
					return nil, nil, err
				}
				seen[id] = true
			}
			match := option.RawDefaultRule{Network: []string{"tcp"}, SourceIPCIDR: allowed}
			add(option.RawDefaultRule{IPVersion: 6}, deny)
			add(match, option.RuleAction{Action: C.RuleActionTypeResolve, ResolveOptions: option.RouteActionResolve{Server: resolver, Strategy: option.DomainStrategy(C.DomainStrategyIPv4Only)}})
			add(option.RawDefaultRule{IPCIDR: append(ippolicy.LocalIPv4(), "100.64.0.0/10", "::/0")}, deny)
			add(match, option.RuleAction{Action: C.RuleActionTypeRoute, RouteOptions: option.RouteActionOptions{Outbound: TunnelTag(id)}})
		}
		add(option.RawDefaultRule{}, deny)
	}
	return ins, rules, nil
}
