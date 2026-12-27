<img src="ui/crusal.svg" width="64" alt="">

# Crusal

Give an Urbit ship running in Terminal or Orraah its own HTTPS address. Keep the pier on your Mac and use a domain you control.

**[Download Crusal for Mac](https://github.com/infosovereignstack/crusal/releases/download/v0.4.1/Crusal-0.4.1-arm64.dmg)** · [Setup guide](docs/setup.md) · [Report a bug](https://github.com/infosovereignstack/crusal/issues/new?template=beta.yml)

![Crusal showing five simulated ships and two paused domains](docs/overview.png)

## Install Crusal

You’ll need an **Apple Silicon Mac**, macOS 13 or newer and a ship running under your macOS account in Terminal or Orraah. Local testing has been on macOS 26.

1. Download **Crusal-0.4.1-arm64.dmg** from [GitHub Releases](https://github.com/infosovereignstack/crusal/releases/tag/v0.4.1). The automatic source code downloads are for developers.
2. Compare the output of the command below with the SHA-256 value on the release page. Stop if they differ.
3. Quit any running copy with **⌘Q**. Open the DMG and **drag Crusal onto the Applications folder** in its window. Replace your previous copy if upgrading.
4. Eject **Install Crusal** in Finder. Launch **Crusal** from Applications. Opening the app directly from Downloads or a mounted disk image runs it from that location.
5. Closing the Crusal window hides it and leaves routes running. Use the Dock to reopen it. Quitting stops remote access. Existing domain settings survive upgrades.

```sh
shasum -a 256 ~/Downloads/Crusal-0.4.1-arm64.dmg
```

**This build is ad hoc signed and has no Apple notarization.** The checksum confirms the file matches the release. It cannot verify the developer. If macOS cannot verify the developer, review [Apple’s guidance](https://support.apple.com/en-us/102445). Only if you trust this build, use **System Settings → Privacy & Security → Open Anyway** after the first launch attempt. Stop if macOS reports malware or damage.

## Start with a local test

1. Start a test ship in Terminal or Orraah and wait for Landscape. Open Crusal and allow access to the pier folder if prompted.
2. Wait about ten seconds for discovery. If the ship is missing, use **Ships → Choose pier folder…** and select its running pier. Select the ship and choose **Open Landscape**. Check that the expected ship opens.
3. Optionally save a subdomain, then quit and reopen Crusal. The domain should still be there with access paused.

You can complete this test without changing DNS or opening a router port. Crusal never asks for your Urbit login code.

## New in 0.4.1

- **Terminal discovery** finds running local Vere ships automatically. Crusal confirms each ship’s name over its verified loopback port, so a custom pier folder name works. [See how it works](docs/setup.md#try-it-locally).
- **Choose pier folder…** checks a running pier for this session, including ships started with a renamed executable.
- **Finder icons** now render correctly at small sizes.

## App features

- **Updates** checks GitHub for stable releases at startup and every six hours. Use **Crusal → Check for Updates** for a manual check. Crusal verifies the download and asks before installing and restarting. All routes start paused.
- **Connection**, **Domain setup** and **Test connection** open in the main window. The background uses native macOS translucency.
- **Ship addresses** lets you assign names like `ship.example.org` together after [one-time DNS setup](docs/setup.md#one-domain-for-several-ships). Existing addresses are preserved.
- **Statistics** shows disk usage, CPU and packets from local readings. History accumulates while the app runs.
- **Ships → Manage → Advanced** shows ship details, installed desks and read-only `+vats` output.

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

Use Xcode and Go matching `go.mod`. Run `./build.sh` to create the app. The Swift shell exchanges local messages with a bundled Go helper over pipes. Fonts and the Crusal logo are bundled locally. AppKit draws the live, blurred window background. Dependency notices are in the app’s Resources directory.

- `go test ./...` checks routing, configuration and a temporary pair of WireGuard peers.
- `CRUSAL_LOCAL_TEST=1 go test -v -count=1 ./...` also checks anonymous login pages over loopback HTTPS against running Orraah ships. Set `CRUSAL_TERMINAL_TEST=1` to test local Vere discovery and the login pages without the registry.
- `CRUSAL_KEYCHAIN_TEST=1 go test -run TestLocalKeychain -count=1` checks writing, reading and deleting a disposable login Keychain entry.
- `python3 ui_test.py` uses Playwright and Chromium with a temporary registry after building.
- `./preview.sh` launches a separate preview build with temporary settings and uses sample ship names to verify the native window and preview the tabs. The connection preview may show a local network address. Only publish the simulated overview generated by the UI test.


### Build a disk image

Packaging uses Python 3.11 and dmgbuild on macOS 26. From a clean commit with the build dependencies installed, run the following commands.

```sh
python3 -m venv build/dmg-tools
build/dmg-tools/bin/python -m pip install dmgbuild==2.0.0
./package.sh
```

The script archives tracked files, builds both executables, creates a read-only disk image with an Applications shortcut and verifies a copied bundle. It writes the DMG and checksum to `build/`. Keep the release tag, bundle version and asset name in sync. The updater looks for a stable tag like `v0.4.1` with `Crusal-0.4.1-arm64.dmg` and its GitHub-provided SHA-256 digest.
