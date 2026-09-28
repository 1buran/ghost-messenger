# AGENTS.md

Instructions for AI agents working in this repository.

## Agent-Specific Instructions

- After changes to logic, public API, or a refactoring, add a note to
  `~/worklogs/ghost-messenger.txt` (the maintainer's local notes, outside the
  repo) describing what changed and why. Write new entries at the beginning of
  the file (newest first) using the `@date`, `@title` and `@pt` markers.
- Update `CHANGELOG.md` under `[Unreleased]` in the same change set for every
  notable change (public API, behavior, fixes, removals, security); do not
  defer changelog assembly to release time.

## Language policy

- All project files: code, comments, README, and this file: English only.

## About the project

Ghost Messenger is a decentralized messenger built on libp2p:

- `ghost/` — Go module (`github.com/1buran/ghost-messenger/ghost`),
  built into the Android library `ghost.aar` via `gomobile bind`; it
  also runs as a web client.
- `android/` — Android app (Kotlin).
- `ghost/static/src` — web client (Vite + Tailwind + Alpine.js); the
  assets are embedded into the binary via `//go:embed static/*`.
- `fdroid/` — the private F-Droid repository: the Cloudflare Worker that serves
  it, the repository description and the icon. `ghost/cmd/fdroidrepo/` builds
  the index and publishes it.
- `main.go` at the repo root — a helper script for computing blake3 hashes
  (not part of the main module).

## Commands

All Go commands run from the `ghost/` directory (that is where `go.mod` lives):

```sh
cd ghost/protocol && protoc --go_out=. --go_opt=paths=source_relative message.proto
cd ..
go build ./...
go test ./...
golangci-lint run --fix                     # uses .golangci.yml from the repo root; must report 0 issues before commit
gomobile bind -v -target=android -androidapi 30 -o ../android/app/libs/ghost.aar .
```

The root `.golangci.yml` applies to the module in `ghost/`.

`gofmt` and `go vet` are covered by golangci-lint; run them directly only for spot checks.

CI runs the same lint on pushes and pull requests via CircleCI (`.circleci/config.yml`).

CSS/JS build:

```sh
npm run build
```

Publishing the Android app (builds the APK, writes the repository index, signs it
and uploads it). Release through the `xc` tasks, never by hand: the task names
carry a space, so quote them.

```sh
xc "fdroid version" <versionName>   # bump versionCode and versionName
xc "fdroid publish"                 # requires build: AAR, web assets, APK, index, upload
xc "fdroid check"                   # verify the deployed repository
```

`fdroid publish` depends on `build`, so the Go core and the web assets are
rebuilt first; `fdroid check` walks the deployed repository the way a client does
and writes and deletes a probe object, so a wrong admin token, a missing R2
binding or a half-uploaded release is reported by name. Run it after every
publish, before touching the phone.

## F-Droid repository

The app is published through a private repository: a Cloudflare Worker with an R2
bucket behind it. The publisher is `ghost/cmd/fdroidrepo`, a plain Go command.
Do not reintroduce `fdroidserver`, Python or a shell wrapper: the index is small
enough to write ourselves, and every external tool it does need (`gradle`,
`aapt2`, `apksigner`, `jarsigner`) is already required to build the app.

Rules that came out of the F-Droid client's source and must not be broken:

- **v1 field order.** The client parses `index-v1.json` with a streaming parser
  that requires the order `repo`, `requests`, `apps`, `packages`. The field order
  of the structs in `index.go` is load-bearing.
- **Paths.** In the v1 index `apkName` is a bare file name and both icons resolve
  to `/icons/<name>`; in the v2 index every `name` is rooted (`/app-release.apk`).
  A leading slash in the v1 `apkName` makes the client ask for `//app-release.apk`.
- **Signatures.** Both jars are signed with the `fdroid` alias of the release
  keystore. The client wants exactly one code signer with exactly one certificate
  and refuses `MD5-Digest` and `SHA1-Digest` attributes, which is why the command
  signs with `SHA256withRSA` and `-digestalg SHA-256`. Signature files named
  `META-INF/FDROID.SF`/`.RSA` are what the client expects to find, because
  fdroidserver writes the alias in upper case and `jarsigner` does the same.
- **Publish order.** `entry.jar` is the commit point: assets and the index go up
  first, `entry.jar` last, so a client never reads an index that points at a file
  that is not uploaded yet.
- **The APK must stay under 100 MB.** The upload goes through the Worker, and
  Cloudflare rejects a bigger request body. That is why only `arm64-v8a` is built
  (`ndk.abiFilters` in `android/app/build.gradle`) and why the core is bound with
  `-ldflags="-s -w"`: four ABIs with debug information make a 174 MB APK, which
  cannot be published at all, while the published combination is about 37 MB. Do
  not drop either flag; if the APK grows back over the limit, switch the upload to
  the R2 S3 API instead of removing ABIs silently. The command refuses to upload
  a file above the limit and says why.
- **Reads and writes.** Reads need HTTP Basic auth, writes need the admin token.
  The client cannot send bearer tokens, Cloudflare Access or signed URLs, and it
  sets `followRedirects = false`, so an R2 presigned URL is not an option either:
  the Worker has to stream the bytes. Cloudflare Pages cannot host the APK
  (25 MiB per file) and GitHub Pages cannot ask for a password.
- **Secrets stay outside the repo.** The keystore and `keystore.properties` live
  in `~/.config/ghost-messenger/`, the publish credentials in
  `~/.config/ghost-messenger/publish.env` (both gitignored). Back the keystore up:
  losing it means the app can only be reinstalled, never updated.
- **Versioning.** `versionCode` must strictly increase for every published build
  and `versionName` is read from the APK, so `android/app/build.gradle` is the
  single source of truth. Every `versionCode` needs its
  `fastlane/metadata/android/<locale>/changelogs/<versionCode>.txt`, otherwise
  the listing keeps showing the previous release notes.
- **The listing** is `fastlane/metadata/android/en-US/` (title, descriptions,
  screenshots); everything else the index carries — licence, author, links,
  categories, the repository description, the first-publish date — is in
  `fdroid/repo.json`.
- **The icon.** `fdroid/icon.png` (1024×1024, transparent corners) is the
  repository icon, the listing icon and the source of the launcher mipmaps; there
  is no vector source, so a replacement is a PNG and the procedure (any square
  PNG of at least 512×512, subject inside the central 60%) is in `README.md`.
  Regenerate the mipmaps with it, or the app keeps the old launcher icon.
- `-serve <addr>` exists for pre-flight checks over `adb reverse` with the same
  Basic auth; it is plain HTTP and is not meant to be exposed.
- `-check` and the `fdroid check` task verify a deployed repository without a
  phone: the read lock, the read credentials, the admin token, the digest the
  signed entry names and the size of every file the index lists. Add a rule there
  when a publish breaks in a way the check should have caught.
- `-qr` and the `fdroid qr` task draw the two codes that add the repository to a
  phone, right in the terminal: the first carries the credentials and the
  fingerprint of the `fdroid` alias, the second only the address. Nothing is
  written to disk, so the codes leave no file behind, but they do land in the
  scrollback. This is the one place that writes to stdout without going through
  `ghost/logging`: a code is a drawing, and a level prefix would break the quiet
  zone around it. Drawing needs `qrencode`.
- `fdroid/worker.js` is deployed by hand in the Cloudflare dashboard. Keep it the
  single source of truth for the Worker: the repository only adds a route, a
  bucket binding and three secrets.

## Go architecture

- `bridge.go` — entry point for Android (`StartNode`); starts the
  libp2p host and a local HTTP service on `127.0.0.1:0`.
- `node/` — libp2p host setup, DHT discovery, stream handlers.
- `storage/` — BadgerDB, repositories (`peers`, `rooms`, `events`, `specs`) and migrations.
- `chat/`, `contacts/`, `identity/`, `cache/` — services.
- `handlers/` — HTTP handlers for the WebView.
- `sse/` — Server-Sent Events for the UI (technical messages, errors).
- `logging/` — application logger: fans records out to the console and the UI log
  tab, and owns the record format.
- `protocol/` — protobuf messages (generated from `message.proto`).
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
  never call `core.Dispatcher.Send` synchronously.

## Coding Style & Naming Conventions

- Go 1.27; format with `gofmt` and pass `golangci-lint` (config in `.golangci.yml`) before committing.
- Follow standard Go conventions: exported identifiers use `CamelCase`, package/file names use lowercase single words.
- Every exported type and function requires a Godoc comment (enforced by `godoclint`).
- Error strings are lowercase, have no trailing punctuation, and use "failed" phrasing (`"failed to X"` or `"X failed"`). Wrap the cause with `%w`: `fmt.Errorf("failed to load X: %w", err)`.
- JSON/other non-Go files use Prettier (`printWidth: 100`).

## Conventions

- Wrap errors with `fmt.Errorf("...: %w", err)`.
- Log through `ghost/logging` (`logging.New`), which fans records out to the
  console and the UI; nothing is written to stdout directly. Levels: `Fail`
  (Error) when the operation did not achieve its goal, `Warn` when the code
  handled an abnormal situation and continues (retry, fallback), `Success`
  (`Info`) for status. `Success`/`Fail` carry the ✓/✕ prefixes; do not
  hand-roll `WithPrefix("✓")`/`WithPrefix("✕")` — `WithPrefix` is for
  non-standard glyphs (⡫, 🚀, …) only. The UI frame type follows the level:
  Error → `Error`, Warn → `Warn`, the rest → `Tech`.
- Send domain and UI events (messages, roster, alerts, …) through the injected
  notifier (`sse.Bus`), not through the logger.
- Do not call `slog.SetDefault`: application loggers are built by
  `ghost/logging`, which fans records out to the console and the UI. Replacing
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

- `CHANGELOG.md` follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/)
  and the project follows [Semantic Versioning](https://semver.org/spec/v2.0.0.html).
- Keep the `[Unreleased]` section at the top and add entries there as part of
  the change set. Categories, in this order: `Backward Incompatible Changes`,
  `Added`, `Changed`, `Deprecated`, `Removed`, `Fixed`, `Security`.
- Release by moving the `[Unreleased]` entries under a new
  `## [vX.Y.Z] - YYYY-MM-DD` heading and leaving `[Unreleased]` in place, then
  tag `main` twice with lightweight tags, `git tag vX.Y.Z` for the release and
  `git tag ghost/vX.Y.Z` for the Go module, and push both:
  `git push origin vX.Y.Z ghost/vX.Y.Z`. The module lives in the `ghost/`
  subdirectory, so the module proxy and dependants (`ghost-messenger-sdk`)
  resolve versions only under the prefixed name, while the plain tag names the
  release. Both tags point at the same commit; do not move a published
  `ghost/vX.Y.Z`, the proxy caches it immutably and a fix needs a new patch
  version.
- Do not edit the `Version` fallback in `ghost/bridge.go`: it is only a
  placeholder, and the real version is injected at build time from
  `git describe --tags --match 'v[0-9]*'` via ldflags (see `README.md`). The
  anchored pattern matters: bare `v*` crosses slashes and would match a
  `vendor/v1.0.0` tag too, and with no pattern the `ghost/vX.Y.Z` module tag
  wins over the release tag.

## Commit & Pull Request Guidelines

- Never commit or push without explicit approval from the user. Prepare the changes, show what was done, and wait for the user's go-ahead.
- Before committing Go changes, run `golangci-lint run --fix` from `ghost/` and make sure it reports 0 issues; it uses the project `.golangci.yml` and covers `gofmt`/`go vet`.
- Commit messages follow [Conventional Commits](https://www.conventionalcommits.org/en/v1.0.0/#specification): `type: description`, lowercase and imperative (e.g. `fix: prevent racing of requests`, `feat: add send media content`, `docs: document the public api`).
- Keep the commit subject within 50 characters
- Wrap the commit body at 72 characters: hard-wrap every line at a word boundary, so no body line is longer than 72 characters.
- Split a change set into thematic commits by slicing what is already on disk: never roll the working tree back, hand-craft intermediate file states or rewrite commits to make every commit in the series build on its own.
- A file that carries several themes goes into a single commit; only the final state has to pass `go build`, `go test` and the linter.
