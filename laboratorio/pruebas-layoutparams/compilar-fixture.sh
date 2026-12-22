#!/bin/sh
set -eu
: "${APKC_AAPT2:?Falta APKC_AAPT2}" "${APKC_ANDROID_JAR:?Falta APKC_ANDROID_JAR}"
[ "$#" = 1 ] || { echo "Uso: $0 archivo-salida.apk" >&2; exit 2; }
[ ! -e "$1" ] || { echo "Ya existe el fixture APK" >&2; exit 2; }
base=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT HUP INT TERM
mkdir -p "$tmp/res/values" "$tmp/res/layout"
cp "$base/values.xml" "$tmp/res/values/styles.xml"
cp "$base/layout.xml" "$tmp/res/layout/main.xml"
cp "$base/layout-theme.xml" "$tmp/res/layout/theme_limits.xml"
"$APKC_AAPT2" compile --dir "$tmp/res" -o "$tmp/resources.zip"
"$APKC_AAPT2" link -I "$APKC_ANDROID_JAR" --manifest "$base/manifest.xml" -o "$tmp/layoutparams.apk" "$tmp/resources.zip"
cp "$tmp/layoutparams.apk" "$1"
