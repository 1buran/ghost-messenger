#!/bin/bash
LIB_DEST="android/app/libs"
mkdir -p "$LIB_DEST"

echo "🚀 Buil Go-core of GHOST..."

cd ghost && gomobile bind -v -target=android -androidapi 30 -o "../$LIB_DEST/ghost.aar" .
cd -

if [ $? -eq 0 ]; then
    echo "✅ Done! Android lib has been added to $LIB_DEST"
else
    echo "❌ Build failed"
    exit 1
fi
