package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"time"

	"go4.org/netipx"

	"github.com/ArghTeam/razdacha/internal/api"
	"github.com/ArghTeam/razdacha/internal/ingressguard"
	"github.com/ArghTeam/razdacha/internal/lists"
	"github.com/ArghTeam/razdacha/internal/netstack"
	"github.com/ArghTeam/razdacha/internal/networkstate"
	"github.com/ArghTeam/razdacha/internal/singbox"
	"github.com/ArghTeam/razdacha/internal/store"
)

var errNoAppliedGeneration = errors.New("clients are guarded: explicit Apply is required to initialize network policy")

// networkPublication is accessed only while the gate mutex is held.
type networkPublication struct {
	checkRuntime    func(context.Context) error
	checkPublicPort func(ingressguard.Endpoint) error
	publicGuard     func([]ingressguard.Endpoint, bool) error
	manager         *lists.Manager
	guard           func(bool) error
	route           func(context.Context) error
	wg              func(context.Context, store.Settings) error
	validateWG      func(context.Context, store.Settings) error
	nft             func(context.Context, store.Snapshot, map[string]lists.List) (int, error)
	path            string
	bootstrapPath   string
	contents        map[string]lists.List
	initialized     bool
	uncertain       bool
}

type networkGeneration = networkstate.Generation

func readGeneration(path string) (networkGeneration, error) {
	return networkstate.Read(path, networkstate.CommittedKind)
}

func writeGeneration(path string, gen networkGeneration) error {
	gen.Kind = networkstate.CommittedKind
	return networkstate.Write(path, gen)
}

// publish validates before mutation, then closes client ingress across every
// publication boundary. The separate kernel guard survives daemon failure.
func (g *applyGate) publish(ctx context.Context, snap store.Snapshot, recovery, repair bool) (singbox.ApplyResult, error) {
	return g.publishChecked(ctx, snap, recovery, repair, false, nil)
}

func (g *applyGate) publishChecked(ctx context.Context, snap store.Snapshot, recovery, repair bool, automatic bool, runtimeReady func(context.Context) error) (singbox.ApplyResult, error) {
	g.activityEpoch++
	n := g.network
	artifactDir, err := filepath.Abs(filepath.Join(filepath.Dir(n.path), "lists", "native"))
	if err != nil {
		return singbox.ApplyResult{}, fmt.Errorf("resolve native artifact root: %w", err)
	}
	// A detected failure of an active watched artifact is runtime uncertainty,
	// even when the pending candidate removes that source. Close immediately;
	// a later validated publication can repair it using a new immutable artifact.
	if n.initialized && !n.uncertain {
		for _, l := range n.contents {
			if l.Native != nil {
				if err := l.Native.Verify(artifactDir, l.Subnets, l.TransportSubnets); err != nil {
					guardErr := n.guard(true)
					if g.store != nil {
						guardErr = errors.Join(guardErr, g.emergencyPublicGuard())
					}
					n.uncertain = true
					return singbox.ApplyResult{}, fmt.Errorf("clients remain guarded: active native artifact verification: %w", errors.Join(err, guardErr))
				}
			}
		}
	}
	// Clone policy, including nested slices/maps, before retaining it as applied.
	data, err := json.Marshal(snap)
	if err != nil {
		return singbox.ApplyResult{}, fmt.Errorf("copy candidate policy: %w", err)
	}
	if err := json.Unmarshal(data, &snap); err != nil {
		return singbox.ApplyResult{}, fmt.Errorf("copy candidate policy: %w", err)
	}
	if err := validateWGPolicy(snap.Settings, snap.Peers); err != nil {
		return singbox.ApplyResult{}, fmt.Errorf("%w: %w", singbox.ErrGenerateFailed, err)
	}
	if n.validateWG != nil {
		if err := n.validateWG(ctx, snap.Settings); err != nil {
			return singbox.ApplyResult{}, fmt.Errorf("%w: %w", singbox.ErrGenerateFailed, err)
		}
	}
	contents := n.contents
	if !recovery {
		contents = nil
		if n.manager != nil {
			contents = n.manager.Snapshot()
		}
	}
	selected := make(map[string]lists.List)
	for _, src := range lists.Sources(snap) {
		if l, ok := contents[src.URL]; ok {
			selected[src.URL] = l
			if src.Format != lists.FormatPlain {
				if l.Native == nil {
					return singbox.ApplyResult{}, fmt.Errorf("%w: native artifact authority missing", singbox.ErrGenerateFailed)
				}
				if err := l.Native.Verify(artifactDir, l.Subnets, l.TransportSubnets); err != nil {
					return singbox.ApplyResult{}, fmt.Errorf("%w: native artifact verification: %w", singbox.ErrGenerateFailed, err)
				}
			}
		} else {
			return singbox.ApplyResult{}, fmt.Errorf("%w: required list is not loaded", singbox.ErrGenerateFailed)
		}
	}
	a := *g.inner
	a.PlainLists = frozenPlainLists(selected)
	if g.store != nil {
		live, e := g.store.RealityRuntime(ctx, snap)
		if e != nil {
			return singbox.ApplyResult{}, e
		}
		addresses, e := net.InterfaceAddrs()
		if e != nil {
			return singbox.ApplyResult{}, fmt.Errorf("enumerate gateway addresses: %w", e)
		}
		for _, address := range addresses {
			prefix, e := netip.ParsePrefix(address.String())
			if e != nil {
				continue
			}
			ip := prefix.Addr().Unmap()
			if ip.Is4() {
				live.LocalAddresses = append(live.LocalAddresses, netip.PrefixFrom(ip, 32).String())
			}
		}
		if ip, e := netip.ParseAddr(snap.Settings.EndpointHost); e == nil && ip.Unmap().Is4() {
			live.LocalAddresses = append(live.LocalAddresses, netip.PrefixFrom(ip.Unmap(), 32).String())
		}
		a.Reality = live
	}
	if !recovery && (!n.initialized || !n.uncertain) {
		if err := api.CheckTunnelSources(snap.Tunnels); err != nil {
			return singbox.ApplyResult{}, fmt.Errorf("%w: %w", singbox.ErrGenerateFailed, err)
		}
		if err := g.awg.Preflight(ctx, snap.Tunnels); err != nil {
			return singbox.ApplyResult{}, fmt.Errorf("%w: %w", singbox.ErrGenerateFailed, err)
		}
		if err := checkProxyPorts(ctx, g.base, snap); err != nil {
			return singbox.ApplyResult{}, fmt.Errorf("%w: %w", singbox.ErrGenerateFailed, err)
		}
	}
	publicUncertain := g.store != nil && g.publicGuarded()
	var prepared *singbox.Prepared
	if n.uncertain || publicUncertain {
		prepared, err = a.PrepareRecovery(ctx, snap)
	} else {
		prepared, err = a.Prepare(ctx, snap)
	}
	if err != nil {
		return singbox.ApplyResult{}, err
	}
	defer prepared.Close()
	changedGeneration := !reflect.DeepEqual(g.base, snap) || !reflect.DeepEqual(n.contents, selected)
	needRestart := n.uncertain || publicUncertain || prepared.Changed() || changedGeneration
	if !repair && !needRestart {
		res, err := prepared.Commit(ctx, false)
		count := len(generationSubnets(snap, selected)) + len(generationTransportSubnets(snap, selected))
		res.NftSubnets = &count
		return res, err
	}
	if err := ctx.Err(); err != nil {
		return singbox.ApplyResult{}, err
	}
	candidate, err := prepared.ConfigData()
	if err != nil {
		return singbox.ApplyResult{}, err
	}
	if g.store != nil {
		if err := g.stagePublic(candidate, automatic); err != nil {
			if errors.Is(err, errPublicPortBusy) {
				return singbox.ApplyResult{}, err
			}
			n.uncertain = true
			guardErr := n.guard(true)
			return singbox.ApplyResult{}, fmt.Errorf("close public ingress: %w", errors.Join(err, guardErr))
		}
	}
	n.uncertain = true
	if err := n.guard(true); err != nil {
		return singbox.ApplyResult{}, fmt.Errorf("close client ingress: %w", err)
	}
	if n.wg != nil {
		if err := n.wg(ctx, snap.Settings); err != nil {
			return singbox.ApplyResult{}, fmt.Errorf("clients remain guarded: configure WireGuard: %w", err)
		}
	}
	if n.route != nil {
		if err := n.route(ctx); err != nil {
			return singbox.ApplyResult{}, fmt.Errorf("clients remain guarded: publish policy routing: %w", err)
		}
	}
	if err := g.awg.Reconcile(ctx, snap.Tunnels); err != nil {
		return singbox.ApplyResult{}, fmt.Errorf("clients remain guarded: %w", err)
	}
	res, err := prepared.Commit(ctx, needRestart)
	if err != nil {
		return res, fmt.Errorf("clients remain guarded: %w", err)
	}
	if runtimeReady != nil {
		if err := runtimeReady(ctx); err != nil {
			return res, fmt.Errorf("clients remain guarded: runtime readiness: %w", err)
		}
	}
	count, err := n.nft(ctx, snap, selected)
	if err != nil {
		return res, fmt.Errorf("clients remain guarded: publish nft policy: %w", err)
	}
	if err := ctx.Err(); err != nil {
		return res, fmt.Errorf("clients remain guarded: %w", err)
	}
	for _, l := range selected {
		if l.Native != nil {
			if err := l.Native.Verify(artifactDir, l.Subnets, l.TransportSubnets); err != nil {
				return res, fmt.Errorf("clients remain guarded: native artifact changed during publication: %w", err)
			}
		}
	}
	version := 5
	if len(snap.Proxies) > 0 {
		version = 6
	}
	if networkstate.RequiresNativeExits(snap) {
		version = 7
	}
	if networkstate.RequiresDirectFakeIP(snap) {
		version = 8
	}
	if err := writeGeneration(n.path, networkGeneration{Version: version, Policy: snap, Lists: selected}); err != nil {
		return res, fmt.Errorf("clients remain guarded: %w", err)
	}
	seedPath := n.bootstrapPath
	if seedPath == "" {
		seedPath = filepath.Join(filepath.Dir(n.path), networkstate.BootstrapFile)
	}
	if err := networkstate.DiscardBootstrap(seedPath); err != nil {
		return res, fmt.Errorf("clients remain guarded: %w", err)
	}
	g.base = snap
	if n.manager != nil {
		n.manager.SetCommittedSources(lists.Sources(snap))
	}
	n.contents = selected
	n.initialized = true
	if err := ctx.Err(); err != nil {
		return res, fmt.Errorf("clients remain guarded: %w", err)
	}
	if g.store != nil {
		if err := g.releasePublic(candidate, automatic); err != nil {
			_ = n.guard(true)
			return res, fmt.Errorf("clients remain guarded: release public ingress: %w", err)
		}
	} else if err := n.guard(false); err != nil {
		return res, fmt.Errorf("clients remain guarded: release ingress guard: %w", err)
	}
	n.uncertain = false
	res.NftSubnets = &count
	return res, nil
}

func (g *applyGate) refreshLists(ctx context.Context) (singbox.ApplyResult, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if !g.network.initialized {
		return singbox.ApplyResult{}, errNoAppliedGeneration
	}
	return g.publish(ctx, g.base, false, false)
}

func watchAppliedLists(ctx context.Context, mgr *lists.Manager, g *applyGate, log *slog.Logger) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-mgr.Updates():
		}
		if _, err := g.refreshLists(ctx); err != nil && ctx.Err() == nil {
			log.Error("List generation not published", "error", err)
		}
	}
}

func generationSubnets(snap store.Snapshot, contents map[string]lists.List) []string {
	out := ruleSubnets(snap.Rules)
	for _, src := range lists.Sources(snap) {
		out = append(out, contents[src.URL].Subnets...)
	}
	return out
}

func (g *applyGate) appliedSources() []lists.Source {
	g.mu.Lock()
	defer g.mu.Unlock()
	if !g.network.initialized {
		return nil
	}
	return lists.Sources(g.base)
}

func (g *applyGate) networkStatus() error {
	g.mu.Lock()
	defer g.mu.Unlock()
	if !g.network.initialized {
		return fmt.Errorf("%w: %w", api.ErrNetworkGuarded, errNoAppliedGeneration)
	}
	if g.network.uncertain || (g.store != nil && g.publicGuarded()) {
		return fmt.Errorf("%w: retry Apply to recover a coherent generation", api.ErrNetworkGuarded)
	}
	return nil
}

var _ api.CoherentApplier = (*applyGate)(nil)

// ApplyCurrent acquires the editable snapshot inside the publication lock so a
// concurrent peer allocation cannot precede publication of stale peer identity.
func (g *applyGate) ApplyCurrent(ctx context.Context, st *store.Store) (singbox.ApplyResult, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	snap, err := st.Snapshot(ctx)
	if err != nil {
		return singbox.ApplyResult{}, err
	}
	return g.publish(ctx, snap, false, true)
}

func (g *applyGate) CreatePeer(ctx context.Context, st *store.Store, name string, now time.Time) (store.Peer, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if !g.network.initialized {
		return store.Peer{}, fmt.Errorf("%w: %w", api.ErrNetworkGuarded, errNoAppliedGeneration)
	}
	snap, err := st.Snapshot(ctx)
	if err != nil {
		return store.Peer{}, err
	}
	if snap.Settings.WGPool != g.base.Settings.WGPool || snap.Settings.WGServerAddress != g.base.Settings.WGServerAddress {
		return store.Peer{}, fmt.Errorf("%w: apply WireGuard address settings before creating peers", api.ErrNetworkGuarded)
	}
	reserved := make([]string, 0, len(g.base.Peers))
	for _, p := range g.base.Peers {
		reserved = append(reserved, p.Address)
	}
	return api.CreatePeerFromSnapshot(ctx, st, name, now, snap, reserved)
}

func validateWGPolicy(settings store.Settings, peers []store.Peer) error {
	cfg, err := netstack.WGConfigFromSettings(settings)
	if err != nil {
		return err
	}
	for _, p := range peers {
		addr, err := netip.ParseAddr(p.Address)
		if err != nil {
			return errors.New("stored peer address is invalid")
		}
		if !cfg.Address.Contains(addr) || addr == cfg.Address.Masked().Addr() || addr == netipx.RangeOfPrefix(cfg.Address).To() {
			return errors.New("candidate WireGuard pool excludes a stored peer")
		}
		if addr == cfg.Address.Addr() {
			return errors.New("candidate WireGuard server address collides with a stored peer")
		}
	}
	return nil
}

// initialWGSettings trusts a checked routing record, never editable policy when
// one exists. A genuinely legacy DB fallback is administrative access only; the
// already-installed guard remains until explicit Apply authorizes publication.
func initialWGSettings(ctx context.Context, st *store.Store, dbPath string) (store.Settings, error) {
	dir := filepath.Dir(dbPath)
	gen, err := readGeneration(filepath.Join(dir, networkstate.CommittedFile))
	if errors.Is(err, os.ErrNotExist) {
		gen, err = networkstate.Read(filepath.Join(dir, networkstate.BootstrapFile), networkstate.BootstrapKind)
	}
	if errors.Is(err, os.ErrNotExist) {
		return st.Settings(ctx)
	}
	if err != nil {
		return store.Settings{}, err
	}
	return gen.Policy.Settings, nil
}

// Pending is a read-only policy comparison under the same publication gate.
func (g *applyGate) Pending(ctx context.Context, st *store.Store) (bool, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	snap, err := st.Snapshot(ctx)
	if err != nil {
		return false, err
	}
	if !g.network.initialized || g.network.uncertain || (g.store != nil && g.publicGuarded()) {
		return true, nil
	}
	// Publication and recovery retain JSON-round-tripped policy. Compare the
	// same persisted representation so RawMessage whitespace and nil versus
	// JSON null do not turn an unchanged database snapshot into pending edits.
	applied, err := json.Marshal(g.base)
	if err != nil {
		return false, fmt.Errorf("encode applied policy for pending comparison: %w", err)
	}
	editable, err := json.Marshal(snap)
	if err != nil {
		return false, fmt.Errorf("encode editable policy for pending comparison: %w", err)
	}
	return !bytes.Equal(applied, editable), nil
}

func generationTransportSubnets(snap store.Snapshot, contents map[string]lists.List) []string {
	var out []string
	for _, src := range lists.Sources(snap) {
		out = append(out, contents[src.URL].TransportSubnets...)
	}
	return out
}

func proxyDependencies(snap store.Snapshot, p store.Proxy) []byte {
	var target *store.Tunnel
	for i := range snap.Tunnels {
		if snap.Tunnels[i].ID == p.TunnelID {
			target = &snap.Tunnels[i]
			break
		}
	}
	clients := map[string]string{}
	for _, c := range snap.Peers {
		if slices.Contains(p.PeerIDs, c.ID) && c.Enabled && !c.WireGuardDisabled {
			clients[c.ID] = c.Address
		}
	}
	data, _ := json.Marshal([]any{snap.Settings.WGServerAddress, target, clients})
	return data
}

// WithAppliedProxy keeps the listener stable across a bounded authenticated probe.
func (g *applyGate) WithAppliedProxy(snap store.Snapshot, p store.Proxy, probe func()) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	if !g.network.initialized || g.network.uncertain || !bytes.Equal(proxyDependencies(snap, p), proxyDependencies(g.base, p)) || (g.store != nil && g.publicGuarded()) {
		return false
	}
	for _, active := range g.base.Proxies {
		if reflect.DeepEqual(active, p) {
			if probe != nil {
				probe()
			}
			return true
		}
	}
	return false
}

func checkProxyPorts(ctx context.Context, base, next store.Snapshot) error {
	sameHost := base.Settings.WGServerAddress == next.Settings.WGServerAddress
	held := map[int]bool{}
	for _, p := range base.Proxies {
		if sameHost && p.Enabled {
			held[p.Port] = true
		}
	}
	for _, p := range next.Proxies {
		if !p.Enabled || held[p.Port] {
			continue
		}
		l, err := (&net.ListenConfig{}).Listen(ctx, "tcp4", net.JoinHostPort(next.Settings.WGServerAddress, fmt.Sprint(p.Port)))
		if err != nil {
			return fmt.Errorf("proxy port %d is unavailable: %w", p.Port, err)
		}
		if err := l.Close(); err != nil {
			return fmt.Errorf("release proxy port: %w", err)
		}
	}
	return nil
}
