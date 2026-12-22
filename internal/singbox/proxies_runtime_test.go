package singbox

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/ArghTeam/razdacha/internal/store"
)

// Keep authentication, source matching and rejection real. Only listener addresses
// and the terminal dial target are moved to loopback for this fixture.
func TestBrowserProxyRuntime(t *testing.T) {
	bin := os.Getenv("RAZDACHA_TEST_SINGBOX")
	if bin == "" {
		t.Skip("set RAZDACHA_TEST_SINGBOX to exercise managed listeners")
	}
	sink := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(204) }))
	defer sink.Close()
	snap := peerExitSnapshot()
	snap.Peers[0].EgressTunnelID = nil
	snap.Peers[1].Address = "127.0.0.1"
	snap.Rules = nil
	ports := map[int]bool{snap.Settings.WGListenPort: true, snap.Settings.RealityListenPort: true}
	for _, scheme := range []string{"http", "socks5"} {
		for _, peer := range []string{"a", "b"} {
			port := sniffFreePort(t)
			for ports[port] {
				port = sniffFreePort(t)
			}
			ports[port] = true
			snap.Proxies = append(snap.Proxies, store.Proxy{ID: scheme + peer, Name: "Fixture", Protocol: scheme, Port: port, Username: "test", Password: "synthetic", PeerIDs: []string{peer}, TunnelID: "exit", Enabled: true})
		}
	}
	opts, err := Generate(snap, nil)
	if err != nil {
		t.Fatal(err)
	}
	data, err := Marshal(opts)
	if err != nil {
		t.Fatal(err)
	}
	var config map[string]any
	if err = json.Unmarshal(data, &config); err != nil {
		t.Fatal(err)
	}
	listeners := config["inbounds"].([]any)[2:]
	for _, in := range listeners {
		in.(map[string]any)["listen"] = "127.0.0.1"
	}
	config["inbounds"] = listeners
	delete(config, "experimental")
	config["outbounds"] = []any{map[string]any{"type": "direct", "tag": TunnelTag("exit"), "inet4_bind_address": "127.0.0.1"}, map[string]any{"type": "block", "tag": TagDirect}}
	route := config["route"].(map[string]any)
	rules := route["rules"].([]any)[1:]
	route["rules"] = rules
	for _, item := range rules {
		rule := item.(map[string]any)
		if rule["outbound"] == TunnelTag("exit") {
			rule["override_address"] = "127.0.0.1"
			rule["override_port"] = sink.Listener.Addr().(*net.TCPAddr).Port
		}
	}
	data, err = json.Marshal(config)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "fixture.json")
	if err = os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	proc := exec.Command(bin, "run", "-D", dir, "-c", path)
	var logs bytes.Buffer
	proc.Stderr = &logs
	proc.Stdout = &logs
	if err = proc.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		_ = proc.Process.Kill()
		_ = proc.Wait()
		if bytes.Contains(logs.Bytes(), []byte("synthetic")) || bytes.Contains(logs.Bytes(), []byte("password=bad")) {
			t.Error("proxy password appeared in runtime logs")
		}
	}()
	for _, p := range snap.Proxies {
		addr := net.JoinHostPort("127.0.0.1", strconv.Itoa(p.Port))
		until := time.Now().Add(3 * time.Second)
		for {
			conn, e := net.DialTimeout("tcp", addr, 100*time.Millisecond)
			if e == nil {
				_ = conn.Close()
				break
			}
			if time.Now().After(until) {
				t.Fatal(e)
			}
			time.Sleep(20 * time.Millisecond)
		}
		for _, tc := range []struct {
			password, host string
			want           bool
		}{
			{"synthetic", "203.0.113.8", p.PeerIDs[0] == "b"}, {"bad", "203.0.113.8", false}, {"synthetic", "10.0.0.1", false},
		} {
			proxy := &url.URL{Scheme: p.Protocol, Host: addr, User: url.UserPassword(p.Username, tc.password)}
			client := http.Client{Timeout: 2 * time.Second, Transport: &http.Transport{Proxy: http.ProxyURL(proxy), DisableKeepAlives: true}}
			res, e := client.Get(fmt.Sprintf("http://%s/", tc.host))
			if e == nil {
				_ = res.Body.Close()
			}
			if (e == nil && res.StatusCode == 204) != tc.want {
				t.Fatalf("unexpected access for %s target %s, expected success %v", p.ID, tc.host, tc.want)
			}
		}
	}
}
