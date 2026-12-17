# Ghost Messenger

[![CircleCI](https://dl.circleci.com/status-badge/img/gh/1buran/ghost-messenger/tree/main.svg?style=svg&circle-token=CCIPRJ_FSPgSxkkHkLhnnCEtxForZ_1e85a42fafd56984890c09f27dae2bbd5a914283)](https://dl.circleci.com/status-badge/redirect/gh/1buran/ghost-messenger/tree/main)
[![Coverage](https://img.shields.io/endpoint?url=https%3A%2F%2Fgist.githubusercontent.com%2F1buran%2Fe9f9868f91c063a811182e7183b307a0%2Fraw%2Fcoverage.json)](https://app.circleci.com/pipelines/github/1buran/ghost-messenger?branch=main)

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
- **Contacts with context** — QR/link invites with explicit MEET consent and
  local tags for people, places and roles.
- **Cross-platform** — native Android and desktop clients share the same Go
  core and web client.

## Demo

A short walkthrough from onboarding and contacts to All Chats, message actions
and direct chats:

https://github.com/user-attachments/assets/76ad15d4-97fd-435b-bb74-51f56ad784d0

<table>
  <tr>
    <td align="center">
      <a href="https://i.imgur.com/p0vbTWe.png" title="All Chats feed">
        <img alt="All Chats feed" src="https://i.imgur.com/p0vbTWe.png" width="260" />
      </a>
      <br><sub>All Chats feed</sub>
    </td>
    <td align="center">
      <a href="https://i.imgur.com/j9uMUkA.png" title="Direct chat">
        <img alt="Direct chat" src="https://i.imgur.com/j9uMUkA.png" width="260" />
      </a>
      <br><sub>Direct chat</sub>
    </td>
    <td align="center">
      <a href="https://i.imgur.com/LLRzR9g.png" title="Connections">
        <img alt="Connections" src="https://i.imgur.com/LLRzR9g.png" width="260" />
      </a>
      <br><sub>Connections</sub>
    </td>
  </tr>
  <tr>
    <td align="center">
      <a href="https://i.imgur.com/NeTauAI.png" title="Share invite">
        <img alt="Share invite" src="https://i.imgur.com/NeTauAI.png" width="260" />
      </a>
      <br><sub>Share invite</sub>
    </td>
    <td align="center">
      <a href="https://i.imgur.com/gOTR432.png" title="Message actions">
        <img alt="Message actions" src="https://i.imgur.com/gOTR432.png" width="260" />
      </a>
      <br><sub>Message actions</sub>
    </td>
    <td align="center">
      <a href="https://i.imgur.com/CkqJFbs.png" title="Reactions">
        <img alt="Reactions" src="https://i.imgur.com/CkqJFbs.png" width="260" />
      </a>
      <br><sub>Reactions</sub>
    </td>
  </tr>
</table>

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
`type <selector> <text>`,
`value <selector> <var>`, `expect-prefix <$var> <prefix>`, `expect-reloaded`,
`expect-url <suffix>`, `expect-visible <selector>`,
`expect-absent <selector>`, `screenshot <name>`, `record-start <name>`,
`record-stop` and `wait <ms>`. `fill` pastes a value in one step; `type` presses
characters one by one, so it is visible in headed mode. Variables are expanded
as `$name` in `fill` and `type` arguments.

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
cd protocol && protoc --go_out=. --go_opt=paths=source_relative message.proto file.proto device.proto device_control.proto pair_devices.proto pair_contacts.proto sync_contacts.proto sync_nodes.proto sync_messages.proto sync_notice.proto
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
    -c:v libx264 -pix_fmt yuv420p -crf 24 -preset medium -movflags +faststart -an \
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
  (`addJavascriptInterface`), the web client has none, and the button is drawn
  disabled when the object is missing.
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
