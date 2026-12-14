#!/usr/bin/env bash
# Build one authored terminal test fixture. Never downloads or runs a JAR.
set -euo pipefail
[[ $# == 2 ]] || { printf 'Uso: %s bench|termdb salida.jar\n' "$0" >&2; exit 2; }
here=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)
case "$1" in
 bench) entry=CliModeBench; source="$here/CliModeBench.java"; dependencies='picocli.jar' ;;
 termdb) entry=TerminfoProof; source="$here/../terminfo/TerminfoProof.java"; dependencies='' ;;
 *) exit 2 ;;
esac
out=$2
[[ ! -e "$out" && ! -L "$out" ]] || { printf 'La salida ya existe.\n' >&2; exit 2; }
tmp=$(mktemp -d)
trap 'rm -rf -- "$tmp"' EXIT
if command -v javac >/dev/null; then
  compiler=(javac)
else
  compiler=(java -m jdk.compiler/com.sun.tools.javac.Main)
fi
"${compiler[@]}" -source 17 -target 17 -encoding UTF-8 -d "$tmp" "$source"
python3 - "$tmp" "$out" "$entry" "$dependencies" <<'PY'
from pathlib import Path
from zipfile import ZipFile, ZipInfo
import sys

classes, out, entry, dependencies = sys.argv[1:]
root = Path(classes)
compiled = sorted(root.glob('*.class'))
if not compiled or not (root / (entry + '.class')).is_file():
    raise SystemExit('No se compiló la clase de prueba esperada.')
manifest = f'Manifest-Version: 1.0\r\nMain-Class: {entry}\r\n'
if dependencies:
    manifest += f'Class-Path: {dependencies}\r\n'
with ZipFile(out, 'x') as archive:
    archive.writestr(ZipInfo('META-INF/MANIFEST.MF'), (manifest + '\r\n').encode('ascii'))
    for file in compiled:
        archive.writestr(ZipInfo(file.name), file.read_bytes())
PY
