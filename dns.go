package main

import (
	"context"
	"crypto/rand"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"maps"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"time"
)

type diagnostics struct{ PublicIP, Wildcard, WildcardHost, Host, Resolution, Home, Problem string }

func publicIPv4(s string) bool {
	ip, e := netip.ParseAddr(s)
	if e != nil || !ip.Is4() || !ip.IsGlobalUnicast() || ip.IsPrivate() {
		return false
	}
	for _, block := range []string{"0.0.0.0/8", "100.64.0.0/10", "192.0.0.0/24", "192.0.2.0/24", "198.18.0.0/15", "198.51.100.0/24", "203.0.113.0/24", "240.0.0.0/4"} {
		if netip.MustParsePrefix(block).Contains(ip) {
			return false
		}
	}
	return true
}

var errIP = errors.New("Couldn’t confirm this Mac’s public IPv4 address with ipify.")
var errDDNS = errors.New("Namecheap didn’t confirm the update. Check the home A + Dynamic DNS record and the domain’s Dynamic DNS password.")

// Keep URL-bearing transport errors out of logs, alerts and feedback.
func fetch(ctx context.Context, c *http.Client, address string) ([]byte, bool) {
	req, e := http.NewRequestWithContext(ctx, "GET", address, nil)
	if e != nil {
		return nil, false
	}
	resp, e := c.Do(req)
	if e != nil {
		return nil, false
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, false
	}
	b, e := io.ReadAll(io.LimitReader(resp.Body, 16385))
	return b, e == nil && len(b) <= 16384
}
func publicIP(ctx context.Context, c *http.Client) (string, error) {
	data, ok := fetch(ctx, c, "https://api.ipify.org")
	ip := strings.TrimSpace(string(data))
	if !ok || !publicIPv4(ip) {
		return "", errIP
	}
	return ip, nil
}

func updateDNS(ctx context.Context, c *http.Client, zone, password, ip string) error {
	if !validDomain(zone) || password == "" || !publicIPv4(ip) {
		return errDDNS
	}
	q := url.Values{"domain": {zone}, "host": {"home"}, "password": {password}, "ip": {ip}}
	b, ok := fetch(ctx, c, "https://dynamicdns.park-your-domain.com/update?"+q.Encode())
	var reply struct {
		Errors string `xml:"ErrCount"`
		Done   string `xml:"Done"`
		IP     string `xml:"IP"`
	}
	if !ok || xml.Unmarshal(b, &reply) != nil || reply.Errors != "0" || !strings.EqualFold(reply.Done, "true") || reply.IP != ip {
		return errDDNS
	}
	return nil
}

func dnsResult(ips []net.IP, target string) string {
	if len(ips) == 0 {
		return "No address found"
	}
	for _, ip := range ips {
		if ip.To4() == nil {
			return "Check the AAAA record · IPv6 detected"
		}
	}
	if target == "" {
		return "IPv4 found · target unknown"
	}
	for _, ip := range ips {
		if ip.String() != target {
			return "IPv4 differs from target"
		}
	}
	return "Matches target IPv4"
}

func resolve(ctx context.Context, host, ip string) string {
	ips, e := net.DefaultResolver.LookupIP(ctx, "ip", host+".")
	if e != nil {
		var de *net.DNSError
		if errors.As(e, &de) && de.IsNotFound {
			return "No DNS record found"
		}
		return "DNS lookup failed"
	}
	return dnsResult(ips, ip)
}

func (a *app) diagnose(id string) {
	n := a.config.Network
	d := diagnostics{Host: a.config.Domains[id]}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if n.Mode == "direct" {
		g := defaultGateway()
		if g.IP != "" && g.accepts(n.IP) {
			d.PublicIP, _ = publicIP(ctx, boundClient(n.IP))
			if d.PublicIP == "" {
				d.Problem = errIP.Error()
			}
		} else {
			d.Problem = "Select a Direct address on the default network first."
		}
	} else {
		d.PublicIP, _, _ = net.SplitHostPort(n.Endpoint)
	}
	if d.Host != "" {
		d.Resolution = resolve(ctx, d.Host, d.PublicIP)
	}
	if a.config.Zone != "" {
		d.Home = resolve(ctx, "home."+a.config.Zone, d.PublicIP)
		suffix := a.config.Zone
		if strings.HasSuffix(d.Host, ".ships."+suffix) {
			suffix = "ships." + suffix
		}
		d.WildcardHost = "*." + suffix
		d.Wildcard = resolve(ctx, "check-"+strings.ToLower(rand.Text()[:12])+"."+suffix, d.PublicIP)
	}
	a.checks = d
}

func (a *app) configureDNS(c command) error {
	if len(a.enabled) > 0 {
		return errors.New("Pause all routes before editing domain settings.")
	}
	next := a.config
	if c.Action == "zone" {
		zone := strings.ToLower(strings.TrimSpace(c.Domain))
		if zone != "" && (!validDomain(zone) || !validDomain("home."+zone)) {
			return errors.New("Enter your domain, such as example.org, without a wildcard or URL.")
		}
		if next.DDNS && zone != next.Zone {
			return errors.New("Disconnect Namecheap before changing your domain.")
		}
		next.Zone = zone
		a.checks = diagnostics{}
		return a.save(next)
	}
	if !c.Consent || c.Domain != next.Zone || next.Zone == "" {
		return errors.New("Save and confirm the domain first.")
	}
	if c.Action == "disconnectDNS" && next.DDNS {
		next.DDNS = false
		if err := a.save(next); err != nil {
			return err
		}
		a.dnsStatus = ""
		_, err := keychain(2, next.Zone, "")
		if err != nil {
			return errors.New("Updates stopped. Remove the Crusal Namecheap Dynamic DNS password in Keychain Access.")
		}
		return nil
	}
	if c.Action != "connectDNS" || next.DDNS || next.Network.Mode != "direct" {
		return errors.New("Select Direct and check your domain settings.")
	}
	g := defaultGateway()
	if g.IP == "" || !g.accepts(next.Network.IP) {
		return errNetwork
	}
	if _, err := keychain(1, next.Zone, c.Secret); err != nil {
		return err
	}
	next.Network.Router = g.IP
	next.DDNS = true
	if err := a.save(next); err != nil {
		_, _ = keychain(2, next.Zone, "")
		return err
	}
	a.dnsStatus = "Ready · waiting for an enabled ship"
	return nil
}

// Keep existing *.ships routes working. A custom alias in the parent zone
// must not silently start home DDNS just because it shares the suffix.
func managed(zone, host, id string) bool {
	return zone != "" && (strings.HasSuffix(host, ".ships."+zone) || host == shipHost(zone, id))
}

func shipHost(zone, id string) string {
	label := strings.ToLower(id)
	host := label + "." + zone
	if zone == "" || label == "home" || strings.Contains(label, ".") || !validDomain(host) {
		return ""
	}
	return host
}

// Only offer names that can be assigned without changing an existing route.
func (a *app) suggestions() map[string]string {
	out := map[string]string{}
	taken := map[string]bool{}
	for _, h := range a.config.Domains {
		taken[h] = true
	}
	for _, s := range a.ships {
		h := shipHost(a.config.Zone, s.Name)
		if h != "" && !taken[h] && a.config.Domains[s.Name] == "" {
			out[s.Name] = h
			taken[h] = true
		}
	}
	return out
}

func (a *app) assign(c command) error {
	if err := a.refresh(); err != nil {
		return err
	}
	names := a.suggestions()
	if len(names) == 0 || !maps.Equal(names, c.Assignments) {
		return errors.New("The available addresses changed. Refresh ships and review the list again.")
	}
	next := a.config
	next.Domains = copyDomains(next.Domains)
	maps.Copy(next.Domains, names)
	return a.save(next)
}

type dnsOutcome struct {
	id     int
	status string
}

func syncDNS(ctx context.Context, c config) string {
	g := defaultGateway()
	if g.IP == "" || g.IP != c.Network.Router || !g.accepts(c.Network.IP) {
		return errNetwork.Error()
	}
	client := boundClient(c.Network.IP)
	ip, err := publicIP(ctx, client)
	if err != nil {
		return err.Error()
	}
	host := "home." + c.Zone
	ips, err := net.DefaultResolver.LookupIP(ctx, "ip", host+".")
	if err != nil || len(ips) != 1 || ips[0].To4() == nil {
		return "No change made. Check that " + host + " has exactly one A record and no AAAA record."
	}
	if ips[0].String() == ip {
		return "Current · " + time.Now().Format("15:04")
	}
	password, err := keychain(0, c.Zone, "")
	if err != nil {
		return err.Error()
	}
	if updateDNS(ctx, client, c.Zone, password, ip) != nil {
		return errDDNS.Error()
	}
	return fmt.Sprintf("Updated %s at %s", host, time.Now().Format("15:04"))
}

// Keep the UI and Pause action responsive while Keychain or DNS is slow.
func (a *app) manageDNS() {
	needed := false
	for h, id := range a.enabled {
		if managed(a.config.Zone, h, id) {
			needed = true
		}
	}
	if !needed || !a.config.DDNS || a.config.Network.Mode != "direct" {
		if a.cancelDNS != nil {
			a.cancelDNS()
			a.cancelDNS = nil
			a.dnsID++
		}
		a.nextDNS = time.Time{}
		if a.config.DDNS {
			a.dnsStatus = "Idle · no matching Direct route"
		}
		return
	}
	if a.cancelDNS != nil || time.Now().Before(a.nextDNS) {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	a.cancelDNS = cancel
	a.dnsStatus = "Checking home." + a.config.Zone + "…"
	a.dnsID++
	go func(id int, c config) {
		result := syncDNS(ctx, c)
		a.dnsDone <- dnsOutcome{id, result}
	}(a.dnsID, a.config)
}
