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
gomobile bind -v -target=android -androidapi 30 -o ../android/app/libs/ghost.aar .
```

## Tasks

These are tasks of [xc](https://github.com/joerdav/xc) runner.

### build
req:  build-css

Build Go-core (ghost.aar)

```
LIB_DEST="android/app/libs"
mkdir -p "$LIB_DEST"
VERSION=$(git describe --tags --always --dirty)
cd ghost && gomobile bind -v -target=android -androidapi 30 -ldflags="-X github.com/1buran/ghost-messenger/ghost.Version=$VERSION -checklinkname=0" -o "../$LIB_DEST/ghost.aar" .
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

### echo bot
req:  build-css

Run echo bot

```
cd ghost && GHOST_MESSENGER_STORAGE_PATH=.ghost-echo-bot go run cmd/bot/main.go
```
