<img src="ui/crusal.svg" width="64" alt="">

# Crusal

Give an Urbit ship running in Orraah its own HTTPS address. Keep the pier on your Mac and use a domain you control.

**[Download the Mac beta](https://github.com/infosovereignstack/crusal/releases/tag/v0.3.0-beta.1)** · [Setup guide](docs/setup.md) · [Report a bug](https://github.com/infosovereignstack/crusal/issues/new?template=beta.yml)

![Crusal showing five simulated ships and one paused domain](docs/overview.png)

## Install the beta

You’ll need an **Apple Silicon Mac**, macOS 13 or newer and a ship managed by Orraah on the same Mac. Both executables target macOS 13. Testing so far has been on macOS 26.

1. Under **Assets** on the [beta release](https://github.com/infosovereignstack/crusal/releases/tag/v0.3.0-beta.1), download **Crusal-0.3.0-beta.1-arm64.zip**. The source archives are for developers.
2. Verify the archive before opening it. In Terminal, run the command below and compare the result with the SHA-256 value on the release page. Stop if they differ.
3. Quit any previous copy of Crusal with **⌘Q**. Unzip the download, drag **Crusal.app** to Applications and open it. Your saved domains remain on this Mac.

```sh
shasum -a 256 ~/Downloads/Crusal-0.3.0-beta.1-arm64.zip
```

**This beta is ad hoc signed and has no Apple notarization.** The checksum confirms the file matches the release. It cannot verify the developer. If macOS cannot verify the developer, review [Apple’s guidance](https://support.apple.com/en-us/102445). Only if you trust this build, use **System Settings → Privacy & Security → Open Anyway** after the first launch attempt. Stop if macOS reports malware or damage.

## Start with a local test

1. Open a test ship in Orraah and wait for Landscape. Open Crusal and allow access to the pier folder if prompted.
2. Click **Refresh ships**, select the ship and choose **Open Landscape**. Check that the expected ship opens.
3. Optionally save a subdomain, then quit and reopen Crusal. The domain should still be there with access paused.

You can complete this test without changing DNS or opening a router port. Crusal never asks for your Urbit login code.

## New in 0.3 Beta 1

- **Domain setup** suggests a hostname for each ship after you configure [two DNS records](docs/setup.md#one-domain-for-several-ships). Optional Namecheap Dynamic DNS keeps the shared home address current. The password lives in macOS Keychain.
- **Connection** detects the default router. Keep Manual for an existing forward or opt into a temporary UPnP, PCP or NAT-PMP lease.
- **Test connection** checks DNS and creates a one-time QR code for a phone on cellular data.

Router protocols and Namecheap updates are experimental. They were tested against simulated replies. Live hardware, live DNS updates and off-network HTTPS still need field testing. Upgrading preserves existing domain assignments and starts with all routes paused.

## Try remote access

| Mode | What you need | Where DNS points |
| --- | --- | --- |
| [Direct](docs/setup.md#direct) | Reachable public IPv4 and router access. Forward TCP 443 to the Mac on TCP 8443 manually or with a compatible router. | Home public IP |
| [WireGuard gateway](docs/setup.md#wireguard-gateway) · experimental | Your own public server with WireGuard and TCP forwarding. | Gateway public IP |

Follow the [setup guide](docs/setup.md) before enabling a domain. Anyone can reach an enabled ship’s web interface and public apps. Direct mode also reveals your home IP. Certificate issuance can publish the hostname in public logs. Use a test ship and a dedicated subdomain.

Test from a phone on cellular data. Verify the HTTPS certificate and ship identity. **Pause access** when done, then remove unused DNS and forwarding rules. Closing the window keeps routes running. **⌘Q** stops them all.

## Send feedback

Open **Settings → Copy test summary** and review it before choosing **Report on GitHub**. Tell us which step you tried, what you expected and what happened. Issues are public. Leave out ship names, domains, addresses, private keys, codes, cookies, the Orraah registry and unredacted screenshots.

## Development

Use Xcode and Go matching `go.mod`. Run `./build.sh` to create the app. The Swift shell exchanges local messages with a bundled Go helper over pipes. UI assets, including the Crusal logo and background, are bundled locally. Dependency notices are in the app’s Resources directory.

- `go test ./...` checks routing, configuration and a temporary pair of WireGuard peers.
- `CRUSAL_LOCAL_TEST=1 go test -v -count=1 ./...` also checks anonymous login pages over loopback HTTPS against running Orraah ships.
- `CRUSAL_KEYCHAIN_TEST=1 go test -run TestLocalKeychain -count=1` checks writing, reading and deleting a disposable login Keychain entry.
- `python3 ui_test.py` uses Playwright and Chromium with a temporary registry after building.
- `./preview.sh` launches a separate preview build with temporary settings and uses sample ship names for the two preview images. The connection preview may show a local network address. Only publish the simulated overview generated by the UI test.


Run `./package.sh` from a clean commit on an Apple Silicon Mac to build the beta ZIP and checksum in `build/`. It uses only tracked files and verifies the extracted app’s signature.
