#!/usr/bin/env bash
set -euo pipefail

if [[ $# -ne 1 ]]; then
  echo "usage: $0 OUT/classes.dex" >&2
  exit 2
fi
: "${ANDROID_HOME:?set ANDROID_HOME to an Android SDK containing platform-34 and build-tools 34.0.0}"

out=$1
sdk="$ANDROID_HOME"
platform="$sdk/platforms/android-34/android.jar"
d8="$sdk/build-tools/34.0.0/d8"
[[ -r "$platform" ]] || { echo "missing $platform" >&2; exit 1; }
[[ -x "$d8" ]] || { echo "missing executable $d8" >&2; exit 1; }

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
mkdir -p "$tmp/classes" "$tmp/dex" "$(dirname "$out")"
if command -v javac >/dev/null 2>&1; then
  javac -source 8 -target 8 -d "$tmp/classes" "$(dirname "$0")/SplitFixture.java"
else
  java --module jdk.compiler/com.sun.tools.javac.Main -source 8 -target 8 \
    -d "$tmp/classes" "$(dirname "$0")/SplitFixture.java"
fi
"$d8" --lib "$platform" --min-api 21 --output "$tmp/dex" "$tmp/classes/com/apkc/stringsplit/SplitFixture.class"
cp "$tmp/dex/classes.dex" "$out"
sha256sum "$out"
