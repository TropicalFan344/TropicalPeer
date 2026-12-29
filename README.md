<p align="center">
  <img src="build/appicon.png" width="112" alt="TropicalPeer icon">
</p>

<h1 align="center">TropicalPeer</h1>

<p align="center">Send files straight from one device to another, across the internet.<br>No accounts, no cloud, no size limits.</p>

---

TropicalPeer is a peer-to-peer file drop for **Windows, macOS, Linux and Android**. Two devices pair once with a short code like `7-orchid-tiger`. After that, either one can send files to the other, whether they're on the same Wi-Fi or on opposite sides of the world. Files travel device to device and are never stored on a server.

- **Works across networks.** Paired devices connect directly with UDP hole punching. If that fails, they fall back to an end-to-end encrypted relay.
- **Private by design.** Pairing uses a PAKE (CPace), so the server never learns the code. Transfers are encrypted over QUIC and checked with SHA-256.
- **Self-hosted.** A small rendezvous server introduces devices to each other. Run your own on a VPS or at home.
- **Pause, resume, and pick up where it stopped.** Either side can pause a transfer and either side can resume it. If the connection drops or either app quits, the sender reconnects by itself, and only the rest of the file is sent. Pressing Resume later, or sending the same file again after both apps restarted, continues it too.
- **Share by link.** For someone without the app: make a link or a QR code, and they download the files in any browser, straight from your device over WebRTC, end-to-end encrypted. If the connection drops, the page reconnects and continues where it stopped, as long as it stays open. Let only the first person download, or anyone with the link, and see each one under a made-up name like "Orchid Tiger" with a Cancel button. Turn on "Let them send files back" and they can send you files from the same page, or make an "Ask for files" link that only collects them; you're asked every time. Needs a server set up for it; see [Share by link](#share-by-link).
- **Per-device control.** For each device you choose whether to ask first, accept automatically (optionally up to a size), or block it. You can also give it its own download folder.
- **Send text, or a note with files.** Send a link, an address or a code straight to a paired device, or add a few words that show with the files on the other side. On a computer, click 💬 on a device (or right-click it, or paste onto it); on a phone, type under the photo, file and folder buttons. Texts go device to device like files and are kept only until the app closes. Devices that block you don't get them, and an older app on the other side is named rather than failing quietly.
- **10 languages:** English, 繁體中文, 简体中文, 日本語, 한국어, Español, Français, Deutsch, Português (Brasil), Русский.

## How it works

```
  Device A ──── pairing, introductions ────┐
     │                                     ▼
     │                          Rendezvous server (cmd/server)
     │                                     ▲
     │        files, direct (QUIC)         │
     └──────────── Device B ───────────────┘
              (encrypted relay through the server only if no direct path exists)
```

Every device needs a rendezvous server address, which you set in **Settings → Network**. See [Run a rendezvous server](#run-a-rendezvous-server).

## Build it

You build on the platform you're targeting: Windows builds Windows, a Mac builds macOS, Linux builds Linux, and any of them can build Android. Each platform has one script that checks your tools, installs the small ones it can (the Wails CLI, gomobile), and puts the result in `release/`.

### Tools you need

| | Windows app | macOS app | Linux app | Android app |
|---|---|---|---|---|
| [Go](https://go.dev/dl/) 1.27+ | ✓ | ✓ | ✓ | ✓ |
| [Node.js](https://nodejs.org/) 20+ | ✓ | ✓ | ✓ | ✓ |
| Other | [WebView2](https://developer.microsoft.com/microsoft-edge/webview2/) (already on Windows 10/11) | macOS 13+, Xcode command line tools: `xcode-select --install` | GTK 3 and WebKitGTK 4.1 development packages, squashfs-tools (see [Linux](#linux)) | [Android Studio](https://developer.android.com/studio), plus an NDK installed from *SDK Manager → SDK Tools → NDK (Side by side)* |

The Wails CLI (desktop) and gomobile (Android) are installed automatically the first time you build.

### Windows

```powershell
git clone https://github.com/<you>/TropicalPeer.git
cd TropicalPeer
powershell -ExecutionPolicy Bypass -File scripts\build-windows.ps1
```

→ `release\TropicalPeer-<version>.exe`, a single portable file.

### macOS

```sh
git clone https://github.com/<you>/TropicalPeer.git
cd TropicalPeer
sh scripts/build-mac.sh
```

→ `release/TropicalPeer-<version>.dmg`, a universal app for Apple silicon and Intel.

The app is signed ad hoc and not notarized. The first time someone opens it on another Mac, macOS blocks it. To allow it, right-click the app → **Open**. On macOS 15 and later, go to **System Settings → Privacy & Security → Open Anyway** instead.

### Linux

On Debian or Ubuntu, install the build packages first (the script lists them for Fedora and Arch):

```sh
sudo apt install build-essential pkg-config libgtk-3-dev libwebkit2gtk-4.1-dev squashfs-tools
git clone https://github.com/<you>/TropicalPeer.git
cd TropicalPeer
sh scripts/build-linux.sh
```

→ `release/TropicalPeer-<version>.AppImage`, a single file for x64 systems, and on Debian and Ubuntu also `release/tropicalpeer_<version>_amd64.deb`.

- **AppImage:** make it executable and open it (`chmod +x TropicalPeer-*.AppImage`). It adds itself to the applications menu and updates itself. It uses the system's WebKitGTK 4.1 and says what to install if that's missing.
- **.deb:** `sudo apt install ./tropicalpeer_*_amd64.deb`. It says when there's a new version, which you install the same way.

Closing the window keeps the app running in the tray. On a desktop without tray icons, such as GNOME without the AppIndicator extension, closing the window quits the app.

### Android

On Windows:

```powershell
powershell -ExecutionPolicy Bypass -File scripts\build-android.ps1
```

On macOS or Linux:

```sh
sh scripts/build-android.sh
```

→ `release/TropicalPeer-<version>.apk`. Useful options:

- `-Install` / `--install`: also installs the APK on a phone connected over USB (USB debugging on).
- `-SkipEngine` / `--skip-engine`: only rebuilds the interface, much faster when you've only changed `frontend/src`.

The script finds the Android SDK, NDK and JDK in their default Android Studio locations. If yours are elsewhere, set `ANDROID_HOME`, `ANDROID_NDK_HOME` or `JAVA_HOME`. Gradle needs JDK 21 to 24.

#### Signing

Without a key of your own, the APK is signed with your machine's debug key. It installs and runs normally, but a phone can only update it with an APK signed by the same key. To publish builds people will keep updating, create a release key once:

```sh
keytool -genkeypair -v -keystore frontend/android/keystore/my-release.jks \
  -alias tropicalpeer -keyalg RSA -keysize 2048 -validity 10000
```

Then create `frontend/android/keystore/keystore.properties`:

```properties
storeFile=../keystore/my-release.jks
storePassword=...
keyAlias=tropicalpeer
keyPassword=...
```

Git ignores the whole `keystore/` folder. Back it up somewhere safe: if you lose the key, installed copies can never be updated.

### Builds on GitHub

[`.github/workflows/build.yml`](.github/workflows/build.yml) runs the same scripts on GitHub's machines on every push to `main`. The builds appear under **Actions → (a run) → Artifacts**. Pushing a version tag also publishes them as a release:

```sh
git tag v0.1.4
git push origin v0.1.4
```

To sign Android release builds with your own key on GitHub, add these repository secrets: `ANDROID_KEYSTORE_BASE64` (the output of `base64 -w0 my-release.jks`), `ANDROID_KEYSTORE_PASSWORD`, `ANDROID_KEY_ALIAS` and `ANDROID_KEY_PASSWORD`.

### Automatic updates

The apps check the latest GitHub release a little after starting and every 6 hours, download the new version and install it (Settings → Updates turns this off):

- **Windows, macOS and the Linux AppImage:** the app replaces itself and restarts once no transfer is running, after a 15-second notice with "Not now". If you choose "Not now", the update is applied when the app quits.
- **Android:** the app downloads the update, then Android asks you to confirm. The first time, Android also asks you to allow TropicalPeer to install apps.

Updates are only installed when they are **signed**: the release step signs `checksums.txt` with an update key, and the apps check it against the public key in [`internal/update`](internal/update/update.go). To set it up:

1. Make a key once (keep the file private and backed up, like the Android key):
   ```sh
   go run ./cmd/signrelease -keygen frontend/android/keystore/update-signing.key
   ```
   Put the printed public key in `PublicKey` in `internal/update/update.go`.
2. Add the key file's contents as the repository secret `UPDATE_SIGNING_KEY`.
3. For Android, also add the four `ANDROID_*` secrets above: Android only installs an update signed with the same key as the installed app.

Releases made without the secret are published unsigned, and the apps won't install them.

## Run a rendezvous server

The server is a single file with no dependencies. It keeps nothing on disk (except its HTTPS certificate when [share by link](#share-by-link) is on), so there's nothing to set up. Builds for Linux, Windows and macOS (x64 and ARM64) are attached to each [release](../../releases). To build them yourself, run this on any OS:

```sh
sh scripts/build-server.sh                                          # macOS / Linux
powershell -ExecutionPolicy Bypass -File scripts\build-server.ps1   # Windows
```

→ `release/server/tropicalpeer-server-<os>-<arch>`, all six from one machine.

It listens on port **7777** (TCP and UDP), plus UDP **7877** for router detection. Open all three on the firewall, then enter the server's address and port in each device's Settings.

- **At home:** `tropicalpeer-server -upnp` asks your router to forward the ports and prints the address to share. A home address can change; a free dynamic DNS name keeps it stable. [`scripts/duckdns.example.ps1`](scripts/duckdns.example.ps1) is a ready-made DuckDNS updater for Windows.
- **On a Linux VPS** (use `linux-arm64` on ARM machines and Raspberry Pis):

  ```sh
  sudo install -m 755 tropicalpeer-server-linux-amd64 /usr/local/bin/tropicalpeer-server
  sudo tee /etc/systemd/system/tropicalpeer-server.service >/dev/null <<'EOF'
  [Unit]
  Description=TropicalPeer rendezvous server
  After=network-online.target
  Wants=network-online.target

  [Service]
  ExecStart=/usr/local/bin/tropicalpeer-server
  DynamicUser=yes
  Restart=on-failure

  [Install]
  WantedBy=multi-user.target
  EOF
  sudo systemctl enable --now tropicalpeer-server
  sudo ufw allow 7777 && sudo ufw allow 7877/udp     # if ufw is your firewall
  ```

  Check it with `systemctl status tropicalpeer-server` or `journalctl -u tropicalpeer-server -f`. Many cloud providers also have a firewall in their web console, so open the same ports there.

Other options: `-listen :PORT`, `-relay=false` (no relaying), `-relay-rate MB/s` (the default cap is 32), and `-alt-port`. Run `tropicalpeer-server -h` for all of them.

The server never sees file contents or pairing codes, and it tells a device where another one is only after that device confirms they are paired (devices on 0.1.5 or older skip that check until they update). Relayed traffic is end-to-end encrypted between the two devices.

### Share by link

Links let someone download from your device in a browser, without the app. For that the server also serves the download page over HTTPS, relays the browser's WebRTC setup, and runs a TURN relay for when the two can't reach each other directly. It needs a domain name. Turn it on with `-domain`:

| Port | For |
|---|---|
| TCP 443, or what `-web` says | The download page and the browser's connection (HTTPS) |
| TCP and UDP 3478 (`-turn-port`) | STUN and the TURN relay |
| UDP 40100–40119 (`-turn-relay`) | Relayed traffic, one port per connection |

- **At home, with DuckDNS** (free): many home connections block incoming port 443, so use another port. With a `.duckdns.org` name and your DuckDNS token, the server gets its certificate from Let's Encrypt through DuckDNS (no port 443 needed) and keeps the name pointed at your current address, which replaces the updater script:

  ```sh
  tropicalpeer-server -upnp -domain yourname.duckdns.org -web :8443 -duckdns-token YOUR_TOKEN
  ```

  The token can come from the `DUCKDNS_TOKEN` environment variable instead. At startup the server checks that its ports answer at your public address. Some routers accept the UPnP request and then don't pass the traffic; it then names the ports to forward by hand on the router's port forwarding page, to this computer.
- **At home, with your own domain on Cloudflare:** the same, through Cloudflare's API. In the Cloudflare dashboard, create an API token from the "Edit zone DNS" template for your domain's zone, then:

  ```sh
  tropicalpeer-server -upnp -domain share.example.com -web :8443 -cloudflare-token YOUR_TOKEN
  ```

  The token can come from the `CLOUDFLARE_API_TOKEN` environment variable instead. The server creates or updates the name's A record with your current address, every 10 minutes, and keeps it **DNS only**: Cloudflare's proxy can't carry the TURN relay, so don't turn it on for this name.
- **On a VPS** with your own domain pointing at it: `-domain example.com` gets a certificate on port 443 by itself. Add these to the systemd unit above, so it can keep the certificate and use port 443:

  ```ini
  ExecStart=/usr/local/bin/tropicalpeer-server -domain example.com -acme-dir /var/lib/tropicalpeer-server/acme
  StateDirectory=tropicalpeer-server
  AmbientCapabilities=CAP_NET_BIND_SERVICE
  ```

  and open the ports: `sudo ufw allow 443/tcp && sudo ufw allow 3478 && sudo ufw allow 40100:40119/udp`.
- **Behind a reverse proxy** that already does HTTPS (Caddy, nginx): `-domain example.com -web-plain -web 127.0.0.1:8080 -web-url https://example.com/r/`, and have the proxy forward `/`, `/r/` and `/ws` to `127.0.0.1:8080` (WebSockets included). The TURN ports stay open as above.

### Keys in a config file

Instead of typing tokens on the command line, put them in `tropicalpeer-server.json`, in the folder you start the server from or next to the server program (`-config PATH` picks another file):

```json
{
  "cloudflare_api_token": "YOUR_DNS_TOKEN",
  "duckdns_token": "",
  "cloudflare_turn_key_id": "YOUR_TURN_KEY_ID",
  "cloudflare_turn_api_token": "YOUR_TURN_KEY_API_TOKEN"
}
```

Leave out what you don't use. A flag or environment variable given still wins over the file. Anyone who can read the file can use the keys, so keep it private.

### Cloudflare's TURN relay

Two devices behind symmetric routers (each gives every destination its own port) can't punch through to each other the usual way. Many such routers keep a socket's own port when they can, so the apps try that too: each side opens a fresh socket on a random port and tells the other through the server, and the two connect directly. Where a router doesn't keep ports, only a relay works, and a relay on a home connection depends on that connection. With a Cloudflare Realtime TURN key (`cloudflare_turn_key_id` and `cloudflare_turn_api_token` above, or `-cloudflare-turn-key` and `-cloudflare-turn-token`), the server also offers Cloudflare's relay:

- **Apps:** the receiving device reserves an address on Cloudflare's relay when a transfer starts, and the sender tries it next to the server's own relay; the first path to connect wins. Both devices need a version newer than 0.2.3.
- **Links:** browsers get Cloudflare's relay next to the server's. With `-turn-port 0` the server runs no TURN relay of its own, which frees TCP and UDP 3478 and the `-turn-relay` ports on your router.

The key and token stay on the server: devices and browsers get credentials made for one transfer or one link visit, which the server revokes when it ends. Relayed traffic counts against your Cloudflare allowance.

A link can also take files: a share link if its owner turns that on, and an "Ask for files" link always. The app asks before anything arrives, because anyone who has the link can offer files. This needs a server running this version or newer, since the server hosts the page.

For a device that can't scan or click the link, choose **Show a code** on it: the other person opens your server's link page (`https://example.com/r/`, or just `https://example.com`) and types a code like `7-orchid-tiger`. A code works for 10 minutes and stops after 3 wrong tries; the link itself carries on. The server only sees the number in the code, never the words or the link's secret. This needs a server running this version or newer.

Links end when the sending app quits. A dropped connection to the server, or a server restart, doesn't end them: the app reconnects them for 15 minutes, and downloads already running carry on, since they go device to browser.

**What the server sees:** that someone opened a link, and their IP address. The secret part of a link sits after `#`, which browsers never send to servers. A browser must prove it has the secret before your device starts a connection or the server hands it relay access, so knowing a link's address alone gets nobody anywhere. Each link also has its own key, which only your device holds: the browser checks your device's signature, so a server in the middle can't read or change the files, and nobody who received the link can pose as you. The TURN relay only carries traffic for browsers your device let in, and doesn't reach into the server's network (`-turn-allow-lan` changes that). One limit applies to any web app like this: whoever serves the download page could serve a modified page that reads the secret. If you run your own server, that's you.

## Develop

```sh
wails dev                    # desktop app with live reload
cd frontend && npm run dev   # interface only, in a browser
go test ./...                # engine tests (run once a build has produced frontend/dist)
```

| Path | What's there |
|---|---|
| `internal/` | The engine: identity, pairing, NAT traversal, relay, transfers (`appcore` is the app layer shared by desktop and Android) |
| `main.go`, `internal/desktopapp` | The Wails desktop shell (`internal/desktop` has its OS integrations) |
| `scripts/` | The build scripts above |
| `mobile/` | The Go engine as an Android library (gomobile) |
| `frontend/src/` | The Svelte 5 interface, shared by every platform |
| `frontend/android/` | The Capacitor Android shell and its native plugin |
| `cmd/server`, `cmd/tpcli` | The rendezvous server and a command-line client (`tpcli share <file>` makes a link) |
| `internal/linkshare`, `web/` | Share by link: the sending side, and the browser's download page. `cd web && npm run build` rebuilds the page into `internal/server/webdist`, which the server embeds |
| `locales/` | All UI text, one JSON file per language ([how to add or fix a language](locales/README.md)) |
| `build/icon/` | The app icon sources ([how to regenerate](build/icon/README.md)) |
| `DESIGN.md`, `PRODUCT.md` | The design system and product brief |

## Troubleshooting

Each device keeps a short log of how its transfers ended, `tropicalpeer.log`, in its profile folder (`%APPDATA%\TropicalPeer` on Windows, `~/Library/Application Support/TropicalPeer` on macOS, `~/.config/TropicalPeer` on Linux). Settings shows which version a device runs. Please include both when reporting a problem.

## Status

This is early software.
And this is fully vibe coded, so if you find a bug or have a feature request, please open an issue. (Or you can blame me for that @_@

## License

[MIT](LICENSE)
