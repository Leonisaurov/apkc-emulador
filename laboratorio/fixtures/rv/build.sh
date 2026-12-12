#!/usr/bin/env bash
# Independent test APK: compile only our adapter/activity; reuse unchanged AndroidX DEX streams.
set -euo pipefail
cd "$(dirname "$0")"
: "${ANDROID_HOME:?}" "${JAVA_HOME:?}"
ORIG=$(realpath "$1"); OUT=$(realpath -m "$2")
echo "72fdb596045116bf5ba1b5bdf5b26fddb9acc0bd074ad9f2da9eb0ae85e83a4e  $ORIG" | sha256sum -c -
JAR="$ANDROID_HOME/platforms/android-34/android.jar"; BT="$ANDROID_HOME/build-tools/34.0.0"
TMP=$(mktemp -d); trap 'rm -rf "$TMP"' EXIT
mkdir -p "$TMP/api" "$TMP/classes" "$TMP/dex"
export PATH="$JAVA_HOME/bin:$PATH"
"$JAVA_HOME/bin/javac" -encoding UTF-8 --release 8 -g -classpath "$JAR" -d "$TMP/api" $(find signature -name '*.java')
"$JAVA_HOME/bin/javac" -encoding UTF-8 --release 8 -g -classpath "$JAR:$TMP/api" -d "$TMP/classes" $(find src -name '*.java')
"$BT/d8" --lib "$JAR" --classpath "$TMP/api" --min-api 23 --output "$TMP/dex" $(find "$TMP/classes" -name '*.class')
"$BT/aapt2" compile --dir res -o "$TMP/res.zip"
"$BT/aapt2" link -I "$JAR" --manifest AndroidManifest.xml -o "$TMP/base.apk" "$TMP/res.zip"
python3 - "$TMP" "$ORIG" "$OUT" <<'PY'
import sys,zipfile,re,pathlib
p,original,out=sys.argv[1:]
with zipfile.ZipFile(p+'/base.apk') as base,zipfile.ZipFile(original) as source,zipfile.ZipFile(out,'w',compression=zipfile.ZIP_DEFLATED) as target:
    for n in base.namelist():target.writestr(n,base.read(n))
    dex=[n for n in source.namelist() if re.fullmatch(r'classes\d*\.dex',n)]
    assert len(dex)==29
    for n in dex:target.writestr(n,source.read(n))
    target.write(p+'/dex/classes.dex','classes30.dex')
with zipfile.ZipFile(original) as source,zipfile.ZipFile(out) as target:
    assert all(source.read(n)==target.read(n) for n in dex)
print('29 original DEX streams verified; compiled probe is classes30.dex; compile-only signatures excluded.')
PY
