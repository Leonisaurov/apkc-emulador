#!/usr/bin/env bash
set -euo pipefail
[[ $# = 1 || ( $# = 2 && $2 = --terminfo ) ]] ||
    { echo "usage: build.sh output.jar [--terminfo]" >&2; exit 2; }
main=QueryRoundtrip
if [[ $# = 2 ]]; then main=TerminfoGuest; fi
output=$(realpath -m "$1")
here=$(cd "$(dirname "$0")" && pwd)
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
if [[ $main = TerminfoGuest ]]; then
    java -m jdk.compiler/com.sun.tools.javac.Main -proc:none -encoding UTF-8 -source 17 -target 17 \
        -d "$tmp" "$here/QueryRoundtrip.java" "$here/TerminfoGuest.java"
else
    java -m jdk.compiler/com.sun.tools.javac.Main -proc:none -encoding UTF-8 -source 11 -target 11 \
        -d "$tmp" "$here/QueryRoundtrip.java"
fi
python3 - "$output" "$tmp" "$main" <<'PY'
import pathlib, sys, zipfile
out, classes = map(pathlib.Path, sys.argv[1:3])
main = sys.argv[3]
with zipfile.ZipFile(out, 'w') as jar:
    jar.writestr(zipfile.ZipInfo('META-INF/MANIFEST.MF'), f'Manifest-Version: 1.0\r\nMain-Class: {main}\r\n\r\n'.encode('ascii'))
    for cls in sorted(classes.glob('*.class')):
        jar.writestr(zipfile.ZipInfo(cls.name), cls.read_bytes())
PY
