package main

import (
	"bufio"
	"context"
	"crypto/ecdh"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.zx2c4.com/wireguard/device"
)

type network struct{ Mode, IP, Endpoint, Key, Mapping, Router string }
type config struct {
	Zone    string
	DDNS    bool
	Domains map[string]string
	Network network
}
type command struct {
	Action, Name, Domain, Secret, Desk, Folder string
	Assignments                                map[string]string
	Network                                    network
	Consent                                    bool
}
type app struct {
	history                 history
	span                    int64
	inspecting              bool
	mapping                 *lease
	routerStatus, dnsStatus string
	checks                  diagnostics
	probe                   reachability
	cancelDNS               context.CancelFunc
	nextDNS                 time.Time
	dnsID                   int
	dnsDone                 chan dnsOutcome
	dir, registry           string
	key                     *ecdh.PrivateKey
	config                  config
	ships                   []ship
	terminal                bool
	selectedPiers           map[string][2]int
	mu                      sync.RWMutex
	ports                   map[string]int
	enabled                 map[string]string
	stop                    map[string]chan struct{}
	expiry                  map[string]int64
	tunnel                  *device.Device
	server                  *http.Server
	failure                 chan *http.Server
	transport               *http.Transport
}
type targetID struct{}

func newApp(dir, registry string) (*app, error) {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	key, e := loadKey(dir)
	if e != nil {
		return nil, e
	}
	a := &app{dir: dir, key: key, registry: registry, enabled: map[string]string{}, stop: map[string]chan struct{}{}, expiry: map[string]int64{}, failure: make(chan *http.Server, 1)}
	a.dnsDone = make(chan dnsOutcome, 1)
	a.transport = &http.Transport{DialContext: a.dial, MaxConnsPerHost: 24, MaxIdleConnsPerHost: 8, IdleConnTimeout: 30 * time.Second}
	b, e := os.ReadFile(filepath.Join(dir, "config.json"))
	if e != nil && !os.IsNotExist(e) {
		return nil, e
	}
	if e == nil && json.Unmarshal(b, &a.config) != nil {
		return nil, errors.New("Invalid saved settings")
	}
	if a.config.Domains == nil {
		a.config.Domains = make(map[string]string)
	}
	if a.config.Network.Mode == "" {
		a.config.Network.Mode = "direct"
	}
	return a, nil
}

// Verify the listener again after connecting, before sending headers, cookies or body.
func (a *app) dial(ctx context.Context, network, addr string) (net.Conn, error) {
	id, _ := ctx.Value(targetID{}).(string)
	target := a.target(id)
	d := net.Dialer{Timeout: 3 * time.Second}
	c, e := d.DialContext(ctx, network, addr)
	if e != nil {
		return nil, e
	}
	if id != "" && addr == "127.0.0.1:"+strconv.Itoa(target.Port) && target.verified(a.registry) {
		return c, nil
	}
	c.Close()
	return nil, errors.New("Listener no longer belongs to ship")
}

func (a *app) target(id string) ship {
	a.mu.RLock()
	defer a.mu.RUnlock()
	for _, s := range a.ships {
		if s.Name == id {
			return s
		}
	}
	return ship{}
}

func (a *app) refresh() error {
	ships, e := discover(a.registry)
	if a.terminal {
		ps, issue := localProcesses()
		candidates := terminalCandidates(ps)
		for root, pair := range a.selectedPiers {
			if ps[pair[0]] != nil && ps[pair[1]] != nil {
				continue
			}
			extra, _ := localProcesses(pair[0], pair[1])
			found := false
			for _, s := range terminalCandidates(extra) {
				if s.root == root {
					candidates = append(candidates, s)
					found = true
				}
			}
			if !found {
				delete(a.selectedPiers, root)
			}
		}
		ships = mergeLocal(ships, a.ships, candidates)
		if len(ships) > 0 {
			e = nil
		} else if issue != "" {
			e = errors.New(issue)
		}
	}
	ports := map[string]int{}
	for _, s := range ships {
		ports[s.Name] = s.Port
	}
	for h, id := range a.enabled {
		old := a.target(id)
		if ports[id] == 0 || !slices.ContainsFunc(ships, func(s ship) bool { return s.Name == id && s.sameProcess(old) }) {
			a.disable(h)
		}
	}
	a.mu.Lock()
	a.ports = ports
	a.ships = ships
	a.mu.Unlock()
	return e
}
func (a *app) save(c config) error {
	path := filepath.Join(a.dir, "config.json")
	buf, e := json.MarshalIndent(c, "", "  ")
	if e != nil {
		return e
	}
	if e = os.WriteFile(path+".tmp", buf, 0600); e != nil {
		return e
	}
	if e = os.Rename(path+".tmp", path); e != nil {
		return e
	}
	a.config = c
	return nil
}
func (a *app) apply(c command) error {
	switch c.Action {
	case "choosePier":
		return a.choosePier(c.Folder)
	case "statistics":
		switch c.Domain {
		case "1h":
			a.span = 3600
		case "1d":
			a.span = 86400
		case "7d":
			a.span = 7 * 86400
		case "30d":
			a.span = 30 * 86400
		default:
			a.span = 0
		}
		return nil
	case "assign":
		return a.assign(c)
	case "zone", "connectDNS", "disconnectDNS":
		return a.configureDNS(c)
	case "diagnose":
		a.diagnose(c.Name)
		return nil
	case "probe":
		a.beginProbe(c.Name)
		return nil
	case "probeStatus", "cancelDNS":
		return nil
	}
	if c.Action == "pause" {
		a.disable("")
		return nil
	}
	if c.Action == "network" {
		if len(a.enabled) > 0 {
			return errors.New("Pause all routes before changing connection settings.")
		}
		n := c.Network
		switch n.Mode {
		case "direct":
			n.Router = ""
			if n.Mapping != "" || a.config.DDNS {
				if n.Mapping != "" && (!c.Consent || !slices.Contains([]string{"upnp", "pcp", "pmp"}, n.Mapping)) {
					return errors.New("Confirm automatic forwarding on this router.")
				}
				g := defaultGateway()
				if g.IP == "" || !g.accepts(n.IP) {
					return errNetwork
				}
				n.Router = g.IP
			}
			if !slices.Contains(addresses(), n.IP) {
				return errors.New("Select a home network address.")
			}
		case "gateway":
			n.Mapping, n.Router = "", ""
			if _, e := peer(n); e != nil {
				return e
			}
		default:
			return errors.New("Invalid connection mode.")
		}
		next := a.config
		next.Network = n
		a.checks = diagnostics{}
		a.routerStatus = ""
		return a.save(next)
	}
	old := a.config.Domains[c.Name]
	if c.Action == "stop" && old != "" {
		a.disable(old)
		return nil
	}
	if c.Action == "remove" && old != "" {
		a.disable(old)
		next := a.config
		next.Domains = copyDomains(next.Domains)
		delete(next.Domains, c.Name)
		return a.save(next)
	}
	if e := a.refresh(); e != nil {
		return e
	}
	if c.Action == "status" {
		return nil
	}
	port, found := a.ports[c.Name]
	if !found {
		return errors.New("Ship missing. Refresh and try again.")
	}
	h := strings.ToLower(strings.TrimSpace(c.Domain))
	if !validDomain(h) {
		return errors.New("Enter a domain such as ship.example.com without a protocol, path or port.")
	}
	for id, other := range a.config.Domains {
		if h == other && id != c.Name {
			return errors.New("This domain already belongs to another ship.")
		}
	}
	if c.Action == "save" {
		if old != "" {
			a.disable(old)
		}
		next := a.config
		next.Domains = copyDomains(next.Domains)
		next.Domains[c.Name] = h
		return a.save(next)
	}
	if c.Action == "start" && c.Consent && old == h && c.Network == a.config.Network {
		if port == 0 {
			for _, s := range a.ships {
				if s.Name == c.Name && s.Issue != "" {
					return errors.New(s.Issue)
				}
			}
			return errors.New("Refresh ships to check the local web port.")
		}
		if err := a.publish(h, c.Name); err != nil {
			return err
		}
		a.manageDNS()
		return nil
	}
	return errors.New("Review your settings and confirm before enabling access.")
}

func copyDomains(d map[string]string) map[string]string {
	out := map[string]string{}
	for k, v := range d {
		out[k] = v
	}
	return out
}

func (a *app) respond(c command, err error) {
	chosen := ""
	if c.Action == "choosePier" && err == nil {
		root, _ := filepath.EvalSymlinks(c.Folder)
		for _, s := range a.ships {
			if s.root == root && s.Port > 0 {
				chosen = s.Name
				break
			}
		}
	}
	msg := ""
	if err != nil {
		msg = err.Error()
	}
	gateway := defaultGateway().IP
	a.mu.RLock()
	defer a.mu.RUnlock()
	json.NewEncoder(os.Stdout).Encode(map[string]any{
		"Gateway": gateway, "Checks": a.checks, "Probe": a.probe,
		"RouterStatus": a.routerStatus, "DNSStatus": a.dnsStatus,
		"Chosen": chosen, "Ships": a.ships, "Config": a.config, "IPs": addresses(),
		"Suggestions": a.suggestions(),
		"Trends":      a.history.view(a.span, time.Now().Unix()),
		"Enabled":     a.enabled, "Expiry": a.expiry, "Handshake": lastHandshake(a.tunnel),
		"PublicKey": base64.StdEncoding.EncodeToString(a.key.PublicKey().Bytes()),
		"Error":     msg, "Action": c.Action,
	})
}

func main() {
	home, e := os.UserHomeDir()
	if e != nil {
		panic(e)
	}
	base := filepath.Join(home, "Library", "Application Support")
	a, e := newApp(filepath.Join(base, "Crusal"), filepath.Join(base, "orraah", "orraah_ships.json"))
	if e != nil {
		fmt.Fprintln(os.Stderr, e)
		return
	}
	a.terminal = os.Getenv("CRUSAL_REGISTRY_ONLY") != "1"
	defer a.disable("")
	a.history = loadHistory(a.dir)
	snapshots := make(chan map[string]sample, 1)
	reports := make(chan report, 1)
	var nextSample time.Time
	sampling := false
	collect := func() {
		if sampling || time.Now().Before(nextSample) || len(a.ships) == 0 {
			return
		}
		sampling = true
		nextSample = time.Now().Add(time.Minute)
		go func(ships []ship) { snapshots <- sampleShips(ships) }(a.ships)
	}
	requests := make(chan command)
	go func() {
		defer close(requests)
		scanner := bufio.NewScanner(os.Stdin)
		for scanner.Scan() {
			var c command
			if json.Unmarshal(scanner.Bytes(), &c) == nil {
				requests <- c
			}
		}
	}()
	tick := time.NewTicker(10 * time.Second)
	defer tick.Stop()
	for {
		select {
		case c, ok := <-requests:
			if !ok {
				return
			}
			if c.Action == "inspect" {
				if !a.inspecting {
					a.inspecting = true
					go func() { reports <- inspect(a.registry, c.Name, c.Desk, a.target(c.Name)) }()
				} else {
					json.NewEncoder(os.Stdout).Encode(report{Action: "inspected", Name: c.Name, Problem: "A ship check is already running. Try again shortly."})
				}
				continue
			}
			err := a.apply(c)
			collect()
			c.Secret = ""
			a.respond(c, err)
		case result := <-reports:
			a.inspecting = false
			json.NewEncoder(os.Stdout).Encode(result)
		case rows := <-snapshots:
			sampling = false
			a.history.record(rows, time.Now().Unix())
			a.history.save(a.dir)
		case outcome := <-a.dnsDone:
			if outcome.id == a.dnsID && a.cancelDNS != nil {
				a.cancelDNS()
				a.cancelDNS = nil
				a.dnsStatus = outcome.status
				a.nextDNS = time.Now().Add(5 * time.Minute)
			}
		case <-tick.C:
			if len(a.enabled) == 0 && !time.Now().Before(nextSample) {
				a.refresh()
			}
			collect()
			if len(a.enabled) > 0 {
				a.refresh()
				if l := a.mapping; l != nil && !time.Now().Before(l.renewAt) {
					if e := l.change(leaseSeconds); e != nil {
						a.disable("")
						a.routerStatus = "Routes paused. Check the router’s TCP 443 rule. " + e.Error()
					}
				}
				a.manageDNS()
			}
		case srv := <-a.failure:
			if srv == a.server {
				a.disable("")
			}
		}
	}
}
