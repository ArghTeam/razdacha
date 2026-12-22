package api

import (
	"strings"
	"testing"
)

func TestProxyInventoryAndExplicitCredentials(t *testing.T) {
	ts := newTestServer(t)
	requireCode(t, ts.do(t, request{method: "GET", path: "/api/proxies/a/credentials"}), 401)
	cookie := ts.login(t)
	c := createPeer(t, ts, cookie, "Client")
	call := func(method, path, body string) response { return ts.auth(t, cookie, method, path, body) }
	res := call("POST", "/api/tunnels", `{"name":"Exit","raw":"`+vlessKeyLink+`"}`)
	requireCode(t, res, 201)
	var target tunnelResponse
	decodeJSONBody(t, res, &target)
	body := `{"name":"Browser","enabled":true,"username":"browser","password":"synthetic-secret","protocol":"http","port":3128,"tunnel_id":"` + target.ID + `","peer_ids":["` + c.ID + `"]}`
	created := call("POST", "/api/proxies", body)
	requireCode(t, created, 201)
	var p struct{ ID string }
	decodeJSONBody(t, created, &p)
	path := "/api/proxies/" + p.ID
	list := call("GET", "/api/proxies", "")
	requireCode(t, list, 200)
	if strings.Contains(list.body+created.body, "synthetic-secret") || strings.Contains(list.body, "password") || !strings.Contains(list.body, "3128") {
		t.Fatal("unsafe or incomplete inventory")
	}
	requireCode(t, call("PUT", path, strings.Replace(body, "synthetic-secret", "", 1)), 200)
	secret := call("GET", path+"/credentials", "")
	requireCode(t, secret, 200)
	if !strings.Contains(secret.body, "synthetic-secret") || !strings.Contains(secret.header.Get("Cache-Control"), "no-store") {
		t.Fatal("credential delivery failed")
	}
	requireCode(t, call("POST", path+"/check", ""), 409)
	requireCode(t, call("DELETE", path, ""), 200)
	requireCode(t, call("GET", path+"/credentials", ""), 404)
}
