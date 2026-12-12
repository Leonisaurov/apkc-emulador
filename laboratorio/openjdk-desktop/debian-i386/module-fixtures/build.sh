#!/bin/sh
set -eu
HERE=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
mkdir -p "${1:?output directory}"
cd "$1"
mkdir -p gui cli
javac --release 17 -d gui "$HERE/gui/module-info.java" "$HERE/gui/sample/view/Pulse.java"
javac --release 17 -d cli "$HERE/cli/module-info.java" "$HERE/cli/sample/cli/Interactive.java"
jar --create --file gui-src.jar --main-class sample.view.Pulse -C gui .
jar --create --file cli-src.jar --main-class sample.cli.Interactive -C cli .
jar --create --file no-module-main.jar -C cli .
python3 - <<'PY'
from zipfile import ZipFile
for name in ('gui','cli'):
    with ZipFile(name+'-src.jar') as source, ZipFile(name+'.jar','w') as output:
        for item in source.infolist():
            # Preserve the ModuleMainClass attribute set by jar, remove
            # the conventional JAR manifest entirely.
            if item.filename != 'META-INF/MANIFEST.MF':
                output.writestr(item, source.read(item))
PY
