# Build

Requirements:
- Android Studio
- Android SDK 11 (api version 30)
- Android NDK
- Java OpenJDK 17 (jdk17-openjdk)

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
