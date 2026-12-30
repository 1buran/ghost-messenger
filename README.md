# Ghost Messenger

[![CircleCI](https://dl.circleci.com/status-badge/img/gh/1buran/ghost-messenger/tree/main.svg?style=svg&circle-token=CCIPRJ_FSPgSxkkHkLhnnCEtxForZ_1e85a42fafd56984890c09f27dae2bbd5a914283)](https://dl.circleci.com/status-badge/redirect/gh/1buran/ghost-messenger/tree/main)
[![Coverage](https://img.shields.io/endpoint?url=https%3A%2F%2Fgist.githubusercontent.com%2F1buran%2Fe9f9868f91c063a811182e7183b307a0%2Fraw%2Fcoverage.json)](https://app.circleci.com/pipelines/github/1buran/ghost-messenger?branch=main)
[![Go Reference](https://pkg.go.dev/badge/github.com/1buran/ghost-messenger.svg)](https://pkg.go.dev/github.com/1buran/ghost-messenger)

Ghost Messenger is a decentralized peer-to-peer messenger built on libp2p. It
has no central servers, no sign-up service and no phone number or email: the
account is a cryptographic identity created and stored on your devices, and
messages travel directly between peers.

**Download clients:**

- Android: [APK](https://ghost-fdroid-public.buran.workers.dev/repo/app-release.apk) or via F-Droid:
  `https://ghost-fdroid-public.buran.workers.dev/repo` — scan the QR code below
- Desktop: [Linux](https://github.com/1buran/ghost-messenger-desktop/releases/latest/download/ghost-messenger-desktop-linux-amd64.tar.gz), [Windows](https://github.com/1buran/ghost-messenger-desktop/releases/latest/download/ghost-messenger-desktop-windows-amd64.zip)
- Web (local development/testing): clone the repository, run `npm ci && npm run build`,
  then `go run ./cmd/web` or `go install ./cmd/web`

<img src="https://raw.githubusercontent.com/1buran/ghost-messenger-android/main/fdroid/repo-public-qr.png" alt="F-Droid repository QR code" width="180" height="180" />

Public F-Droid repository fingerprint:
`8F9356E32B6E36EC20E202C74209E7DCE1AEC51209A67E942B2CE19B825ADD4F`

## Features

- **Decentralized** — libp2p transport, DHT peer discovery and direct
  peer-to-peer connections without a backend or account server.
- **Cryptographic identity** — Ed25519 keys, account-signed device certificates,
  signed messages and files, and encrypted, authenticated libp2p streams.
- **Multi-device accounts** — pair additional devices with a one-time link and
  sync contacts and message history between them.
- **Offline-friendly** — a durable outbox delivers queued messages, edits,
  deletions and reactions when a peer comes back online.
- **Rich chats** — direct messages, the All Chats unified feed with Quick
  Reply, reactions, edits, deletion, forwarding, search and file transfer.
- **Code syntax highlighting** — fenced `[lang] ... [/]` code blocks in text
  messages with the tokenizer and the language set of
  [sugar-high](https://github.com/huozhi/sugar-high), including Go, PHP,
  Python, JavaScript, TypeScript, C/C++, Java, Kotlin, Swift, Rust, Ruby, HTML,
  CSS, JSON, SQL, YAML and shell.
- **Contacts with context** — QR/link invites with explicit MEET consent and
  local tags for people, places and roles.
- **Cross-platform** — native Android and desktop clients share the same Go
  core and web client.

## Demo

A short walkthrough from onboarding and contacts to All Chats, code blocks,
message actions and direct chats:

https://github.com/user-attachments/assets/cf0efd7d-c73e-4b94-8fdf-5b23941e1674

<table>
  <tr>
    <td align="center">
      <a href="https://i.imgur.com/mRDlfGn.png" title="All Chats feed">
        <img alt="All Chats feed" src="https://i.imgur.com/mRDlfGn.png" width="260" />
      </a>
      <br><sub>All Chats feed</sub>
    </td>
    <td align="center">
      <a href="https://i.imgur.com/yZ504ER.png" title="Direct chat">
        <img alt="Direct chat" src="https://i.imgur.com/yZ504ER.png" width="260" />
      </a>
      <br><sub>Direct chat</sub>
    </td>
    <td align="center">
      <a href="https://i.imgur.com/azJzBkv.png" title="Connections">
        <img alt="Connections" src="https://i.imgur.com/azJzBkv.png" width="260" />
      </a>
      <br><sub>Connections</sub>
    </td>
  </tr>
  <tr>
    <td align="center">
      <a href="https://i.imgur.com/zHiVWct.png" title="Share invite">
        <img alt="Share invite" src="https://i.imgur.com/zHiVWct.png" width="260" />
      </a>
      <br><sub>Share invite</sub>
    </td>
    <td align="center">
      <a href="https://i.imgur.com/odRr27t.png" title="Message actions">
        <img alt="Message actions" src="https://i.imgur.com/odRr27t.png" width="260" />
      </a>
      <br><sub>Message actions</sub>
    </td>
    <td align="center">
      <a href="https://i.imgur.com/rFfsxd2.png" title="Reactions">
        <img alt="Reactions" src="https://i.imgur.com/rFfsxd2.png" width="260" />
      </a>
      <br><sub>Reactions</sub>
    </td>
  </tr>
  <tr>
    <td align="center">
      <a href="https://i.imgur.com/8SbtNnS.png" title="Code highlighting">
        <img alt="Code highlighting" src="https://i.imgur.com/8SbtNnS.png" width="260" />
      </a>
      <br><sub>Code highlighting</sub>
    </td>
  </tr>
</table>

## Network Connectivity

Ghost Messenger connects peers with libp2p and no central server. A connection
uses the best route both sides can reach: a direct LAN socket when the peers
share a network, a direct internet socket when at least one side is reachable,
a hole-punched direct path when both are behind friendly NATs, or an encrypted
circuit through a relay when no direct path exists. Discovery, bootstrap and
the core listen setup stay independent of any single server.

### 1. Same local network (LAN/Wi-Fi)

The simplest and preferred path: two devices in the same Wi-Fi or Ethernet
network, with no router configuration, internet access or relay.

- The node listens on TCP and QUIC/UDP using the same port number for both
  transports. The port is taken from the configured range: by default it starts
  at `4000` and scans `100` consecutive ports (`4000–4099`). IPv4 is always
  enabled; IPv6 listeners are added only when `IPv6 Enabled` is on.
- On Android the OS restricts interface enumeration, so the node discovers its
  LAN address with a UDP route probe and advertises it explicitly in addition
  to the wildcard listener. Peers therefore receive a usable LAN address even
  when the platform reports loopback for wildcard sockets.
- A pairing link/QR carries the joining device's listen addresses, so pairing
  can finish over the LAN without DHT. A direct multiaddr, for example one
  resolved by Android NSD, can also be dialled through the host bridge.
- Before dialling, addresses this host cannot use are filtered out: loopback,
  unspecified, link-local and private addresses outside the local subnets are
  dropped. A loopback-only set is kept for two nodes on one machine (tests and
  local development).
- A contact invite carries no network addresses: the peer is found through DHT
  discovery in the global room and then dialled directly over the LAN.

Caveat: guest Wi-Fi, access-point client isolation and some corporate Wi-Fi
networks block client-to-client traffic even inside one subnet. In that case
the connection falls through to the next stage.

### 2. Internet with a direct endpoint: discovery, NAT mapping, IPv6

When the peers are not on the same LAN, they first find each other and then
need at least one endpoint the other side can dial.

**Peer discovery over the internet**

- Each node joins the DHT as a client and advertises itself in
  `ghost-messenger-global-room`. A scan every minute finds peers in that room,
  splits saved contacts and account devices from unconnected peers shown in
  NEARBY, filters unreachable addresses and dials the contacts. On-demand
  connects (for example a pending MEET to a peer that is not a contact yet)
  first use addresses already in the peerstore and then fall back to DHT
  `FindPeer`.
- The bootstrap list combines libp2p's default peers with IPNI mirrors:
  `dnsaddr` entries first, explicit IPv4 TCP and QUIC fallbacks for broken DNS
  or DNSAddr resolution, and WebSocket+TLS entries with an explicit SNI host.
  If one bootstrap entry is blocked or its DNS fails, the node keeps retrying
  the others until the routing table is non-empty.
- The address filter on both the scanner and `Discovery.Connect` prevents dial
  storms to stale loopback, old LAN and unrelated private addresses published
  by the DHT or left in the peerstore.

**Direct paths**

- **NATPortMap (UPnP/NAT-PMP)** — on by default. At startup libp2p asks the
  local router to map the selected TCP/UDP port and advertises the mapped
  external address. This is best effort: routers may disable UPnP/NAT-PMP,
  ignore discovery or map only some ports. When it works, no user action is
  needed.
- **Manual port forwarding** — the fixed port range exists so a user can
  forward one predictable port through the router. Because TCP and QUIC/UDP
  share the same number, forward both protocols for that port. Validation keeps
  the range start at `1024–65535`, the count at `1–1000`, and the computed end
  at or below `65535`; the form shows the end (`start–end`) while editing.
- **IPv6** — off by default and enabled in Settings. When the ISP provides a
  global IPv6 address, the node binds IPv6 TCP/QUIC listeners and advertises
  its global IPv6 endpoints. Inbound IPv6 often bypasses IPv4 NAT, provided
  the router firewall allows the traffic. Link-local addresses are filtered;
  unique-local addresses are usable only inside the local network.

The startup log prints the active network settings (`ipv6`, `nat_port_map`,
`port_start`, `port_count`, `relay`) to make this stage easy to diagnose.

Caveat: a router behind carrier-grade NAT (CGNAT) cannot forward an IPv4 port
even when its local UPnP works, and the ISP may not delegate IPv6. Then neither
side has a direct endpoint and the next stage is required.

### 3. Both peers behind NAT: relay and hole punching

When neither side has a directly reachable address, the connection needs a
relay to establish a path and, when the NATs allow it, DCUtR hole punching to
upgrade to a direct connection.

- **Static relay.** The optional `Relay` field in Settings takes one or more
  relay multiaddrs, normally all dial addresses printed by the relay, one per
  line: for example TCP `/dns4/relay.example/tcp/4001/p2p/12D3KooW...`, QUIC
  `/dns4/relay.example/udp/4001/quic-v1/p2p/12D3KooW...` and TLS WebSocket
  `/dns4/relay.example/tcp/8443/tls/ws/p2p/12D3KooW...`. Addresses are grouped
  by relay peer ID and stored as `"<peer-id>": ["addr1", "addr2"]`; all
  transports of one relay go to libp2p as one candidate, and libp2p picks a
  reachable transport. When set, the node enables the circuit relay transport,
  forced private reachability and `EnableAutoRelayWithStaticRelays` with that
  relay, reserves a slot on it immediately at startup without waiting for
  AutoNAT, and advertises `/p2p-circuit` addresses.
- **Relayed path.** Both peers connect outbound to the relay; the relay forwards
  encrypted libp2p streams between them, so neither side needs an inbound port.
  Without `Relay` set, the node does not reserve a relay slot itself, though it
  can still dial a peer that already advertises a `/p2p-circuit` address.
- **Hole punching (DCUtR) is automatic.** There is no separate hole-punching
  setting: the node keeps DCUtR support enabled, and when a relayed connection
  exists (from a configured relay or a peer's circuit address) libp2p
  automatically coordinates a direct path between the two NATed peers and
  switches traffic to it when successful. This works on many home NATs and
  fails on symmetric NAT or CGNAT; in that case the encrypted relayed
  connection remains in use.

Hole punching is an optimization, not a guarantee: it reduces relay load and
latency when routers allow it, while the relayed route stays the fallback.

### 4. Mobile internet + corporate VPN / strict firewall: relay only

The hardest supported case is one peer on mobile carrier CGNAT (no inbound
IPv4, often no usable IPv6) and the other behind a corporate VPN or strict
firewall that blocks inbound connections and may allow only outbound traffic;
both sides may also block non-standard ports or UDP. There is no direct path
to punch and hole punching cannot help, so the only reliable route is a
self-hosted relay reachable from both peers.

- Both peers set the same relay in Settings → Network (`Relay` field). The
  node validates the multiaddr, logs it at startup and reserves its circuit on
  the relay immediately.
- The restricted network only needs an **outbound** path to the relay. If the
  firewall allows only specific ports, the relay must listen on an allowed
  endpoint (commonly TCP 443 with TLS/WebSocket); otherwise no relay can help
  from inside that network.
- The relay forwards encrypted libp2p streams and sees peer IDs, addresses and
  traffic volume, but not message content: streams remain end-to-end encrypted
  and authenticated between the peers (see [SECURITY.md](SECURITY.md)).
- A relay adds bandwidth and latency overhead. DCUtR still tries to upgrade to
  a direct route when the network permits it; the relay remains the fallback.
- The relay server itself is a separate repository,
  [ghost-messenger-relay](https://github.com/1buran/ghost-messenger-relay); no
  public relay is run by the project. This core already accepts its multiaddr
  in Settings → Network → Relay.

### Settings → Network options

All network options live in one form on the Settings screen, are persisted as
one `settings:network` record and are read once at startup. The form validates
the values before saving and keeps the entered values with an inline error if
something is rejected. A change takes effect after a restart; after saving the
form shows the restart notice, and the startup log prints the active values
(`Network settings ipv6=... nat_port_map=... port_start=... port_count=...
relays=... relay_addresses=...`; `relays` counts unique relay peer IDs and
`relay_addresses` counts all their dial addresses), one `Relay address
configured` line per address, and a `Static relay enabled` line with the
automatic `auto_relay`, `circuit_relay`, `hole_punching` and
`force_private_reachability` flags only when relays are configured.

#### IPv6 Enabled

- **Default:** off.
- **What it does:** adds IPv6 listeners (`/ip6/::/tcp/<port>` and
  `/ip6/::/udp/<port>/quic-v1`) and advertises the host's global IPv6
  addresses next to IPv4. IPv4 stays enabled.
- **When to enable:** when the ISP provides a global IPv6 address and the
  router firewall allows inbound IPv6. A direct IPv6 path bypasses IPv4 NAT
  and CGNAT, so it is especially useful when IPv4 is behind CGNAT or when port
  forwarding is not possible.
- **When to leave off:** on IPv4-only networks, or when IPv6 is broken or
  blackholed by the local network: enabling it only adds unusable listen and
  dial addresses. Link-local addresses are always filtered; unique-local
  addresses work only inside the local network.

#### NATPortMap (UPnP/NAT-PMP)

- **Default:** on.
- **What it does:** at startup libp2p asks the local router, via UPnP or
  NAT-PMP, to map the selected TCP/UDP port to this device and advertises the
  mapped external endpoint. It is best effort: a router that disables
  UPnP/NAT-PMP or ignores discovery leaves the node with its private
  addresses.
- **When to keep enabled:** on a home or small-office router that supports
  UPnP/NAT-PMP — it provides an automatic direct connection without manual
  port forwarding.
- **When to disable:** when the router has no working UPnP/NAT-PMP, when
  network policy forbids UPnP, when manual port forwarding is already used, or
  when debugging unwanted router mappings. Disabling it does not affect LAN
  connections, outbound connections, hole punching or a configured relay.

#### Port range

- **Default:** start `4000`, count `100`, i.e. `4000–4099`.
- **What it does:** sets the first port (`Port start`) and the number of
  consecutive ports (`Count`); the form displays the computed end
  (`start + count - 1`). TCP and QUIC/UDP use the same port number. On startup
  the node picks the first port in the range free for both TCP and UDP; if no
  port is free, it logs a warning and falls back to ephemeral ports.
- **Validation:** start `1024–65535` (above privileged ports), count `1–1000`,
  and the computed end at most `65535`.
- **When to change:** for manual port forwarding, set `Port start` to the port
  forwarded in the router and `Count` to `1` so the node always binds that
  single port; use a larger count when several Ghost nodes run on one machine
  (the next node takes the next free port) or when the lower ports are already
  occupied. With the defaults free, there is no reason to change anything.
- **Caveat:** after changing the range, restart the node and update the router
  forwarding rule to match the new port. The form and the server reject
  privileged ports and ranges that would exceed `65535`.

#### Relay

- **Default:** empty (no relay reservation).
- **What it does:** accepts one or more relay multiaddrs, normally the complete
  list printed by the relay, one per line: for example
  `/dns4/relay.example/tcp/4001/p2p/12D3KooW...`,
  `/dns4/relay.example/udp/4001/quic-v1/p2p/12D3KooW...` and
  `/dns4/relay.example/tcp/8443/tls/ws/p2p/12D3KooW...`. Each line must
  contain an IP or domain and `/p2p/<peer-id>`. On save the addresses are
  normalized and grouped by relay peer ID in `settings:network` as
  `"<peer-id>": ["addr1", "addr2"]`; the form shows a compact monospace list
  and an Edit dialog that replaces the whole list in place. With a relay set,
  the node enables the circuit relay transport, reserves a slot immediately at
  startup (forced private reachability with static AutoRelay), advertises
  `/p2p-circuit` addresses and exchanges encrypted streams through the relay
  when neither side has an inbound port. All transports of one relay are
  passed to libp2p as one candidate, so the swarm dials them and selects a
  reachable one (TCP, QUIC or TLS/WebSocket). Hole punching (DCUtR) is
  automatic, not a separate setting: the node keeps DCUtR support enabled and,
  with a relay set, uses the relayed connection to try to upgrade to a direct
  path when the network permits it. The startup log shows `hole_punching=true`
  in the `Static relay enabled` line only when relays are configured.
- **When to set:** when direct connectivity is impossible or unreliable:
  mobile CGNAT, symmetric NAT, corporate VPN, a firewall that blocks inbound
  connections, or a strict network that allows only outbound traffic. Set the
  same relay on both peers when possible; both peers need an outbound path to
  it. The restricted network must allow a port/protocol to the relay (commonly
  TCP 443 with TLS/WebSocket).
- **When to leave empty:** on a LAN, with working NATPortMap/port forwarding,
  or with a public IPv6 address — a direct route is faster and does not depend
  on relay bandwidth. Leaving the field empty does not prevent dialling a peer
  that already advertises a `/p2p-circuit` address.
- **Validation and trust:** the form rejects any line that is not a multiaddr
  with an IP or domain and `/p2p/<peer-id>`, and caps the list at 16 addresses.
  The relay forwards encrypted libp2p streams and sees peer IDs, addresses and
  traffic volume, but cannot read message content. The self-hosted allowlisted
  relay server lives in
  [ghost-messenger-relay](https://github.com/1buran/ghost-messenger-relay).

### Summary

| Environment | Typical route | Main mechanism |
| --- | --- | --- |
| Two devices on the same Wi-Fi/LAN | Direct LAN TCP or QUIC | Explicit LAN listen addresses, pairing token, global room |
| Home NAT with UPnP/NAT-PMP | Direct via mapped port | `NATPortMap` |
| Router without UPnP | Direct via forwarded port | Fixed port range, manual TCP+UDP forward |
| ISP provides global IPv6 | Direct IPv6 TCP or QUIC | `IPv6 Enabled` |
| Both peers behind NAT, friendly NAT | Hole-punched direct path, relay fallback | Static `Relay` + DCUtR |
| Mobile CGNAT + corporate VPN / strict firewall | Encrypted circuit via relay | Static `Relay` reachable outbound |

Changes to these options apply on the next restart: the form shows a restart
notice after saving and the startup log prints the effective values. Invalid
input is rejected with an inline error in the form and is not saved.

# Build

Requirements:
- Go 1.27
- Tailwind CSS cli (and node) for the web client
- ffmpeg and an authenticated GitHub CLI (`gh`), only to convert and upload the
  demo clip with `xc gh-upload-demo`
- Android SDK 11 (api version 30) with the NDK and `gomobile`, only to build the
  Android library `ghost-vX.Y.Z.aar`
- Java OpenJDK 17 (jdk17-openjdk)

Export env settings:

```sh
export ANDROID_HOME=$HOME/Android/Sdk
export ANDROID_NDK_HOME=$ANDROID_HOME/ndk/29.0.14206865
export PATH=$ANDROID_HOME/platform-tools:$ANDROID_HOME/cmdline-tools/latest/bin:$PATH
```

The web client is built first, because its assets are embedded into the binary,
and the Go module sits at the repository root:

```sh
npm run build
go build ./...
go test ./...
```

The Android library is not built by hand here: the `release` task binds it from a
tagged commit with `-ldflags="-s -w"` and for `arm64-v8a` alone, writes its
digest and creates the GitHub release the Android app takes `ghost-vX.Y.Z.aar`
from (see below). `-s -w` costs nothing for a release build and keeps the
published APK inside the upload limit of the app's F-Droid repository.

The phone release — this repository, the Android app and the F-Droid publish —
is a step-by-step runbook in [RELEASING.md](RELEASING.md).

## Integration tests

Browser scenarios live in `integration_tests/scenarios/*.flow`. They drive the
real web client, handlers, templates, built static bundle and core services
(storage, contacts, handshake, chat, messages and SSE) against two accounts
(Alice and Bobby) connected by an in-memory transport, without starting libp2p
or a DHT. The scenarios are behind the `integration` build tag, so a regular
`go test ./...` stays fast and does not need a browser.

Install Chromium for Playwright Go once:

```sh
go run github.com/mxschmitt/playwright-go/cmd/playwright@v0.6401.0 install chromium
```

Then build the web client and run the scenarios headless:

```sh
npm run build
go test -tags integration ./integration_tests
```

Use `-v` to see the scenario names, and `-run` to pick one:

```sh
go test -tags integration -v ./integration_tests
go test -tags integration -v ./integration_tests -run 'TestScenarios/contacts-messages'
```

To watch the scenario in visible browser windows, add `-headed` and `-slow`
(milliseconds per browser action and per typed character). Values around
`300`–`500` make clicks and typing visible without making the run too long:

```sh
go test -tags integration -v ./integration_tests \
  -run 'TestScenarios/contacts-messages' -headed -slow 500
```

The `xc browser-tests` task builds the web client and runs all scenarios in
visible slowed Chromium windows:

```sh
xc browser-tests
```

In headed mode the two account windows open side by side — Alice on the left and
Bobby right next to it with a small gap — each about a third of the display
width and slightly below the available height. Switching `account` brings that
window to the front without moving it. The outer size comes from the work area
divided by the display scale (`GDK_SCALE`, XFCE's `/Gdk/WindowScalingFactor`, or
GNOME's `scaling-factor`) with room for the frame, browser chrome and desktop
panel. Headed pages use the real window viewport (`noViewport`) instead of a
fixed Playwright viewport, so browser decorations and HiDPI scaling on a 2x XFCE
setup cannot clip the chat input at the bottom.

Scenario files use one command per line: `account <alice|bobby>`, `open <path>`,
`click <selector>`, `open-settings`, `fill <selector> <text>`,
`fill-block <selector>`, `type <selector> <text>`,
`value <selector> <var>`, `expect-prefix <$var> <prefix>`, `expect-reloaded`,
`expect-url <suffix>`, `expect-visible <selector>`,
`expect-absent <selector>`, `screenshot <name>`, `record-start <name>`,
`record-stop` and `wait <ms>`. `fill` pastes a value in one step; `fill-block`
pastes the following lines literally until a line `end` at column zero; `type`
presses characters one by one, so it is visible in headed mode. Variables are
expanded as `$name` in `fill` and `type` arguments; `fill-block` is literal.

The `xc demo` task records the flow in `demo/demo.flow` into
`demo/output/demo.webm` and `demo/output/*.png` screenshots with a fixed portrait
viewport. `xc gh-upload-demo` converts the clip to MP4, uploads it as a GitHub
user attachment and replaces its URL in the Demo section; `xc imgur` uploads the
reviewed screenshots from `demo/output/` to Imgur and replaces their image URLs.
The whole `demo/output/` directory is gitignored. GitHub renders the bare
attachment URL as an inline video player.

## Tasks

These are tasks of [xc](https://github.com/joerdav/xc) runner.

### build

Build the core

```
go build ./...
```

### release
Inputs: VERSION
req:  build-css

Tag the release commit, build the Android library from it and publish it as a
release asset named after the tag, `ghost-vX.Y.Z.aar`, so the version is visible
in the release and on disk; the Android app takes it from there. The release body
is the `CHANGELOG.md` section of the version — what changed since the previous
release — plus the compare link to that release.

```
TAG="v${VERSION}"
if [ -n "$(git status --porcelain)" ]; then
    echo "❌ the tree is dirty, commit or stash first"
    exit 1
fi
if [ "$(git describe --exact-match --tags HEAD 2>/dev/null)" != "$TAG" ]; then
    echo "❌ HEAD is not tagged $TAG: tag the release commit first"
    exit 1
fi
# The repository is private: bind must not ask the module proxy or the checksum
# database about it, and the git insteadOf rewrite fetches it over SSH instead.
export GOPRIVATE="${GOPRIVATE:+$GOPRIVATE,}github.com/1buran/*"
gomobile bind -v -target=android/arm64 -androidapi 30 \
    -ldflags="-s -w -X github.com/1buran/ghost-messenger.Version=${TAG} -checklinkname=0" \
    -o "ghost-${TAG}.aar" .
sha256sum "ghost-${TAG}.aar" > "ghost-${TAG}.aar.sha256"
# the body of the release: the CHANGELOG section of this version, then the
# compare link to the previous release
NOTES=$(mktemp)
awk -v tag="[$TAG]" '
    index($0, "## " tag) == 1 {inside=1; next}
    inside && index($0, "## [") == 1 {exit}
    inside && !started && $0 == "" {next}
    inside {started=1; print}
' CHANGELOG.md > "$NOTES"
PREV=$(git describe --tags --abbrev=0 --match 'v[0-9]*' "$TAG^" 2>/dev/null || true)
if [ -n "$PREV" ]; then
    printf '\n**Full Changelog**: https://github.com/1buran/ghost-messenger/compare/%s...%s\n' \
        "$PREV" "$TAG" >> "$NOTES"
fi
gh release create "$TAG" "ghost-${TAG}.aar" "ghost-${TAG}.aar.sha256" \
    --title "$TAG" --notes-file "$NOTES"
rm -f "$NOTES"
echo "✅ $TAG published with ghost-${TAG}.aar and its digest"
```

Only `arm64-v8a` is built: that is the ABI the app ships, and the other three
would only make the artifact bigger. The digest next to the library is what the
app checks before it assembles an APK around it. `GOPRIVATE` matters because the
repository is private: `gomobile bind` copies the package into a temporary module
and runs `go mod tidy` there, which has to fetch the module itself.

### build-css

Build css/js
```
npm run build
```

### bootstrap-ips

Print the current IPNI bootstrap A records for the explicit fallback list in
`node/announce.go`. Run it once every five core releases before the changelog
commit; if an address changed, update the explicit entries so the new seed ships
with the release.

```
printf '%-12s %-16s %s\n' HOST IP PEER
for pair in \
    "lith-1:QmbLHAnMoJPWSCR5Zhtx6BHJX9KiKNN6tpvbUcqanj75Nb" \
    "chic-1:QmQCU2EcMqAqQPR2i9bChDtGNJchTbq5TbXJJ16u19uLTa" \
    "sing-1:QmcZf59bWwK5XFi76CZX8cbJ4BhTzzA3gU1ZjYZcYW3dwt" \
    "chic-1-b:QmNnooDu7bfjPFoTZYxMNLWUQJyrVwtbZg5gBMjTezGAJN"; do
    host=${pair%%:*}
    peer=${pair#*:}
    ip=$(curl -fsS "https://8.8.8.8/resolve?name=${host}.bootstrap.ipni.io&type=A" \
        | jq -r '.Answer[0].data // empty' || true)
    printf '%-12s %-16s %s\n' "$host" "${ip:-FAILED}" "$peer"
done
```


### protobuf

Rebuild protobuf things

```
cd protocol && protoc --go_out=. --go_opt=paths=source_relative message.proto file.proto device.proto device_control.proto pair_devices.proto pair_contacts.proto sync_contacts.proto sync_certs.proto sync_nodes.proto sync_messages.proto sync_notice.proto
```

### web client
req:  build-css

Run web client

```
go run ./cmd/web
```

### web client 2
req:  build-css

Run second web client

```
GHOST_MESSENGER_STORAGE_PATH=.ghost-messenger2 go run ./cmd/web
```

### browser-tests
req:  build-css

Run browser integration scenarios in visible browser windows

```
go test -tags integration -v ./integration_tests -headed -slow 1000
```

### demo
req:  build-css

Record the demo flow into screenshots and a WebM clip in demo/output/

```
go test -tags integration -v ./integration_tests -run '^TestDemo$' -demo ../demo -slow 50
```

### gh-upload-demo

Convert the demo clip to MP4, upload it to GitHub user attachments and update the README link

```
set -euo pipefail
set +x
ffmpeg -y -loglevel error -i demo/output/demo.webm \
    -c:v libx264 -pix_fmt yuv420p -crf 18 -preset slow -movflags +faststart -an \
    demo/output/demo.mp4
repo_id=$(gh api repos/{owner}/{repo} --jq .id)
token=$(gh auth token)
url=$(curl --silent --show-error --fail-with-body \
    --request POST \
    --header "Authorization: Bearer $token" \
    --header 'Accept: application/json' \
    --url-query "name=demo.mp4" \
    --url-query "content_type=video/mp4" \
    --url-query "repository_id=$repo_id" \
    --data-binary @demo/output/demo.mp4 \
    'https://uploads.github.com/user-attachments/assets' | jq -r '.url')
[[ "$url" == https://github.com/user-attachments/assets/* ]]
sed -i "s#^https://github.com/user-attachments/assets/.*#$url#" README.md
printf 'Uploaded %s\n' "$url"
```

### imgur

Upload the reviewed demo screenshots from demo/output/ to Imgur and update the README links

```
declare -A demo=()
demo["connections.png"]="Connections"
demo["share.png"]="Share invite"
demo["chat.png"]="Direct chat"
demo["code.png"]="Code highlighting"
demo["message-menu.png"]="Message actions"
demo["reactions.png"]="Reactions"
demo["demo.png"]="All Chats feed"

for i in "${!demo[@]}"; do
    . .env && url=$(curl --location https://api.imgur.com/3/image \
        --header "Authorization: Client-ID ${clientId}" \
        --form image=@demo/output/$i \
        --form type=image \
        --form title=GhostMessenger \
        --form description=Demo | jq -r '.data.link')
    sed -i "s#^ *<a href=\"[^\"]*\" title=\"${demo[$i]}\".*#      <a href=\"$url\" title=\"${demo[$i]}\">#" README.md
    sed -i "s#^ *<img alt=\"${demo[$i]}\".*#        <img alt=\"${demo[$i]}\" src=\"$url\" width=\"260\" />#" README.md
done
```

## SDK

The SDK for bots and other clients is a separate module,
[ghost-messenger-sdk](https://github.com/1buran/ghost-messenger-sdk): the node and
bot packages, and the echo bot that used to sit in `ghost/cmd/bot`, live there
and are released on their own.

The [Weather demo bot](https://github.com/1buran/ghost-weather-bot) is a live
example built on the SDK: HTML cards, quick-command buttons, interactive bot
charts and daily digests. Add it in Ghost Messenger with its invite link:

```text
ghost://add/FJ-djwqQ_lk?key=CAESIPeXBA3bsVMPqz36L5HjY5fMD2IE_A-HFOSldOV3jhwr&name=Weather&node=12D3KooWSUrRrWqZv1gisg9KJG47y22zPvssHNWaE9uKPMKNivSN&v=2
```

## The Android app

The Android app and the private F-Droid repository it ships through are a
separate repository, [ghost-messenger-android](https://github.com/1buran/ghost-messenger-android):
the Gradle project, the listing, the Worker, the repository description and the
icon. It pins the core it was built against in `ghost.version` and takes
`ghost-vX.Y.Z.aar` from the release the `release` task publishes; the publishing
itself is the standalone command
[fdroidrepo](https://github.com/1buran/fdroidrepo).

## The desktop app

The desktop client is a separate repository,
[ghost-messenger-desktop](https://github.com/1buran/ghost-messenger-desktop): a
Go + Wails shell that starts the node and loads the web client in a native
window with the system WebView. It consumes the core as a Go module pinned to a
release tag; its release task builds the core's web assets from a checkout at
that tag and publishes Linux and Windows archives.

## The relay

The self-hosted circuit relay for Ghost Messenger is a separate repository,
[ghost-messenger-relay](https://github.com/1buran/ghost-messenger-relay): a
libp2p circuit relay v2 with a peer allowlist for cases where direct
connections and hole punching are impossible (mobile CGNAT, corporate VPN,
strict firewall). Its multiaddr is entered in Settings → Network → Relay; when
set, the core enables static AutoRelay and the circuit relay transport, and
automatic DCUtR hole punching then tries to upgrade the relayed path to a
direct connection. The implementation plan is tracked in that repository's
`todo.md`; no public relay is run by the project.

## Glossary

### GhostID

The external short ID of an account or contact (11 characters). In v2 it is the
account ID; the legacy v1 derivation from a device PeerID is kept for
compatibility. The UI uses it in `#chat/<GhostID>`.

### PeerID

The libp2p peer ID of a node or device, usually 52 characters. A device's
`DeviceID` in `msglog` is its PeerID; one account can have several devices, each
with its own origin stream. `GhostID` and `PeerID` are not interchangeable.

### projection

The materialized message history in `storage/messages`: bodies, indexes,
statuses and reactions read by the UI. It is the read model, not the append-only
source used for replication.

### msglog

`msglog` is the append-only chat event log used for synchronization: an
application-level analogue of an RDBMS binlog, and the source for future
replication between the account's devices and chat peers. It is not the message
history projection: `storage/messages` stores the materialized view read by the
UI, while `storage/msglog` stores immutable signed events that replicas exchange.

- Each origin stream is identified by `(account, device, generation)`.
  `origin_seq` is allocated per stream when an outgoing event is created and is
  committed atomically with the log entry.
- The event log is keyed by `<chat, account, device, gen, seq>`; per-origin
  heads index the streams for pagination.
- `seen` is a per-origin contiguous high-water mark. `have` lists exact events
  already stored above that mark, so a provider does not resend them.
- Direct-chat `chat_id` in `msglog` is canonical:
  `<lower account id>:<higher account id>`. UI URLs and the projection keep
  using the contact ID.
- Sync is pull-based: a provider returns events after `seen`, skipping `have`.
- Replicas announce local history changes with a short `SyncNotice` stream.
  Notices are durable and coalesced per device and chat, and pull only the chat
  named by the canonical `chat_id`. Presence remains the fallback for offline
  devices.
- `ACK` and `EDIT_ACK` are loggable control events, so delivery status
  converges across the account's devices.

## Chat modes

The client has two chat views. They share one message screen and one composer;
the view decides where the stream comes from and what the composer sends to.

- **All Chats** (`#chat`) — the local unified feed of this account's direct
  conversations: every incoming message and every outgoing message sent by this
  account, in chronological order. It is not a group chat or a broadcast, and
  messages between other contacts never appear here. The feed starts
  **read-only**: there is no composer until a sender's name is clicked. That
  opens **Quick Reply**, which aims the next outgoing message at that contact
  without opening their DM. The `To:` badge can change the contact, open the DM,
  or be closed with `×` to return to read-only. The badge holds one recipient
  today; the same control can grow into multi-recipient send later.
- **DM (Direct Messaging)** (`#chat/<peer>`) — one conversation with one peer:
  the stored history of that peer and only its live message frames. The header
  names the peer; the `To:` badge is hidden because the recipient is fixed.

These are the shared terms for the code and issues: `All Chats` is a local feed
of this account's direct conversations, not a room, group or broadcast; `DM` is
a direct conversation, `read-only` is All Chats without a composer, and
`Quick Reply` is the All Chats target badge, not a separate conversation.

## Code blocks

Text messages support fenced code blocks in addition to the manual `>` quote.
The syntax is line-based and is not Markdown: it only recognizes tags at the
start of a line and never parses the code itself.

- A line at column zero that is exactly `[lang]` opens a block; the code starts
  on the next line. Tag names are case-insensitive.
- A line at column zero that is exactly `[/]` closes the block. An unclosed
  block runs to the end of the message.
- `[code]`, `[plain]`, `[text]` and `[plaintext]` open a block without syntax
  highlighting.
- Tags are recognized only at column zero and must be alone on their line.
  Indented tags, inline brackets, trailing characters and unknown tags stay
  ordinary text. Markdown triple-backtick fences are not recognized.
- A block ends at the first line equal to `[/]`, so that line cannot be shown
  inside the block. There is no nesting.
- Inline typography (bold, italic, links) and full Markdown are not supported;
  `> ` quotes still apply to the contiguous leading quoted lines.

The message stays plain text on the wire and in storage. The server escapes it
and renders a `div.msg-code` with the language tag and canonical `data-lang`;
the web client highlights its `pre > code` content with
[sugar-high](https://github.com/huozhi/sugar-high) after the message is inserted
into the page. The same 33 languages as sugar-high are supported: JavaScript
(JSX), TypeScript (TSX), CSS, Python, C, Go, GLSL, Java, Rust, JSON, Diff,
Shell (sh/Bash/Zsh), C++, C#, SQL, HTML (XML), Vue, Svelte, YAML, Markdown,
plain text, Ruby, Kotlin, Swift, PHP, TOML, PowerShell, Dockerfile, GraphQL, HCL
(Terraform), Zig, Lua and Elixir. Vue and Svelte currently use the base HTML
highlighting. Common aliases such as `js`, `ts`, `py`, `php`, `sh`, `bash`,
`rs`, `rb`, `yml`, `md`, `docker` and `terraform` are accepted.

Code blocks render as full-width rows below the sender line and scroll
horizontally on long lines without wrapping; they keep their source markers in
the inline editor and survive reloads, edits, forwarding and search. Line
numbers, a copy button, wrapping and language auto-detection are not
implemented, and HTML messages from bots are a separate path that is not parsed
with this syntax. Highlighting runs in the web client, so older clients that do
not know the tags show them as literal text.

Example message:

```text
Hey, Bobby! Take a look at this method:
[go]
// SaveText stores a text message in the outgoing queue and publishes it to the
// UI. Delivery is performed later by the queue worker.
func (s Service) SaveText(text string, to types.GhostID) (string, error) {
    msg := protocol.NewTextMessage(s.fromID, protocol.GhostMessage_TEXT, text)
    data, err := s.marshal(msg, to)
    if err != nil {
        return msg.GetId(), err
    }
    if err := s.save(msg, data, to); err != nil {
        return msg.GetId(), err
    }
    s.notify.NotifySend(msg.GetId(), htmlpart.RenderText(text), to, s.repo.Alias(to))
    return msg.GetId(), nil
}
[/]

I don't understand why we're calling notify here...
```

## Message deletion

`POST /delete` takes `messageID` and `targetID` and wipes the stored message.
The payload is removed from the history, the row is rendered as `message
deleted`, and its reactions are dropped. A message of the peer can be removed
only on this device; the peer keeps its copy.

Deleting an own message that may already be on the peer also queues a `DELETE`
control message with the target UUID in `text`. It uses the same durable queue
as regular messages, so an offline peer receives it when it appears online. A
message that never left the outgoing queue is cancelled locally without sending
a `DELETE`. The receiver wipes a target only when its author matches the sender
of the `DELETE`.

## Message editing

`POST /edit` takes `messageID`, `targetID` and `msgText` and replaces the stored
payload of an own message. The web client edits a plain text message in place:
one shared editor opens directly below the row, which keeps its service line;
the editor has save and cancel controls. The edited row keeps the original ID,
author and timestamp and is rendered with a small pencil marker at the right
edge, after the reaction chips and next to the delivery flag. Reactions stay
attached.

Editing an own message that may already be on the peer also queues an `EDIT`
control message with the target UUID in `text` and the marshaled replacement in
`blob`. It uses the same durable queue as regular messages, so an offline peer
receives it when it appears online and replaces the payload in place. The
receiver applies an edit only when the author matches the sender of the `EDIT`.
An EDIT is confirmed with a separate `EDIT_ACK`, so the sender knows the control
without inspecting the stored message on ordinary ACKs.
A message that is still queued is edited locally and sent as the regular
message, without an `EDIT`; a failed send attempt does not change that. It gets
no edit marker because the peer never saw the old payload.

## Message reactions

`POST /react` sets the user's reaction on a peer's message; `POST /react/toggle`
sets or removes it. A participant has at most one reaction per message, and own
messages cannot be reacted to. The reaction is stored with the target message
and rendered in place of the delivery flag.

A `REACTION` control carries the target UUID in `text` and the reaction code in
`blob`; a `REACTION_DELETE` carries only the target UUID. Both use the same
durable queue as regular messages, so an offline peer receives them when it
appears online. The generic `ACK` releases the queue entry: unlike an `EDIT`, a
reaction ACK has no target row to update, so no separate reaction ACK type is
needed. Controls are filtered from the history.

## Sharing identity

The Settings screen shows the local name and Ghost ID and offers a share action.
It produces a `ghost://add/<accountID>?v=2&key=<accountKey>&node=<peerID>&name=<alias>`
link and a QR code. The link carries the account ID, its public key and a node
that can reach the account; the alias is a label, not a verified identity. The
link carries no network addresses: the peer is found through the global room and
the DHT.

The share dialog also works for a saved contact, from the share button in its
roster row; the contact is shared with the same v2 account link built from its
stored account key and node.

A client imports an invite with `POST /contact` (`link=<invite>`).
The web client also accepts a `#add/<encodeURIComponent(link)>` fragment. That
is the contract the Android app uses: it registers `ghost://add/...` and loads
the local page with that fragment, so a scanned or clicked invite is added
without a new bridge method. The intent filter lives in the Android repository;
a QR scanner or another app hands the link over as a VIEW intent, and the core
owns the payload and the import.

Pairing uses the same handover under a separate fragment:
`#pair/<encodeURIComponent(link)>`, where the link is the
`ghost://pair/device/...` link shown by the joining device. The web client opens
Settings and fills the Pair device field, but does not submit it: pressing the
button stays the approval. The Android app registers `ghost://pair/...` for it,
so a QR scanner or another app can hand the link over; the intent filter lives
in the Android repository.

A client removes a saved contact with `DELETE /contact?id=<ghostID>`. A plain
contact goes at once, together with the whole conversation, message bodies and
metadata included. A bot is staged under `rmbot:<ghostID>` and hidden from the
roster immediately; the removal is signalled by
`runtime:sweeper:rmbot:<ghostID>:start`, which carries its start time. The
sweeper starts on that event and once at cold start when runtime keys from a
previous run exist, keeps sending `/stop` until the bot answers with
`UNSUBSCRIBE`, then deletes the stored contact and its runtime keys. It retries
only while work remains and stops when the last key is gone, so there is no
periodic polling, and a staged removal completes when the bot becomes reachable.

A custom scheme needs no permission. Add a `VIEW` intent filter with the
`DEFAULT` and `BROWSABLE` categories and `ghost`/`add` as scheme and host;
Android opens the app, or shows a chooser when more than one app handles the
scheme. An in-app scanner avoids the chooser and is the WhatsApp-like path; it
needs the camera permission at runtime.

`GET /share` returns the invite link as plain text and `GET /share/qr` returns
its PNG QR code. With `?id=<ghostID>` they share a saved contact instead of the
local identity. The QR is built by the node itself, so the share screen works
without network access.

## Contact and node sync

The account devices replicate contacts without a central database. The account
master remains the authority for the device topology and the one-time bootstrap;
contact edits are accepted from every active account device.

| Stream | Frame | Direction | Purpose |
| --- | --- | --- | --- |
| `/ghost/pair/devices/1.0.0` | `GhostPairDevices` | master ↔ joiner | One-frame pairing stages. |
| `/ghost/pair/contacts/1.0.0` | `GhostPairContacts` | joiner → master request, master → joiner snapshot | One-time contacts and nodes bootstrap after pairing. |
| `/ghost/sync/contacts/2.0.0` | `GhostContactSync` | active account device ↔ active account device | Steady-state full-contact `PUSH` and `ACK`. |
| `/ghost/sync/certs/1.0.0` | `GhostCertsSync` | active account device ↔ active account device | Device certificate deltas: `REQUEST` with known fingerprints, `CERTS` with missing certificates. |
| `/ghost/sync/nodes/1.0.0` | `GhostNodesSync` | master → device `PUSH`, device → master `ACK` | Master-owned topology updates. |

Every frame travels on its own short stream. The writer closes the stream and
does not wait for a reply on it: an ACK or a snapshot response arrives later on
a new inbound stream.

### Contact state

`GhostContact` carries the complete contact record, `operation=UPDATE|DELETE`
and `updated_at` (UnixNano). `UPDATE` replaces the whole record; `DELETE` marks
the contact as deleted, and only `id`, `operation` and `updated_at` matter. A
device keeps the newest state per contact:

```text
if incoming.updated_at > local.updated_at:
    replace the whole contact
else:
    keep the local state
```

There is no global contact version and no pending queue: every contact is an
independent last-write-wins value. The existing `peer:<id>:*` keys remain the
contact projection; `peer:<id>:state` stores `{updated_at, operation, bot}`.
For a deleted contact, only `peer:<id>:state` remains; the data keys are
removed.

Each device also keeps `acked[peer][contact] = last_acked_updated_at`. This is a
per-peer acknowledgement map, not a shared sequence.

### Post-pairing bootstrap

```text
joiner B                                      master A
   |                                             |
   |  /ghost/pair/devices/1.0.0                  |
   |  PAIR_HELLO / PAIR_ACK / PAIR_ACCEPT ...    |
   |<------------------------------------------->|
   |  save the device certificate                |
   |                                             |  refresh nodes: the joiner
   |                                             |  is now an active device
   |  REQUEST (device-signed)                    |
   |-------------------------------------------->|
   |                                             |  authorize the active device
   |                                             |  build GhostContactsSnapshot:
   |                                             |  contacts + GhostNodes
   |                                             |  sign with the account key
   |<----- SNAPSHOT (device + account signed) ---|
   |  verify, merge contacts, save nodes/certs   |
   |  store the snapshot-applied marker          |
   |  ACK contacts + ACK nodes                   |
   |-------------------------------------------->|
   |  restart is required                        |
```

The snapshot is the only full-state transfer. It includes deleted contacts and
the node list. There is no periodic `PULL`; the steady-state protocol never asks
for a snapshot.

### Local edit

```text
B: user edits Bob
B: one storage transaction:
     peer:<Bob>:* + peer:<Bob>:state {updated_at=T}
B -> A: PUSH [Bob@T]
B -> C: PUSH [Bob@T]
A: T > local? replace; ACK [Bob@T]
C: T > local? replace; ACK [Bob@T]
B: acked[A][Bob]=T, acked[C][Bob]=T
```

A `PUSH` batch contains up to 64 contacts. A device with local changes also
forwards the merged state to its connected peers, so a change can reach a device
through an intermediate node. Duplicate frames are harmless: merging an equal
or older state returns "unchanged" and the receiver only sends an ACK.

### Stale or out-of-order push

```text
A has Bob@100, C has Bob@200
A -> C: PUSH [Bob@100]
C: 100 < 200; do not replace
C -> A: PUSH [Bob@200]
C -> A: ACK [Bob@200]
A: replace with 200; acked[C][Bob]=200
```

Ordering is per contact, so a missing update for one contact cannot block an
update for another. An ACK reports the receiver's current `updated_at`; the
sender advances `acked[peer][contact]` to that value.

### Reconnect and missed pushes

```text
on connection:
A: for every contact where local.updated_at > acked[B][contact] -> PUSH
B: for every contact where local.updated_at > acked[A][contact] -> PUSH
```

Both sides gossip when a connection appears. A node with no `acked` entry for a
peer sends all its states once. Account nodes are added to the discovery dial
targets, and the scan runs every minute; this is connection maintenance, not a
periodic `PULL`. A lost `PUSH` is retried on the next change or connection, and
a stale sender receives the newer state back from the receiver.

### Delete

```text
B -> A/C: PUSH [Bob DELETE @T]
A/C: remove the contact projection
A/C: keep peer:<Bob>:state {operation=DELETE, updated_at=T, bot}
A/C: ACK [Bob@T]
A/C: queue an idempotent history/file purge
```

An older `UPDATE` with `updated_at < T` is ignored. Re-adding Bob is an
`UPDATE` with a newer timestamp. Purge is not part of the contact version: if it
is delayed or retried, the contact state stays consistent.

### Node topology

```text
A (master): LoadDevices -> GhostNodes {version, nodes[]}
A -> every active connected device:
    GhostNodesSync PUSH {version, nodes[]} (account-signed)
B: verify the account signature, save nodes and certs, prune removed account
   certs, ACK {version}
A: nodes_acked[B]=version
```

Only the master writes the topology. Pairing a device, or removing one with
`RemoveNode`, refreshes the node list and pushes it. On a reconnect the master
resends the current list when the peer's acknowledged version is behind. A
contact `PUSH` is accepted only from a node present in the active topology.
Presence is not persisted: a libp2p connection notifiee triggers gossip only for
active nodes.

### What each side expects

- `PUSH` — no reply on the same stream; an `ACK` is expected asynchronously.
- `ACK` — carries the receiver's current `updated_at`; it advances `acked`.
- `REQUEST` — a `SNAPSHOT` or `ERROR` arrives on a new stream.
- `SNAPSHOT` — the snapshot is account-signed; the frame is device-signed. At
  pairing the joiner may not know the master certificate yet, so the account
  signature is the bootstrap trust anchor.
- `ERROR` — the peer rejected the operation; it is logged and not retried on the
  same stream.
- No quorum, no periodic full sync, and no steady-state `PULL`.

## The host contract

The client is a web page, so the few things it cannot do by itself are the host's
job. The contract is this short:

- **`window.GhostAndroid.confirmExit()`** — the quit button in the header asks to
  leave through it. The Android app injects that object into its WebView
  (`addJavascriptInterface`); a browser has neither that object nor a desktop
  bridge, so the quit button is hidden there.
- **`window.GhostDesktop.quit()`** — when the node is started with a
  `DesktopAppController`, the page renders this bridge and the quit button asks
  it to call the controller's `Quit`. The desktop shell passes Wails' own
  `app.Quit`; a plain web client has no controller, so the object is absent and
  the quit button is hidden.
- **`window.GhostAndroid.share(title, text)`** — the Share button in the invite
  dialog asks the host to open the system chooser: a WebView has no Web Share
  API. A browser keeps `navigator.share`, and copies the link when it has none.
- **Relative URLs only** — the page is served by the node on its own loopback port
  and has to stay there: the Android app loads that page alone in its WebView and
  hands every other link to the system browser, so an absolute URL to the node
  would leave the app.
- **Nothing but the node's page in that WebView** — the bridge is injected into
  every frame, so a foreign document would run with it in reach. The app checks
  the parsed host and the node's port on every navigation; the core's part is the
  message sanitizer, which keeps frames, forms and non-standard schemes out of
  the page.
- **The screen is in the URL fragment** — `#roster`, `#logs`, `#settings`, or
  `#chat` for All Chats and `#chat/<peer>` for DM. The client owns it: it mirrors
  the mode and the peer there and restores them on load, so the host may remember
  the fragment and load the page with it to put the user back where they were.

## Chat scrolling

The chat follows new messages only while the user is already at the bottom. A
user who has scrolled up keeps the position; incoming messages are counted by
the `message-square` button, which jumps to the first unread one when tapped.
Messages that arrive while another screen is open are counted too. All Chats also
shows a per-peer unread badge in the roster and a total on the chat tab. A DM
opens only the history and live frames of its peer.

## TODO

Known gaps as they are found. The Android app keeps its own list in
[ghost-messenger-android](https://github.com/1buran/ghost-messenger-android).

- **Quick Reply has one recipient.** The `To:` badge targets one peer;
  multi-recipient send and groups are not implemented. Delivery status and
  unread counts are still tracked per DM peer.
- **The SSE stream does not replay what a client missed.** `/events` frames carry
  no `id:` and the handler keeps no history, so a client that reconnects after a
  gap silently loses the frames in between, and the UI log tab starts empty on
  every reload. Give the frames an `id:` and answer `Last-Event-ID` from a bounded
  ring buffer: the same buffer hands a fresh client the tail of the log, and a
  reconnect racing the previous connection — the single-client gate answers `409`
  while the old one is still closing — no longer loses what was sent in between.
  The roster is no longer at the mercy of this: the client asks for the list on
  load. The messages and the log tab still are.
- **The front end has integration tests but no unit tests or CI job.** Browser
  scenarios live in `integration_tests/scenarios` behind the `integration` build
  tag; they cover onboarding, sharing, contacts and messaging through the real
  handlers and built bundle. Still missing: unit tests for
  `static/src/modules/route.js` and `scroll.js` (pure functions), component tests
  for the Alpine model (which wants the factory moved out of `main.js` into a
  module of its own), and a CI job with a `static/.*` path filter.
