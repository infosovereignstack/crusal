package main

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

func executableRecord(t *testing.T, path string) string {
	t.Helper()
	var st syscall.Stat_t
	if err := syscall.Stat(path, &st); err != nil {
		t.Fatal(err)
	}
	return fmt.Sprintf("ftxt\ntREG\nD%#x\ni%d\nn%s\n", uint32(st.Dev), st.Ino, path)
}

func TestListenerIdentity(t *testing.T) {
	s := entry{PierPath: t.TempDir(), PID: 10}
	run := filepath.Join(s.PierPath, ".run")
	if err := os.WriteFile(run, nil, 0700); err != nil {
		t.Fatal(err)
	}
	table := "p10\n" + executableRecord(t, run) + "f9\ntIPv4\nn*:8082\nTST=LISTEN\n"
	if issue := listenerIssue(s, 8082, parseProcesses(table)); issue != "" {
		t.Fatal(issue)
	}
	for _, bad := range []string{
		strings.Replace(table, "8082", "8083", 1),
		strings.Replace(table, "f9", "p42\nf9", 1),
		strings.Replace(table, "\nD", "\nD0xdeadbeef\nX", 1),
		strings.Replace(table, "\ni", "\ni0\nX", 1),
		strings.Replace(table, "\ni", "\nftxt\ntREG\ni", 1),
		strings.Replace(table, "ftxt", "f7", 1),
		strings.Replace(table, "IPv4", "IPv6", 1),
		strings.Replace(table, "LISTEN", "ESTABLISHED", 1),
	} {
		if listenerIssue(s, 8082, parseProcesses(bad)) == "" {
			t.Fatal("accepted unverified listener")
		}
	}
	if webPort("12321 insecure loopback\n8080 insecure public\n") != 8080 || webPort("12321 insecure public") != 0 || webPort("8080 insecure loopback") != 0 {
		t.Fatal("wrong listener type")
	}
}

func TestVereHardLink(t *testing.T) {
	r := entry{PierPath: t.TempDir(), PID: 99}
	run := filepath.Join(r.PierPath, ".run")
	live := filepath.Join(r.PierPath, ".bin", "live", "vere-v4.6-macos-aarch64")
	if err := os.MkdirAll(filepath.Dir(live), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(live, nil, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(live, run); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{live, run} {
		table := "p99\n" + executableRecord(t, path) + "f8\ntIPv4\nn*:80\nTST=LISTEN\n"
		if issue := listenerIssue(r, 80, parseProcesses(table)); issue != "" {
			t.Fatal(issue)
		}
	}
	// A different file at the original pathname must never validate a stale process.
	old := "p99\n" + executableRecord(t, run) + "f8\ntIPv4\nn*:80\nTST=LISTEN\n"
	if err := os.Rename(run, run+".old"); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(run, nil, 0700); err != nil {
		t.Fatal(err)
	}
	if listenerIssue(r, 80, parseProcesses(old)) == "" {
		t.Fatal("accepted stale executable after .run replacement")
	}
}

func TestDomainSettings(t *testing.T) {
	for _, h := range []string{"a.b/", "a.b:80", "127.0.0.1", "*.example.com", "localhost", "desktop.local", "https://a.com", "-a.net", "a..com", "abc.com\n"} {
		if validDomain(h) {
			t.Fatal(h)
		}
	}
	temp := t.TempDir()
	reg := filepath.Join(temp, "ships.json")
	if e := os.WriteFile(reg, []byte(`[{"name":"alpha","accessCode":"secret"},{"name":"beta"}]`), 0600); e != nil {
		t.Fatal(e)
	}
	a, e := newApp(temp, reg)
	if e != nil {
		t.Fatal(e)
	}
	if e = a.apply(command{Action: "save", Name: "alpha", Domain: "Alpha.Example.org"}); e != nil {
		t.Fatal(e)
	}
	if a.apply(command{Action: "save", Name: "beta", Domain: "alpha.example.org"}) == nil {
		t.Fatal("duplicate accepted")
	}
	if a.apply(command{Action: "start", Name: "alpha", Domain: "alpha.example.org"}) == nil {
		t.Fatal("unapproved launch")
	}
	if e := a.apply(command{Action: "start", Name: "alpha", Domain: "alpha.example.org", Consent: true, Network: a.config.Network}); e == nil || e.Error() != a.ships[0].Issue || a.server != nil || len(a.enabled) != 0 {
		t.Fatal("unverified ship must explain why access is paused")
	}
	b, e := newApp(temp, reg)
	if e != nil || b.config.Domains["alpha"] != "alpha.example.org" || len(b.enabled) > 0 || b.server != nil {
		t.Fatal("incorrect restore")
	}
	if !a.key.Equal(b.key) {
		t.Fatal("device key changed")
	}
	buf, _ := json.Marshal(a.ships)
	if strings.Contains(string(buf), "secret") {
		t.Fatal("leaked registry field")
	}
	if b.apply(command{Action: "remove", Name: "alpha"}) != nil || len(b.config.Domains) > 0 {
		t.Fatal("remove failed")
	}
}

func addRoute(a *app, h, id string, port int) {
	a.enabled[h] = id
	a.stop[h] = make(chan struct{})
	a.ports[id] = port
}
func TestProxy(t *testing.T) {
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host != "one.example.com" || r.Header.Get("X-Forwarded-Proto") != "https" || r.Header.Get("Forwarded") != "" || r.Header.Get("X-Forwarded-For") != "" {
			t.Error("bad proxy headers")
		}
		w.Header().Set("Set-Cookie", "urbauth=test; HttpOnly")
		fmt.Fprint(w, r.URL.RequestURI())
	}))
	defer origin.Close()
	a, _ := newApp(t.TempDir(), "")
	a.transport = &http.Transport{}
	a.ports = map[string]int{}
	addRoute(a, "one.example.com", "a", origin.Listener.Addr().(*net.TCPAddr).Port)
	check := func(host, sni string, code int) {
		req := httptest.NewRequest("GET", "/~/login?next=/", nil)
		req.Host = host
		req.TLS = &tls.ConnectionState{ServerName: sni}
		req.Header.Set("Forwarded", "for=bad")
		req.Header.Set("X-Forwarded-For", "bad")
		w := httptest.NewRecorder()
		a.ServeHTTP(w, req)
		if w.Code != code {
			t.Fatalf("got %d for %s", w.Code, host)
		}
		if code == 200 && (w.Body.String() != "/~/login?next=/" || !w.Result().Cookies()[0].Secure) {
			t.Fatal("unexpected response")
		}
	}
	check("one.example.com", "one.example.com", 200)
	check("one.example.com", "other.example.com", 421)
	check("bad.example.com", "bad.example.com", 421)
	a.disable("one.example.com")
	check("one.example.com", "one.example.com", 421)
	if _, e := a.tlsConfig().GetCertificate(&tls.ClientHelloInfo{ServerName: "bad.example.com"}); e == nil {
		t.Fatal("unauthorized TLS name")
	}
}

// Two ephemeral user-space WireGuard peers on this host, using only loopback as endpoint.
func TestTunnel(t *testing.T) {
	left, _ := loadKey(t.TempDir())
	right, _ := loadKey(t.TempDir())
	d1, one, e := startTunnel(left, right.PublicKey().Bytes(), "", peerIP, clientIP)
	if e != nil {
		t.Fatal(e)
	}
	defer d1.Close()
	data, e := d1.IpcGet()
	if e != nil {
		t.Fatal(e)
	}
	var port string
	for _, line := range strings.Split(data, "\n") {
		if strings.HasPrefix(line, "listen_port=") {
			port = strings.TrimPrefix(line, "listen_port=")
		}
	}
	if port == "" || port == "0" {
		t.Fatal("missing UDP port")
	}
	d2, two, e := startTunnel(right, left.PublicKey().Bytes(), "127.0.0.1:"+port, clientIP, peerIP)
	if e != nil {
		t.Fatal(e)
	}
	defer d2.Close()
	ln, e := two.ListenTCP(&net.TCPAddr{IP: net.ParseIP(clientIP), Port: 8443})
	if e != nil {
		t.Fatal(e)
	}
	srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, "crusal") })}
	go srv.Serve(ln)
	defer srv.Close()
	client := http.Client{Timeout: 7 * time.Second, Transport: &http.Transport{DialContext: one.DialContext}}
	resp, e := client.Get("http://" + clientIP + ":8443")
	if e != nil {
		t.Fatal(e)
	}
	defer resp.Body.Close()
	payload, _ := io.ReadAll(resp.Body)
	if string(payload) != "crusal" || lastHandshake(d2) == 0 {
		t.Fatal("tunnel unavailable")
	}
}

// Optional read-only integration check. No login credentials, public listener or certificate request.
func TestOrraah(t *testing.T) {
	if os.Getenv("CRUSAL_LOCAL_TEST") != "1" {
		t.Skip("optional local Orraah test")
	}
	home, _ := os.UserHomeDir()
	a, e := newApp(t.TempDir(), filepath.Join(home, "Library/Application Support/orraah/orraah_ships.json"))
	if e != nil {
		t.Fatal(e)
	}
	testShipLogins(t, a)
}

func TestTerminalLogins(t *testing.T) {
	if os.Getenv("CRUSAL_TERMINAL_TEST") != "1" {
		t.Skip("optional local Terminal test")
	}
	a, e := newApp(t.TempDir(), "")
	if e != nil {
		t.Fatal(e)
	}
	a.terminal = true
	testShipLogins(t, a)
}

func testShipLogins(t *testing.T, a *app) {
	t.Helper()
	if e := a.refresh(); e != nil {
		t.Fatal(e)
	}
	server := httptest.NewUnstartedServer(a)
	server.StartTLS()
	defer server.Close()
	roots := x509.NewCertPool()
	roots.AddCert(server.Certificate())
	client := &http.Client{Timeout: 10 * time.Second, Transport: &http.Transport{TLSClientConfig: &tls.Config{RootCAs: roots}, DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "tcp", server.Listener.Addr().String())
	}}}
	hits := 0
	for _, s := range a.ships {
		if s.Port == 0 {
			continue
		}
		a.mu.Lock()
		addRoute(a, "example.com", s.Name, s.Port)
		a.mu.Unlock()
		if hits == 0 {
			a.config.Domains[s.Name] = "example.com"
			a.beginProbe(s.Name)
			url := a.probe.URL
			for _, want := range []int{200, 404} {
				check, err := client.Get(url)
				if err != nil {
					t.Fatal(err)
				}
				check.Body.Close()
				if check.StatusCode != want {
					t.Fatalf("phone test returned %d", check.StatusCode)
				}
			}
		}
		resp, err := client.Get("https://example.com/~/login")
		if err != nil {
			t.Fatal(err)
		}
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		resp.Body.Close()
		if resp.StatusCode != 200 || !strings.Contains(string(body), "password") {
			t.Fatalf("port %d unexpected login response %d", s.Port, resp.StatusCode)
		}
		a.disable("example.com")
		hits++
	}
	if hits == 0 {
		t.Fatal("no verified ships")
	}
	t.Logf("%d ships returned a login form over local HTTPS", hits)
}

func TestLinkedPier(t *testing.T) {
	root := t.TempDir()
	pier := filepath.Join(root, "piers", "~sampel-palnet")
	if err := os.MkdirAll(pier, 0700); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(root, "sampel-palnet")
	if err := os.Symlink(pier, link); err != nil {
		t.Fatal(err)
	}
	path, err := filepath.EvalSymlinks(pier)
	if err != nil {
		t.Fatal(err)
	}
	r := entry{Name: "sampel-palnet", PierPath: link, PID: 42, Status: "running"}
	run := filepath.Join(path, ".run")
	if err := os.WriteFile(run, nil, 0700); err != nil {
		t.Fatal(err)
	}
	table := "p42\n" + executableRecord(t, run) + "f1\ntIPv4\nn127.0.0.1:8080\nTST=LISTEN\n"
	if port, issue := checkPort(r, r.Name, parseProcesses(table), ""); port != 0 || !strings.Contains(issue, ".http.ports") {
		t.Fatal("missing port file", port, issue)
	}
	if err := os.WriteFile(filepath.Join(pier, ".http.ports"), []byte("12321 insecure loopback\n8080 insecure public\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if port, issue := checkPort(r, r.Name, parseProcesses(table), ""); port != 8080 || issue != "" {
		t.Fatal("linked pier", port, issue)
	}
	if port, issue := checkPort(r, r.Name, parseProcesses(table), "timeout"); port != 0 || issue != "timeout" {
		t.Fatal("accepted incomplete table", port, issue)
	}
	if port, issue := checkPort(r, r.Name, nil, ""); port != 0 || !strings.Contains(issue, "process") {
		t.Fatal("missing process", port, issue)
	}
	if port, issue := checkPort(r, "wrong", parseProcesses(table), ""); port != 0 || issue == "" {
		t.Fatal("wrong ship", port, issue)
	}
}
