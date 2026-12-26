# AGENTS.md

Instructions for AI agents working in this repository.

## Agent-Specific Instructions

- After changes to logic, public API, or a refactoring, add one note to
  `~/worklogs/ghost-messenger.txt` (the maintainer's local notes, outside the
  repo) describing the final change set and why. Write it once, when the task is
  finished and the user approves the commit; do not log intermediate iterations,
  rework or refactoring. Write new entries at the beginning of the file (newest
  first) using the `@date`, `@title` and `@pt` markers.
- Update `CHANGELOG.md` under `[Unreleased]` only immediately before a commit,
  never during review, testing or intermediate iterations. Describe the final
  state and the net change against the previous commit or release; do not log
  each intermediate fix or rework. Keep the section compact.
- Before implementing a non-trivial design change, show the proposed code
  snippet and wait for explicit approval. Do not change files on a guess, even
  if the work is left uncommitted.
- The git index is the maintainer's review state: never stage, unstage, reset
  the index, or otherwise change what is staged. The maintainer stages files to
  mark them reviewed.
- Review starts when you report a change set as complete and continues until the
  user explicitly approves committing, releasing, or pushing. Do not commit,
  tag, push, update `CHANGELOG.md`, or write the worklog while review is active.

## Language policy

- All project files: code, comments, README, and this file: English only.

## About the project

Ghost Messenger is a decentralized messenger built on libp2p:

- the repository is the Go module `github.com/1buran/ghost-messenger`, the core
  of the messenger: it is built into the Android library `ghost-vX.Y.Z.aar` via
  `gomobile bind` and also runs as a web client.
- `static/src` — web client (Vite + Tailwind + Alpine.js); the assets are
  embedded into the binary via `//go:embed static/*`.
- the Android app, its listing and the private F-Droid repository it ships
  through are a separate repository,
  [ghost-messenger-android](https://github.com/1buran/ghost-messenger-android);
  this one publishes the core to it as a release asset.
- the desktop client is a separate repository,
  [ghost-messenger-desktop](https://github.com/1buran/ghost-messenger-desktop):
  a Go + Wails shell that starts this core's loopback server and loads the web
  client in a native window. It consumes the core as a Go module pinned to a
  release tag; this repository does not build or ship desktop binaries.

## Security

The threat model, cryptographic guarantees and non-guarantees, and the file
transfer integration checklist live in [SECURITY.md](SECURITY.md).

## Commands

All Go commands run from the repository root (that is where `go.mod` lives):

```sh
cd protocol && protoc --go_out=. --go_opt=paths=source_relative device.proto device_control.proto pair_devices.proto message.proto file.proto sync_contacts.proto sync_certs.proto sync_nodes.proto pair_contacts.proto sync_messages.proto sync_notice.proto
cd ..
go build ./...
go test ./...
golangci-lint run --fix                     # uses .golangci.yml from the repo root; must report 0 issues before commit
```

The `.golangci.yml` at the repository root applies to the module there.

`gofmt` and `go vet` are covered by golangci-lint; run them directly only for spot checks.

CI runs the same lint on pushes and pull requests via CircleCI (`.circleci/config.yml`).

Browser integration scenarios live behind the `integration` build tag and need
Chromium for Playwright plus the built web client (see README):

```sh
go test -tags integration ./integration_tests   # headless
xc browser-tests                                # visible browser windows, slowed
```

Before tagging a release, run all tests, including the browser integration
scenarios: `go build ./...`, `go test ./...`, `golangci-lint run --fix`, and
`xc browser-tests` (or `go test -tags integration ./integration_tests` for a
headless run).

CSS/JS build:

```sh
npm run build
```

Releasing the core. A release is one plain tag plus the Android library as a
release asset, named after that tag; the app in
[ghost-messenger-android](https://github.com/1buran/ghost-messenger-android)
takes `ghost-vX.Y.Z.aar` from there and pins the tag in its `ghost.version`.

```sh
xc "release" 0.3.0   # tagged commit only: builds ghost-v0.3.0.aar with its digest, gh release create
```

The task refuses to run on a dirty tree or when `HEAD` is not the tag, because
the artifact has to be reproducible from the release commit. The bind sets
`GOPRIVATE` for `github.com/1buran/*`: the repository is private, and
gomobile tidies a temporary module that has to fetch it. Only `arm64-v8a` is
bound: the app ships that ABI alone, and the digest file is what the app checks
before it assembles an APK. The Android app itself, the listing and the F-Droid
publishing live in that other repository; this one neither builds an APK nor
writes a repository index.

## Go architecture

- `bridge.go` — entry point for Android (`StartNode`); starts the
  libp2p host and a local HTTP service on `127.0.0.1:0`.
- `node/` — libp2p host setup, DHT discovery, stream handlers.
- `node/device/` — device certificates and the cert-on-demand receive state.
- `node/pairing/` — joining-device token and the short one-frame
  master/secondary certificate exchange.
- `node/syncer/contactsync/` — post-pairing bootstrap, steady-state contact
  replication and device certificate deltas between account devices.
- `node/syncer/state/` — replicated contact, device, node and runtime state
  adapters.
- `storage/` — BadgerDB, repositories (`peers`, `devices`, `nodes`, `rooms`,
  `events`, `specs`, `runtime`), `storage/msglog` and migrations.
- `identity/` — local alias, account/device IDs, keys and certificates.
- `handshake/` — MEET handshake: actions, events and pending request state.
- `chat/`, `contacts/`, `cache/` — services.
- `msglog/` — append-only chat event log domain (`Builder`, incoming `Model`),
  the application-level binlog used for sync. It is separate from the message
  projection in `storage/messages`.
- `handlers/` — HTTP handlers for the WebView.
- `sse/` — Server-Sent Events for the UI (technical messages, errors).
- `logging/` — application logger: fans records out to the console and the UI log
  tab, and owns the record format.
- `protocol/` — protobuf messages and every short stream (`message.proto`,
  `file.proto`, `device.proto`, `device_control.proto`, `pair_devices.proto`,
  `pair_contacts.proto`, `sync_contacts.proto`, `sync_certs.proto`,
  `sync_nodes.proto`, `sync_messages.proto sync_notice.proto`).
- `types/` — domain types: `GhostID` (short internal ID) and `PeerID` (libp2p peer.ID).

The SDK for bots and other clients is a separate module,
[ghost-messenger-sdk](https://github.com/1buran/ghost-messenger-sdk); this
repository does not carry it.

## Design Principles

- KISS: prefer the simplest design that works; avoid frameworks and
  avoid layered folder structures (`domain/app/infra`) added for their
  own sake.
- Decoupling: depend on narrow interfaces declared in the consumer
  package, not on concrete types or on one shared fat interface.
  `sse.Bus` is a transport implementation; services receive only the
  methods they need (`chat.Notifier`, `node.Notifier`,
  `node.MessageNotifier`, `ui.Notifier`, `handlers.InfoNotifier`).
- SOLID, Go style:
  - SRP: one package/type = one responsibility (domain rules in
    `domain/`, transport in `sse/`, storage in `storage/`).
  - OCP/LSP: extend through interfaces and composition; avoid type
    switches over concrete types.
  - ISP: keep interfaces small and consumer-side.
  - DIP: services must not import infrastructure packages (libp2p,
    BadgerDB, HTTP, SSE); inject dependencies via constructors.
- Clean architecture: domain rules stay independent of transport and
  storage; wire all dependencies in a composition root (`bridge.go`,
  `cmd/*/main.go`).
- Actor models (`core.Model`): `Update` is a pure state transition and
  must not do I/O; all side effects go through the returned
  `core.Effect`. An effect returns a `core.Msg` only when someone reacts
  to the result; use fire-and-forget (`nil`) otherwise. `Update` must
  never call `core.Dispatcher.Dispatch` synchronously.

## Coding Style & Naming Conventions

- Go 1.27; format with `gofmt` and pass `golangci-lint` (config in `.golangci.yml`) before committing.
- Follow standard Go conventions: exported identifiers use `CamelCase`, package/file names use lowercase single words.
- Every exported type and function requires a Godoc comment (enforced by `godoclint`).
- Error strings are lowercase, have no trailing punctuation, and use "failed" phrasing (`"failed to X"` or `"X failed"`). Wrap the cause with `%w`: `fmt.Errorf("failed to load X: %w", err)`.
- JSON/other non-Go files use Prettier (`printWidth: 100`).

### Web client: htmx first

- Use native htmx attributes (`hx-get`, `hx-post`, `hx-put`, `hx-delete`,
  `hx-target`, `hx-swap`, `hx-target-error`, `hx-sync`, `hx-disabled-elt`)
  and server-rendered HTML fragments for requests and updates.
- Do not hand-write `fetch`, `XMLHttpRequest`, or `htmx.ajax` calls. If htmx
  can issue the request, express it with `hx-*`; keep dynamic values in a form
  or hidden inputs and trigger the request with an htmx event. JavaScript owns
  client state, not request/response plumbing.
- Exceptions are only protocols htmx cannot express safely today: resumable
  binary uploads and request abort/route-race handling. Every exception needs a
  TODO next to the call explaining why it cannot use an `hx-*` request.
- Return a 2xx response with an HTML fragment when htmx has to swap the
  result; use 204 only when no swap is needed. `hx-target-error` requires a
  response body and the `response-targets` extension.
- Serialize requests that share a target with `hx-sync` and disable the
  initiating control with `hx-disabled-elt`; prefer native form validation
  (`required`, `maxlength`) and form value inclusion over manual JS.
- Use `HX-Trigger` only to update a **different** target than the one the
  response swaps: for example, a tag mutation redraws the tag panel and also
  changes the tags in the contact row, so it sets
  `HX-Trigger: contactsChanged`. Do not emit an event when the response already
  contains the only affected view, and never trigger events from a GET.

## Conventions

### Wire protocol

- Read and write are separate functions: a function that reads from a wire
  stream must not also write to it; writing lives in a dedicated helper. Do not
  mix the two directions in one function.
- Read one frame, then `switch` on its message type and call a short, narrow
  handler for that case. Do not inline per-type handling into the read
  function.

### Network resilience

- Do not hold a stream open and wait for a response inside the operation that
  sent the request. Send one frame, close the stream and return; the reply
  arrives later on a new inbound stream.
- Every handshake stage is a short one-way exchange: the sender opens a stream,
  writes one frame and closes it; the receiver's stream handler handles the
  frame and opens its own short stream for the next stage.
- The side that expects a reply keeps short-lived per-attempt state with a TTL
  and correlates replies by peer and a one-time secret. Never assume a stream
  survives the next frame; a lost reply is retried with a new attempt.
- Retry a failed final-stage send, but do not wait for its ACK in the sender:
  keep the completed state until the ACK arrives or the TTL expires, and
  process the ACK in the stream handler.

- Wrap errors with `fmt.Errorf("...: %w", err)`.
- Log through `logging` (`logging.New`), which fans records out to the
  console and the UI; nothing is written to stdout directly. Levels: `Fail`
  (Error) when the operation did not achieve its goal, `Warn` when the code
  handled an abnormal situation and continues (retry, fallback), `Success`
  (`Info`) for status. `Success`/`Fail` carry the ✓/✕ prefixes; do not
  hand-roll `WithPrefix("✓")`/`WithPrefix("✕")` — `WithPrefix` is for
  non-standard glyphs (⡫, 🚀, …) only. The UI frame type follows the level:
  Error → `Error`, Warn → `Warn`, the rest → `Tech`.
- Send domain and UI events (messages, roster, alerts, …) through the injected
  notifier (`sse.Bus`), not through the logger.
- Debug instrumentation is configured at the composition root. Production
  packages must not check debug/logging flags or write debug files directly;
  inject a narrow observer interface or wrap HTTP handlers/middleware. The
  `logging` package owns all debug-file output.
- Do not call `slog.SetDefault`: application loggers are built by
  `logging`, which fans records out to the console and the UI. Replacing
  the global default would hijack `log`/`slog` output from dependencies.
  Control the level with `logging.SetLevel` (`GHOST_LOG_LEVEL`); the UI leg is
  installed once by the composition root (`logging.SetSink(sse.NotifyLog)`),
  because package loggers exist before the SSE bus. The rule is enforced by
  `forbidigo` in `.golangci.yml`.
- Do not mix up domain ID types: `types.GhostID` != `types.PeerID`.
- Declare Android/Kotlin-exported functions in `bridge.go`.
- Do not edit generated code (`*.pb.go`) by hand — change `message.proto` and
  regenerate it with protoc.
- Keep linter fixes minimal and behavior-preserving.

## Changelog & Releases

- The full release, across this repository, the Android app and the F-Droid
  publish, is the runbook [RELEASING.md](RELEASING.md); keep it in step with the
  tasks it describes.
- `CHANGELOG.md` follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/)
  and the project follows [Semantic Versioning](https://semver.org/spec/v2.0.0.html).
- Keep the `[Unreleased]` section at the top. Assemble its entries immediately
  before the commit from the final diff; do not append during review or testing.
  Describe the net change, not every iteration. Categories, in this order:
  `Backward Incompatible Changes`, `Added`, `Changed`, `Deprecated`, `Removed`,
  `Fixed`, `Security`.
- Release by moving the `[Unreleased]` entries under a new
  `## [vX.Y.Z] - YYYY-MM-DD` heading, leaving `[Unreleased]` in place, then tag
  `main` with a lightweight tag and push it: `git tag vX.Y.Z` and
  `git push origin vX.Y.Z`. The module lives at the root of the repository, so
  the plain tag is what the module proxy and the dependants
  (`ghost-messenger-sdk`) resolve. Do not move a published tag: the proxy caches
  it immutably, so a fix needs a new patch version.
- The GitHub release of a version carries the `CHANGELOG.md` section of that
  version — what changed since the previous release — followed by a
  `**Full Changelog**: .../compare/PREV...TAG` line. The `release` task builds
  the body from the changelog; do not ship the GitHub-generated notes.
- Do not edit the `Version` fallback in `bridge.go`: it is only a placeholder,
  and the real version is injected at build time from `git describe --tags` via
  ldflags (see `README.md`).

## Commit & Pull Request Guidelines

- Never commit or push without explicit approval from the user. Prepare the changes, show what was done, and wait for the user's go-ahead. Review remains active from that report until the explicit approval.
- Before committing Go changes, run `golangci-lint run --fix` from the repository root and make sure it reports 0 issues; it uses the project `.golangci.yml` and covers `gofmt`/`go vet`.
- Commit messages follow [Conventional Commits](https://www.conventionalcommits.org/en/v1.0.0/#specification): `type: description`, lowercase and imperative (e.g. `fix: prevent racing of requests`, `feat: add send media content`, `docs: document the public api`).
- Keep the commit subject within 50 characters
- Wrap the commit body at 72 characters: hard-wrap every line at a word boundary, so no body line is longer than 72 characters.
- Split a change set into thematic commits by slicing what is already on disk: never roll the working tree back, hand-craft intermediate file states or rewrite commits to make every commit in the series build on its own.
- A file that carries several themes goes into a single commit; only the final state has to pass `go build`, `go test` and the linter.
