# P2P Messenger

[![CircleCI](https://dl.circleci.com/status-badge/img/gh/1buran/ghost-messenger/tree/main.svg?style=svg&circle-token=CCIPRJ_FSPgSxkkHkLhnnCEtxForZ_1e85a42fafd56984890c09f27dae2bbd5a914283)](https://dl.circleci.com/status-badge/redirect/gh/1buran/ghost-messenger/tree/main)
[![Coverage](https://img.shields.io/endpoint?url=https%3A%2F%2Fgist.githubusercontent.com%2F1buran%2Fe9f9868f91c063a811182e7183b307a0%2Fraw%2Fcoverage.json)](https://app.circleci.com/pipelines/github/1buran/ghost-messenger?branch=main)

# Build

Requirements:
- Go 1.27
- Tailwind CSS cli (and node) for the web client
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
cd protocol && protoc --go_out=. --go_opt=paths=source_relative message.proto file.proto device.proto device_control.proto pairing.proto sync_contacts.proto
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

## Chat modes

The client has two chat modes. They share one message screen and one composer;
the mode decides where the stream comes from and what the composer sends to.

- **IRC Mode** (`#chat`) — one global, IRC-like stream of every incoming and
  outgoing message. It starts **read-only**: there is no composer until a
  message name is clicked. That opens **Quick Reply**, which aims the next
  message at that peer without opening a DM. The `To:` badge can change the
  peer, open the DM, or be closed with `×` to return to read-only. The badge
  holds one recipient today; the same control can grow into multi-recipient
  send later.
- **DM (Direct Messaging)** (`#chat/<peer>`) — one conversation with one peer:
  the stored history of that peer and only its live message frames. The header
  names the peer; the `To:` badge is hidden because the recipient is fixed.

These are the shared terms for the code and issues: `IRC Mode` is not a room or
a group, `DM` is a direct conversation, `read-only` is IRC Mode without a
composer, and `Quick Reply` is the IRC Mode target badge, not a separate
conversation.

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
It produces a `ghost://add/<peerID>?v=1&name=<alias>` link and a QR code. The
link carries the full libp2p peer ID because a Ghost ID is a hash of it and
cannot be reversed; the alias is a label, not a verified identity. The link
carries no network addresses: the peer is found through the global room and the
DHT.

The share dialog also works for a saved contact, from the share button in its
roster row.

A client imports an invite with `POST /contact` (`link=<invite or peer ID>`).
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
  `#chat` for IRC Mode and `#chat/<peer>` for DM. The client owns it: it mirrors
  the mode and the peer there and restores them on load, so the host may remember
  the fragment and load the page with it to put the user back where they were.

## Chat scrolling

The chat follows new messages only while the user is already at the bottom. A
user who has scrolled up keeps the position; incoming messages are counted by
the `message-square` button, which jumps to the first unread one when tapped.
Messages that arrive while another screen is open are counted too. IRC Mode also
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
- **The front end has no tests.** Only the Go side is covered: `package.json`
  still has the stub `test` script, and CI filters on `*.go` alone, so a change
  under `static/` runs nothing at all. Three pieces, cheapest first: unit tests
  for `static/src/modules/route.js` (pure functions, Vitest with jsdom);
  component tests that mount the Alpine data on a DOM fixture, which wants the
  factory moved out of `main.js` into a module of its own so htmx and the SSE
  stream stay out of the tests; and one smoke test in a real headless browser
  against the built bundle, because `hashchange` and Back are exactly where jsdom
  and Chromium are known to part ways. The CI side is a `static/.*` path filter
  and a `npm ci && npm test` job.
