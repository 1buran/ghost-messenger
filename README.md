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

Build the core

```
go build ./...
```

### release
Inputs: VERSION
req:  build-css

Tag the release commit, build the Android library from it and publish it as a
release asset; the Android app takes `ghost.aar` from there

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
    -o ghost.aar .
sha256sum ghost.aar > ghost.aar.sha256
gh release create "$TAG" ghost.aar ghost.aar.sha256 --title "$TAG" --generate-notes
echo "✅ $TAG published with ghost.aar and its digest"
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


### protobuf

Rebuild protobuf things

```
cd protocol && protoc --go_out=. --go_opt=paths=source_relative message.proto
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
`ghost.aar` from the release the `release` task publishes; the publishing itself
is the standalone command
[fdroidrepo](https://github.com/1buran/fdroidrepo).
