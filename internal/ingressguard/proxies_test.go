package ingressguard

import (
	"strings"
	"testing"
)

func TestProxyStartupRequiresPrivateAuthenticatedGateway(t *testing.T) {
	good := `{"inbounds":[{"type":"direct","tag":"dns-in","listen":"10.8.0.1","listen_port":53},{"type":"http","tag":"proxy-test","listen":"10.8.0.1","listen_port":3128,"users":[{"username":"test","password":"demo"}]}]}`
	if _, err := ConfigEndpoints([]byte(good)); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{strings.ReplaceAll(good, "10.8.0.1", "0.0.0.0"), strings.Replace(good, "demo", "", 1), strings.Replace(good, "10.8.0.1", "10.8.0.2", 1)} {
		if _, err := ConfigEndpoints([]byte(bad)); err == nil {
			t.Fatal("unsafe proxy listener accepted")
		}
	}
}
