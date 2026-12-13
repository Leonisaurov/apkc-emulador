#!/usr/bin/env bash
# Build only the authored local fixture, without dependencies or network.
set -euo pipefail
: "${1:?supply a new output JAR path}"
output="$1"
here="$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)"
work="$(mktemp -d)"
trap 'rm -rf -- "$work"' EXIT
if command -v javac >/dev/null; then javac -source 17 -target 17 -d "$work" "$here/ChooserProbe.java"
else java -m jdk.compiler/com.sun.tools.javac.Main -source 17 -target 17 -d "$work" "$here/ChooserProbe.java"
fi
python3 - "$work" "$output" <<'PY'
from pathlib import Path
from zipfile import ZipFile, ZipInfo
import sys
classes, jar = map(Path, sys.argv[1:])
with ZipFile(jar, "x") as target:
    for name, payload in (
        ("META-INF/MANIFEST.MF", b"Manifest-Version: 1.0\r\nMain-Class: ChooserProbe\r\n\r\n"),
        ("ChooserProbe.class", (classes / "ChooserProbe.class").read_bytes()),
    ):
        target.writestr(ZipInfo(name, (2026, 1, 1, 0, 0, 0)), payload)
PY
