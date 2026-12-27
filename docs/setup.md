# Set up Crusal

[Install Crusal](../README.md#install-crusal) · [Direct](#direct) · [WireGuard gateway](#wireguard-gateway) · [Local data](#local-data-and-scope)

## Try it locally

1. Start a ship in Terminal or Orraah under the same macOS account as Crusal. Leave the ship running and wait for Landscape to load.
2. Open **Crusal → Ships**. Crusal checks for ships every ten seconds while the window is visible. Allow access to the pier folder if macOS asks.
3. If a Terminal ship is missing, click **Choose pier folder…** and select the ship’s own folder containing `.urb`. This also works for a renamed Vere executable. A manual selection lasts for the current run of Crusal and the ship. Repeat it after either restarts if automatic detection misses the ship.
4. Select **Manage → Open Landscape** and check the ship name before signing in. Enter your login code only on the ship’s own login page.

**Terminal** discovery looks for local `urbit`, `vere` and `.run` processes. Crusal matches the worker holding `.vere.lock` and pier storage to its parent process and checks the listeners listed in `.http.ports`. It uses the read-only `our` query on the local loopback port to confirm the ship name, even for a custom folder. Both the IPv4 web listener and a separate working loopback listener are required. Ships running over SSH on a different computer or inside a VM or container are outside this check. Discovery leaves remote access off.

**Orraah** discovery uses the registry when present. Vere can give the same executable two names, `.run` and a versioned file under `.bin/live`. Crusal compares the device and inode of the running executable with the pier’s `.run` file, so both names work. The same process must own the ship’s web listener.

If the ship shows **Unverified**, open **Manage → Overview** and read the message above **Check again**. Check that Landscape opens locally on this Mac. If macOS denied access, allow Crusal to read the folder containing the pier and reopen the app. Verification checks the local process before any router or DNS setup matters. The app keeps remote access off until it verifies the port. You can share the message without sending a login code or the Orraah registry.

Use **Add domain** to save one ASCII hostname per ship. For instance, `chat.example.com` and `draw.example.com` can both point to the same Mac. Use a domain you control in place of the example. Saving a name only makes a local assignment. Router automation and Namecheap updates require a separate opt-in. Public certificate validation happens on the first HTTPS connection.

## One domain for several ships

**Domain setup** gives each ship an address like `marzod.example.org`. Saving addresses keeps public access paused. Choose one Mac or gateway for all the ships served by these DNS records.

1. In **Connection**, save your Direct address or WireGuard settings. Keep an existing manual port forward on **Manual**.
2. With all routes paused, choose **Domain setup**, enter the domain you control, such as `example.org`, and click **Save domain**.
3. Check the existing records at your DNS provider. On Namecheap, open **Domain List → Manage → Advanced DNS**. If `home` and `*` are free, create these two records once. Substitute your domain for `example.org`.

| Host | Record type | Value |
| --- | --- | --- |
| `home` | A + Dynamic DNS for a changing home IP, or A for a fixed IP | Public IPv4 of your home router or gateway |
| `*` | CNAME | `home.example.org` |

**The wildcard sends otherwise unused subdomains to the same address**, including names unrelated to your ships. The root domain and existing explicit records keep their own settings. If you already use a wildcard or want to limit this to specific ships, leave the wildcard alone and use a CNAME per ship, such as `marzod` pointing to `home.example.org`. If `home` serves another purpose, use individual A records and leave Crusal’s Dynamic DNS disconnected. See [Namecheap’s wildcard guide](https://www.namecheap.com/support/knowledgebase/article.aspx/597/2237/how-can-i-set-up-a-catchall-wildcard-subdomain/).

4. Review **Ship addresses**. Check that suggested names are free at your DNS provider. Choose **Assign** to save all suggested names, or use **Add domain** to save just one. Crusal skips existing assignments and names already assigned to another ship in Crusal. You can repeat this when you add ships.
5. In **Test connection**, select the ship and click **Run checks**. If you use individual DNS records, check the ship’s address even if the wildcard lookup fails. Enable each route separately after you verify the destination. Crusal only serves enabled hostnames and requests an individual HTTPS certificate for each.

**Upgrading from an older build.** Existing `ship.ships.example.org` addresses continue to work with the old `*.ships` record. To shorten one, configure the new DNS record first, then choose **Domains → Edit → Use ship.example.org** and save. Test the shorter name and enable it. Keep the old record until all routes that rely on it have moved.

### Namecheap Dynamic DNS

This is optional for Direct mode. Enable [Dynamic DNS](https://www.namecheap.com/support/knowledgebase/article.aspx/595/11/how-do-i-enable-dynamic-dns-for-a-domain/) on a supported Namecheap DNS plan and [prepare the home record](https://www.namecheap.com/support/knowledgebase/article.aspx/43/11/how-do-i-set-up-a-host-for-dynamic-dns/). In **Domain setup → Connect Namecheap**, enter only the domain’s **Dynamic DNS password** in the native Mac prompt. Never enter your account password, API key or Urbit code.

Crusal saves this credential locally in the login Keychain. “Password saved” confirms storage. Namecheap validates it on an actual update. The domain-level password can authorize changes to other dynamic records, so keep it private. Crusal uses the [HTTPS update endpoint](https://www.namecheap.com/support/knowledgebase/article.aspx/29/11/how-to-dynamically-update-the-hosts-ip-with-an-https-request/) only for `home`. It cannot create the initial records or edit website and mail records through a zone-wide API.

An enabled Direct route using the ship’s own name (for example, `marzod.example.org` for `~marzod`) or a legacy `.ships.example.org` address activates updates. A custom alias like `chat.example.org` alone does not. Crusal checks [ipify](https://www.ipify.org/) at startup of the route and approximately every five minutes. It checks the saved local IP and gateway, reads DNS and requests an update if the single IPv4 differs. It skips ambiguous or missing answers. Verify that you are on the intended network before enabling access. VPNs, split DNS and carrier-grade NAT can produce misleading results. A local router address alone does not uniquely identify your network.

Pause all routes and select **Disconnect Namecheap** to stop updates and remove the saved password. DNS records remain in place. Remove unused public records at your provider, especially if your IP may be reassigned. A hostname that points directly to an old address will need a separate update.

### Optional automatic port forwarding

**Manual** is the default. Leave it selected if TCP 443 already goes to this Mac on 8443. Only use automatic forwarding on a trusted router you administer. There is no need to provide a router password. Crusal reads the default IPv4 route, then contacts the gateway only when you request automatic forwarding. It cannot enable disabled protocols or configure an upstream ISP router.

In **Connection → Direct**, choose your Mac’s address, select one supported protocol, read the consent text and save. Allow local network access if macOS asks. The protocol is tried when you enable the first route. If it fails, check the router before trying another setting.

| Protocol | Behavior |
| --- | --- |
| UPnP | Discovers the gateway service and checks TCP 443. Requests a finite lease. Checks the destination and Crusal’s label before renewal or removal. |
| PCP | Requests a temporary mapping with a unique nonce and requires the requested external port. |
| NAT-PMP | Use only when this Mac’s port 8443 is dedicated to Crusal. NAT-PMP cannot prove ownership and can replace or remove an existing lease for that endpoint. |

Crusal requests a 30-minute lease, renews it around halfway through and shares it across all active ships. A failed renewal pauses routes. When the last route stops, Crusal requests removal. Quitting unexpectedly, switching networks or a noncompliant router may leave a rule behind. Verify removal in your router. Manual rules are managed separately.

### Check the connection

Open **Test connection**, select the ship and click **Run checks**. Direct mode contacts ipify to determine the public IPv4. Gateway mode uses the configured endpoint. The Mac’s DNS resolver checks the ship, the shared home name and a random wildcard name when configured. A DNS match cannot establish inbound access. Check stale AAAA records if IPv6 is reported.

With the route enabled, select **Create phone test**. Disable Wi-Fi on your phone and open the QR code in your browser. The link works once for three minutes. This HTTPS request ends at Crusal before the ship, requires no login and uses no third-party testing service. The Mac confirms receipt. Only the person holding the phone can confirm cellular was used. If a preview consumes the link, generate a fresh one. Finally, visit the normal domain and verify the ship and certificate separately.

## Direct

```text
Browser → home router TCP 443 → Crusal on the Mac TCP 8443 → selected ship on 127.0.0.1
```

Direct requires reachable public IPv4, inbound TCP 443 and the ability to configure the home router. A private IP on your Mac is normal. Check the router’s internet-facing WAN address with the ISP. If there is a second router, both must pass the connection. If the ISP shares one public address across households, request a reachable address or use the gateway option.

1. In **Connection → Direct**, choose the Mac’s wired or Wi-Fi address on the router’s network. Reserve that address in the router’s DHCP settings. Crusal currently lists private IPv4 addresses on macOS en interfaces.
2. Use the wildcard setup above or point an A record for each selected hostname to the router’s **public** IPv4. Use DNS-only records, avoid stale AAAA records and enable dynamic DNS at the router or DNS provider if your public IP changes.
3. Choose automatic forwarding above or manually forward external TCP 443 to **the Mac’s reserved address, TCP 8443**. This single rule covers all ships. Leave 80, 8080–8084 and diagnostic ports unforwarded. If macOS asks, permit the Crusal helper to accept incoming connections only on the intended network.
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

## Statistics and Advanced

**Statistics** uses the pier sizes Orraah reports. Terminal ships have no disk size reading. Crusal samples macOS CPU and packet counters for verified ship processes about once a minute. CPU includes workers. Packets are cumulative received and sent counts for the process. Counters can reset on restart or socket changes. Missing readings stay blank. The ranges limit how much recorded history is displayed. The app keeps up to 30 days in `statistics.json` under its Application Support folder. Quit Crusal and delete that file to clear local history.

**Ships → Manage → Advanced** uses verified local ports to request the selected ship’s identity, sponsor, life and rift, and verbose `+vats` output. Select a desk’s **+vats** button to refresh that desk alone. The displayed replay event and detected loom may come from the latest boot lines in Orraah’s local log. The replay event can be behind the current ship. Missing fields mean the local source did not supply them. Desk reports stay in memory. Review the output before sharing it.

## Updates

Crusal checks the public GitHub Releases API after launch and every six hours. A sidebar notice appears when a newer stable version is available. You can also choose **Crusal → Check for Updates** or use **Settings**. GitHub receives standard network request information, including the current version, without any ship data.

The app asks before downloading and checks the disk image against the asset digest supplied by GitHub. When installed as `Crusal.app` in Applications, it validates the new bundle and asks before swapping it in and restarting. The restart pauses access. Copies elsewhere offer the disk image for manual installation. The release and digest come from the same provider. Ad hoc signing does not authenticate the publisher.

## Local data and scope

- Crusal reads process and open-file information for discovery. It leaves the pier files and Orraah registry unchanged. Crusal never uses access codes or sends the full registry to the interface.
- Settings, a per-installation WireGuard key and TLS cache live in `~/Library/Application Support/Crusal`. Protect this directory and its backups. The private key uses file permissions 0600. The WireGuard private key and TLS material remain in local files. Keychain storage covers the Namecheap credential.
- Keep the Mac awake and the ship running. Settings persist across launches. Enabled routes and appearance preferences are session-only. There is no login item or automatic gateway deployment.
- This build uses ad hoc signing. Before general distribution, test off-network DNS, ACME issuance and renewal, authenticated Urbit event streams and reconnects, review the security model, and sign and notarize a release.
