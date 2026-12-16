#!/usr/bin/env bash
set -euo pipefail
src=$(cd "$1" && pwd -P)
out=$(realpath -m "$2")
test ! -e "$out"
test "$(git -C "$src" rev-parse HEAD)" = b2747abca7b2ae6e88739c4bb7c06f9bbd39dab7
test -z "$(git -C "$src" status --porcelain)"
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
cd "$work"
cp -r "$src/src" sanitized
# Unavailable UML-generation metadata; consumed by neither the game nor javac.
find sanitized -name '*.java' -exec sed -i -e '/import com.modeliosoft.modelio.javadesigner.annotations.objid;/d' -e '/^[[:space:]]*@objid (/d' {} +
mkdir classes
mapfile -t sources < <(find sanitized -name '*.java' | LC_ALL=C sort)
java -m jdk.compiler/com.sun.tools.javac.Main -source 17 -target 17 -proc:none -encoding UTF-8 -d classes "${sources[@]}"
python3 - "$out" <<'PY'
import sys, zipfile
from pathlib import Path
with zipfile.ZipFile(sys.argv[1], 'x', zipfile.ZIP_DEFLATED) as z:
 z.writestr(zipfile.ZipInfo('META-INF/MANIFEST.MF',(2020,1,1,0,0,0)),b'Manifest-Version: 1.0\r\nMain-Class: main_game\r\n\r\n')
 for path in sorted(Path('classes').rglob('*.class')):
  i=zipfile.ZipInfo(str(path.relative_to('classes')),(2020,1,1,0,0,0))
  z.writestr(i,path.read_bytes(),compress_type=zipfile.ZIP_DEFLATED,compresslevel=9)
PY
test "$(sha256sum "$out" | cut -d' ' -f1)" = a147c7de0af6b32e493906cb1f6474632052a59f25ac47f1f166b3eb43242683
