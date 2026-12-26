package main

import (
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"golang.zx2c4.com/wireguard/conn"
	"golang.zx2c4.com/wireguard/device"
	"golang.zx2c4.com/wireguard/tun/netstack"
)

// One tunnel per Mac. Neither the host routing table nor the system VPN changes.
const clientIP = "10.88.0.2"
const peerIP = "10.88.0.1"

func loadKey(dir string) (*ecdh.PrivateKey, error) {
	path := filepath.Join(dir, "wireguard.key")
	curve := ecdh.X25519()
	raw, err := os.ReadFile(path)
	if err == nil {
		return curve.NewPrivateKey(raw)
	}
	if !os.IsNotExist(err) {
		return nil, err
	}
	k, err := curve.GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return nil, err
	}
	_, err = f.Write(k.Bytes())
	if e := f.Close(); err == nil {
		err = e
	}
	return k, err
}

func peer(settings network) ([]byte, error) {
	key, e := base64.StdEncoding.Strict().DecodeString(settings.Key)
	if e != nil || len(key) != 32 || strings.Trim(string(key), "\x00") == "" {
		return nil, errors.New("Enter the gateway’s 32-byte public key in Base64.")
	}
	addr, e := netip.ParseAddrPort(settings.Endpoint)
	if e != nil || !addr.Addr().Is4() || !addr.Addr().IsGlobalUnicast() || addr.Port() == 0 {
		return nil, errors.New("Use a gateway IPv4 address and UDP port, for example 203.0.113.9:51820.")
	}
	return key, nil
}

func startTunnel(private *ecdh.PrivateKey, pub []byte, endpoint, local, remote string) (*device.Device, *netstack.Net, error) {
	tun, stack, e := netstack.CreateNetTUN([]netip.Addr{netip.MustParseAddr(local)}, nil, 1280)
	if e != nil {
		return nil, nil, e
	}
	d := device.NewDevice(tun, conn.NewDefaultBind(), device.NewLogger(device.LogLevelSilent, ""))
	config := fmt.Sprintf("private_key=%x\npublic_key=%x\nallowed_ip=%s/32\n", private.Bytes(), pub, remote)
	if endpoint != "" {
		config += "endpoint=" + endpoint + "\npersistent_keepalive_interval=25\n"
	}
	if e = d.IpcSet(config); e == nil {
		e = d.Up()
	}
	if e != nil {
		d.Close()
		return nil, nil, errors.New("Cannot start the WireGuard peer. Check the gateway settings.")
	}
	return d, stack, nil
}

func listener(n network, key *ecdh.PrivateKey) (net.Listener, *device.Device, error) {
	switch n.Mode {
	case "direct":
		for _, addr := range addresses() {
			if addr == n.IP {
				ln, e := net.Listen("tcp4", net.JoinHostPort(addr, "8443"))
				return ln, nil, e
			}
		}
		return nil, nil, errors.New("Choose this Mac’s home network address in Connection.")
	case "gateway":
		pub, e := peer(n)
		if e != nil {
			return nil, nil, e
		}
		d, stack, e := startTunnel(key, pub, n.Endpoint, clientIP, peerIP)
		if e != nil {
			return nil, nil, e
		}
		ln, e := stack.ListenTCP(&net.TCPAddr{IP: net.ParseIP(clientIP), Port: 8443})
		if e != nil {
			d.Close()
			return nil, nil, e
		}
		return ln, d, nil
	}
	return nil, nil, errors.New("Choose Direct or WireGuard.")
}

func lastHandshake(d *device.Device) int64 {
	if d == nil {
		return 0
	}
	// IpcGet contains private material. Extract only this timestamp.
	conf, _ := d.IpcGet()
	for _, line := range strings.Split(conf, "\n") {
		if s, ok := strings.CutPrefix(line, "last_handshake_time_sec="); ok {
			n, _ := strconv.ParseInt(s, 10, 64)
			return n
		}
	}
	return 0
}
