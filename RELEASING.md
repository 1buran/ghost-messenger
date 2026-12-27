# Releasing

How a new version of the app reaches the phone, step by step, in the three
repositories involved in the phone release. The tasks below do all of it; every
step also lists the commands the task runs, so the same release can be cut by
hand.

```
ghost-messenger (core)                         ghost-messenger-android            phone
┌──────────────────────┐                     ┌──────────────────────┐          ┌─────────┐
│ tag vX.Y.Z           │                     │ ghost.version = tag  │          │ F-Droid │
│ xc "release"         │──ghost-vX.Y.Z.aar──▶│ xc "core"  (sha256)  │          │ client  │
│   bind + sha256      │  + .sha256          │ xc "fdroid version"  │          │         │
│   gh release create  │                     │ changelogs/<vc>.txt  │          │         │
└──────────────────────┘                     │ xc "build" → APK     │          │         │
                                             │ xc "fdroid publish"  │──index──▶│         │
                                             │ xc "fdroid check"    │          └─────────┘
                                             └──────────────────────┘
```

One release = one core tag (only when the core changed) + one app version +
one publish. Only the core is tagged: the app carries no tags at all, its
`versionCode` is the marker the client compares, and the release notes live in
`fastlane/metadata/android/<locale>/changelogs/<versionCode>.txt`. The app version
and the core version move independently: an app-only change needs steps 2 and 3
only, a core-only change that the app should ship needs all three.

## One-time setup

- `gh` installed and authenticated (`gh auth status`): it fetches the core
  artifact in the app repository and creates the release in the core one.
- `fdroidrepo` installed: `xc "fdroid install"` in the app repository.
- The keystore and the credentials, outside both repositories:
  `~/.config/ghost-messenger/release.keystore`,
  `android/keystore.properties` (gitignored, in the app repository) and
  `~/.config/ghost-messenger/publish.env`.
- `gomobile`, the Android SDK with the NDK, and `ANDROID_HOME` /
  `ANDROID_NDK_HOME` exported, to build the core library.
- The core repository is private, so the Go toolchain needs to be allowed to
  fetch it without the module proxy: `GOPRIVATE` must cover
  `github.com/1buran/ghost-messenger` (the tasks export it themselves). A git
  credential for GitHub is needed too (`git@github.com:` over SSH, or the
  `insteadOf` rewrite).

## 1. The core: tag and publish the library

Do this only when the core changed.

### Bootstrap IP fallback

The explicit IPNI addresses in `node/announce.go` are a fallback for networks
where DNS/DoH is blocked; DNS remains the source of truth. Check them once
every five core releases, before the changelog commit, so a refreshed seed
ships with the release:

```sh
xc "bootstrap-ips"
```

Compare the output with `ipniBootstrapAddrs` in `node/announce.go`; if an IP or
port changed, update the explicit entries and the "as of" date. Last check:
`v0.46.0` (2026-12-27). Update this line when you run the check; the next check
is five core releases later.

```sh
cd ~/projects/ghost-messenger

# 1. Decide the version. Pre-1.0: a breaking change is a minor bump. The
#    module lives at the root of the repository, so the tag is the version.

# 2. Move the [Unreleased] entries of CHANGELOG.md under
#    ## [vX.Y.Z] - YYYY-MM-DD and leave [Unreleased] in place.
$EDITOR CHANGELOG.md
git add CHANGELOG.md
git commit -m "docs: release vX.Y.Z"
git push origin main

# 3. Tag the release commit and push the tag: the GitHub release is created
#    from it, and an existing tag is never moved.
git tag vX.Y.Z
git push origin vX.Y.Z

# 4. Build the Android library from the tag and publish it as a release asset.
#    The task refuses to run on a dirty tree or when HEAD is not the tag.
xc "release" X.Y.Z
```

By hand, step 4 is:

```sh
export GOPRIVATE="${GOPRIVATE:+$GOPRIVATE,}github.com/1buran/*"
TAG=vX.Y.Z
npm run build                      # the web assets are embedded into the binary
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
```

The release body is the `CHANGELOG.md` section of the version — what changed
since the previous release — plus the compare link to that release, not the
GitHub-generated notes: the changelog is the source of truth and the page should
show it.

Only `arm64-v8a` is bound, and the digest is published next to the library: the
app checks it before it assembles an APK. `ghost-sources.jar`, which the bind
also writes, is gitignored and is not published.

Both the artifact and its digest carry the tag, so the release list and the
checkout say which version they hold without opening anything.

Check it:

```sh
gh release view vX.Y.Z --json assets --jq '[.assets[].name]'
unzip -l "ghost-vX.Y.Z.aar" | grep jni/   # exactly one: jni/arm64-v8a/libgojni.so

# Which version the library declares about itself. `-s -w` strips the symbols,
# not the build info, and the flags the release task used are recorded there:
# the app compares this with its pin before it builds, so a release cut from the
# wrong commit or uploaded under the wrong name cannot go unnoticed.
unzip -p "ghost-vX.Y.Z.aar" 'jni/*/libgojni.so' > /tmp/libgojni.so
go version -m /tmp/libgojni.so | grep ldflags
#   -ldflags="-s -w -X github.com/1buran/ghost-messenger.Version=vX.Y.Z -checklinkname=0"
# Without the Go toolchain the same field is a string in the library:
#   unzip -p "ghost-vX.Y.Z.aar" 'jni/*/libgojni.so' \
#       | grep -a -o 'ghost-messenger\.Version=v[^ "]*'
```

## 2. The app: pin the core, bump the version, write the changelog

```sh
cd ~/projects/ghost-messenger-android

# 1. Pin the new core release (skip if the core did not change).
printf 'vX.Y.Z\n' > ghost.version

# 2. Fetch the artifact and check its sha256. Run this after the pin change:
#    it fails loudly if the release, the asset or the digest is wrong.
xc "core"

# 3. Bump the app version: versionCode +1, versionName to the new one.
xc "fdroid version" 1.2          # versionCode 2 → 3, versionName "1.2"

# 4. Write the release notes for the NEW versionCode — the file name is the
#    versionCode, not the versionName. A short `Release Changes:` list with one
#    lowercase added/changed/fixed line per user-visible change. Do this before
#    publishing.
$EDITOR fastlane/metadata/android/en-US/changelogs/3.txt

# 5. Build the signed APK and check what went in.
xc "build"
"$ANDROID_HOME"/build-tools/*/aapt2 dump badging \
    android/app/build/outputs/apk/release/app-release.apk | head -1

# 6. Commit the pin, the version and the changelog. Without this the next
#    release starts from the old versionCode and clients see nothing.
git add ghost.version android/app/build.gradle \
        fastlane/metadata/android/en-US/changelogs/3.txt
git commit -m "chore: release 1.2"
git push
```

By hand: steps 1, 3 and 4 are files — `ghost.version`, `versionCode` and
`versionName` in `android/app/build.gradle`, and the changelog file. Step 2 is
`gh release download vX.Y.Z --repo 1buran/ghost-messenger --pattern
'ghost-vX.Y.Z.aar*' --dir android/app/libs --clobber` followed by `(cd
android/app/libs && sha256sum -c ghost-vX.Y.Z.aar.sha256)`. The artifact keeps the
name it was published under, so the previous `*.aar` goes from `libs` first: the
build picks up every one of them and two would collide. Step 5 is `cd android &&
./gradlew --quiet assembleRelease`. Releases cut before the assets carried the tag
published `ghost.aar` and `ghost.aar.sha256`; the `core` task falls back to those
names.

Only the app's `versionCode` must strictly increase; `versionName` is free text
the client shows. A release without a new changelog file publishes without
release notes — the client then keeps showing the previous ones. Keep the file
to a concise `Release Changes:` list: one lowercase `added`/`changed`/`fixed`
line per user-visible change, no prose and no core version footer:

    Release Changes:
    - added contact device certificate sync between paired devices
    - fixed message history sync stalling on large inline images

## 3. Publish to F-Droid and verify

```sh
cd ~/projects/ghost-messenger-android

xc "fdroid publish"    # indexes the APK and uploads the repository
xc "fdroid check"      # phone-free verification of what is deployed
```

By hand, `publish` is `fdroidrepo -env ~/.config/ghost-messenger/publish.env`
from the app repository root: the defaults find `android/` (the APK),
`android/keystore.properties` (the keys), `fastlane/metadata/android` (the
listing) and `fdroid/repo.json` (the repository facts).

The publish uploads the assets first and `entry.jar` last, so a client never
reads an index that points at a file that is not there yet, and it verifies the
stored size of every file afterwards. Re-running it is safe: the file names are
stable and the index is rebuilt.

Then:

- On the phone: **F-Droid → the repository → pull to refresh**. The app should
  offer the update, and its card should show the new release notes.
- On a new phone, `xc "fdroid qr"` draws the two codes that add the repository.
- To see the deployed facts without a phone. Note where each part lives in the
  v1 index: the version is under `packages`, the release notes of the newest
  version are under `apps[].localized`:

  ```sh
  set -a; . ~/.config/ghost-messenger/publish.env; set +a
  curl -s -u "$BASIC_USER:$BASIC_PASS" "$REPO_URL/index-v1.json?cb=$(date +%s)" | jq -r '
      .packages["com.ghost.messenger"][0] as $p
      | .apps[0].localized["en-US"] as $l
      | "versionCode=\($p.versionCode) versionName=\($p.versionName) whatsNew=\($l.whatsNew // "none")"'
  ```

  `?cb=` is there to slip past a cached copy at the edge; without it the host may
  answer with the previous index for a while.

## What went wrong before, and why

| Symptom                                                       | Cause and fix                                                                                                                                                 |
| ------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `git add … changelogs/3.txt` fails: no such file              | The changelog was not written. Write it **before** publishing, then re-run `xc "fdroid publish"` — a re-publish is safe and adds the notes.                   |
| The published version has no release notes                    | The changelog file was missing at publish time. Create `changelogs/<versionCode>.txt` and publish again.                                                      |
| Clients never see the update                                  | `versionCode` did not increase, or `android/app/build.gradle` was left uncommitted and the next build went back to the old number. Commit it.                 |
| `gomobile: go mod tidy failed … 404` / it asks for a username | The private core could not be fetched: export `GOPRIVATE` for `github.com/1buran/*` and make sure the git credential works.                                   |
| `❌ the tree is dirty, commit or stash first`                 | The release task builds from a clean checkout of the tag on purpose. Commit or stash; the library, its digest and `ghost-sources.jar` are already gitignored. |
| `xc: no xc compatible markdown file found`                    | `xc` only collects tasks under a `## Tasks` heading.                                                                                                          |
| `403` while uploading                                         | `ADMIN_TOKEN` does not match the host secret. The value is read literally: no quotes, no escaping, no trailing space.                                         |
| `failed to upload … is over the … limit`                      | The APK grew past the host's request body limit. Keep `ndk.abiFilters` at `arm64-v8a` and the core bound with `-s -w`, or move the upload elsewhere.          |
| `publish` cannot find an APK                                  | `xc "build"` was not run, or it produced an unsigned APK because `android/keystore.properties` is missing on this machine.                                    |

## What each moving part is

| Thing                                                       | What it is                                                                                                                     |
| ----------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------ |
| Core tag `vX.Y.Z`                                           | The version of the Go module: it is what the SDK and the app pin.                                                              |
| `ghost-vX.Y.Z.aar` + `.sha256`                              | The core compiled for Android, published as release assets named after the tag; the digest is checked before the APK is built. |
| `ghost.version`                                             | The app's pin: which core release the APK is built from.                                                                       |
| `versionCode` / `versionName`                               | The app's own version, in `android/app/build.gradle`; the client compares `versionCode` to decide what is an update.           |
| `fastlane/metadata/android/<locale>/`                       | The listing the client shows, including `changelogs/<versionCode>.txt`.                                                        |
| `fdroid/repo.json`                                          | The facts the index carries that the APK cannot say: licence, author, links, categories, first-publish date, icons.            |
| `index-v1.json`, `index-v2.json`, `entry.json`, `entry.jar` | What `fdroidrepo` builds and uploads; `entry.jar` is signed and is the file the client fetches first.                          |
| `fdroid/worker.js`                                          | The host: Basic auth on reads, admin token on writes, an R2 bucket behind it. Deployed by hand in the Cloudflare dashboard.    |

## Desktop client

The desktop client is a separate repository,
[ghost-messenger-desktop](https://github.com/1buran/ghost-messenger-desktop).
It consumes the core as a Go module pinned to a release tag, does not use the
Android library, and has its own version and its own plain tag. Its release is
a GitHub release with a Linux tarball, a Windows zip and a checksum file. The
phone flow above stays independent.

The desktop `core` task builds the core's web assets from the checkout at
`../ghost-messenger`; the desktop `release` task refuses to run unless that
checkout is at the tag pinned in `ghost.version`. Check out the core tag
before building the desktop release, not the branch that happens to be checked
out.

### 1. Pin the core and bump the desktop version

Do this when the core changed. The desktop `ghost.version` is the core tag from
the phone/core release above.

```sh
cd ~/projects/ghost-messenger
git checkout vX.Y.Z        # the core tag published in step 1 above

cd ~/projects/ghost-messenger-desktop
printf 'vX.Y.Z\n' > ghost.version
xc "core"                  # sync go.mod and build the core's web assets
git add ghost.version go.mod go.sum
git commit -m "chore: bump core to vX.Y.Z"
```

### 2. Cut the desktop release

The desktop version `vA.B.C` is independent of the core version. Move the
`[Unreleased]` entries of `CHANGELOG.md` under
`## [vA.B.C] - YYYY-MM-DD`, leaving `[Unreleased]` in place, then commit, tag
and publish:

```sh
cd ~/projects/ghost-messenger-desktop
$EDITOR CHANGELOG.md
git add CHANGELOG.md
git commit -m "docs: release vA.B.C"
git push origin main
git tag vA.B.C
git push origin vA.B.C
xc "release" A.B.C
```

The task requires a clean desktop tree, `HEAD` tagged `vA.B.C`, the core
checkout at `ghost.version`, and an authenticated `gh`. It builds the two
archives and runs `gh release create --verify-tag`; the release body is the
`CHANGELOG.md` section of the version plus the compare link.

Linux is built natively with cgo and WebKitGTK. Windows is cross-compiled on
Linux with cgo disabled because Wails' Windows backend is pure Go; no mingw is
needed, but the exe has to be smoke-tested on Windows before the release is
announced. macOS is not built yet.

The finished release carries three stable-named assets, so
`/releases/latest/download/<name>` always resolves to the latest release:

- `ghost-messenger-desktop-linux-amd64.tar.gz` — binary and `LICENSE`.
- `ghost-messenger-desktop-windows-amd64.zip` — exe and `LICENSE`.
- `ghost-messenger-desktop-SHA256SUMS` — digests of both archives.

Check it:

```sh
gh release view vA.B.C --json assets --jq '[.assets[].name]'
gh release view vA.B.C --json body --jq .body
```

The core checkout is left on the tag after the build; switch it back to your
branch when done. Signing and installers are not wired yet.
