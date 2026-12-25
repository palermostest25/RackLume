#!/usr/bin/env bash
# SPDX-License-Identifier: MIT
#
# Builds the native RackLume Android mobile app using only the Android SDK
# (build-tools + one platform) and a JDK: no Gradle, no downloads.
#
#   ANDROID_HOME   SDK root (default ~/android-sdk)
#   VERSION_NAME   e.g. 0.2.0 (default: git describe or 0.2.0)
#   VERSION_CODE   integer, must grow with each release (default: git commit count)
#   KEYSTORE       signing keystore (default ~/.config/racklume/mobile-release.jks, created if missing)
#   KEYSTORE_PASS  its password (default: read from $KEYSTORE.pass, created with it)
#
# Output: android-mobile/out/racklume-mobile.apk and android-mobile/out/release.json.
# Copy both to <RackLume data dir>/mobile/ to publish; the server offers the APK
# at /mobile and the app updates itself from /api/mobile/latest.
set -euo pipefail
cd "$(dirname "$0")"

SDK=${ANDROID_HOME:-${ANDROID_SDK_ROOT:-$HOME/android-sdk}}
BT=$(ls -d "$SDK"/build-tools/* | sort -V | tail -1)
PLATFORM=$(ls -d "$SDK"/platforms/android-* | sort -V | tail -1)
ANDROID_JAR=$PLATFORM/android.jar

MIN_SDK=24

VERSION_NAME=${VERSION_NAME:-$( (git describe --tags --abbrev=0 2>/dev/null || echo v0.2.0) | sed 's/^v//')}
VERSION_CODE=${VERSION_CODE:-$(git rev-list --count HEAD 2>/dev/null || echo 1)}

KEYSTORE=${KEYSTORE:-$HOME/.config/racklume/mobile-release.jks}
if [ ! -f "$KEYSTORE" ]; then
  mkdir -p "$(dirname "$KEYSTORE")"
  umask 077
  head -c 24 /dev/urandom | base64 | tr -d '/+=' > "$KEYSTORE.pass"
  keytool -genkeypair -keystore "$KEYSTORE" -storepass:file "$KEYSTORE.pass" -alias racklume-mobile \
    -keyalg RSA -keysize 3072 -validity 18250 -dname "CN=RackLume Mobile" >/dev/null
  echo "Created signing key $KEYSTORE (password in $KEYSTORE.pass). Back both up." >&2
fi
if [ -z "${KEYSTORE_PASS:-}" ]; then KEYSTORE_PASS=$(cat "$KEYSTORE.pass"); fi

OUT=out
B=$OUT/build
rm -rf "$B"
mkdir -p "$B/res" "$B/classes" "$B/gen"

echo "RackLume Mobile $VERSION_NAME ($VERSION_CODE), $(basename "$BT")"

"$BT/aapt2" compile --dir res -o "$B/res/main.zip"
"$BT/aapt2" link -o "$B/unsigned.apk" -I "$ANDROID_JAR" --manifest AndroidManifest.xml \
  --java "$B/gen" \
  --version-code "$VERSION_CODE" --version-name "$VERSION_NAME" \
  "$B/res/main.zip"

find src "$B/gen" -name '*.java' > "$B/sources.txt"
javac -Xlint:-options -source 8 -target 8 -bootclasspath "$ANDROID_JAR" -classpath "$ANDROID_JAR" \
  -encoding UTF-8 -d "$B/classes" @"$B/sources.txt"

"$BT/d8" --release --min-api "$MIN_SDK" --lib "$ANDROID_JAR" --output "$B" $(find "$B/classes" -name '*.class')
(cd "$B" && zip -q -j unsigned.apk classes.dex)

"$BT/zipalign" -f -p 4 "$B/unsigned.apk" "$B/aligned.apk"
"$BT/apksigner" sign --ks "$KEYSTORE" --ks-pass "pass:$KEYSTORE_PASS" --ks-key-alias racklume-mobile \
  --out "$OUT/racklume-mobile.apk" "$B/aligned.apk"
"$BT/apksigner" verify "$OUT/racklume-mobile.apk"

SHA=$(sha256sum "$OUT/racklume-mobile.apk" | cut -d' ' -f1)
cat > "$OUT/release.json" <<JSON
{"versionCode": $VERSION_CODE, "versionName": "$VERSION_NAME", "sha256": "$SHA"}
JSON
rm -f "$OUT/racklume-mobile.apk.idsig"
echo "Built $OUT/racklume-mobile.apk ($(du -h "$OUT/racklume-mobile.apk" | cut -f1)), sha256 $SHA"
