#!/usr/bin/env bash
# Build a small unsigned APK into a test directory. No SDK or binary is fetched.
set -euo pipefail
f=$(realpath "$(dirname "$0")/fixtures/share")
out=$(realpath -m "${1:?new output directory}")
aapt2=${AAPT2:-aapt2}
java=${JAVA_BIN:-java}
test ! -e "$out"
mkdir -m 700 -p "$out"
tmp=$(mktemp -d)
trap 'rm -rf -- "$tmp"' EXIT
mkdir -p "$tmp"/{src,classes,dex}
android=$(realpath "${ANDROID_JAR:?SDK platform android.jar required}")
support=$(realpath "${FILE_PROVIDER_JAR:?Android Support v4 support-compat classes.jar required}")
r8=$(realpath "${R8_JAR:?D8/R8 jar required}")
"$aapt2" compile --dir "$f/res" -o "$tmp/res.zip"
"$aapt2" link --manifest "$f/AndroidManifest.xml" --java "$tmp/src"   -I "$android" -o "$tmp/fixture.apk" "$tmp/res.zip"
find "$f/src" "$tmp/src" -name '*.java' -print > "$tmp/sources"
if test -n "${ECJ_JAR:-}"; then
  "$java" -jar "$ECJ_JAR" -nowarn -encoding UTF-8 -source 8 -target 8     -classpath "$android:$support" -d "$tmp/classes" @"$tmp/sources"
else
  "${JAVAC:-javac}" --release 8 -classpath "$android:$support" -d "$tmp/classes" @"$tmp/sources"
fi
(cd "$tmp/classes"; zip -q -r "$tmp/app.jar" .)
"$java" -cp "$r8" com.android.tools.r8.D8 --min-api 26 --lib "$android"   --output "$tmp/dex" "$tmp/app.jar" "$support"
(cd "$tmp/dex"; zip -q "$tmp/fixture.apk" classes*.dex)
mv "$tmp/fixture.apk" "$out/share-fixture.apk"
printf '%s\n' 'APKC bridge' > "$out/expected.txt"
