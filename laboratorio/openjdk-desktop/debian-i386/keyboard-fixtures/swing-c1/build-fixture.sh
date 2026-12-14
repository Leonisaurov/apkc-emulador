#!/usr/bin/env bash
# Build only the authored local fixture, without dependencies or network.
set -euo pipefail
: "${1:?supply a new output JAR path}"
output="$1"
here="$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)"
work="$(mktemp -d)"
trap 'rm -rf -- "$work"' EXIT
if command -v javac >/dev/null; then javac -source 17 -target 17 -cp "$(dirname "$output")/charmap.jar" -d "$work" "$here/C1Bench.java" "$here/../charmap-edt/AwtHeartbeat.java"
else java -m jdk.compiler/com.sun.tools.javac.Main -source 17 -target 17 -cp "$(dirname "$output")/charmap.jar" -d "$work" "$here/C1Bench.java" "$here/../charmap-edt/AwtHeartbeat.java"
fi
python3 - "$work" "$output" <<'PY'
from pathlib import Path
from zipfile import ZipFile, ZipInfo
import sys
classes, jar = map(Path, sys.argv[1:])
with ZipFile(jar, "x") as target:
    for name, payload in (
        ("META-INF/MANIFEST.MF", b"Manifest-Version: 1.0\r\nMain-Class: C1Bench\r\nClass-Path: charmap.jar\r\n\r\n"),
    ):
        target.writestr(ZipInfo(name, (2026, 1, 1, 0, 0, 0)), payload)
    for file in sorted(classes.glob("*.class")):
        target.writestr(ZipInfo(file.name, (2026, 1, 1, 0, 0, 0)), file.read_bytes())
PY
