package networkstate

import (
	"fmt"
	"path/filepath"
	"testing"

	"github.com/ArghTeam/razdacha/internal/lists"
	"github.com/ArghTeam/razdacha/internal/store"
)

func TestPublicAuthenticationRequiresVersionFive(t *testing.T) {
	for _, kind := range []string{CommittedKind, BootstrapKind} {
		for _, version := range []int{1, 2, 3, 4, 5, 6, 7, 8, 9} {
			t.Run(fmt.Sprintf("%s-v%d", kind, version), func(t *testing.T) {
				path := filepath.Join(t.TempDir(), "generation.json")
				for _, policy := range []store.Snapshot{
					{Settings: store.Settings{RealityEnabled: true}},
					{RealityIdentityID: "identity"},
					{RealityAdmissions: []store.RealityAdmission{{PeerID: "client", CredentialID: "opaque", Revision: 1}}},
					{Peers: []store.Peer{{WireGuardDisabled: true}}},
					{Peers: []store.Peer{{RealityEnabled: true, RealityRevision: 1, RealityCredentialID: "opaque"}}},
				} {
					if err := Write(path, Generation{Kind: kind, Version: version, Policy: policy, Lists: map[string]lists.List{}}); err != nil {
						t.Fatal(err)
					}
					_, err := Read(path, kind)
					if (err == nil) != (version >= 5 && version <= 8) {
						t.Fatalf("transport authority v%d admitted=%v", version, err == nil)
					}
				}
			})
		}
	}
}

func TestProxyGenerationRequiresVersionSix(t *testing.T) {
	path := filepath.Join(t.TempDir(), "generation.json")
	for _, version := range []int{5, 6} {
		policy := store.Snapshot{Proxies: []store.Proxy{{ID: "browser"}}}
		if err := Write(path, Generation{Kind: CommittedKind, Version: version, Policy: policy, Lists: map[string]lists.List{}}); err != nil {
			t.Fatal(err)
		}
		g, err := Read(path, CommittedKind)
		if version == 5 && err == nil {
			t.Fatal("old generation admitted proxy authority")
		}
		if version == 6 && (err != nil || len(g.Policy.Proxies) != 1) {
			t.Fatal("lost proxy authority", err)
		}
	}
}
