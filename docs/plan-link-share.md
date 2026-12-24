# Share by link plan

The sender's app makes a link, shown as a QR code. Anyone who opens it in a
browser, with no app installed, downloads the files straight from the
sender's device over WebRTC. The sender chooses "first person only" or
"anyone with the link", sees each receiver under a generated name, and can
cancel any one of them. The rendezvous server only introduces the two sides,
as it does today; it never sees the files or the link's secret.

Paired devices keep using QUIC. Links are a separate, smaller path for people
who don't have the app.

## Status

| Step | What | Status |
|---|---|---|
| 0 | Prototype: server WebSocket + TURN, `tpcli share` sender, bare receiver page | Done: 1 GB to Android Chrome on another network (~10 MB/s) and to Safari on macOS (~10 MB/s), SHA-256 matches; desktop Chrome 40-50 MB/s; wrong key rejected |
| 1 | Server: HTTPS, `/ws` signaling, embedded TURN, receiver page, `-domain` autocert | Done, plus DuckDNS DNS-01 certificates and a port check at startup |
| 2 | Engine: `internal/linkshare` (pion/webrtc sender), appcore methods and events | Done; links reconnect to the server for 15 minutes after losing it |
| 3 | Desktop UI: Links page, QR code, receivers list; receiver page styled per DESIGN.md; all 10 locales | Done: Links page and receiver page in all 10 languages (the page loads only its language, ~1 KB); Safari, Chrome desktop and Android tested |
| 4 | Android sender (same engine; Kotlin only for the share sheet entry) | Done: Links tab, Share button (Android share menu), "Share by link" in the share sheet, foreground service while a link is open. Tested: 210 MB from the phone (in the background) to a PC on another network |
| 5 | README: running a server with links, what the page host can and can't see | Done |
| 6 | Short codes: type `7-orchid-tiger` on the page instead of scanning or clicking | Done; tested in Chrome on Windows and Android and Safari on macOS, with codes from the desktop and Android apps |

## Decisions

The open questions were put to Jev (TypeSafe's decision model, `jev-1.13.0`)
with the project's principles and the browser constraints as state. Its
picks, with how sure it was, and what was decided:

| Question | Jev's pick (confidence) | Decided |
|---|---|---|
| Receiver page implementation | TypeScript page with its own small protocol (1.00) | Yes. Go to WASM would bundle megabytes and quic-go doesn't run in a browser anyway |
| Link authentication | Secret in the URL fragment, MACing both DTLS fingerprints (0.91) | Yes |
| Relay when direct fails | TURN embedded in the server (0.70) | Yes |
| Approve receivers by default | Start right away, "Ask me first" per link (0.68) | Yes |
| Default expiry | Until the sender stops it or quits the app (0.69) | Yes |
| Default receiver limit | First person only (0.64) | Yes |
| Receiver names | Sender's app generates them (0.59) | Yes. A browser could claim any name; the sender's app is the side that has to trust it |
| UI placement | New rail page "Links" (0.52) | Yes, see Desktop UI |
| HTTPS | Built-in autocert with `-domain`, plus a plain-HTTP mode for behind a reverse proxy (0.37) | Low confidence; proposed, confirm |
| Where the page is served from | Server serves it; a setting can point links at a separate static host (0.34) | Low confidence; proposed, confirm |

The last two came back close to even between the options. They are judgment
calls about who runs servers and how much they trust the operator, so they
stay open until the owner confirms them.

## How it works

```
  Sender's app ──TCP presence (existing)──┐
       │                                  ▼
       │                       Rendezvous server
       │                     HTTPS: /r/<id> page, /ws signaling
       │                     UDP: TURN (fallback only)
       │                                  ▲
       └──── WebRTC DataChannel ──── Browser (scanned the QR code)
                (direct, or through TURN as DTLS ciphertext)
```

### The link

`https://<page host>/r/<linkID>#<secret>`

- `linkID`: the first 10 bytes of SHA-256("tropicalpeer-link-id\n" | public
  key), base32, where the key is an Ed25519 key the sender's app makes for
  this link. The server routes by it, and only the holder of the private key
  can host it.
- `secret`: 16 random bytes, base64url, in the fragment. Browsers never send
  the fragment to any server, so the server can't learn it.
- The QR code encodes the whole URL. The link lives only in the sender's
  app's memory; it ends when the sender stops it or quits.

### Signaling

Each open link has its own TCP connection from the sender's app to the
server (newline JSON, like pairing), so it doesn't touch presence. The
server announces the `links` capability and its page URL in `registered`.

- `link_host {link, publicKey, time, sig}` → `link_hosted {webURL}`: start
  routing a link. The server checks that the ID is the key's and that `sig`
  (over "tropicalpeer-link-host" | link | time, within 5 minutes) is valid,
  and refuses an ID that is already hosted. Closing the connection stops it.
- `link_visitor {session}`: the server tells the sender someone opened it.
- `link_signal {session, data}`: first the page's key check (`{hello}`), then
  SDP and ICE candidates, both directions.
- `link_admit {session}` → `link_admitted {session, ice}`: the sender vouches
  for a page that passed the key check; only then does the server hand out
  STUN/TURN servers, to both sides.
- `link_drop {session, error}`: either side ends a visitor; the sender can
  give the page a reason (`auth`, `used`, `cancel`).

The browser connects to `wss://<server>/ws` and sends `{"type":"open","link":id}`.
The server gives it a session ID (no STUN/TURN servers yet) and relays
`signal` messages between it and the sender. If the link isn't open, the
page says "This link has ended or the sender is offline." The page's first
signal is `{hello: HMAC-SHA256(secret, "tropicalpeer-link-v2" | "hello" |
linkID | session)}`. Until the sender has checked it, nothing else happens:
no WebRTC, no candidates, no TURN credentials. A page that knows only the
link ID learns nothing about the sender, not even its addresses, and the
sender's app doesn't list it; one that never sends a valid hello is dropped
after 30 seconds.

TURN credentials are TURN REST style (HMAC of a per-start server secret), but
the server also checks each request against its list of admitted sessions:
they work while the link is hosted (or for 15 minutes after its host went
away, while it reconnects), until the sender drops the session, and for 12
hours at most. A session's relay sends to public addresses, and to private
ones only where that session's own sender or browser connects from (a sender
on the server's own network; one on the server's own machine counts as the
machine's addresses). Loopback, multicast, link-local, carrier-grade NAT and
reserved ranges are always refused. `-turn-allow-lan` opens all private
addresses; it's off by default. Each client address gets at most 12
allocations.

The server enforces nothing about limits; the sender's app decides who gets
files. The server only rate-limits opens per IP and caps visitors per link
(e.g. 50 waiting) so a leaked link can't flood the sender.

### Authentication

A server that relays signaling could swap in its own DTLS certificates and
sit in the middle. To stop that, once the DataChannel opens:

```
page   → HMAC-SHA256(secret, P("browser"))
sender → publicKey, Ed25519-Sign(linkKey, P("sender"))
P(role) = "tropicalpeer-link-v2" | role | linkID | session
          | sender fingerprint | browser fingerprint
```

The page checks that the public key hashes to the link ID and that the
signature is good. In the middle the two legs have different fingerprints,
so neither check passes. Everyone who received the link knows the secret,
but only the sender has the key, so nobody who had the link can pose as the
sender (for example by hosting the link after it stopped). Neither side
sends anything else until the other's check passes. After that, DTLS carries
everything, so there's no second encryption layer.

The fingerprints must be the ones DTLS actually used. The sender hashes the
certificate the page presented in the handshake, not what the page's
description says. The page refuses a description with more than one
fingerprint (DTLS might accept a certificate by one while the check covers
another), and where the browser exposes the sender's certificate (Chromium),
checks it against the description too.

What this doesn't cover: whoever serves the receiver page can serve code that
reads the fragment. That's why the page host is configurable (see
"Page hosting").

### Short codes

A link can have a short code (`internal/linkshare/code.go`, `web/src/code.ts`),
for a device that can't scan or click it. It gets a page the link's ID and
secret; everything after that is the usual flow, on a new connection.

```
app    → server   link_code {req}                 (over the link's connection)
server → app      link_code {req, nameplate: "7"}  the app adds two words
page   → server   {"type":"code","number":"7"}     server → app: link_visitor {nameplate}
app    → page     {pake}                           signal messages from here on
page   → app      {pake, proof}
app    → page     {box}                            AES-GCM of {link, secret}
```

- The PAKE is CPace, as in pairing, with its own context. The page's side is
  written on noble's ristretto255 and matches `filippo.io/cpace`.
- The proof is checked before anything is sent, so a page, or a server in the
  middle, learns whether a guess was right only by using up a try. After 3 wrong
  or malformed answers the code ends, and the owner has to ask for a new one:
  replacing it automatically would allow guessing forever. 250² words make that
  about 1 in 20,000 per code.
- The downside: someone who tries numbers can use up a code's tries. The server
  allows 10 tries a minute per address; the link itself isn't affected.
- A code lasts 10 minutes, and ends when the link loses the server, since its
  number goes with the connection.
- Numbers are shared with pairing codes, so each side can say when a code was
  meant for the other.
- The page knows the word list (`web/src/words.ts`), so a misspelt word is
  caught before it uses up a try.
- While someone has a one-person link open, the app hides its code.
- `/` leads to `/r/`, which without a link asks for the code. The app shows
  the `/r/` address, since a proxy may forward only that. A code works only
  on the page of the server that gave its number.
- The server says it supports codes with `caps: ["linkCodes"]` in `link_hosted`.

### Data protocol

One ordered, reliable DataChannel. JSON control messages are strings; file
data is binary.

1. Sender → `{"type":"hello","name":"Orchid Tiger","files":[{name,size}],"total"}`.
   The page shows "Orchid Tiger: you're receiving 3 files (1.2 GB) from Moon
   Laptop".
2. Browser → `{"type":"get","index":0}` once the receiver presses Download
   (the browser needs a click to save files anyway).
3. Sender streams 64 KiB binary chunks (Safari's message limit is the
   tightest), with backpressure through `bufferedAmountLowThreshold`, then
   `{"type":"end","index":0,"sha256":"…"}`. The hash comes at the end so the
   sender doesn't read big files twice.
4. The browser hashes as it goes (incremental SHA-256 from a small library;
   WebCrypto can't hash a stream). If the hash doesn't match, it deletes the
   file and says so.
5. Several files: "Download all" saves one store-only zip streamed in the
   page (no compression, so it stays fast); single files can also be saved
   one by one.

Cancel from the sender: `{"type":"cancel"}`, then close. Cancel from the
browser: `{"type":"cancel"}`, then close.

### Picking up a dropped download

While the page stays open, a lost connection doesn't lose the download
(`internal/linkshare/resume.go`):

- The sender's hello carries a random `ticket`. After a loss the page keeps
  the unfinished file open and opens the link again, for up to 10 minutes by
  itself and then when the person presses Continue.
- Its first message adds `resume`, an HMAC of the new session keyed with the
  ticket. The server sees the proof, never the ticket. The new connection
  goes through all the usual checks and stays the same visitor.
- It asks for the rest with `{"type":"get","index":0,"offset":…,"prefix":"…"}`.
  The sender hashes that part of the file again and refuses if it changed.
- A "first person only" link is held for them for 10 minutes. The owner sees
  "Lost the connection; it continues when they're back" and can turn them
  away, which is final, as is cancelling on the page.

Closing or reloading the page starts the download over: a browser can't
reopen a half-saved file.

### Saving in the browser

| Browser | How |
|---|---|
| Chrome / Edge on desktop | `showSaveFilePicker`, writing straight to disk |
| Chrome on Android, Firefox, Safari 15.4+ | Service worker stream: the page feeds a `ReadableStream` that a service-worker URL serves as a download |
| Anything else | In-memory Blob, with a size warning above ~500 MB |

iPhone Safari with very large files is the riskiest case. Step 0 tests it
first.

## Server (`internal/server`, `cmd/server`)

- New HTTP listener (`net/http`), on 443 by default when links are enabled:
  - `GET /r/<id>`: the receiver page (built from `web/`, embedded with
    `go:embed`), with a strict CSP and no third-party scripts.
  - `GET /ws`: WebSocket signaling (gorilla/websocket is already an indirect
    dependency through Wails).
- TURN through pion/turn on UDP and TCP 3478, relay ports UDP 40100-40119
  (outside the Windows dynamic range, where Hyper-V/WSL reserve blocks such
  as 49162-49261). Credentials are per session (TURN REST style). `-relay-rate` caps each
  allocation too (32 MB/s by default); a session gets at most 6 allocations
  and the server 256.
- New flags: `-domain` (Let's Encrypt via `autocert`, TLS-ALPN on 443),
  `-cert`/`-key` (own certificate), `-http` (plain HTTP behind a reverse
  proxy), `-turn-port`, `-links=false` to turn the whole feature off.
- `-upnp` also forwards 443 and the TURN port.
- `registered` gains `caps: ["links"]` and `webURL`. Older servers don't send
  them, and the Links page explains that the server needs an update.

## Engine (`internal/linkshare`)

- Uses pion/webrtc; it reads `transfer.Source`, so desktop paths and Android
  document descriptors both work.
- `Link {ID, URL, Files, Limit (one | unlimited), AskFirst, Created}`;
  `Visitor {Session, Name, Status (waiting | asking | sending | done |
  cancelled | failed), Done, Total, Speed}`.
- Names: two words from the `internal/pairing` word list, unique within the
  link.
- With "first person only", the first visitor who passes the MAC check takes
  the link. Later visitors get "This link was already used". If that first
  person's download fails, the sender can reopen the link from the row.
- Appcore methods (same names on desktop and mobile `Call`): `CreateLink`,
  `StopLink`, `CancelVisitor`, `AllowVisitor`, `Links`.
- Events: `link:update`, `link:visitor`.

## Desktop UI

Follows DESIGN.md.

- **Rail:** "Links" between Transfers and Settings (18px Lucide `Link` icon),
  with a count badge for active visitors, like Transfers.
- **Links page:** the header action is "New link" (pick files, or drop them on
  the page). Each link is a bordered block with the QR code on the left, and
  on the right the file summary, the URL with a copy button, the limit ("First
  person only" / "Anyone with the link"), "Ask me first", and a secondary
  "Stop link". Below it, one row per receiver in the Transfer Row style: their
  bed and generated name, progress and speed, and Cancel.
- **No Peers shortcut in v1:** Jev preferred the Links page alone over the
  page plus a shortcut (0.68 to 0.20), and the Peers header keeps its one
  action.
- **Ask me first:** reuses the Offer Strip the other way round ("Orchid Tiger
  wants to download 3 files"), with Allow / Decline.
- **Not available:** when the server lacks `links`, the page shows one
  sentence and a link to the Network page, like the other network states.
- **Phone layout:** the same page stacked; the QR code fills the width so
  someone next to you can scan it.

All new text is keys in `locales/*.json`. The receiver page picks its
language from `navigator.language` from the same files, bundled at build
time.

## Receiver page (`web/`)

Its own small Vite + Svelte build, sharing `app.css` tokens and fonts with
the app so it looks like TropicalPeer. It's one screen: sender's name, the
receiver's generated name, file list, Download, progress, then "Done. Check
your downloads". Target size is under 150 KB, gzipped, without fonts.

## Page hosting

By default links point at the server's own `/r/` page. Settings → Network gets
a "Link page address" field. People who don't want to trust the server
operator with the page code can host the `web/` build themselves (a release
asset, e.g. on GitHub Pages) and point links at it; the page then connects to
the server's `/ws` (CORS allowed for that origin only). The README says
plainly that whoever serves the page could read the link's secret.

## Testing

- **Step 0 targets:** a 5 GB file to Chrome on the Android phone (over `adb`;
  `adb shell am start -a android.intent.action.VIEW -d <url>`, and
  `adb forward tcp:9222 localabstract:chrome_devtools_remote` for the
  console) on Wi-Fi and on mobile data; to Safari on the Mac
  (`ssh mac`, 192.168.1.111); and a forced-TURN run (`iceTransportPolicy:
  "relay"`). Record the throughput of each.
- **Go tests:** signaling routing, the MAC check (a man-in-the-middle relay in
  the test fails it), limits and cancel, visitor flood caps. Two pion peers in
  one process stand in for the browser.
- **Page tests:** a hash mismatch deletes the file; the zip stream opens
  correctly on Windows, macOS and Android.

## Findings so far

- pion on Android needs `-ldflags=-checklinkname=0` (its `wlynxg/anet`
  dependency); the gomobile build will need the same.
- Windows reserves UDP port blocks for Hyper-V/WSL; the relay range must
  avoid them (hence 40100-40119).
- On the test router (CHT GEMTEK I-040G-W), many UPnP forwards let the first
  packet in but replies never get out (7777 and 7790 worked; 7791, 8443,
  9443 and others didn't, same binary). Forwards added by hand work. The
  server should check its ports from outside and say which aren't reachable.
- Incoming TCP 443 doesn't reach that home connection at all (likely the
  ISP), so Let's Encrypt's TLS-ALPN check can't work there. With a
  `.duckdns.org` domain the server gets the certificate by DNS-01 through the
  DuckDNS API (`-duckdns-token`, default `$DUCKDNS_TOKEN`) and serves HTTPS on
  another port (`-web :8443`). It also keeps the DuckDNS address current.
  A domain on Cloudflare works the same way with `-cloudflare-token`
  (default `$CLOUDFLARE_API_TOKEN`): the server keeps the name's A record on
  the address Cloudflare sees (DNS only, as the proxy can't carry TURN) and
  sets `_acme-challenge.<name>` for DNS-01.
- Chrome on Android has `showSaveFilePicker`; on phones the page skips it and
  downloads straight to Downloads.
- A phone drops its server connection whenever the app is briefly in the
  background (e.g. Android's file picker), so whether the server supports
  links is remembered across reconnects; a link has its own connection.
- First person only: the link is spent when that person finishes. If they
  leave or fail first, the next person gets it.
- Test builds of the Android app install next to the real one
  (`app.tropicalpeer.dev`, "TropicalPeer Dev").

## Risks

- Large files on iPhone Safari may hit memory limits, even through the
  service worker. If they do, the page says so above a size, and the plan
  needs revisiting.
- Browser DataChannels top out well below QUIC (roughly 100 to 500 Mbit/s,
  depending on the browser).
- A home-hosted server needs a domain name and port 443 reachable for
  Let's Encrypt. A dynamic DNS name works; a bare IP doesn't.
