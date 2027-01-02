#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")"
: "${ANDROID_HOME:?}" "${JAVA_HOME:?}"
BT="$ANDROID_HOME/build-tools/34.0.0"
JAR="$ANDROID_HOME/platforms/android-34/android.jar"
OUT="${1:?output signed APK}"
TMP=$(mktemp -d)
trap 'rm -rf "$TMP"' EXIT
mkdir -p "$TMP/gen" "$TMP/classes" "$TMP/dex"
"$BT/aapt2" compile --dir res -o "$TMP/res.zip"
"$BT/aapt2" link -I "$JAR" --manifest AndroidManifest.xml --java "$TMP/gen" -o "$TMP/app.apk" "$TMP/res.zip"
"$JAVA_HOME/bin/javac" --release 8 -classpath "$JAR" -d "$TMP/classes" $(find src "$TMP/gen" -name '*.java' -print)
"$BT/d8" --lib "$JAR" --min-api 23 --output "$TMP/dex" $(find "$TMP/classes" -name '*.class' -print)
(cd "$TMP/dex" && zip -q "$TMP/app.apk" classes.dex)
"$JAVA_HOME/bin/keytool" -genkeypair -noprompt -keystore "$TMP/test.keystore" -storepass android -keypass android \
  -alias task-snapshot-fixture -keyalg RSA -keysize 2048 -validity 2 \
  -dname "CN=APKC First Party Task Snapshot Fixture, O=Test, C=US"
"$BT/apksigner" sign --ks "$TMP/test.keystore" --ks-pass pass:android --key-pass pass:android --out "$OUT" "$TMP/app.apk"
"$BT/apksigner" verify --verbose "$OUT"
sha256sum "$OUT"
