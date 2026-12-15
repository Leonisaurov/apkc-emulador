#!/usr/bin/env bash
set -euo pipefail
[[ $# = 1 ]] || { echo "usage: build.sh output.jar" >&2; exit 2; }
output=$(realpath -m "$1")
here=$(cd "$(dirname "$0")" && pwd)
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
java -m jdk.compiler/com.sun.tools.javac.Main -proc:none -encoding UTF-8 -source 17 -target 17 \
    -d "$tmp" "$here/LargeResource.java"
python3 - "$output" "$tmp/LargeResource.class" <<'PY'
import pathlib, sys, zipfile
out, cls = map(pathlib.Path, sys.argv[1:])
with zipfile.ZipFile(out, 'w', compression=zipfile.ZIP_STORED) as jar:
    jar.writestr(zipfile.ZipInfo('META-INF/MANIFEST.MF'), b'Manifest-Version: 1.0\r\nMain-Class: LargeResource\r\n\r\n')
    jar.writestr(zipfile.ZipInfo('LargeResource.class'), cls.read_bytes())
    jar.writestr(zipfile.ZipInfo('intake-data.bin'), bytes(range(256))*6144)
PY
