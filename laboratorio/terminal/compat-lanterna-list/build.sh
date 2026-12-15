#!/usr/bin/env bash
set -euo pipefail
if [[ $# != 2 ]]; then echo "usage: build.sh upstream-2048.jar output-dir" >&2; exit 2; fi
dependency=$(realpath "$1")
expected=6bd4a2bcd65731f06a865622803a03362b7e36ac1e2d9a1c8f4d2ee69c89e64a
[[ $(sha256sum "$dependency" | cut -d' ' -f1) == "$expected" ]]
output=$(mkdir -p -- "$2"; realpath "$2")
here=$(cd "$(dirname "$0")" && pwd)
tmp=$(mktemp -d)
trap 'rm -rf -- "$tmp"' EXIT
# Disable annotation processing; never run the external classes on the host.
java -m jdk.compiler/com.sun.tools.javac.Main -proc:none -encoding UTF-8 -source 11 -target 11 \
    -classpath "$dependency" -d "$tmp" "$here/LanternaList.java"
python3 - "$output/lanterna-list.jar" "$tmp/LanternaList.class" <<'PY'
import pathlib, sys, zipfile
jar, cls = map(pathlib.Path, sys.argv[1:])
with zipfile.ZipFile(jar, 'w', compression=zipfile.ZIP_DEFLATED) as out:
    manifest = b"Manifest-Version: 1.0\r\nMain-Class: LanternaList\r\nClass-Path: lanterna-original.jar\r\n\r\n"
    out.writestr(zipfile.ZipInfo('META-INF/MANIFEST.MF'), manifest)
    out.writestr(zipfile.ZipInfo('LanternaList.class'), cls.read_bytes())
PY
cp -- "$dependency" "$output/lanterna-original.jar"
sha256sum "$output/"*.jar
