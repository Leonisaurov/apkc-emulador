#!/bin/sh
set -eu
: "${APKC_AAPT2:?Falta APKC_AAPT2}" "${APKC_ANDROID_JAR:?Falta APKC_ANDROID_JAR}"
[ "$#" = 1 ] || exit 2
base=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT HUP INT TERM
mkdir -p "$tmp/res/values" "$tmp/res/layout"
cp "$base/values.xml" "$tmp/res/values/styles.xml"
if [ "${APKC_TEXTSTYLE_EDGE:-0}" = 1 ]; then
    sed 's/ android:paddingLeft="8dp"//' "$base/layout.xml" > "$tmp/res/layout/main.xml"
else
    cp "$base/layout.xml" "$tmp/res/layout/main.xml"
fi
"$APKC_AAPT2" compile --dir "$tmp/res" -o "$tmp/resources.zip"
"$APKC_AAPT2" link -I "$APKC_ANDROID_JAR" --manifest "$base/manifest.xml" -o "$1" "$tmp/resources.zip"
