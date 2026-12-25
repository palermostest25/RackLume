#!/usr/bin/env bash
# SPDX-License-Identifier: MIT
# Builds and unit-tests the native RackLume iOS SwiftUI app and packages an
# unsigned IPA (for AltStore, SideStore, Feather, or Sideloadly).
set -euo pipefail
cd "$(dirname "$0")"

VERSION_NAME=${VERSION_NAME:-0.2.0}
BUILD_NUMBER=${BUILD_NUMBER:-1}
OUT_DIR=${OUT_DIR:-build}
rm -rf "$OUT_DIR"
mkdir -p "$OUT_DIR"

echo "=== Building & testing RackLume iOS ($VERSION_NAME / $BUILD_NUMBER) ==="
SIM_ID=$(xcrun simctl list devices available | grep -E "iPhone (17|16|15|14)" | head -n 1 | sed -E 's/.*\(([0-9A-F-]+)\).*/\1/' || true)
if [ -n "$SIM_ID" ]; then
  echo "Running unit tests on simulator $SIM_ID..."
  xcodebuild test \
    -project RackLume.xcodeproj \
    -scheme RackLume \
    -destination "platform=iOS Simulator,id=$SIM_ID" \
    -derivedDataPath "$OUT_DIR/DerivedData" \
    MARKETING_VERSION="$VERSION_NAME" \
    CURRENT_PROJECT_VERSION="$BUILD_NUMBER" \
    CODE_SIGNING_ALLOWED=NO
else
  echo "No iPhone simulator found; building for generic iOS Simulator..."
  xcodebuild build-for-testing \
    -project RackLume.xcodeproj \
    -scheme RackLume \
    -destination "generic/platform=iOS Simulator" \
    -derivedDataPath "$OUT_DIR/DerivedData" \
    MARKETING_VERSION="$VERSION_NAME" \
    CURRENT_PROJECT_VERSION="$BUILD_NUMBER" \
    CODE_SIGNING_ALLOWED=NO
fi

echo "=== Building unsigned Release IPA (iphoneos) ==="
xcodebuild build \
  -project RackLume.xcodeproj \
  -scheme RackLume \
  -configuration Release \
  -sdk iphoneos \
  -destination "generic/platform=iOS" \
  -derivedDataPath "$OUT_DIR/DerivedDataDevice" \
  MARKETING_VERSION="$VERSION_NAME" \
  CURRENT_PROJECT_VERSION="$BUILD_NUMBER" \
  CODE_SIGNING_ALLOWED=NO \
  CODE_SIGNING_REQUIRED=NO \
  CODE_SIGN_IDENTITY=""

APP_PATH="$OUT_DIR/DerivedDataDevice/Build/Products/Release-iphoneos/RackLume.app"
mkdir -p "$OUT_DIR/Payload"
cp -R "$APP_PATH" "$OUT_DIR/Payload/RackLume.app"
(cd "$OUT_DIR" && zip -qr racklume-ios.ipa Payload)
SHA=$(shasum -a 256 "$OUT_DIR/racklume-ios.ipa" | cut -d' ' -f1)
echo "Built $OUT_DIR/racklume-ios.ipa, sha256 $SHA"
