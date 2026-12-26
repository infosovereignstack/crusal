# Set up Crusal

[Install the beta](../README.md#install-the-beta) · [Direct](#direct) · [WireGuard gateway](#wireguard-gateway) · [Local data](#local-data-and-scope)

## Try it locally

Open **Crusal**. Start a ship in Orraah and grant access to its pier folder if macOS asks. Crusal checks the recorded process, executable file identity, public web port and TCP listener before showing a ship as running. Click **Manage** and **Open Landscape** to reach the local ship. Enter your login code only on the ship’s own login page.

Vere can give the same executable two names, `.run` and a versioned file under `.bin/live`. Crusal compares the device and inode of the running executable with the pier’s `.run` file, so both names work. The same process must own the ship’s web listener.

If the ship shows **Unverified**, open **Manage → Overview** and read the message above **Refresh ships**. Check that Orraah opens Landscape on this Mac. If macOS denied access, allow Crusal to read the folder containing the pier and reopen the app. Verification checks the local process before any router or DNS setup matters. The app keeps remote access off until it verifies the port. You can share the message without sending a login code or the Orraah registry.

Use **Add domain** to save one ASCII hostname per ship. For instance, `chat.example.com` and `draw.example.com` can both point to the same Mac. Use a domain you control in place of the example. Crusal does not update DNS or your router. A saved name is a local assignment. Public certificate validation happens on the first HTTPS connection.

## Direct

```text
Browser → home router TCP 443 → Crusal on the Mac TCP 8443 → selected ship on 127.0.0.1
```

Direct requires reachable public IPv4, inbound TCP 443 and the ability to configure the home router. A private IP on your Mac is normal. Check the router’s internet-facing WAN address with the ISP. If there is a second router, both must pass the connection. If the ISP shares one public address across households, request a reachable address or use the gateway option.

1. In **Connection → Direct**, choose the Mac’s wired or Wi-Fi address on the router’s network. Reserve that address in the router’s DHCP settings. Crusal currently lists private IPv4 addresses on macOS en interfaces.
2. Point an A record for each selected hostname to the router’s **public** IPv4. Use DNS-only records, avoid stale AAAA records and enable dynamic DNS at the router or DNS provider if your public IP changes.
3. Forward external TCP 443 to **the Mac’s reserved address, TCP 8443**. This single rule covers all ships. Leave 80, 8080–8084 and diagnostic ports unforwarded. If macOS asks, permit the Crusal helper to accept incoming connections only on the intended network.
4. Review the ship and domain, then choose **Enable access**. The first HTTPS connection triggers [Let’s Encrypt TLS-ALPN-01](https://letsencrypt.org/docs/challenge-types/#tls-alpn-01). Give it time to validate, then retry if needed. Test the URL over cellular data. A home Wi-Fi test may fail if your router lacks NAT loopback. Verify the HTTPS certificate and ship identity before signing in.
5. To withdraw a route, select **Pause access**. Remove unused DNS records and the router rule when finished. A port change or failed listener check also pauses the affected route.

Direct reveals the home IP. Enabling either mode makes the ship’s web interface, including deliberately public app routes, reachable by visitors. Urbit still controls login. Crusal provides no extra login wall. The app never proxies diagnostic ports. It does not reconfigure other listeners that Orraah exposes to the LAN.

## WireGuard gateway

This option uses a public server you control. It works behind many home NAT configurations when outbound UDP is allowed. The browser uses ordinary HTTPS. The Mac makes a WireGuard connection to the server while Crusal runs. Only Crusal’s internal networking stack participates in the tunnel.

1. Open **Connection → WireGuard**. Copy the Mac’s public key. Keep both private keys on their respective machines.
2. Use a dedicated WireGuard peer on your gateway. Choose a nonconflicting network. This prototype currently requires the following addresses. Example server configuration for an otherwise unused interface follows.

```ini
[Interface]
Address = 10.88.0.1/32
ListenPort = 51820
PrivateKey = <server private key>

[Peer]
PublicKey = <public key shown by Crusal>
AllowedIPs = 10.88.0.2/32
```

3. Enter the gateway’s public key and IPv4 endpoint, such as `203.0.113.9:51820`, in Crusal. The Mac accepts only the gateway’s 10.88.0.1 address over the tunnel.
4. Configure a TCP pass-through proxy on the gateway from public TCP 443 to 10.88.0.2 port 8443. Example HAProxy sections for a dedicated host follow. The gateway needs inbound TCP 443 and the WireGuard UDP port. Keep administration restricted.

```haproxy
frontend crusal_https
    bind :443
    mode tcp
    timeout client 1h
    default_backend crusal_mac
backend crusal_mac
    mode tcp
    timeout connect 8s
    timeout server 1h
    server local_mac 10.88.0.2:8443 source 10.88.0.1
```

5. Point each domain’s A record to the public gateway. Enable the route and test over cellular. Check the **Last handshake** value. The gateway must pass the TLS handshake unchanged for certificate validation. Use a trusted gateway operator, since the public endpoint can redirect requests.

## Local data and scope

- Orraah’s registry and per-pier port files are read only. Crusal never uses access codes or sends the full registry to the interface.
- Settings, a per-installation WireGuard key and TLS cache live in `~/Library/Application Support/Crusal`. Protect this directory and its backups. The private key uses file permissions 0600. These secrets are not in Keychain yet.
- Keep the Mac awake and Orraah running. Settings persist across launches. Enabled routes and appearance preferences are session-only. There is no login item or automatic gateway deployment.
- This local build uses ad hoc signing. Before general distribution, test off-network DNS, ACME issuance and renewal, authenticated Urbit event streams and reconnects, review the security model, and sign and notarize a release. The app has no built-in update service. Download new builds from GitHub Releases.
