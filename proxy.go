package main

import (
	"context"
	"crypto/tls"
	"errors"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"golang.org/x/crypto/acme/autocert"
)

var fqdn = regexp.MustCompile(`^([a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z]([a-z0-9-]{0,61}[a-z0-9])?$`)

func validDomain(h string) bool {
	if len(h) > 253 || !fqdn.MatchString(h) {
		return false
	}
	for _, suffix := range []string{".localhost", ".local", ".test", ".invalid", ".example", ".arpa", ".internal", ".onion"} {
		if strings.HasSuffix(h, suffix) {
			return false
		}
	}
	return true
}

func (a *app) route(host string) string {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.enabled[strings.ToLower(host)]
}

func (a *app) tlsConfig() *tls.Config {
	ac := &autocert.Manager{Cache: autocert.DirCache(filepath.Join(a.dir, "certs")), Prompt: autocert.AcceptTOS,
		HostPolicy: func(_ context.Context, h string) error {
			if a.route(h) == "" {
				return errors.New("unknown domain")
			}
			return nil
		}}
	cfg := ac.TLSConfig()
	cfg.MinVersion = tls.VersionTLS12
	cfg.GetCertificate = func(hello *tls.ClientHelloInfo) (*tls.Certificate, error) {
		host := strings.ToLower(hello.ServerName)
		if a.route(host) == "" {
			return nil, errors.New("unassigned hostname")
		}
		cert, e := ac.GetCertificate(hello)
		if e == nil && cert.Leaf != nil && len(hello.SupportedProtos) > 0 && hello.SupportedProtos[0] != "acme-tls/1" {
			a.mu.Lock()
			a.expiry[host] = cert.Leaf.NotAfter.Unix()
			a.mu.Unlock()
		}
		return cert, e
	}
	return cfg
}

func (a *app) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	host := strings.ToLower(r.Host)
	if h, p, err := net.SplitHostPort(host); err == nil && (p == "443" || p == "8443") {
		host = h
	}
	id := a.route(host)
	if id == "" || r.TLS == nil || !strings.EqualFold(host, r.TLS.ServerName) || r.Method == "CONNECT" || r.URL.IsAbs() {
		http.Error(w, "Unknown route", 421)
		return
	}
	a.mu.RLock()
	port := a.ports[id]
	a.mu.RUnlock()
	if port == 0 {
		http.Error(w, "Ship unavailable", 503)
		return
	}
	if a.serveProbe(w, r, host) {
		return
	}
	dst := &url.URL{Scheme: "http", Host: "127.0.0.1:" + strconv.Itoa(port)}
	proxy := httputil.ReverseProxy{
		Transport: a.transport, FlushInterval: -1, ErrorLog: log.New(io.Discard, "", 0),
		Rewrite: func(p *httputil.ProxyRequest) {
			p.SetURL(dst)
			p.Out.Host = host
			p.Out.Header.Del("X-Real-IP")
			p.Out.Header.Set("X-Forwarded-Proto", "https")
			p.Out.Header.Set("X-Forwarded-Host", host)
		},
		ErrorHandler: func(w http.ResponseWriter, _ *http.Request, _ error) { http.Error(w, "Ship unavailable", 502) },
		ModifyResponse: func(resp *http.Response) error {
			cookies := resp.Header.Values("Set-Cookie")
			resp.Header.Del("Set-Cookie")
			for _, c := range cookies {
				if !strings.Contains(strings.ToLower(c), "; secure") {
					c += "; Secure"
				}
				resp.Header.Add("Set-Cookie", c)
			}
			return nil
		},
	}
	ctx, cancel := context.WithCancel(context.WithValue(r.Context(), targetID{}, id))
	defer cancel()
	a.mu.RLock()
	done := a.stop[host]
	a.mu.RUnlock()
	if done == nil {
		http.Error(w, "Route disabled", 503)
		return
	}
	go func() {
		select {
		case <-done:
			cancel()
		case <-ctx.Done():
		}
	}()
	proxy.ServeHTTP(w, r.WithContext(ctx))
}

func (a *app) publish(domain, id string) error {
	if a.server == nil {
		ln, d, e := listener(a.config.Network, a.key)
		if e != nil {
			return e
		}
		// Reserve 8443 before asking the router to expose it.
		if err := a.acquire(a.config.Network); err != nil {
			ln.Close()
			return err
		}
		srv := &http.Server{Handler: a, TLSConfig: a.tlsConfig(), ReadHeaderTimeout: 12 * time.Second,
			IdleTimeout: 90 * time.Second, MaxHeaderBytes: 64 << 10, ErrorLog: log.New(io.Discard, "", 0)}
		a.server = srv
		a.tunnel = d
		go func() {
			err := srv.ServeTLS(ln, "", "")
			if err != nil && !errors.Is(err, http.ErrServerClosed) {
				select {
				case a.failure <- srv:
				default:
				}
			}
		}()
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.enabled[domain] == "" {
		a.enabled[domain] = id
		a.stop[domain] = make(chan struct{})
	}
	return nil
}

func (a *app) disable(host string) {
	a.mu.Lock()
	for h, done := range a.stop {
		if host == "" || host == h {
			if a.probe.Host == h {
				a.probe = reachability{}
			}
			close(done)
			delete(a.enabled, h)
			delete(a.stop, h)
		}
	}
	empty := len(a.enabled) == 0
	a.mu.Unlock()
	if empty && a.server != nil {
		a.server.Close()
		a.server = nil
		if a.tunnel != nil {
			a.tunnel.Close()
			a.tunnel = nil
		}
		a.transport.CloseIdleConnections()
	}
	a.manageDNS()
	if empty {
		a.release()
	}
}
