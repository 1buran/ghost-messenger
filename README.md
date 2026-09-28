# P2P Messenger

[![CircleCI](https://dl.circleci.com/status-badge/img/gh/1buran/ghost-messenger/tree/main.svg?style=svg&circle-token=CCIPRJ_FSPgSxkkHkLhnnCEtxForZ_1e85a42fafd56984890c09f27dae2bbd5a914283)](https://dl.circleci.com/status-badge/redirect/gh/1buran/ghost-messenger/tree/main)
[![Coverage](https://img.shields.io/endpoint?url=https%3A%2F%2Fgist.githubusercontent.com%2F1buran%2Fe9f9868f91c063a811182e7183b307a0%2Fraw%2Fcoverage.json)](https://app.circleci.com/pipelines/github/1buran/ghost-messenger?branch=main)

# Build

Requirements:
- Android Studio
- Android SDK 11 (api version 30)
- Android NDK
- Java OpenJDK 17 (jdk17-openjdk)
- Tailwind CSS cli

Export env settings:

```sh
export ANDROID_HOME=$HOME/Android/Sdk
export ANDROID_NDK_HOME=$ANDROID_HOME/ndk/29.0.14206865
export PATH=$ANDROID_HOME/platform-tools:$ANDROID_HOME/cmdline-tools/latest/bin:$PATH
```

Inside `ghost` dir (go part):

```sh
gomobile bind -v -target=android -androidapi 30 -ldflags="-s -w" -o ../android/app/libs/ghost.aar .
```

`-s -w` strips the debug information from the Go core. It costs nothing for a
release build and takes the published APK from 50 MB down to 37 MB, which is what
keeps it inside the upload limit of the F-Droid repository (see below).

## Tasks

These are tasks of [xc](https://github.com/joerdav/xc) runner.

### build
req:  build-css

Build Go-core (ghost.aar)

```
LIB_DEST="android/app/libs"
mkdir -p "$LIB_DEST"
# Only the release tags: `ghost/vX.Y.Z` is the Go module tag and would win here.
VERSION=$(git describe --tags --match 'v[0-9]*' --always --dirty)
cd ghost && gomobile bind -v -target=android -androidapi 30 -ldflags="-s -w -X github.com/1buran/ghost-messenger/ghost.Version=$VERSION -checklinkname=0" -o "../$LIB_DEST/ghost.aar" .
if [ $? -eq 0 ]; then
    echo "✅ Done! Android lib has been added to $LIB_DEST"
else
    echo "❌ Build failed"
    exit 1
fi
```

### build-css

Build css/js
```
npm run build
```


### protobuf

Rebuild protobuf things

```
cd ghost/protocol && protoc --go_out=. --go_opt=paths=source_relative message.proto
```

### web client
req:  build-css

Run web client

```
cd ghost && go run cmd/web/main.go
```

### web client 2
req:  build-css

Run second web client

```
cd ghost && GHOST_MESSENGER_STORAGE_PATH=.ghost-messenger2 go run cmd/web/main.go
```

### fdroid version
Inputs: VERSION

Bump versionCode and versionName for a release

```
GRADLE="android/app/build.gradle"
CODE=$(grep -m1 -E "^[[:space:]]*versionCode[[:space:]]+[0-9]+" "$GRADLE" | grep -oE "[0-9]+")
if [ -z "$CODE" ]; then
    echo "❌ no versionCode in $GRADLE"
    exit 1
fi
NEXT=$((CODE + 1))
sed -i -E "s/^([[:space:]]*)versionCode[[:space:]]+${CODE}$/\1versionCode ${NEXT}/" "$GRADLE"
sed -i -E "s/^([[:space:]]*)versionName[[:space:]]+\".*\"$/\1versionName \"${VERSION}\"/" "$GRADLE"
git --no-pager diff -- "$GRADLE"
echo "✅ versionCode ${CODE} → ${NEXT}, versionName → ${VERSION}"
echo "✍️  write fastlane/metadata/android/en-US/changelogs/${NEXT}.txt, then run xc [fdroid publish]"
```

### fdroid install

Install the publisher, which is a separate command and not part of this module

```
go install github.com/1buran/fdroidrepo@v0.1.0
```

### fdroid publish
req:  build

Build the signed release APK, index it and publish the private F-Droid repository

```
fdroidrepo -build-cmd "./gradlew --quiet assembleRelease" -build-dir android -env ~/.config/ghost-messenger/publish.env
```

### fdroid check

Check the published repository through the Worker: the password, the admin token and every file the index names

```
fdroidrepo -check -env ~/.config/ghost-messenger/publish.env
```

### fdroid qr

Draw the QR codes that add the repository to a phone right in the terminal: one carries the credentials and the fingerprint, the other only the address (needs `qrencode`)

```
fdroidrepo -qr -env ~/.config/ghost-messenger/publish.env
```

### fdroid serve
req:  build

Build the repository and serve it locally with the same Basic auth, for a pre-flight check over adb reverse

```
fdroidrepo -build-cmd "./gradlew --quiet assembleRelease" -build-dir android -no-publish -serve :8080 -env ~/.config/ghost-messenger/publish.env
```

## SDK

The SDK for bots and other clients is a separate module,
[ghost-messenger-sdk](https://github.com/1buran/ghost-messenger-sdk): the node and
bot packages, and the echo bot that used to sit in `ghost/cmd/bot`, live there
and are released on their own.

## F-Droid

The app ships through a private F-Droid repository: a Cloudflare Worker in front
of an R2 bucket, where reads need a password and writes need a separate admin
token. The repository address is a `*.workers.dev` subdomain, because Cloudflare
Pages cannot host the APK (25 MiB per file) and GitHub Pages cannot ask for a
password.

The F-Droid client is the consumer: it speaks HTTP Basic auth and nothing else,
so the password is what protects the repository, and the signed index is what
protects the phone from a swapped APK.

### What lives where

```
fdroid/
├── worker.js            the Worker: Basic auth on reads, admin token on writes
├── repo.json            repository name, licence, author, categories, links
└── icon.png             1024x1024, the repository and listing icon
fastlane/metadata/android/en-US/
├── title.txt, short_description.txt, full_description.txt
├── changelogs/<versionCode>.txt
└── images/phoneScreenshots/*.png
```

The publisher is not here: it is the standalone command
[fdroidrepo](https://github.com/1buran/fdroidrepo), which builds, indexes, signs
and uploads the repository. It treats this project as any other, installs with
`go install` (the `fdroid install` task) and is pinned at a version there, so
the knowledge of what the F-Droid client wants lives in its repository.

Nothing secret is in the tree. The keys live in
`~/.config/ghost-messenger/` and the publisher's credentials in
`~/.config/ghost-messenger/publish.env`; both are outside the repository, and
`android/keystore.properties` and `publish.env` are gitignored. The tasks pass
that path explicitly, because the command defaults to its own
`~/.config/fdroidrepo/publish.env`.

### The APK size budget

The upload goes through the Worker, and Cloudflare refuses a request body above
100 MB, so the APK has to stay below that — with room to grow:

| Build | APK |
| --- | --- |
| four ABIs, debug information, unsigned | 174 MB |
| arm64-v8a only (`ndk.abiFilters` in `android/app/build.gradle`) | 50 MB |
| arm64-v8a and the core bound with `-ldflags="-s -w"` | **37 MB** |

Almost all of it is the Go core: one `libgojni.so` per ABI, about 40 MB each with
debug information and 28 MB without. `-s -w` in the `xc build` task and the
`abiFilters` line are therefore load-bearing for publishing, not just tidiness:
the four-ABI build cannot be uploaded at all. If a future change pushes the APK
back over ~100 MB, either drop more from it or move the upload to the R2 S3 API
instead of the Worker.

Should the app ever have to run on 32-bit or x86 devices, add those ABIs back and
switch the upload path rather than the other way round.

### Replacing the icon

`fdroid/icon.png` (1024×1024) carries three roles: the repository icon in the
F-Droid client, the app icon in the listing, and the source of the launcher
mipmaps. Any square PNG fits — generated art, a drawing, a mock-up screenshot —
as long as it is at least 512×512, because the largest mipmap is 192×192:

```sh
magick <new-icon>.png -resize 1024x1024! fdroid/icon.png
for d in mdpi:48 hdpi:72 xhdpi:96 xxhdpi:144 xxxhdpi:192; do
    density=${d%%:*}; size=${d##*:}
    magick fdroid/icon.png -resize ${size}x${size} \
        android/app/src/main/res/mipmap-$density/ic_launcher.png
done
```

Keep the subject inside the central 60% of the canvas: an Android launcher masks
the corners of a square icon, and F-Droid draws it at a few dozen pixels.

The current art is a rounded square whose corners are transparent, so a launcher
crops it without showing a light square behind the rounding. A generator that
draws a rounded square on a light background leaves either opaque corners or a
faint film of them, and both are a one-liner away from being right. Opaque
corners, the first attempt of this icon, are flood-filled from the four corners:

```sh
magick <new-icon>.png -alpha set -fuzz 12% -fill none \
    -draw "color 0,0 floodfill" -draw "color 1023,0 floodfill" \
    -draw "color 0,1023 floodfill" -draw "color 1023,1023 floodfill" \
    fdroid/icon.png
```

A faint film, which is what the current file arrived with (`alpha` around 4 of
255 outside the rounding), is pushed to zero while the anti-aliased edge is kept:

```sh
magick <new-icon>.png -channel A -level 4%,100% +channel \
    -strip fdroid/icon.png
```

Check both with `magick fdroid/icon.png -format '%[pixel:p{0,0}]' info:`; the
corner should read `srgba(0,0,0,0)` and the pixels inside the art should stay
opaque.

Then republish, so the new digests reach the index.

### One-time setup

1. Create an R2 bucket (`ghost-messenger-fdroid`) in the Cloudflare dashboard.
   Do not enable its public `r2.dev` address: the objects are served only
   through the Worker, which is what enforces the password.

2. Create a Worker, paste `fdroid/worker.js` and add:

   | Binding | Type | Value |
   | --- | --- | --- |
   | `REPO` | R2 bucket | `ghost-messenger-fdroid` |
   | `BASIC_USER` | secret | the reader name, for example `ghost` |
   | `BASIC_PASS` | secret | a long password (this is the only lock) |
   | `ADMIN_TOKEN` | secret | a second long random value, for publishing |

   The Worker answers at `https://<worker>.<account>.workers.dev`, and the
   repository address is that URL with `/repo` appended.

   Add them in the **Production** environment and press **Deploy** afterwards:
   settings changes create a new version, and the running one keeps its old
   `env` until it is deployed. A Worker that is missing the `REPO` binding
   answers `500` with the names it does see, which is what tells a typo in a
   binding name apart from a version that was never deployed.

3. Create the signing keys. Both aliases live in one keystore, because that is
   what the Android build reads; `ghost-messenger` signs the APK and `fdroid`
   signs the index:

   ```sh
   mkdir -p ~/.config/ghost-messenger
   keytool -genkeypair -keystore ~/.config/ghost-messenger/release.keystore \
       -alias ghost-messenger -keyalg RSA -keysize 4096 -validity 10000
   keytool -genkeypair -keystore ~/.config/ghost-messenger/release.keystore \
       -alias fdroid -keyalg RSA -keysize 4096 -validity 10000
   ```

   Then write `android/keystore.properties` (gitignored):

   ```properties
   storeFile=/home/<user>/.config/ghost-messenger/release.keystore
   storePassword=<password>
   keyAlias=ghost-messenger
   keyPassword=<password>
   indexKeyAlias=fdroid
   ```

   **Back up the keystore and its password.** Without them the published app can
   never be updated, only reinstalled.

4. Write `~/.config/ghost-messenger/publish.env` and `chmod 600` it:

   ```properties
   REPO_URL=https://<worker>.<account>.workers.dev/repo
   BASIC_USER=ghost
   BASIC_PASS=<the reader password>
   ADMIN_TOKEN=<the admin token>
   ```

   The values are read literally: nothing is expanded, `$` and `\` included, and
   only quotes that wrap the whole value are dropped. So write a secret exactly
   as the dashboard holds it — no surrounding quotes, no escaping, no trailing
   space — or the Worker answers `403` on every upload. The reliable way to
   write such a file is a quoted heredoc, which expands nothing:

   ```sh
   cat > ~/.config/ghost-messenger/publish.env <<'EOF'
   REPO_URL=https://<worker>.<account>.workers.dev/repo
   BASIC_USER=ghost
   BASIC_PASS=<the reader password>
   ADMIN_TOKEN=<the admin token>
   EOF
   chmod 600 ~/.config/ghost-messenger/publish.env
   ```

### Publishing a release

Four steps, three of them a task. The task names carry a space, so quote them,
or run `xc` with no arguments and pick from the list:

```sh
xc "fdroid install"          # once per machine: go install fdroidrepo@v0.1.0
xc "fdroid version" 1.1      # versionCode + 1, versionName 1.1, and a reminder
$EDITOR fastlane/metadata/android/en-US/changelogs/2.txt   # what the client shows
xc "fdroid publish"          # npm run build + gomobile bind + APK + index + upload
xc "fdroid check"            # the password, the admin token and every published file
```

`fdroid publish` requires `build`, so the Go core and the web assets are rebuilt
beforehand: an APK built from a stale `ghost.aar` would ship an old client. Write
the changelog file for the new `versionCode`, or the listing keeps showing the
previous notes.

`fdroid check` is the phone-free verification: it reads the repository exactly
like a client (401 without a password, `entry.json`, the index digest, every file
the index names) and writes and deletes a probe object, so a wrong admin token, a
missing R2 binding or a half-uploaded release is reported by name. It prints one
line per file and exits non-zero on the first surprise.

Useful flags of the publisher:

```sh
fdroidrepo -no-publish                             # build the repository locally only
fdroidrepo -no-publish -serve :8080                # and serve it with the same Basic auth
fdroidrepo -apk <path>                             # index an APK you built already
fdroidrepo -check                                  # what the fdroid check task runs
```

The command reads `versionCode` and `versionName` from the APK itself, so they
cannot drift away from `android/app/build.gradle`; everything else comes from
`fdroid/repo.json` and the `fastlane` listing. It writes `index-v1.json`,
`index-v1.jar`, `index-v2.json`, `entry.json` and `entry.jar`, signs both jars
with `jarsigner` (the JDK the Android build already needs) and uploads the APK
first and `entry.jar` last, so a client never sees an index that points at a file
that is not there yet. Afterwards it reads every uploaded file back with the
Basic credentials, so a truncated upload is noticed before the index goes out.

### Adding the repository to the phone

The quickest way is the QR task, which draws both codes in the terminal:

```sh
xc "fdroid qr"
```

The first one carries the address, the reader name, the password and the
fingerprint of the index certificate, so one scan sets the repository up and the
client asks nothing: the `fdroidrepos://` scheme is the client's own, and it
moves the credentials into its username and password fields. The second one
carries the address alone, for letting the client ask for the credentials. Scan
either of them from the phone: **Settings → Repositories → Add repository → the
camera button**.

Nothing is written to disk, but the password does end up in the scrollback of the
terminal, so clear it if someone else uses that screen. Drawing needs `qrencode`
and a terminal that renders ANSI colours, which any modern one does.

By hand instead, one line with the credentials included — the client strips them
out and stores them, and the `/repo` suffix is part of the address:

```
https://ghost:<password>@<worker>.<account>.workers.dev/repo
```

Paste it into **Settings → Repositories → Add repository** and check the
fingerprint it shows against the `fdroid` alias of the keystore:

```sh
keytool -list -v -keystore ~/.config/ghost-messenger/release.keystore -alias fdroid
```

### Checking a publish without a phone

`xc "fdroid check"` is the first answer: it walks the deployed repository the way
a client does — the password lock, `entry.json`, the digest of the index it names,
the size of every file the index lists — and writes and deletes a probe object to
prove the admin token and the R2 binding still work.

A desktop F-Droid client is the second opinion, because it parses `index-v1.jar`
with its own code. Against the deployed Worker, or against `-serve :8080` with
`adb reverse tcp:8080 tcp:8080`:

```sh
go run mvdan.cc/fdroidcl@latest repo add ghost 'https://ghost:<password>@<worker>.<account>.workers.dev/repo'
go run mvdan.cc/fdroidcl@latest update
go run mvdan.cc/fdroidcl@latest show com.ghost.messenger
```

`fdroidcl` reads `index-v1.jar` and never checks its signature, so a green run
there says the repository layout and the JSON are right; the signatures are what
the phone checks, and `jarsigner -verify` on the two jars covers that locally.

### Two caveats

- Moving between this repository and the official F-Droid one means
  uninstalling the app first: the official build is signed with F-Droid's key,
  and Android refuses to update an app whose signature changed.
- `-serve` exists for pre-flight checks over `adb reverse`; it is the same
  Basic auth as the Worker, but plain HTTP, so it is not for anything else.
