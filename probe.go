package main

import (
	"crypto/rand"
	"net/http"
	"strings"
	"time"
)

// A browser on a second network can prove that an HTTPS request reached
// this route. Never infer reachability from a LAN hairpin connection.
const probePrefix = "/.well-known/crusal-check/"

type reachability struct {
	Host, URL string
	Expires   int64
	Received  bool
}

func (a *app) beginProbe(id string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	h := a.config.Domains[id]
	a.probe = reachability{}
	if id != "" && h != "" && a.enabled[h] == id {
		a.probe = reachability{Host: h, URL: "https://" + h + probePrefix + rand.Text(), Expires: time.Now().Add(3 * time.Minute).Unix()}
	}
}
func (a *app) serveProbe(w http.ResponseWriter, r *http.Request, host string) bool {
	if !strings.HasPrefix(r.URL.Path, probePrefix) {
		return false
	}
	a.mu.Lock()
	p := &a.probe
	ok := r.Method == "GET" && !p.Received && p.Expires > time.Now().Unix() && p.Host == host && p.URL == "https://"+host+r.URL.Path
	if ok {
		p.Received = true
		p.URL = ""
	}
	a.mu.Unlock()
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	if !ok {
		http.NotFound(w, r)
		return true
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Write([]byte("Crusal received this HTTPS request. Return to the Mac to see the result. No sign-in needed."))
	return true
}
