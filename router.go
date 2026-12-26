package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/binary"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os/exec"
	"strings"
	"time"
)

// Only the Mac's selected interface and its private default IPv4 gateway
// are eligible. Never accept a control address supplied by the web view.
type gatewayInfo struct{ IP, Interface string }

func defaultGateway() gatewayInfo {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "/sbin/route", "-n", "get", "default").Output()
	if err != nil {
		return gatewayInfo{}
	}
	var g gatewayInfo
	for _, line := range strings.Split(string(out), "\n") {
		f := strings.Fields(line)
		if len(f) != 2 {
			continue
		}
		switch f[0] {
		case "gateway:":
			g.IP = f[1]
		case "interface:":
			g.Interface = f[1]
		}
	}
	if !net.ParseIP(g.IP).To4().IsPrivate() || !strings.HasPrefix(g.Interface, "en") {
		return gatewayInfo{}
	}
	return g
}

func (g gatewayInfo) accepts(ip string) bool {
	iface, e := net.InterfaceByName(g.Interface)
	if e != nil {
		return false
	}
	list, e := iface.Addrs()
	if e != nil {
		return false
	}
	for _, a := range list {
		v, subnet, e := net.ParseCIDR(a.String())
		if e == nil && v.String() == ip && subnet.Contains(net.ParseIP(g.IP)) && ip != g.IP {
			return true
		}
	}
	return false
}

const leaseSeconds = 1800

var (
	errMapping  = errors.New("Router didn’t confirm TCP 443 → 8443. Check the router settings or use manual forwarding.")
	errConflict = errors.New("TCP 443 already has a rule. Keep your existing rule and choose Manual, or resolve the conflict on the router.")
	errNetwork  = errors.New("The saved Mac address and default router don’t match this network. Check Connection.")
)

type lease struct {
	net              network
	nonce            [12]byte
	renewAt          time.Time
	service, control string
	client           *http.Client
}

func boundClient(ip string) *http.Client {
	d := net.Dialer{LocalAddr: &net.TCPAddr{IP: net.ParseIP(ip)}, Timeout: 3 * time.Second}
	return &http.Client{Transport: &http.Transport{DialContext: d.DialContext, DisableKeepAlives: true},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }, Timeout: 5 * time.Second}
}

func (l *lease) change(seconds uint32) error {
	g := defaultGateway()
	if g.IP == "" || g.IP != l.net.Router || !g.accepts(l.net.IP) {
		return errNetwork
	}
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	if l.net.Mapping == "upnp" {
		if l.control == "" {
			if seconds == 0 {
				return nil
			}
			if err := l.discover(ctx); err != nil {
				return err
			}
		}
		if err := l.upnp(ctx, seconds); err != nil {
			return err
		}
		if seconds != 0 {
			return nil
		}
	} else {
		granted, err := l.datagram(ctx, seconds)
		if err != nil {
			return err
		}
		seconds = granted
	}
	l.renewAt = time.Now().Add(time.Duration(seconds) * time.Second / 2)
	return nil
}

func (a *app) acquire(n network) error {
	if n.Mode != "direct" || n.Mapping == "" || a.mapping != nil {
		return nil
	}
	l := &lease{net: n, client: boundClient(n.IP)}
	if _, err := rand.Read(l.nonce[:]); err != nil {
		return errMapping
	}
	if err := l.change(leaseSeconds); err != nil {
		return err
	}
	a.mapping = l
	a.routerStatus = "TCP 443 forwarded to this Mac on 8443"
	return nil
}

func (a *app) release() {
	if l := a.mapping; l != nil {
		a.mapping = nil
		a.routerStatus = "Automatic forwarding stopped"
		if err := l.change(0); err != nil {
			a.routerStatus = "Couldn’t confirm removal. Check the router’s TCP 443 rule."
		}
	}
}

// UPnP replies are untrusted. Restrict HTTP to the actual gateway, including
// relative URL resolution. No proxies, DNS names, credentials or redirects.
func routerURL(raw, base, ip string) string {
	u, e := url.Parse(raw)
	if e != nil || raw == "" {
		return ""
	}
	if base != "" {
		b, err := url.Parse(base)
		if err != nil {
			return ""
		}
		u = b.ResolveReference(u)
	}
	if u.Scheme != "http" || u.Hostname() != ip || u.User != nil || u.Fragment != "" {
		return ""
	}
	return u.String()
}

func (l *lease) discover(ctx context.Context) error {
	c, e := net.ListenUDP("udp4", &net.UDPAddr{IP: net.ParseIP(l.net.IP)})
	if e != nil {
		return errMapping
	}
	defer c.Close()
	c.SetDeadline(time.Now().Add(1600 * time.Millisecond))
	query := "M-SEARCH * HTTP/1.1\r\nHOST: 239.255.255.250:1900\r\nMAN: \"ssdp:discover\"\r\nMX: 1\r\nST: urn:schemas-upnp-org:device:InternetGatewayDevice:1\r\n\r\n"
	_, e = c.WriteToUDP([]byte(query), &net.UDPAddr{IP: net.IPv4(239, 255, 255, 250), Port: 1900})
	if e != nil {
		return errMapping
	}
	buf := make([]byte, 4096)
	for {
		n, src, err := c.ReadFromUDP(buf)
		if err != nil {
			return errors.New("No UPnP gateway answered. Check Local Network permission or select Manual.")
		}
		if src.IP.String() != l.net.Router {
			continue
		}
		for _, line := range strings.Split(string(buf[:n]), "\n") {
			k, v, _ := strings.Cut(line, ":")
			if !strings.EqualFold(k, "location") {
				continue
			}
			addr := routerURL(strings.TrimSpace(v), "", l.net.Router)
			if addr != "" {
				return l.describe(ctx, addr)
			}
		}
	}
}

func (l *lease) describe(ctx context.Context, addr string) error {
	req, e := http.NewRequestWithContext(ctx, "GET", addr, nil)
	if e != nil {
		return errMapping
	}
	resp, e := l.client.Do(req)
	if e != nil {
		return errMapping
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return errMapping
	}
	decoder := xml.NewDecoder(io.LimitReader(resp.Body, 256<<10))
	base := addr
	for {
		t, err := decoder.Token()
		if err != nil {
			return errMapping
		}
		tag, ok := t.(xml.StartElement)
		if !ok {
			continue
		}
		if tag.Name.Local == "URLBase" {
			var b string
			if decoder.DecodeElement(&b, &tag) != nil {
				return errMapping
			}
			if value := routerURL(strings.TrimSpace(b), "", l.net.Router); value != "" {
				base = value
			}
		}
		if tag.Name.Local != "service" {
			continue
		}
		var svc struct {
			Type    string `xml:"serviceType"`
			Control string `xml:"controlURL"`
		}
		if decoder.DecodeElement(&svc, &tag) != nil {
			return errMapping
		}
		switch svc.Type {
		case "urn:schemas-upnp-org:service:WANIPConnection:1", "urn:schemas-upnp-org:service:WANIPConnection:2", "urn:schemas-upnp-org:service:WANPPPConnection:1":
			u := routerURL(strings.TrimSpace(svc.Control), base, l.net.Router)
			if u != "" {
				l.control = u
				l.service = svc.Type
				return nil
			}
		}
	}
}

type soapResult struct {
	Code     int    `xml:"Body>Fault>detail>UPnPError>errorCode"`
	Client   string `xml:"Body>GetSpecificPortMappingEntryResponse>NewInternalClient"`
	Port     int    `xml:"Body>GetSpecificPortMappingEntryResponse>NewInternalPort"`
	Label    string `xml:"Body>GetSpecificPortMappingEntryResponse>NewPortMappingDescription"`
	Duration int    `xml:"Body>GetSpecificPortMappingEntryResponse>NewLeaseDuration"`
	Enabled  string `xml:"Body>GetSpecificPortMappingEntryResponse>NewEnabled"`
}

func (l *lease) soap(ctx context.Context, action, extra string) (soapResult, error) {
	var r soapResult
	body := fmt.Sprintf(`<?xml version="1.0"?><s:Envelope xmlns:s="http://schemas.xmlsoap.org/soap/envelope/" s:encodingStyle="http://schemas.xmlsoap.org/soap/encoding/"><s:Body><u:%s xmlns:u="%s"><NewRemoteHost></NewRemoteHost><NewExternalPort>443</NewExternalPort><NewProtocol>TCP</NewProtocol>%s</u:%s></s:Body></s:Envelope>`, action, l.service, extra, action)
	req, e := http.NewRequestWithContext(ctx, "POST", l.control, strings.NewReader(body))
	if e != nil {
		return r, errMapping
	}
	req.Header.Set("Content-Type", `text/xml; charset="utf-8"`)
	req.Header.Set("SOAPAction", `"`+l.service+"#"+action+`"`)
	resp, e := l.client.Do(req)
	if e != nil {
		return r, errMapping
	}
	defer resp.Body.Close()
	if xml.NewDecoder(io.LimitReader(resp.Body, 32768)).Decode(&r) != nil {
		return soapResult{}, errMapping
	}
	if resp.StatusCode != 200 || r.Code != 0 {
		return r, errMapping
	}
	return r, nil
}

func (l *lease) upnp(ctx context.Context, seconds uint32) error {
	label := fmt.Sprintf("Crusal-%x", l.nonce[:6])
	ours := func(r soapResult) bool { return r.Client == l.net.IP && r.Port == 8443 && r.Label == label }
	const get = "GetSpecificPortMappingEntry"
	r, e := l.soap(ctx, get, "")
	if e == nil && !ours(r) {
		return errConflict
	}
	if e != nil && r.Code != 714 {
		return errMapping
	}
	if seconds == 0 {
		if r.Code == 714 {
			return nil
		}
		_, e = l.soap(ctx, "DeletePortMapping", "")
		return e
	}
	args := fmt.Sprintf("<NewInternalPort>8443</NewInternalPort><NewInternalClient>%s</NewInternalClient><NewEnabled>1</NewEnabled><NewPortMappingDescription>%s</NewPortMappingDescription><NewLeaseDuration>%d</NewLeaseDuration>", l.net.IP, label, seconds)
	if r, e = l.soap(ctx, "AddPortMapping", args); e != nil {
		if r.Code == 718 {
			return errConflict
		}
		if r.Code == 725 {
			return errors.New("This router only offers permanent rules. Use Manual to set one up yourself.")
		}
		return e
	}
	r, e = l.soap(ctx, get, "")
	if e != nil || !ours(r) {
		return errMapping
	}
	if r.Duration < 60 || r.Duration > leaseSeconds || (r.Enabled != "1" && r.Enabled != "true") {
		_, _ = l.soap(ctx, "DeletePortMapping", "")
		return errMapping
	}
	l.renewAt = time.Now().Add(time.Duration(r.Duration) * time.Second / 2)
	return nil
}

// PCP MAP (RFC 6887) uses a per-lease nonce and PREFER_FAILURE to require
// exactly 443. NAT-PMP (RFC 6886) has no nonce and is explicitly opt-in.
func (l *lease) packet(seconds uint32) []byte {
	be := binary.BigEndian
	if l.net.Mapping == "pmp" {
		p := make([]byte, 12)
		p[1] = 2
		be.PutUint16(p[4:], 8443)
		if seconds != 0 {
			be.PutUint16(p[6:], 443)
		}
		be.PutUint32(p[8:], seconds)
		return p
	}
	p := make([]byte, 60)
	p[0] = 2
	p[1] = 1
	be.PutUint32(p[4:], seconds)
	copy(p[8:24], net.ParseIP(l.net.IP).To16())
	copy(p[24:36], l.nonce[:])
	p[36] = 6
	be.PutUint16(p[40:], 8443)
	be.PutUint16(p[42:], 443)
	if seconds != 0 {
		p = append(p, 2, 0, 0, 0)
	}
	return p
}
func (l *lease) parseReply(p []byte, remove bool) (uint32, error) {
	be := binary.BigEndian
	var port uint16
	var life uint32
	if l.net.Mapping == "pmp" {
		if len(p) != 16 || p[0] != 0 || p[1] != 130 || be.Uint16(p[2:]) != 0 || be.Uint16(p[8:]) != 8443 {
			return 0, errMapping
		}
		port = be.Uint16(p[10:])
		life = be.Uint32(p[12:])
	} else {
		if len(p) < 24 || p[0] != 2 || p[1] != 129 {
			return 0, errMapping
		}
		if p[3] == 11 {
			return 0, errConflict
		}
		if p[3] != 0 || len(p) < 60 || !bytes.Equal(p[24:36], l.nonce[:]) || p[36] != 6 || be.Uint16(p[40:]) != 8443 {
			return 0, errMapping
		}
		life = be.Uint32(p[4:])
		port = be.Uint16(p[42:])
	}
	if remove && life == 0 {
		return 0, nil
	}
	if remove || life < 60 {
		return 0, errMapping
	}
	if port != 443 {
		return 0, errConflict
	}
	return life, nil
}
func (l *lease) datagram(ctx context.Context, seconds uint32) (uint32, error) {
	conn, e := net.DialUDP("udp4", &net.UDPAddr{IP: net.ParseIP(l.net.IP)}, &net.UDPAddr{IP: net.ParseIP(l.net.Router), Port: 5351})
	if e != nil {
		return 0, errMapping
	}
	defer conn.Close()
	buf := make([]byte, 1100)
	for _, delay := range []time.Duration{500 * time.Millisecond, 1500 * time.Millisecond} {
		if ctx.Err() != nil {
			break
		}
		conn.SetDeadline(time.Now().Add(delay))
		if _, e = conn.Write(l.packet(seconds)); e != nil {
			break
		}
		n, err := conn.Read(buf)
		if err != nil {
			continue
		}
		life, err := l.parseReply(buf[:n], seconds == 0)
		if err == errConflict && l.net.Mapping == "pmp" && seconds > 0 {
			_, _ = conn.Write(l.packet(0))
		}
		return life, err
	}
	return 0, errMapping
}
