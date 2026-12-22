#!/bin/sh
set -eu
: "${APKC_AAPT2:?Falta APKC_AAPT2}" "${APKC_ANDROID_JAR:?Falta APKC_ANDROID_JAR}"
[ "$#" = 1 ] || { echo "Uso: $0 directorio-salida" >&2; exit 2; }
base=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
mkdir -p "$1"
salida=$(CDPATH= cd -- "$1" && pwd)
[ ! -e "$salida/style.apk" ] && [ ! -e "$salida/style-legacy.apk" ] && [ ! -e "$salida/style-theme.apk" ] || { echo "Ya existen las APK del fixture" >&2; exit 2; }
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT HUP INT TERM
mkdir -p "$tmp/res/values" "$tmp/res/layout"
cp "$base/values.xml" "$tmp/res/values/styles.xml"
cp "$base/layout.xml" "$tmp/res/layout/main.xml"
sed 's/supportsRtl="true"/supportsRtl="false"/' "$base/manifest.xml" > "$tmp/legacy.xml"
"$APKC_AAPT2" compile --dir "$tmp/res" -o "$tmp/resources.zip"
"$APKC_AAPT2" link -I "$APKC_ANDROID_JAR" --manifest "$base/manifest.xml" -o "$tmp/style.apk" "$tmp/resources.zip"
"$APKC_AAPT2" link -I "$APKC_ANDROID_JAR" --manifest "$tmp/legacy.xml" -o "$tmp/style-legacy.apk" "$tmp/resources.zip"
mkdir -p "$tmp/theme/res/values" "$tmp/theme/res/layout"
cp "$base/values-theme.xml" "$tmp/theme/res/values/styles.xml"
cp "$base/layout-theme.xml" "$tmp/theme/res/layout/main.xml"
"$APKC_AAPT2" compile --dir "$tmp/theme/res" -o "$tmp/theme.zip"
"$APKC_AAPT2" link -I "$APKC_ANDROID_JAR" --manifest "$base/manifest.xml" -o "$tmp/style-theme.apk" "$tmp/theme.zip"
cp "$tmp/style.apk" "$salida/style.apk"
cp "$tmp/style-legacy.apk" "$salida/style-legacy.apk"
cp "$tmp/style-theme.apk" "$salida/style-theme.apk"
