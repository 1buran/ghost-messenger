# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

## [v0.49.1] - 2026-12-28

### Changed

- Log rows use the full width with left padding only, and log timestamps are
  dimmed to 60% opacity without extra right margin.

## [v0.49.0] - 2026-12-28

### Backward Incompatible Changes

- `AndroidMessageListener` is renamed to `AppMessageListener`, and the matching
  `sse.Bus` interface and setter are renamed to `AppMessageListener` and
  `SetAppMessageListener`.
- `StartNodeWithContext` takes an `AppMessageListener` and a
  `DesktopAppController`; the plain web client passes nil for both.

### Added

- Desktop hosts can pass a `DesktopAppController` to `StartNodeWithContext`:
  the page renders `window.GhostDesktop` and its quit button calls the
  controller's `Quit` through `POST /host/quit`. The same
  `AppMessageListener` hook announces incoming messages to Android and the
  desktop host; the quit button is hidden when no host bridge is present.

## [v0.48.0] - 2026-12-27

### Added

- Bot HTML messages can carry a declarative line chart: a `.bot-chart`
  container with a `data-chart` JSON payload is drawn by the web client as an
  interactive SVG chart with a legend, grid and tooltip on hover and tap. The
  renderer lives in the separate `sdk.js` bundle loaded with the page, validates
  the payload strictly and leaves the fallback text on invalid data; scripts and
  canvases stay forbidden in message HTML. The plot keeps horizontal side
  padding and compact axis labels that scale with the chat width, and the
  tooltip stays aligned inside the padded container.

## [v0.47.0] - 2026-12-27

### Added

- `GhostBotManifest.Access` marks admin-only bot commands with `PUBLIC` and
  `ADMIN` levels; the manifest validator rejects unknown levels, and the web
  client groups admin commands at the end of the bot menu under an
  `ADMIN COMMANDS` heading, in red with a `shield-cog-corner` icon and a
  red-tinted description.

## [v0.46.0] - 2026-12-27

### Backward Incompatible Changes

- `messages.Delete` takes no author argument anymore: any participant of a
  direct chat may delete any message of the conversation, while targets in
  another chat are ignored.

### Fixed

- Deleting any message of a direct chat now removes it on both sides: an
  incoming deletion queues the durable `DELETE` for the chat peer, every
  deletion replicates through the msglog to the account devices, and a target
  that has not arrived yet is tombstoned and materialized as a deleted
  placeholder when it arrives, without its content.

## [v0.45.3] - 2026-12-27

### Changed

- Inline chat images are sized in CSS: they keep their natural width up to
  75% of the chat column and shrink proportionally above that, without script
  measuring or refitting; images wider than three columns now cap at 75%
  instead of filling the column.

## [v0.45.2] - 2026-12-27

### Fixed

- Settings device rows put the revoke button on the device ID line in the
  top-right corner, and the copy button stays attached to the end of the ID
  when the ID wraps across lines.

## [v0.45.1] - 2026-12-27

### Fixed

- Web client icons keep their previous vertical spacing inside buttons,
  message controls and Settings device rows: the icon box uses block display
  instead of inline-block, so it no longer adds a line box around itself.

## [v0.45.0] - 2026-12-27

### Backward Incompatible Changes

- Bot HTML messages no longer render Lucide `data-lucide` icon placeholders;
  bots use the client's CSS icon classes such as
  `<i class="gi gi-terminal w-4 h-4"></i>` instead.

### Changed

- The web client renders its Lucide icons as generated CSS masks on short
  `gi-*` classes instead of scanning and replacing `data-lucide` placeholders
  at runtime; icon sizes, colors and thin 1.5px strokes stay the same.

### Fixed

- Sync log lines use paired `incoming request` and `outgoing response`
  wording: received pages and certificate deltas are logged as `incoming
  request` with `received`/`applied` counts, while served pages and
  certificates are logged as `outgoing response` with `sent` counts.

## [v0.44.1] - 2026-12-26

### Fixed

- Sync logs report the actual frame direction: received message pages and
  certificate deltas are incoming responses, while served pages and
  certificates are outgoing responses.

## [v0.44.0] - 2026-12-26

### Added

- Account devices sync contact device certificates over the additive
  `/ghost/sync/certs/1.0.0` delta stream: a requester sends SHA-256 fingerprints
  of its cached and waiting certificates and receives only missing ones.
  Certificates of contacts not synced yet wait locally and are promoted when
  the contact arrives; new active certificates trigger a message sync pass.

### Changed

- Sync logs share one format: `sync messages|certs|contacts|nodes` with explicit
  incoming/outgoing direction, `from=`/`to=` peer attributes and
  `sent`/`received`/`applied` counters; certificate sync uses the `certsync`
  component.

### Fixed

- Message history sync limits each response page by the sync frame size, so
  large inline images no longer block replication of later messages.

## [v0.43.2] - 2026-12-21

### Fixed

- Quick forward from All Chats keeps the attached message when the Quick Reply
  recipient changes and sends both the forward and its comment to the selected
  contact.

## [v0.43.1] - 2026-12-21

### Changed

- Updated the Go and web dependency stacks, including libp2p v0.55.0,
  libp2p-kad-dht v0.43.1, go-doh-resolver v0.6.0, blake3 v1.5.3, Vite v8.4.5,
  Tailwind CSS v4.3.5, Alpine.js v3.17.6, htmx v2.0.11 and lucide v1.94.0.

## [v0.43.0] - 2026-12-20

### Added

- Clicking log lines on the System Logs screen copies them to the clipboard as one
  newline-separated block and shows a green Copied confirmation that fades out
  after three seconds.
- Text messages support fenced code blocks opened by a `[lang]` line at column
  zero and closed by `[/]` (or running to the end of the message), highlighted
  with the same language set as
  [sugar-high](https://github.com/huozhi/sugar-high); the README documents the
  syntax, supported languages and limitations.

### Fixed

- Pending MEET requests and accepts are retried in the background with a
  per-peer backoff from 30 seconds to 15 minutes instead of looking the peer up
  in the DHT every 15 seconds until the request TTL expires.

## [v0.42.1] - 2026-12-20

### Fixed

- Message history sync ignores connections from unknown peers instead of
  queueing a pass for every libp2p connection, so a burst of DHT peer
  connections no longer fills the trigger queue and logs warnings.
- Discovery keeps direct local-network addresses already learned from a peer
  when the DHT provider record carries only relay or public addresses, so a
  contact with a configured relay is still reachable directly on the same LAN.

## [v0.42.0] - 2026-12-20

### Added

- The reaction palette includes the 🚀 rocket in the Event group.
- The log screen keeps the scroll position while the user reads earlier
  records: new logs are counted on a button at the bottom, which jumps to
  the newest one.

### Changed

- The log screen is titled System Logs instead of System Console, and the
  network section in Settings is called Network Options.
- The default quick reaction row uses 🚀 instead of 💩; the pile of poo
  remains available in the full reaction palette.
- The demo recording captures the 430×860 layout at 2× resolution (860×1720),
  and `xc gh-upload-demo` encodes the MP4 at CRF 18 with the slow preset; the
  README demo clip and screenshots are refreshed.

### Fixed

- DHT announcements no longer include localhost addresses, and discovery dials
  only filtered addresses from the current scan before reconnecting to failed
  contacts with backoff from 2 to 15 minutes.

## [v0.41.0] - 2026-12-18

### Added

- Settings shows a copy button next to each paired device peer ID; the
  confirmation fades out after a few seconds.

### Changed

- Settings → Network checkboxes use the violet-400 fill with a black ✓, and the
  hint explains that the listen port range is used regardless of NATPortMap.
- Startup network logs use the ⣾ prefix and group configured relay addresses in
  one record.

## [v0.40.0] - 2026-12-18

### Added

- Network settings are persisted as one `settings:network` JSON record and
  editable in Settings → Network: IPv6 Enabled, NATPortMap (UPnP/NAT-PMP), a
  listen port range given as start port and port count with a computed end, and
  optional static relay multiaddrs grouped by relay peer ID. Defaults are IPv6
  off, NATPortMap on, ports 4000–4099 and no relay; changes apply after restart.
- Static relay support with static AutoRelay, circuit relay transport, forced
  private reachability and automatic DCUtR hole punching over relayed
  connections. Startup logs count unique relay peer IDs and all their dial
  addresses, list each address, and report whether a relay reservation is
  acquired, not established within 20 seconds, or lost.
- The README documents connectivity stages (LAN, direct internet, relay and
  hole punching, relay-only networks), Settings → Network options and the
  separate self-hosted relay repository.

### Changed

- The node selects one free TCP/UDP port from the configured range and uses it
  for wildcard and explicit interface listeners, keeping advertised addresses
  and NAT port mappings on a stable port instead of independent ephemeral
  ports.
- The Settings → Network form provides compact port range inputs with step
  arrows and a relay address editor with a fully wrapping address list.

### Fixed

- Peer connections filter out loopback, unspecified, link-local and private
  addresses outside the local networks before dialling, while keeping
  loopback-only sets for nodes on the same machine; this prevents noisy failed
  dials to stale or unreachable addresses.

## [v0.39.1] - 2026-12-18

### Added

- The node requests UPnP/NAT-PMP port mappings and advertises explicit IPv6
  listen addresses, improving direct connectivity for peers behind NAT and on
  IPv6 networks.

### Changed

- The README lists download clients as a bullet list: Android APK and F-Droid
  repository with its QR code and fingerprint, stable-named latest desktop
  assets and local web client build instructions.

### Fixed

- Peer connections and MEET delivery try known peerstore addresses before
  falling back to DHT peer lookup instead of failing with `routing: not found`;
  room discovery caches announced addresses, and failed connections log the
  underlying dial error.

## [v0.39.0] - 2026-12-17

### Added

- Demo recording flow (`demo/demo.flow`) recorded by `xc demo` into
  `demo/output/demo.webm` and screenshots: onboarding, invite sharing, contacts
  with local tags, All Chats quick replies, message edits and deletions,
  reactions and direct chats; `xc imgur` publishes the reviewed screenshots and
  updates the README links.
- Browser integration scenarios can record demo clips and screenshots, and now
  drive the real core services over an in-memory transport instead of fakes.
- `xc gh-upload-demo` converts the recorded demo clip to MP4, uploads it as a
  GitHub user attachment and updates its link in the README Demo section.

### Changed

- The global chat view is now called All Chats everywhere; the README explains
  that it is the local unified feed of the account's direct conversations, not a
  group chat or broadcast.
- Integration scenarios support four accounts with aliases and the `screenshot`,
  `record-start`, `record-stop` and `wait` commands.
- The README leads with a Ghost Messenger overview and feature highlights,
  links the direct Android APK, the public F-Droid repository with its
  fingerprint and the latest Linux and Windows desktop binaries, embeds the demo
  video through GitHub user attachments and shows six screenshots in a linked
  2x3 thumbnail grid; `xc imgur` updates the new markup.

## [v0.38.0] - 2026-12-15

### Added

- Bot HTML command buttons support `success`, `danger` and `neutral` accent
  variants in addition to the default bot accent.

### Changed

- Bot HTML command buttons use a quieter resting style and restore the full
  bot accent on hover.

## [v0.37.0] - 2026-12-15

### Added

- Bot HTML messages can carry quick-command buttons: the sanitizer allows
  `button` elements with `type="button"`, `class="bot-button"` and a slash
  command value, the web client renders them in the bot style and sends the
  command as a typed bot command on click, the same way the bot menu does.

## [v0.36.0] - 2026-12-15

### Added

- The bot command menu filters commands by the typed prefix, supports
  Up/Down selection with Enter to choose the highlighted item, and opens
  automatically only for a bot whose manifest is not stored yet, suggesting
  `/start`.

### Changed

- The bot command menu scrolls without a visible scrollbar.
- Startup logs list stream protocols as separate lines with a shorter timezone
  line, and migrations already applied are reported as done.

### Fixed

- A direct bot chat no longer opens the command menu when a manifest is
  stored: the panel is hidden inside a stable wrapper that htmx attribute
  settling does not strip. Mouse and keyboard share one highlighted item.
- A lone `/` is no longer sent as a bot command: the send button stays
  inactive and the server ignores the empty command.

## [v0.35.1] - 2026-12-14

### Fixed

- Creating a new account from onboarding now reloads the page onto Connections
  instead of leaving the onboarding overlay on screen with a disabled button.

## [v0.35.0] - 2026-12-14

### Backward Incompatible Changes

- Version 1 invite links (`ghost://add/<peerID>?v=1`) and bare peer IDs are no
  longer generated or accepted; invites always use the v2 account form with the
  account ID, account key and node.
- Incoming messages require a device certificate: the legacy v1 envelope
  verification path and its helper API are removed.
- The legacy `MEET = 1` message type is reserved; only the explicit `MEET_*`
  types are accepted and dispatched.

### Fixed

- Sharing a saved bot or any contact whose node derives the account ID now
  returns the v2 account invite instead of a v1 node link. The Add contact field
  accepts invite links only.

## [v0.34.0] - 2026-12-14

### Backward Incompatible Changes

- Bot protocol `2.0.0`: the legacy `SPEC` message and base64 manifest are
  removed; bots use typed `BOT` frames on `/ghost/bot/2.0.0`.

### Added

- Typed bot protocol: `GhostBot` frames and manifests share `GhostBot.Type`
  (`CUSTOM`, `START`, `STOP`, `SUBSCRIBE`, `UNSUBSCRIBE`, `SUBSCRIPTIONS`,
  `HELP`, `UPDATE`, `MANIFEST`). `POST /send-bot` sends slash commands and
  ordinary text; `POST /send` stays text-only.
- The bot menu renders server-side from the stored manifest, loads for a
  direct bot chat and updates over the `Spec` SSE event. Bot contacts are
  detected from the advertised protocol in the local peerstore and presence
  scans.
- Pending `MEET_ACCEPT` answers are stored and retried while the requester is
  offline.

### Changed

- Bot manifests are stored and replicated as marshaled protobuf instead of
  base64 text.

### Removed

- Legacy base64 bot specification validation and the `SPEC` message type.

### Fixed

- `MEET_ACK`, `MEET_ACCEPT`, `MEET_DECLINE` and mutual requests match the
  outgoing request by node as well as by account ID, so v2 peers complete the
  handshake and appear in the roster.
- A peer with a pending outgoing MEET can deliver its answer, device list and
  messages before the contact is saved instead of being dropped as unknown.

## [v0.33.0] - 2026-12-13

### Added

- Startup logs list every stream protocol with a human-readable name and its
  version.

### Changed

- A new account lands on Connections after onboarding instead of the boot
  console, so the name can be set right away.
- The Connections name field is now one row with an `I AM` prefix on a
  contact-like background; the hint is shorter, and Settings and Connections
  share the same top spacing under the navigation bar.
- Hints, empty states and inactive tabs use a shared readable `violet-400`
  color; device names and certificate dates use the same muted monospace style.

### Fixed

- The log screen's top fade no longer hides the first lines on mobile.

## [v0.32.2] - 2026-12-13

### Fixed

- Bot command manifests now replicate as part of the contact state, so a bot
  contact synced to another account device keeps its command menu instead of
  showing only `/start`.

## [v0.32.1] - 2026-12-13

### Added

- Visible progress logs for device certificate exchange, account device-list
  delivery, contact gossip and snapshots, nodes sync and served msglog pages,
  including counts and versions.

## [v0.32.0] - 2026-12-13

### Added

- Message history replication over an append-only msglog. Every published
  message gets a signed per-device origin stream; account devices and direct-chat
  peers exchange `seen`/`have` progress over `/ghost/sync/messages/1.0.0` and
  pull missing pages when a peer comes online. Imported events are applied to the
  local projection without unread markers, while the UI keeps using the contact
  ID.
- Delivery status replication: `ACK` and `EDIT_ACK` are signed loggable events,
  so delivered/edited status converges across the account's devices.
- History change notices over `/ghost/sync/notify/1.0.0`. Notices are durable
  and coalesced per device and canonical chat, and pull only the changed chat;
  presence remains the fallback for offline devices.
- Account device lists are broadcast once to existing contacts and sent to every
  newly accepted contact, so direct-chat history can be pulled in both
  directions without waiting for a first message from each device.
- Open chats apply `/history/updates`: new rows append in place and visible rows
  are patched out of band for replicated ACK, EDIT, DELETE and REACTION changes.
- A paired secondary drains the full message history before the first UI reload;
  onboarding reports the number of imported events while it waits, and the final
  restart screen reports `Message history synced`.
- The pairing contact snapshot carries cached contact device certificates, so a
  new device can verify history events from contact devices before they
  reconnect.
- `GHOST_DEBUG_LOG=1` writes an optional debug file named by device Peer ID;
  it contains application logs and raw SSE frames.
- Pairing onboarding shows a sequential timeline for pairing, contacts, device
  certificates, message history and restart, with short pauses between stages.
- The account master can revoke another account device from Settings. Revocation
  deletes and permanently blocks the certificate, broadcasts the new signed
  device list to contacts, and durably asks every account device to block it;
  the revoked device erases its local data and renders a terminal screen.

### Changed

- The onboarding restart screen keeps the completed pairing timeline and the
  Ghost Messenger heading, and shows the manual restart instruction instead of
  a separate message-history status.
- Once pairing starts, the onboarding welcome block hides the QR code, link and
  generate button so the stage timeline becomes the only visible progress UI.
- Onboarding stages stay visible for one second each, the completed timeline
  stays for 1.5 seconds, and the restart instruction has normal card spacing.
- Message projection keys and history cursors now use UUIDv7 message ids;
  protocol, control and FILE ids are UUIDv7 too. `Message.Timestamp` was
  removed: display time and day grouping come from the signed payload.
- Reaction and edit state resolve changes by the UUIDv7 event id. Queue TTL is
  derived from the message id, and DELETE keeps a permanent tombstone.
- Device certificates now live under `device:certs:`; a startup migration moves
  existing `device:<peer>` certificates without requiring account regeneration.

### Fixed

- Duplicate chat rows with the same message id are removed after history swaps,
  keeping FILE events from appearing multiple times.
- A file stream is accepted from any verified device of a contact account,
  not only from its primary peer, so secondary devices can finish large file
  transfers.
- Msg sync skips events from revoked devices instead of aborting the whole
  page. Blocked origins advance their seen cursor without being applied, so
  later valid messages import and unusable history is not fetched forever.
- Synced edit ACKs resolve the target through a persisted edit-control map, so
  other account devices re-light the delivery check after an edit instead of
  leaving it cleared forever.
- Synced EDIT, DELETE, REACTION and ACK events now update an already-open chat
  on other account devices with the same OOB SSE frames as direct transport;
  new messages still use the history-append path.
- Editing a queued message rebuilds its local msglog event when the payload
  changed, so the next delivery sends the latest text without allocating a new
  origin sequence.
- History and history-update fragments are returned with `Cache-Control:
  no-store`, so a tab switch cannot render a stale edit or reaction.
- Pairing bootstrap uses the peer and account from the verified contact
  snapshot, so the first history pull runs before the restart with the joined
  account rather than the temporary pre-pairing identity.
- Synced edits and deletes of incoming messages no longer stop history import:
  a local-only change that needs no control frame is treated as applied.
- A newly paired secondary receives the account alias in the contact snapshot,
  and the local account is no longer exposed as a contact.
- An incremental history append that breaks UUIDv7 row order reloads the open
  view, so files and older rows stay in chronological order.
- A message delivered by both the offline queue and msglog sync is rendered
  once: duplicate live frames and already-visible history rows are ignored.
- A projection failure no longer advances the sync `seen` cursor, so the event
  is retried instead of being lost.
- Synced own messages no longer enter the outgoing queue, and stale queue
  entries whose msglog event belongs to another device are dropped instead of
  being re-sent with a foreign signature.
- A sync provider requests a missing device certificate on demand, closing the
  authorization race while a device list is still being delivered.
- Self-chats are rejected by canonical chat IDs and skipped during sync, so they
  cannot produce unauthorized requests or invalid notices.
- Direct messages now try every known node of the recipient account instead of
  staying postponed for one offline contact node. The node list is cached for
  24 hours and invalidated when device certificates, account keys or contact
  routing change.
- Editing a message in the desktop client now focuses the textarea and keeps the
  whole editor above the composer on WebKitGTK.

### Security

- Synced msglog events are verified against the origin device certificate and
  signed payload. A direct-chat provider serves only chats where the local
  account participates and only to a device of one of the two chat accounts.
- A revoke frame is accepted only when signed with the account key and delivered
  by the master peer; revoked peer IDs remain blocked against TOFU re-import.

## [v0.31.0] - 2026-12-05

### Backward Incompatible Changes

- Account-device pairing moved from `/ghost/pair/1.0.0` to
  `/ghost/pair/devices/1.0.0`; steady-state contact sync moved to
  `/ghost/sync/contacts/2.0.0`. The post-pairing bootstrap and master-owned node
  topology use `/ghost/pair/contacts/1.0.0` and `/ghost/sync/nodes/1.0.0`.
  Older builds cannot pair with or join sync from this core; upgrade every
  device before testing multi-device flows.

### Added

- Steady-state contact replication between active account devices. A device
  keeps the newest `updated_at` per contact and exchanges signed `PUSH`/`ACK`
  frames on local changes and on connection, so aliases, tags, bot flags and
  deletions converge without a central server. Deleted contacts keep a deletion
  state, and an older update cannot revive them. Batches are capped at 64
  contacts, and each peer has its own acknowledgement watermark.
- Master-owned account node topology over `/ghost/sync/nodes/1.0.0`: the master
  publishes an account-signed, monotonically versioned node list; devices verify
  it, save certificates, prune removed nodes and acknowledge the version.
- Account device presence in Settings: online devices use the same green status
  icon as online contacts, while offline devices stay red.
- Version 2 account invites: a linked device shares the account ID, pinned
  account key and its own reachable node, and adding a contact accepts both
  invite versions.

### Changed

- The roster stores a replicated state per contact (`peer:<id>:state`) next to
  the existing contact projection. Existing saved contacts get a state on
  startup, so they join replication without a database migration.
- Contact edits, alias changes, tags and deletion go through one state write and
  publish the merged state to the other account devices. Local file and history
  purge stays idempotent.
- The contact sync service moved to `node/syncer/contactsync`, with replicated
  storage adapters in `node/syncer/state`. Pairing, contacts bootstrap and node
  sync now use separate protobuf frames and stream IDs.
- Discovery treats account nodes as dial targets in addition to saved contacts;
  nodes are dialed by the regular scan instead of a separate permanent
  connection loop.

### Fixed

- ACKs for messages, edits, file descriptors and device lists go to the
  transport peer that delivered the frame, not to the contact's stored node.
  This stops retries to an offline node and keeps the delivery checkmark bound
  to the device that actually sent the message.
- Failed best-effort ACKs no longer publish chat alerts; the missing ACK alone
  leaves the delivery checkmark inactive.
- Pairing refreshes the account node list before the joiner requests contacts,
  so the new device is active and authorized for its own bootstrap.

### Security

- Contact and node frames are signed, and bootstrap snapshots remain
  account-signed. A device accepts contact pushes only from a node in the
  master-owned topology and prunes certificates removed from it.

## [v0.30.0] - 2026-12-02

### Added

- Contact sync between account devices: after pairing, the joining device
  pulls the account roster from the master over `/ghost/sync/contacts/1.0.0`.
  The snapshot is signed with the account key and carries every contact's
  alias, last known node, account key, bot flag and tags; the joiner verifies
  it, applies it and stores the version durably. Chat history and files are
  not synced yet.
- The startup gate shows "Syncing contacts" until the snapshot is applied,
  then asks for a restart: Android offers a restart button, desktop and web
  ask to quit and start the messenger again.
- After a device is paired, the account master sends saved contacts a signed
  account device list as a durable `DEVICE_LIST` control message. The list is
  retried while a contact is offline, acknowledged after the certificates are
  verified and stored, and never appears in chat history.

### Fixed

- Pairing links no longer carry loopback or duplicate endpoints, and the
  onboarding QR is rendered larger, so a phone camera can scan it reliably.

## [v0.29.0] - 2026-11-30

### Added

- Device identity: an account key issues a `GhostDeviceCert` that authorizes a
  separate device key to act for the account. Certificates are fetched on demand
  over `/ghost/device/1.0.0`; a bounded pending buffer holds cert-less messages
  until the certificate arrives, including a late unsolicited `DEVICE_CERT`.
- `storage/devices` persists verified device certificates, and contacts pin the
  account public key independently of the transport peer key.
- Device pairing: a joining device shows a one-time
  `ghost://pair/device/...` link; the master approves it from Settings, and the
  short one-frame `/ghost/pair/1.0.0` exchange issues and stores the device
  certificate.
- First-launch onboarding: create a new account or join an existing one. A
  joined device restarts under the paired account.
- The `#pair/<encoded link>` deep link opens Settings with the pairing link
  filled in; the form is not submitted automatically.
- Settings shows the account devices. The master sees every attached device
  with its name, PeerID, platform icon and issue date; a secondary sees only
  the master. The list refreshes when pairing completes.

### Changed

- Incoming chat messages accept either the legacy v1 transport-key signature or
  a verified device certificate. Legacy v1 contacts keep their existing Ghost
  IDs and Peer IDs without a database migration.
- `contacts.Add` takes the account ID and the contact node explicitly, so a
  contact is no longer derived only from the transport peer ID.
- Existing installations without a device certificate keep their key and
  contacts, issue a self-signed certificate for the same device key, and remain
  account masters without onboarding.
- Device certificates carry a signed `desktop` display hint, passed from the
  joining device in its pairing link, so the roster distinguishes desktop and
  mobile clients. Certificates issued before the field still verify.
- Pairing sends no master certificate: each side stores only its own mandate,
  and the account public key remains the trust anchor.
- Settings orders actions by frequency: add contact, pair device, account
  devices, quick reactions. The action buttons share one fixed size, and both
  inputs use native required validation.

### Fixed

- Malformed or empty pairing links are rejected before a session is created.
  Add-contact and pairing failures share the same transient status line, which
  clears itself instead of lingering on the page.

### Security

- `SECURITY.md` documents the device certificate and pairing model, its
  guarantees and the remaining limits: no revocation yet, and the account key
  stays the root of trust. The signed `desktop` field is public display metadata.

## [v0.28.0] - 2026-11-22

### Added

- Chat history renders a day separator between local calendar days, in the
  global feed and direct chats. More pagination keeps the separator at the
  page boundary.

### Changed

- Message editing opens one shared inline editor below the edited row instead
  of a dialog. The row keeps its timestamp, name and delivery state; the editor
  grows with the draft and follows the chat scroll.

## [v0.27.1] - 2026-11-20

### Changed

- Native audio and video controls share the dark scheme, and the video frame
  keeps a black background inside the message card.

### Fixed

- A video the browser cannot decode, such as HEVC from a phone, no longer sits
  as a black square: the player is replaced with a codec note and a link to
  download the file for VLC or MPV. Audio that cannot play gets the same
  fallback.

## [v0.27.0] - 2026-11-20

### Added

- Resumable file transfer core for the Go library: the `FILE` message, the
  `GhostFileTransfer` descriptor and a `/ghost/file/1.0.0` stream with chunked
  upload, per-chunk ACKs, a sliding window, an optional whole-file SHA-256 and
  resume from a persisted cursor.
- File transfer in the web client: the browser streams the selected `File` to
  `PUT /send-file/body` in slices, so the Go node never holds the whole body in
  memory; progress and the ready download are published over SSE. Incoming
  files are stored under `<storage>/files/<id>` and resume from a Badger cursor.
- FILE rows show MIME or extension icons, size, upload progress and a ready
  download link.
- Completed incoming audio and video files play in the browser's native player;
  only `audio/*` and `video/*` are served inline, while other files stay
  downloads.
- `SECURITY.md` documents the message and file transfer threat model.

### Changed

- The outgoing queue checks that the transport reports the peer as connected
  before writing; an offline message stays `queued` and is drained when the
  peer appears.
- Removing a contact deletes the files it transferred.
- The FILE progress bar fades out and collapses after completion on both sides;
  native media controls own seeking, and ready files no longer keep a transfer
  bar. Native audio controls follow the dark scheme and the app accent.

### Fixed

- Incoming `FILE` descriptors are stored and acknowledged: the receiver and the
  body handler resolve the short Ghost ID to the libp2p peer ID instead of
  decoding it as one.
- FILE stubs whose body never started are marked `failed` on startup instead of
  being retried forever.

## [v0.26.0] - 2026-11-17

### Changed

- The top navigation adapts to narrow screens: roster and messages stay
  visible, while logs, settings and quit move into a `chevrons-right` menu.
  When search is open on a narrow screen, the form takes the whole top bar.

## [v0.25.0] - 2026-11-17

### Added

- Message search: an inline search in the chat header finds literal,
  case-insensitive text in the open conversation or, in All Chats, in all
  stored messages. More pages older matches, and a click opens the history
  around the found message.

### Fixed

- Incoming HTML messages render the reactions on the header line, so the
  payload takes the full width instead of shrinking to make room for them.

## [v0.24.1] - 2026-11-16

### Changed

- Quote and forward blocks use a 1px rail set 2px from the edge, and the
  forward header aligns with the rail; the quote text sits closer to it.

## [v0.24.0] - 2026-11-16

### Added

- Message quoting: the quote action copies the visible message into the composer
  with a `> ` prefix on every line, and the renderer turns the leading block into
  a quote with a left rail. The quote keeps the existing draft and places the
  caret after the quote when the draft is empty, or at the end of the draft.
- Quick forward: a message menu action attaches the source above the composer
  and sends a regular forward back to its conversation, followed by the composer
  text as a separate comment. The forward copies the content, so both survive
  deletion of the original.

### Changed

- Forwarded messages use a compact orange header and an orange left rail; the
  forwarded body keeps the message color and matches the manual quote size.

## [v0.23.0] - 2026-11-16

### Added

- Message editing: an author can replace the payload of an own message. The
  edit is stored locally, delivered through the durable queue and marked with a
  pencil; `EDIT` and `EDIT_ACK` carry the control and its confirmation.

### Changed

- The right side of a message row is one ordered strip: reactions, the
  deleted/edit marker and the delivery flag. The flag keeps the right edge, the
  marker sits next to it, and incoming edited rows align the marker with the
  peer's delivery column.
- Deleted rows show the canonical `This message was deleted` text in smaller
  orange type with an `X` marker sized like the delivery flag; the redacted
  pencil marker keeps its smaller size.

### Fixed

- Reactions now use the durable outgoing queue, so a reaction set or removed
  while the peer is offline is delivered when it appears online. Both control
  types are filtered from the history and released by the generic ACK.

## [v0.22.0] - 2026-11-13

### Backward Incompatible Changes

- `chat.Notifier` now includes `NotifyDeleted`; custom notifier implementations
  must handle the deleted message row.

### Added

- Message deletion: the author can delete a message for both sides, or remove any
  message locally; the payload and reactions are wiped and replaced with a
  `message deleted` placeholder. A `DELETE` control message uses the durable
  outgoing queue, while a message that never left the queue is removed without
  network traffic. Deleting asks for confirmation first.
- `DELETE` protocol message and `Deleted` message status.
- SSE `Delete` frame carrying an out-of-band rendered row for the live chat.

### Changed

- The chat layout is split into reusable partials for the message menu, deletion
  dialog, emoji pickers and forward dialog.

### Fixed

- The direct-chat header now follows the contact's presence: `Presence` frames
  update the open peer straight from the frame, so the online indicator no
  longer stays stuck on the previous state.

### Security

- A received `DELETE` is applied only when its sender is the original message
  author; mismatched and unknown targets are ignored.

## [v0.21.0] - 2026-11-11

### Backward Incompatible Changes

- `chat.Repository` now requires `Saved(id types.GhostID) bool`; custom
  implementations must report whether the target is a saved contact.
- `messages.MessagesQueued` now carries `[]SavedMessage` with the peer of each
  message instead of a flat ID list, so a forward batch can be drained per
  peer.
- `/send` and `/set-alias` are POST-only, and the other mutating endpoints
  accept only their documented HTTP methods.

### Added

- Durable outgoing queue: a message to an offline peer is stored, retried up
  to three times with a short backoff, and then parked until the peer appears
  online. Presence drains all parked messages for that peer, so an offline
  recipient no longer causes endless dial attempts.
- Delivery state machine `Queued → Sending → WaitForAck → Delivered`, with
  `Sending` and `WaitForAck` timeouts, startup recovery and a 15-day TTL;
  expired messages are marked `Failed` and removed from the queue.
- ACK handling verifies the sender, marks the message delivered and removes
  its queue entry; permanent send errors fail the message immediately.

### Changed

- The periodic queue sweep now only expires messages and requeues stale
  `Sending`/`WaitForAck` states; ordinary `Queued` messages wait for a
  presence event instead of being dialed every minute.
- Delivery logs are concise by default; the full transport error, including
  every libp2p dial address, is emitted only at debug level.

### Fixed

- A message is no longer left `Sending` after a restart or a stalled send; it
  returns to the queue and is retried.
- Send failures for an offline saved contact no longer produce a chat alert;
  the message is postponed instead.

### Security

- Outgoing targets are validated in the HTTP handlers and in the chat service:
  messages and reactions for Ghost IDs that are not saved contacts are
  rejected.
- The local HTTP server accepts only the loopback hosts it listens on, and
  state-changing requests must be same-origin.
- The `/events` SSE stream no longer sends `Access-Control-Allow-Origin: *`.

## [v0.20.0] - 2026-11-09

### Added

- Message reactions: one reaction per participant, chosen from the full emoji
  palette or eight configurable quick reactions. Reactions are stored as state
  on the target message, survive restarts and are delivered live; tapping an
  existing chip sets or removes the user's own reaction. Only the peer's
  messages can be reacted to.
- Settings: the quick reaction row can be replaced slot by slot, with defaults
  seeded on first start.
- Protocol: `REACTION` and `REACTION_DELETE` message types, plus the `React`
  and `ReactDel` SSE frames for live reaction updates.

## [v0.19.1] - 2026-11-07

### Fixed

- Android: the node advertises a LAN address in addition to loopback. Explicit
  listen addresses are built from the UDP-dial probe that discovery already
  uses, so peers can find and dial the node over Wi-Fi.

## [v0.19.0] - 2026-11-07

### Added

- Contact tags: add and remove short tags from the contact menu, edit them in a
  dialog without leaving it, and see them in the contact row. Tags are trimmed,
  limited to 32 characters and sanitized with the strict HTML policy before
  storage.
- Android invites open the system share chooser through the
  `GhostAndroid.share(title, text)` host call. A browser keeps
  `navigator.share` and copies the link when the API is absent.

## [v0.18.1] - 2026-11-07

### Fixed

- DHT bootstrap resolves `dnsaddr` records through IP-based DoH endpoints
  (Cloudflare, Google, Quad9) before the system resolver, so it follows DNS
  updates on networks that block the system DNS.
- DHT bootstrap also dials explicit IPNI IPv4 TCP/QUIC and WSS-with-SNI
  addresses as a last-resort fallback when DNS is unavailable.

## [v0.18.0] - 2026-11-06

### Backward Incompatible Changes

- MEET uses explicit `MEET_REQUEST`, `MEET_ACCEPT`, `MEET_DECLINE`,
  `MEET_UPDATE` and `MEET_ACK` messages; `MEET = 1` stays only as the legacy
  alias. A client that does not understand the new types cannot complete a
  mixed-version handshake.
- SSE `MeetRequest` is renamed to `PromptMeet`, and the monolithic `Roster`
  event is replaced by `Presence` (one contact row) and `Nearby` (the full
  list). Clients must listen to the new events.
- The node dials only saved contacts. Strangers are shown in NEARBY, and MEET
  resolves the peer through the DHT only when the user asks for it.

### Added

- Contact removal: `DELETE /contact?id=<ghostID>` deletes a plain contact with
  its conversation and bot spec. A bot is staged under `rmbot:<ghostID>` and is
  deleted by the sweeper after it answers `/stop` with `UNSUBSCRIBE`.
- MEET handshake: requests live in `meet:in:` and `meet:out:` with a 7-day TTL;
  `POST /meet`, `POST /meet/accept` and `POST /meet/decline` implement the local
  actions. The outgoing request is delivered in the background and the peer
  confirms receipt with `MEET_ACK`; accept, decline or the TTL remove it.
  Importing an invite saves the contact and sends `MEET_REQUEST`.
- The CONNECTIONS screen: CONTACTS is the contact list with the actions menu;
  NEARBY lists peers outside contacts and offers a single MEET action.
- PENDING MEETS: `GET /roster/pending` lists every unanswered incoming request
  from `meet:in`; accept and decline work from the list. The panel refreshes on a
  new MEET, after an answer and when the tab is opened.

### Changed

- Contacts are only peers imported from an invite or accepted through MEET;
  presence no longer writes a peer record. The `peer:` repository is the contact
  store, and NEARBY is an in-memory window capped at 20 peers.
- CONTACTS is rendered cold from storage and updated pointwise with `Presence`;
  NEARBY is re-rendered from discovery scans and re-filtered after a contact
  change, so an accepted contact leaves it immediately.
- Discovery separates scanning from dialing: `Scan` returns contacts and NEARBY,
  the loop publishes NEARBY first and dials contacts sequentially, and only a
  changed sorted peer set is published.
- Conversation data from peers outside contacts is dropped before storage and
  ACK; the MEET control messages, SPEC and ACK are still accepted. An accept or
  decline must match an outgoing request, and an update applies only to a saved
  contact.
- MEET delivery uses a hot queue for clicks and a cold queue refilled by a
  periodic scan of stored requests; `MEET_ACK` marks a request delivered so the
  cold scan does not resend it. Both workers stop with the node context.
- UI: the CONNECTIONS title, violet NEARBY aliases, a MEET confirmation that
  auto-dismisses or can be closed, a closable incoming MEET prompt, and DECLINE
  instead of CANCEL.
- CONNECTIONS is split into CONTACTS, NEARBY and PENDING MEETS tabs. The name
  block and tabs stay fixed while each panel scrolls independently; CONTACTS and
  NEARBY stay mounted for live SSE updates.

### Fixed

- DHT bootstrap also tries the IPNI mirrors of the public peers, so a block of
  `bootstrap.libp2p.io` or its old addresses does not prevent the node from
  joining the DHT; bootstrap logs now include the dialed address.
- Accepting a MEET re-filters NEARBY at once.
- Multiline SSE frames prefix every line with `data:`, so `Presence` rows are
  delivered whole.
- Bot specs are rendered as base64 text in `data-spec`, so the client can decode
  them.
- Messages from a removed contact are no longer stored or acknowledged, which
  removes hidden conversations and `wrong destination address` alerts.

## [v0.17.0] - 2026-10-27

### Added

- Roster rows open an actions menu (ellipsis) with Share, Tag and Remove. Tag
  and Remove lead to `/contact` for now; their update and delete requests will
  follow.

### Changed

- The roster uses the same horizontal padding as Settings.
- The nickname field is more compact, carries a heading above it and has a
  Save / Broadcast new name button; Enter still saves as before.
- The roster scrolls with the same thin neon scrollbar as the chat and logs.

## [v0.16.0] - 2026-10-27

### Added

- Identity sharing in Settings: the current name and Ghost ID, a share action
  that produces a `ghost://add/<peerID>?v=1&name=<alias>` link and a QR code,
  and the same action for a saved contact from its roster row.
- Adding a contact by pasting an invite link or a Peer ID (`POST /contact`).
  The web client also accepts the `#add/<encoded link>` fragment, so the Android
  app can hand over a scanned or clicked invite without a new bridge method.
- `GET /share` returns the invite link as plain text and `GET /share/qr` returns
  its PNG QR code; with `?id=<ghostID>` they share a saved contact instead of the
  local identity. The QR is built by the node itself, so sharing works offline.

### Fixed

- The settings and roster name fields render the current alias instead of the
  one captured when the node started.

## [v0.15.0] - 2026-10-27

### Backward Incompatible Changes

- The new `FORWARD` message type is not understood by older clients: they skip
  it, do not store or acknowledge it, and do not render it.

### Added

- Message forwarding: select stored messages, pick one or more contacts, and
  send every recipient a copy. The copy keeps the original HTML layout or
  image, shows a `Forwarded from <alias> · <time>` header, and gets a new
  message ID, so delivery status and ACKs stay per recipient.
- Forwarding a forwarded message flattens it: the original source note and
  content are kept instead of nesting envelopes.

### Changed

- Incoming message frames and stored history now carry the protocol message ID,
  which the web client uses to select messages for forwarding.
- The web client caps a forwarding batch at 20 messages and 20 recipients,
  matching the endpoint; once a limit is reached, further selections are
  dimmed and disabled.

## [v0.14.0] - 2026-10-26

### Added

- Failed outgoing messages paint the reserved left rail with the alert red.
  Stored history renders the `failed` state, and a live send failure publishes
  a `Failed` SSE event that marks the message in place.

### Changed

- In a direct conversation, outgoing messages are labelled with the local
  alias; the global feed keeps the recipient's alias, where that is the useful
  name.
- Message nicknames are printed without square brackets and dimmed to the
  timestamp color, so the message text reads first.

## [v0.13.0] - 2026-10-23

### Added

- Full-screen image viewer: tapping a chat image opens it over the whole
  screen; tapping it again, pressing Esc or Back (including the Android Back
  gesture) closes the viewer without leaving the chat.

### Changed

- Image messages are sized from their intrinsic width: a picture that fits the
  chat keeps its original size, one comparable to the chat takes 75% of its
  width, and one several times wider fills it, with the sender line above the
  picture and the picture centered in the chat width.

## [v0.12.0] - 2026-10-23

### Added

- All Chats starts read-only: the composer is hidden until a message name is
  clicked. That opens Quick Reply, where a `To:` badge shows the target, opens
  the peer picker, has a DM shortcut, and can be closed with `×` to return to
  read-only.

### Changed

- All Chats now names itself in the header instead of showing the last selected
  peer as if it were the open conversation.

## [v0.11.0] - 2026-10-23

### Added

- Unread badges: the chat navigation shows the total number of missed incoming
  messages, and each roster row shows its peer's count, including messages
  filtered out of the open direct chat.

## [v0.10.1] - 2026-10-23

### Fixed

- Switching peers clears the previous chat page immediately, so the old direct
  history is not visible while the next page loads.

## [v0.10.0] - 2026-10-23

### Added

- Direct chat mode: `#chat/<peer>` loads only that peer's stored history and
  accepts only its live message frames, while service notices stay global;
  `#chat` remains the global feed.
- `GET /history` accepts a `peer` parameter and keeps it in the pagination
  cursor URL.
- Bot specification frames carry the peer that sent them, so a direct chat
  only applies the selected bot's command menu.

### Changed

- History is requested by the client after the route and peer are resolved,
  with an abortable request so switching peers cannot show a stale page.

### Fixed

- Outgoing image frames use the `Out` event instead of `In`, so sent images
  follow the outgoing scroll behavior.

## [v0.9.1] - 2026-10-20

### Fixed

- Technical messages (`tech`, `warn`, `error`, `alert`, `info` and room
  notices) now render their timestamp; all template data uses `map[string]any`,
  so the renderer's default time injection applies.

## [v0.9.0] - 2026-10-20

### Backward Incompatible Changes

- `chat.Channel.Send` and `node.P2PChannel.Send` now take a marshaled protobuf
  payload. `protocol.WritePayload` writes it to the stream; `protocol.Write`
  remains a wrapper. The transport reads with `protocol.ReadIncoming`, and
  `protocol.Read` remains a compatibility wrapper.
- Incoming processing is split into independent dispatcher consumers:
  `messages.AckModel`, `messages.SaveModel` and `messages.StatusModel` handle
  ACKs, persistence and delivery status instead of `messages.Router`.
  `messages.NewRouter` now takes only the roster and notifier, and the models
  accept only `protocol.Incoming`.
- The history page item is now `messages.Message` instead of `messages.Item`,
  and its opaque pagination field is `Cursor` instead of `Key`.

### Added

- Chat history is persisted in BadgerDB. Text, HTML and image messages are
  stored as raw protobuf bodies under `msg:body:<nano>:<uuid>`, with a per-peer
  index under `msg:peer:<ghostID>:<nano>:<uuid>` and metadata under
  `msg:meta:<uuid>`. The metadata holds status, direction, peer and the
  fixed-width nano; it also deduplicates message IDs. The global feed is a
  reverse scan of the body keys. `storage.Storage` exposes `SaveMessage`,
  `LoadMessages`, `FeedMessages`, `UpdateMessageStatus` and `RawMessage` for the
  upcoming history UI.
- Message delivery state is tracked: outgoing messages move
  `pending -> sent|failed -> delivered`; incoming messages are `received`;
  `delivered` and `received` are terminal. An incoming ACK is applied by
  `StatusModel`, so a status change never rewrites the message body.
- On startup the chat feed loads the latest stored messages through
  `GET /history`; stored text, HTML and image messages render with their
  original timestamps. `messages.Message` carries the timestamp used by the
  history renderer.
- The history feed is cursor-paginated: a `more` control at the top loads older
  messages, and the viewport stays at the top of each loaded page. The page size
  is 25 messages.

### Changed

- Outgoing and incoming messages are marshaled once: outgoing bytes go to both
  the history and `protocol.WritePayload`; incoming storage uses the payload
  returned by `protocol.ReadIncoming`. Control messages are not stored.
- Incoming ACK, storage and status updates run as independent effects; `Router`
  only renders messages and handles control commands. Storage keeps one copy of
  a duplicate and it is still acknowledged, but the UI renders duplicates until
  a separate dedupe model is added.
- Message HTML parts take the timestamp from the render call instead of
  formatting the current time, so live and stored messages share one renderer.

### Fixed

- History now renders the ACK indicator for outgoing messages whose stored
  status is `delivered`; previously the history renderer ignored that status.
- Pagination no longer jumps the chat down when older messages are inserted:
  the viewport stays at the top of the newly loaded page, and the `more` control
  is now a brighter neon button with a `chevron-up` icon on each side.

## [v0.8.0] - 2026-10-17

### Changed

- The chat screen no longer jumps to the bottom on every incoming message. It
  follows new messages only while the user is already at the bottom; a user who
  has scrolled up keeps the position and gets a `message-square` counter with the
  number of unread messages, which jumps to the first unread one when tapped.
  Messages that arrive while another screen is open are counted too. The counter
  belongs to the single message stream, not to a peer, because the client still
  keeps no per-peer conversations.

## [v0.7.3] - 2026-10-02

### Fixed

- The welcome glow runs again after a reload that starts on the boot console.
  The glow was skipped whenever the URL named a screen at all, and the console
  is a screen like any other: a client that came back to it — the Android app
  remembers the screen its page was on — sat on the console and never moved on to
  the roster. Only a chat route suppresses the glow now, which is the one screen
  that has to stay put while the roster brings its peer in.

## [v0.7.2] - 2026-10-02

### Fixed

- The client no longer flashes the contacts screen before the boot console. The
  body carried `x-cloak` from the start, but the stylesheet had no `[x-cloak]`
  rule, so the attribute did nothing: until Alpine applied `x-show`, the sections
  were painted in document order — the roster first, the console last. The rule
  is in the base layer now, and nothing is drawn before the tree is initialized.

## [v0.7.1] - 2026-10-02

### Fixed

- The roster reaches a client that has just connected. The list was pushed over
  the stream only when it changed, so a page that arrived after the last change —
  the Android WebView, rebuilt every time the task is swiped away while the node
  lives on in the service — rendered an empty contact list, and a URL fragment
  naming a chat could not be resolved. The client asks the node for the list now
  (`GET /roster` on load), and the handler renders it with the same code the
  stream pushes through.

## [v0.7.0] - 2026-10-02

### Added

- The screen lives in the URL fragment: `#roster`, `#logs`, `#settings` and
  `#chat/<peer>`. The client mirrors the section and the peer a reply is aimed at
  there and restores them on load, so a reload no longer starts from the roster.
  The fragment is part of the host contract now — a host may load the page with
  one — which is how the Android app comes back to the screen the user left after
  the task is swiped away. The peer is the reply target, not a conversation: the
  messages screen is one SSE-fed stream and keeps no history of its own yet.

## [v0.6.0] - 2026-10-02

### Added

- A quit button in the client header, next to Settings: it asks to quit the way
  the Back gesture does on the last screen — the app's own Exit, Restart, Cancel
  prompt — so reaching that prompt no longer takes one press per screen the
  session has walked through. In a browser the button is disabled, there is
  nothing to quit there; the client tells the two environments apart by the
  `window.GhostAndroid` bridge the app injects, and the whole contract with the
  host — the bridge method, relative URLs, the node's page being the only
  document the app loads — is written down in the README.

## [v0.5.0] - 2026-10-01

### Backward Incompatible Changes

- `StartNode` takes the listener that receives the incoming messages the node
  announces: `StartNode(storagePath string, listener AndroidMessageListener)`.
  A caller that wants none passes nil; `StartNodeWithContext` is unchanged.

### Added

- The node announces every incoming message to the Android app: the
  `AndroidMessageListener` handed to `StartNode` receives a one-line plain-text
  preview of each accepted message — the sender, and the body with markup
  dropped, whitespace collapsed and the result cut at 160 runes — so the app can
  show it in the notification shade. The announcement does not go through the
  WebView or the SSE stream, so it reaches the app even when no UI is connected.
  The web client starts the node without a listener and is unaffected.

## [v0.4.3] - 2026-10-01

### Fixed

- The command menu of a bot drops back to the base one (`/start`) when the bot
  is stopped. The unsubscribe control deleted the stored manifest but told the
  open chat nothing, so the chat kept showing the commands of the bot that had
  already stopped — the roster refresh alone did not reach it. The router now
  publishes an empty specification on `UNSUBSCRIBE`, the inverse of the
  specification it publishes on `SPEC`.

## [v0.4.2] - 2026-09-30

### Fixed

- A contact that turns out to be a bot is marked as one. A bot serves the bot
  protocol and the message protocol both, so the network reports it in the peers
  and in the bots list at once, and the roster stored it as a plain contact
  before the bots pass could run: `Add` only applies to a contact that is not
  saved yet — it rewrites the alias — so the flag could never be set afterwards.
  The bot flag is what the UI shows the command menu for, so a direct chat with
  such a bot offered no menu at all. Contacts already stored as plain ones are
  upgraded in place, and a valid bot specification marks its sender as a bot too,
  which no longer depends on the peerstore knowing the bot protocol.

## [v0.4.1] - 2026-09-30

### Changed

- Release assets carry the tag: the library is published as `ghost-vX.Y.Z.aar`
  with `ghost-vX.Y.Z.aar.sha256` next to it, instead of `ghost.aar`. The bind
  output and its digest are named the same way in the working tree, so both the
  release list and the checkout say which version they hold. The Android app
  looks for the versioned name first and falls back to the old one, so releases
  cut before this still pin.

## [v0.4.0] - 2026-09-30

### Added

- The web client keeps a history entry per screen, so the platform Back can walk
  the screens. The Android app renders the client in a WebView, where
  `canGoBack()` stayed false because the screens are sections of one document:
  every Back press asked whether to exit and the screens could not be walked at
  all. The boot console is replaced instead of pushed, so Back returns to the
  roster and the exit question appears only from there.

### Changed

- `node.NewHost` installs a libp2p resource manager, so the streams and the
  transport memory a peer and the node as a whole may spend are bounded now (4
  Ki streams and 1 GiB system-wide, 768 streams per peer). The limits are scaled
  from 1 GiB instead of the device memory, because the node also runs on a phone
  where the app gets far less than the total RAM.

### Security

- `protocol.IdleReader` and `protocol.ReadTimeout` (30 seconds) cut a peer that
  stalls in the middle of a message: every chunk that arrives renews the read
  deadline, so a slow transfer still finishes, while a silent one is dropped.
  The node's stream handler reads through it; before this a peer could hold a
  stream, and the buffer the message is read into, for as long as it wanted.
- `protocol.Read` no longer allocates the buffer for the length prefix before the
  body arrives. The prefix is unauthenticated at that point: the sender and the
  signature are checked only after the body is read, so a peer could claim 4 GiB
  with four bytes and reserve that much address space and heap for every stream
  it opened, with no read deadline to end it. A couple of hundred such streams
  exhausted the node, and the Android app with it, which has a much smaller
  address space. The buffer now grows with the bytes that actually arrive, so a
  stream costs the receiver what the peer really sends.

## [v0.3.0] - 2026-09-28

### Backward Incompatible Changes

- The Go module moved from `github.com/1buran/ghost-messenger/ghost` to
  `github.com/1buran/ghost-messenger`: every import loses the `/ghost` segment
  (`.../ghost/types` is `.../types` now) and the root package is imported as
  `ghost "github.com/1buran/ghost-messenger"`. The generated protobuf code was
  regenerated, because its descriptor carries the module path. The old module
  path keeps resolving only for the tags that already exist under it
  (`ghost/v0.1.0`, `ghost/v0.2.0`).
- The F-Droid publisher is no longer part of this module: `ghost/cmd/fdroidrepo`
  does not exist any more, so anything that ran it from a checkout has to install
  [fdroidrepo](https://github.com/1buran/fdroidrepo) instead (`go install
  github.com/1buran/fdroidrepo@v0.1.0`) and call the installed command.

### Changed

- The module lives at the root of the repository, so a release is one plain tag:
  the path-prefixed `ghost/vX.Y.Z` tag is gone, and with it the reason for the
  anchored `git describe --match 'v[0-9]*'` pattern the build task used to carry.
- The core is published to the app as a release asset: the new `release` task
  refuses to run on a dirty tree or when `HEAD` is not the tag, binds `ghost.aar`
  for `arm64-v8a` only, writes `ghost.aar.sha256` next to it and creates the
  GitHub release. The app pins the tag in its `ghost.version` and checks the
  digest before it builds an APK.

### Removed

- The Android app, the fastlane listing, the Cloudflare Worker, the repository
  description and the icon, and the `fdroid` tasks moved to
  [ghost-messenger-android](https://github.com/1buran/ghost-messenger-android).
  This module no longer builds an APK, keeps a keystore or knows how the
  repository is published.

## [v0.2.0] - 2026-09-28

### Backward Incompatible Changes

- The SDK is no longer part of this module: it lives in
  [ghost-messenger-sdk](https://github.com/1buran/ghost-messenger-sdk) and is
  imported from there. `github.com/1buran/ghost-messenger/ghost/sdk` does not
  resolve any more, so a bot or another client built against it has to change its
  imports and take the new module as a dependency.
- `migrations.Run` takes only the store now: it logs through `ghost/logging`
  instead of the removed `logInfo`/`logError` callbacks.
- `node.Announce` and `node.NewDiscoveryService` no longer take a dispatcher:
  node status and transport errors are log records now.

### Added

- `ghost/logging`: the application logger. It fans every record out to a plain
  console line and to the UI log tab (Tech/Warn/Error SSE frames); the level is
  set with `logging.SetLevel`. The console line keeps the timestamp, the level
  and the component; the UI frame keeps only the prefixes and the message.
- Prefix helpers: `logging.Prefix` for any glyph, the predefined `Success` (✓)
  and `Fail` (✕) attributes, and the `WithPrefix`, `Success` and `Fail` methods
  of the logger returned by `New`. Successive prefixes compose into one column:
  `WithPrefix("a")` after `WithPrefix("b")` renders `a b`.
- Application, migration and node lifecycle messages now reach the console and
  the UI log tab from a single `logger.Info`/`logger.Error` call.
- `sse.NotifyLog` waits up to two seconds for room in the shared channel and then
  drops the frame: a burst of logs is not lost, while a stalled consumer cannot
  block the node; a stalled `/events` connection is dropped by a write deadline.
- The UI log tab renders three frame types now — `Tech`, `Warn` and `Error` —
  one per record level, each with its own colour.
- Repeated records are throttled: a diagnostic that repeats (like
  `◯ Azazel status=offline` once a minute) is printed once and then collapses
  into one line per five minutes carrying a trailing count of the suppressed
  repeats (`◯ Azazel status=offline ... 4 suppressed ...`), the way the runtime
  marks elided stack frames. The bucket key is the FNV hash of the rendered line
  without the timestamp, level and component, with
  the words sorted, so attribute order (for example, the order of peer addresses)
  does not matter while different aliases are counted separately; the console and
  the UI are throttled independently. Every level is throttled, errors included,
  so an error storm is collapsed the same way. Once the window elapsed or
  `maxSuppressed` lines piled up the bucket is reported and reset, so the burst
  continues in the same bucket. A pause longer than the window discards the count
  of the finished burst instead of leaking it into the new one, and a background
  watcher deletes the buckets of lines that went quiet.

- `ghost/cmd/fdroidrepo`: the publisher of the private F-Droid repository. One
  command builds the signed release APK, reads `versionCode`, `versionName`,
  `minSdkVersion`, `targetSdkVersion`, the permissions and the native code out of
  it with `aapt2` (and the signing certificate with `apksigner`), writes
  `index-v1.json`, `index-v1.jar`, `index-v2.json`, `entry.json` and `entry.jar`,
  signs both jars with `jarsigner` using the `fdroid` alias of the release
  keystore and uploads everything through the Worker. No `fdroidserver`, no
  Python and no shell wrapper: the index formats come from the F-Droid client's
  own parser, and `-no-publish`, `-no-build`, `-apk`, `-out`, `-env` and `-serve`
  cover a local dry run and a pre-flight server with the same Basic auth.
- `-check` in the same command, wired to the `xc "fdroid check"` task: it reads
  the deployed repository the way a client does — the lock (401 without a
  password), the read credentials, `entry.json`, the digest of the index it
  names, the size of every file the index lists — and writes and deletes a probe
  object, so a wrong admin token, a missing R2 binding or a half-uploaded release
  is reported by name. No phone needed to know whether a publish landed.
- `-qr`, wired to the `xc "fdroid qr"` task: the two codes that add the
  repository to a phone, drawn in the terminal instead of written to a file. The
  credentials one uses the client's `fdroidrepos://` scheme and carries the
  fingerprint of the `fdroid` alias, so a single scan sets the repository up; the
  other one holds the address alone.
- `fdroid/worker.js`: the Cloudflare Worker in front of the R2 bucket. Reads
  (`GET`, `HEAD`, `Range`) need HTTP Basic auth, which is the only scheme the
  F-Droid client sends; writes (`PUT`, `DELETE`) need a separate admin token, so
  the credentials the phone carries cannot change the repository. It streams the
  objects out of R2, because the client does not follow redirects and Cloudflare
  Pages cannot host a file above 25 MiB.
- `fdroid/repo.json`: the repository description the index carries — name,
  licence, author, source code, issue tracker, categories, locale, the
  first-publish date and the icon paths.
- The F-Droid listing: `fastlane/metadata/android/en-US/` with the title,
  descriptions and per-`versionCode` changelogs, and `fdroid/icon.png` for the
  repository and the app icon.
- Tests for the publisher: the v1 field order the client's streaming parser
  requires, the paths both index formats resolve, the `entry.json` digest
  contract, the path traversal guard, the properties parser and a real
  `keytool`/`jarsigner` round trip that also asserts no SHA-1 or MD5 digests
  reach the manifest.

### Changed

- The Android app now has a launcher icon: `res/mipmap-*/ic_launcher.png`,
  downscales of `fdroid/icon.png` with transparent corners, declared in
  `AndroidManifest.xml`. The same file is the repository icon and the listing
  icon, and `README.md` describes how to replace it.
- Release builds of the Android app are signed when `android/keystore.properties`
  exists (gitignored, points at `~/.config/ghost-messenger/release.keystore`);
  without it the release APK stays unsigned instead of failing, so a fresh clone
  still builds.
- The Android app is built for `arm64-v8a` only (`ndk.abiFilters`) and the Go
  core is bound with `-ldflags="-s -w"`, which takes the release APK from 174 MB to
  37 MB. Both are needed to publish it at all: the F-Droid repository is uploaded
  through the Cloudflare Worker, whose request body limit is 100 MB.
- Console lines look like `2026/09/22 17:44:43 INF [node] ✓ node started`: a
  three-letter level, the component in brackets, a prefix column (`✓`, `⡫`, …)
  and quoted `key=value` attributes. UI frames keep only the prefixes, the
  message and `key: value` attributes (`✕ failed error: unexpected EOF`), because
  the UI renders Tech and Error itself. Attributes are quoted on the console
  only: the Android client draws a frame as it is, so a quoted value would show
  the quotes around it.
- Scoped loggers are built once per package via `logging.New(component)`
  instead of cloning the `slog` handler on every call.
- `GHOST_LOG_LEVEL` now also controls the web client, not only the bot.
- Log frames bypass the core dispatcher (`sse.NotifyLog`) so the log tab keeps
  their order: the dispatcher runs effects concurrently and reorders frames.
- Node status and transport errors are logged through `ghost/logging`, so they
  now also reach the console and obey `GHOST_LOG_LEVEL` (`warn` hides them from
  the UI too; before they were always shown).
- Message delivery failures are logged too (`ERR [chat] ✕ failed to send
  message to=Alice error="…"`) instead of going straight to the UI bus; the UI
  alert on a failed send stays.
- `Warn` marks handled abnormalities (retrying, falling back) and no longer
  carries the ✕ prefix: ✓/✕ are the outcome marks of `Success`/`Fail`, and
  `WithPrefix` is left for non-standard glyphs (`⡫`, `🚀`, …).
- `ghost/logging` is split into `init.go`, `logger.go` and `handler.go`, and its
  fan-out is the standard `slog.MultiHandler`.
- `slog.SetDefault` is rejected by the `forbidigo` linter (`.golangci.yml`):
  application loggers come from `ghost/logging`.
- Console lines are written to stderr; on Android logcat shows them with the
  ERROR priority.

### Removed

- `ghost/sdk` — `sdk.Node`, `sdk/bot` and the `handlers`, `news`, `pusher` and
  `subscriptions` packages under it — and the `ghost/cmd/bot` example: the SDK
  moved to [ghost-messenger-sdk](https://github.com/1buran/ghost-messenger-sdk),
  so it is versioned and released on its own instead of with the messenger.
- `node.NoticeTech`, `node.NoticeError` and `sse.NoticeModel`: node status and
  transport errors are plain log records (`INF [node] ✓ Create DHT instance`).
- `sse.Bus.NotifyError`, `sse.Bus.NotifyTech` and the `NotifyError` methods of
  the `chat` and `messages` notifier contracts: those notifications are log
  records now.

### Fixed

- The repository the publisher builds by default now lands in the user cache
  directory instead of `$HOME/<cache directory>` / `~/home/<user>/.cache`: the
  flag helper joined the home directory with an already absolute cache path, so
  the default `-out` was nested one level too deep and left a stray tree behind.
- The repository publisher uploads `entry.json` next to `entry.jar`. It wrote
  the file locally and never listed it for upload, so a published repository
  carried the signed `entry.jar` without the plain description beside it.
- The size check after an upload reads with the Basic credentials, the way the
  phone does. It sent the admin token, which the read side of the Worker
  refuses, so every publish ended in `401 Unauthorized` after uploading
  everything.
- A rejected upload now says that the Worker refused the admin token and points
  at the likely cause — a value wrapped in quotes or escaped by a shell — instead
  of a bare `403 Forbidden`.
- The Worker answers with the binding names it can see when `REPO` is missing or
  is not an R2 bucket binding (`configuration error: the REPO R2 bucket binding
  is a string; env has: …`), instead of Cloudflare's opaque `error code: 1101`.
  A binding added under another name, one left in a version that was never
  deployed and a plain variable holding the bucket name look identical from
  outside, and the message tells them apart. Names only, and only after the
  password.

## [v0.1.0] - 2026-09-20

### Backward Incompatible Changes

- Removed the SDK logging helpers `sdk.LogInit`, `sdk.LogMsg`, `bot.Logf`
  and `news.Service.Logf`; use `log/slog` directly.

### Added

- `GHOST_LOG_LEVEL` environment variable controls the bot log level
  (`info` by default, `debug` enables the trace logs).

### Changed

- Replaced the standard `log` package with `log/slog` in `sdk/**`, `core`
  and `storage/migrations`, using the default plain-text handler
  (`2026/09/20 13:57:28 INFO ✓ node started component=sdk`).
- Errors are logged at `Error` level with the cause in an `error` attribute
  instead of being formatted into the message; high-frequency traces moved
  to `Debug` and transient failures to `Warn`.
- Each package scopes its records with a `component` attribute (`sdk`, `bot`,
  `news`, `pusher`, `core`, `migrations`); migrations also add the
  `migration` name.
- Key lifecycle and failure lines keep the `✓`/`✕` markers.
