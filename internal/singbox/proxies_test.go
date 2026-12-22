package singbox

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"

	"github.com/ArghTeam/razdacha/internal/ingressguard"
	"github.com/ArghTeam/razdacha/internal/store"
	C "github.com/sagernet/sing-box/constant"
)

func TestPrivateProxyRules(t *testing.T) {
	for _, protocol := range []string{"http", "socks5"} {
		snap := peerExitSnapshot()
		snap.Proxies = []store.Proxy{{ID: "test", Name: "Browser", Protocol: protocol, Port: 3128, Username: "test", Password: "synthetic", PeerIDs: []string{"b"}, TunnelID: "exit", Enabled: true}}
		opts, err := Generate(snap, nil)
		if err != nil {
			t.Fatal(err)
		}
		data, err := Marshal(opts)
		if err != nil {
			t.Fatal(err)
		}
		if endpoints, err := ingressguard.ConfigEndpoints(data); err != nil || len(endpoints) != 0 {
			t.Fatal("invalid private startup listener", err)
		}
		rules := opts.Route.Rules
		for _, r := range rules[1:6] {
			if !slices.Equal(r.DefaultOptions.Inbound, []string{"proxy-test"}) {
				t.Fatal("proxy rule lost scope")
			}
		}
		resolve, route := rules[2].DefaultOptions, rules[4].DefaultOptions
		if resolve.ResolveOptions.Server != "proxy-dns-exit" || route.RouteOptions.Outbound != "tun-exit" || !slices.Equal(route.SourceIPCIDR, []string{"10.8.0.3/32", "10.8.0.1/32"}) || !slices.Equal(route.Network, []string{"tcp"}) || rules[5].DefaultOptions.Action != C.RuleActionTypeReject || !slices.Contains(rules[3].DefaultOptions.IPCIDR, "10.0.0.0/8") {
			t.Fatal("unsafe proxy policy")
		}
		if bin := os.Getenv("RAZDACHA_TEST_SINGBOX"); bin != "" {
			path := filepath.Join(t.TempDir(), "proxy.json")
			if err := os.WriteFile(path, data, 0o600); err != nil {
				t.Fatal(err)
			}
			if out, err := exec.Command(bin, "check", "-c", path).CombinedOutput(); err != nil {
				t.Fatalf("runtime rejected %s: %v %s", protocol, err, out)
			}
		}
		for _, reason := range []string{"removed", "disabled", "unavailable"} {
			bad := snap
			switch reason {
			case "removed":
				bad.Peers = nil
			case "disabled":
				bad.Peers = slices.Clone(snap.Peers)
				bad.Peers[1].WireGuardDisabled = true
			case "unavailable":
				bad.Tunnels = nil
			}
			got, err := Generate(bad, nil)
			if err != nil {
				t.Fatal(err)
			}
			fallback := got.Route.Rules[1].DefaultOptions
			if fallback.Action != C.RuleActionTypeReject || len(fallback.SourceIPCIDR) != 0 || !slices.Equal(fallback.Inbound, []string{"proxy-test"}) {
				t.Fatal(reason, "allowed fallthrough")
			}
		}
	}
}
