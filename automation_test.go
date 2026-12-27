package main

import (
	"context"
	"crypto/rand"
	"crypto/tls"
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type transportFunc func(*http.Request) (*http.Response, error)

func (f transportFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func response(status int, s string) *http.Response {
	return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(s)), Header: make(http.Header)}
}

func TestDNSPolicy(t *testing.T) {
	for _, ip := range []string{"127.0.0.1", "192.168.0.1", "100.64.12.34", "0.0.0.0", "2001:db8::1", "::ffff:8.8.8.8", "203.0.113.1", "junk", "224.0.0.1"} {
		if publicIPv4(ip) {
			t.Fatal(ip)
		}
	}
	for h, want := range map[string]bool{
		"zod.example.org": true, "zod.ships.example.org": true, "old.ships.example.org": true,
		"zod.ships.example.org.net": false, "www.example.org": false, "zod.example.org.net": false,
		"other.zod.example.org": false, "example.org": false,
	} {
		if managed("example.org", h, "zod") != want {
			t.Fatal("wrong DDNS scope", h)
		}
	}
	if dnsResult([]net.IP{net.ParseIP("1.1.1.1")}, "1.1.1.1") != "Matches target IPv4" || !strings.Contains(dnsResult([]net.IP{net.ParseIP("::1")}, "1.1.1.1"), "AAAA") {
		t.Fatal("address comparison")
	}
	c := boundClient("192.168.1.2")
	secret := "fake?do&not=log"
	reply := "<interface-response><ErrCount>0</ErrCount><Done>true</Done><IP>1.1.1.1</IP></interface-response>"
	c.Transport = transportFunc(func(r *http.Request) (*http.Response, error) {
		if r.URL.Scheme != "https" {
			t.Fatal("insecure endpoint")
		}
		if r.URL.Host == "api.ipify.org" {
			return response(200, "1.1.1.1\n"), nil
		}
		q := r.URL.Query()
		if r.URL.Host != "dynamicdns.park-your-domain.com" || r.URL.Path != "/update" || q.Get("host") != "home" || q.Get("ip") != "1.1.1.1" || q.Get("domain") != "example.org" || q.Get("password") != secret {
			t.Fatal("unexpected DNS request")
		}
		if reply == "error" {
			return nil, fmt.Errorf("transport: %s", secret)
		}
		if reply == "redirect" {
			x := response(302, "")
			x.Header.Set("Location", "https://elsewhere.invalid")
			return x, nil
		}
		return response(200, reply), nil
	})
	ctx := context.Background()
	ip, err := publicIP(ctx, c)
	if err != nil || ip != "1.1.1.1" || updateDNS(ctx, c, "example.org", secret, ip) != nil {
		t.Fatal("expected update")
	}
	for _, reply = range []string{"error", "redirect", "malformed", strings.Replace(reply, "1.1.1.1", "8.8.8.8", 1), "<response><ErrCount>1</ErrCount></response>"} {
		if err := updateDNS(ctx, c, "example.org", secret, ip); err != errDDNS {
			t.Fatal("unsafe error")
		}
	}
}

func TestAssignShipAddresses(t *testing.T) {
	dir := t.TempDir()
	reg := filepath.Join(dir, "ships.json")
	if err := os.WriteFile(reg, []byte(`[{"name":"~zod"},{"name":"marzod"},{"name":"nus"},{"name":"home"},{"name":"bad.name"}]`), 0600); err != nil {
		t.Fatal(err)
	}
	a, err := newApp(dir, reg)
	if err != nil {
		t.Fatal(err)
	}
	a.config.Zone = "example.org"
	a.config.Domains["marzod"] = "custom.ships.example.org"
	a.config.Domains["another"] = "nus.example.org"
	if err := a.refresh(); err != nil {
		t.Fatal(err)
	}
	names := a.suggestions()
	if len(names) != 1 || names["zod"] != "zod.example.org" {
		t.Fatal(names)
	}
	if err := a.apply(command{Action: "assign", Assignments: map[string]string{"zod": "wrong.example.org"}}); err == nil {
		t.Fatal("accepted a stale plan")
	}
	if err := a.apply(command{Action: "assign", Assignments: names}); err != nil {
		t.Fatal(err)
	}
	if len(a.suggestions()) != 0 || len(a.enabled) != 0 || a.config.Domains["zod"] != "zod.example.org" ||
		a.config.Domains["marzod"] != "custom.ships.example.org" || a.config.Domains["another"] != "nus.example.org" {
		t.Fatal("assignment overwrote an address or enabled a route")
	}
}

func TestNoAutomaticSideEffects(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	if err := os.WriteFile(path, []byte(`{"Network":{"Mode":"direct","IP":"192.168.0.10"},"Domains":{"zod":"old.example.org"}}`), 0600); err != nil {
		t.Fatal(err)
	}
	a, err := newApp(dir, "")
	if err != nil {
		t.Fatal(err)
	}
	if err = a.apply(command{Action: "zone", Domain: "Example.ORG"}); err != nil {
		t.Fatal(err)
	}
	if a.config.Zone != "example.org" || a.config.DDNS || a.config.Network.Mapping != "" || a.config.Domains["zod"] != "old.example.org" || a.server != nil {
		t.Fatal("migration changed user choices")
	}
	for _, cmd := range []command{{Action: "zone", Domain: "*.invalid"}, {Action: "connectDNS", Domain: "example.org", Secret: "private"}, {Action: "network", Network: network{Mode: "direct", Mapping: "upnp"}}} {
		if a.apply(cmd) == nil {
			t.Fatal("accepted invalid or unconfirmed action")
		}
	}
	a.config.DDNS = true
	a.enabled["old.example.org"] = "zod"
	a.manageDNS()
	if a.cancelDNS != nil {
		t.Fatal("legacy hostname started DDNS")
	}
	a.enabled["zod.ships.example.org"] = "zod"
	a.config.Network.Mode = "gateway"
	a.manageDNS()
	if a.cancelDNS != nil {
		t.Fatal("started home updates on gateway")
	}
	data, _ := os.ReadFile(path)
	if strings.Contains(string(data), "private") {
		t.Fatal("secret in settings")
	}
}

func TestGatewayOnly(t *testing.T) {
	const g = "192.168.1.1"
	const root = "http://192.168.1.1:5000/root.xml"
	for _, addr := range []string{"http://localhost/", "http://192.168.1.2/", "//evil.test", "http://me@192.168.1.1", "http://192.168.1.1.evil.test", "file:///etc/hosts", "http://[::1]/"} {
		if routerURL(addr, root, g) != "" {
			t.Fatal(addr)
		}
	}
	if routerURL("/control", root, g) != "http://192.168.1.1:5000/control" {
		t.Fatal("relative control path")
	}
}

func TestUPnPLease(t *testing.T) {
	l := lease{net: network{Router: "192.168.1.1", IP: "192.168.1.50"}, client: boundClient("")}
	ctx := context.Background()
	current := ""
	var adds, removes int
	l.client.Transport = transportFunc(func(req *http.Request) (*http.Response, error) {
		if req.Method == "GET" {
			return response(200, `<root><device><serviceList><service><serviceType>urn:schemas-upnp-org:service:WANIPConnection:1</serviceType><controlURL>/control</controlURL></service></serviceList></device></root>`), nil
		}
		if req.URL.String() != "http://192.168.1.1:5000/control" {
			t.Fatal("wrong control URL")
		}
		body, _ := io.ReadAll(req.Body)
		if !strings.Contains(string(body), "<NewExternalPort>443</NewExternalPort><NewProtocol>TCP</NewProtocol>") {
			t.Fatal("wrong mapping")
		}
		action := req.Header.Get("SOAPAction")
		code := 200
		result := ""
		switch {
		case strings.Contains(action, "GetSpecificPortMappingEntry"):
			if current == "" {
				code = 500
				result = "<Fault><detail><UPnPError><errorCode>714</errorCode></UPnPError></detail></Fault>"
			} else {
				result = "<GetSpecificPortMappingEntryResponse><NewInternalClient>192.168.1.50</NewInternalClient><NewInternalPort>8443</NewInternalPort><NewEnabled>1</NewEnabled><NewLeaseDuration>600</NewLeaseDuration><NewPortMappingDescription>" + current + "</NewPortMappingDescription></GetSpecificPortMappingEntryResponse>"
			}
		case strings.Contains(action, "AddPortMapping"):
			if !strings.Contains(string(body), "<NewLeaseDuration>1800</NewLeaseDuration>") {
				t.Fatal("expected finite lease")
			}
			adds++
			current = fmt.Sprintf("Crusal-%x", l.nonce[:6])
		case strings.Contains(action, "DeletePortMapping"):
			removes++
			current = ""
		default:
			t.Fatal("unexpected action")
		}
		return response(code, "<Envelope><Body>"+result+"</Body></Envelope>"), nil
	})
	if err := l.describe(ctx, "http://192.168.1.1:5000/root"); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := l.upnp(ctx, leaseSeconds); err != nil {
			t.Fatal(err)
		}
	}
	if time.Until(l.renewAt) > 301*time.Second || time.Until(l.renewAt) < 290*time.Second {
		t.Fatal("wrong renewal time")
	}
	if l.upnp(ctx, 0) != nil || adds != 2 || removes != 1 {
		t.Fatal("unexpected lifecycle")
	}
	current = "Other application"
	if l.upnp(ctx, 0) != errConflict || l.upnp(ctx, leaseSeconds) != errConflict || adds != 2 || removes != 1 {
		t.Fatal("touched existing rule")
	}
}

func TestRouterPackets(t *testing.T) {
	be := binary.BigEndian
	l := lease{net: network{Mapping: "pcp", IP: "192.168.1.50"}}
	l.nonce[0] = 1
	p := l.packet(leaseSeconds)
	if len(p) != 64 || p[60] != 2 || be.Uint16(p[40:]) != 8443 || be.Uint16(p[42:]) != 443 || p[36] != 6 || len(l.packet(0)) != 60 {
		t.Fatal("PCP request")
	}
	p[1] = 129
	if n, err := l.parseReply(p, false); err != nil || n != leaseSeconds {
		t.Fatal("PCP reply")
	}
	p[24] = 2
	if _, err := l.parseReply(p, false); err == nil {
		t.Fatal("wrong nonce")
	}
	l.net.Mapping = "pmp"
	p = l.packet(leaseSeconds)
	if len(p) != 12 || p[1] != 2 || be.Uint16(p[4:]) != 8443 || be.Uint16(p[6:]) != 443 {
		t.Fatal("NAT-PMP request")
	}
	response := make([]byte, 16)
	response[1] = 130
	copy(response[8:], p[4:])
	if n, e := l.parseReply(response, false); e != nil || n != leaseSeconds {
		t.Fatal("NAT-PMP reply")
	}
	be.PutUint16(response[10:], 444)
	if _, e := l.parseReply(response, false); e != errConflict {
		t.Fatal("accepted alternate port")
	}
}

func TestPhoneCheck(t *testing.T) {
	a, _ := newApp(t.TempDir(), "")
	a.ports = map[string]int{}
	host := "test.example.org"
	a.config.Domains["zod"] = host
	a.beginProbe("zod")
	if a.probe.URL != "" {
		t.Fatal("probe for inactive route")
	}
	addRoute(a, host, "zod", 8080)
	a.beginProbe("zod")
	addr := a.probe.URL
	request := func(url string) int {
		r := httptest.NewRequest("GET", strings.TrimPrefix(url, "https://"+host), nil)
		r.Host = host
		r.TLS = &tls.ConnectionState{ServerName: host}
		w := httptest.NewRecorder()
		a.ServeHTTP(w, r)
		return w.Code
	}
	if request(addr+"other") != 404 || a.probe.Received || request(addr) != 200 || !a.probe.Received || request(addr) != 404 {
		t.Fatal("probe must work once")
	}
	a.beginProbe("zod")
	a.probe.Expires = 1
	if request(a.probe.URL) != 404 {
		t.Fatal("expired")
	}
	a.disable("")
	if a.probe.URL != "" || request(addr) != 421 {
		t.Fatal("probe persisted after pause")
	}
}

// Opt-in integration test with a unique disposable entry. Never select a real domain.
func TestLocalKeychain(t *testing.T) {
	if os.Getenv("CRUSAL_KEYCHAIN_TEST") != "1" {
		t.Skip("optional macOS Keychain check")
	}
	zone := strings.ToLower(rand.Text()) + ".invalid"
	value := rand.Text()
	if _, err := keychain(1, zone, value); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := keychain(2, zone, ""); err != nil {
			t.Error(err)
		}
	})
	if got, err := keychain(0, zone, ""); err != nil || got != value {
		t.Fatal("Keychain round-trip failed")
	}
	if _, err := keychain(1, zone, "different"); err == nil {
		t.Fatal("unexpected overwrite")
	}
	if _, err := keychain(2, zone, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := keychain(0, zone, ""); err == nil {
		t.Fatal("temporary credential was retained")
	}
}
