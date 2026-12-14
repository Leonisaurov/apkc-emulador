#!/usr/bin/env bash
set -euo pipefail
: "${1:?supply a new output JAR path}"
out="$1"
here="$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)"
classes="$(mktemp -d)"
trap 'rm -rf -- "$classes"' EXIT
if command -v javac >/dev/null; then
  javac -source 17 -target 17 -d "$classes" "$here/CaseProbe.java"
else
  java -m jdk.compiler/com.sun.tools.javac.Main -source 17 -target 17 -d "$classes" "$here/CaseProbe.java"
fi
python3 - "$classes" "$out" <<'PY'
from pathlib import Path
from zipfile import ZipFile
import sys
classes, out = map(Path, sys.argv[1:])
with ZipFile(out, 'x') as jar:
    jar.writestr('META-INF/MANIFEST.MF', b'Manifest-Version: 1.0\r\nMain-Class: CaseProbe\r\n\r\n')
    for path in sorted(classes.glob('*.class')):
        jar.writestr(path.name, path.read_bytes())
PY
