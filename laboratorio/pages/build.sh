#!/usr/bin/env bash
# WEB must be a disposable checkout: the inventory is materialized there.
set -euo pipefail
LAB=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)
WEB=$(realpath -e "${1:?disposable apkc-web checkout required}")
OUT=$(realpath -m "${2:?fresh site output directory required}")
EXPECTED=c4bf75ac322aebd5e45c5da8fe8194d8c7c5e4a5
test "$(git -C "$WEB" rev-parse HEAD)" = "$EXPECTED"
test -z "$(git -C "$WEB" status --porcelain)"
case "$OUT/" in "$WEB/"*|"$LAB/"*) echo 'Output cannot be inside the sources' >&2; exit 2;; esac
test ! -e "$OUT"
mkdir -p "$OUT"/{android/vendor,java,licenses}
sh "$LAB/materializar-preview.sh" "$(dirname "$LAB")" "$WEB"
# Do not redistribute the screenshot crops, whose third-party graphics
# licenses were not established. This changes only the disposable build copy.
python3 - "$WEB/apkc/preview.go" <<'PY'
import pathlib, re, sys
p = pathlib.Path(sys.argv[1])
s, count = re.subn(r'(?ms)^var recortesCelComprimidos = map\[string\]string\{\n.*?^\}',
                   'var recortesCelComprimidos = map[string]string{}', p.read_text())
assert count == 1, 'Screenshot crop table was not uniquely identified'
p.write_text(s)
PY
export GOOS=js GOARCH=wasm CGO_ENABLED=0
(cd "$WEB/apkc" && go build -buildvcs=false -trimpath -o "$OUT/android/apkc.wasm" .)
(cd "$LAB/../javase" && go build -buildvcs=false -trimpath -o "$OUT/java/java-preview.wasm" ./cmd/jar-browser)
cp "$LAB/pages/"{index.html,home.css} "$OUT/"
cp "$LAB/"{style.css,app.js,host.js,interaccion.js} "$OUT/android/"
cp "$LAB/pages/"{isolate.js,isolate-sw.js} "$OUT/android/"
cp "$LAB/vendor/"{fs-fragmento.js,lienzo.js,vista-previa.js} "$OUT/android/vendor/"
cp "$LAB/"{java-preview.css,java-preview.js,java-preview-worker.js} "$OUT/java/"
GOROOT=$(go env GOROOT)
cp "$GOROOT/lib/wasm/wasm_exec.js" "$OUT/android/"
cp "$GOROOT/lib/wasm/wasm_exec.js" "$OUT/java/"
cp "$LAB/vendor/LICENSE" "$OUT/licenses/android-browser-MIT.txt"
cp "$WEB/apkc/LICENSE" "$OUT/licenses/apkc-MIT.txt"
cp "$WEB/LICENSE" "$OUT/licenses/apkc-web-MIT.txt"
cp "$WEB/NOTICE.md" "$OUT/licenses/apkc-web-notices.txt"
if test -f "$GOROOT/LICENSE"; then
  cp "$GOROOT/LICENSE" "$OUT/licenses/go-BSD.txt"
else
  # Linux Debian packages move this file out of the Go tree.
  cp "$GOROOT/../../share/doc/golang-1.24-src/copyright" "$OUT/licenses/go-BSD.txt"
fi
GOMODCACHE=$(go env GOMODCACHE)
for module in github.com/fsnotify/fsnotify@v1.10.1 github.com/hashicorp/go-version@v1.6.0 golang.org/x/sys@v0.33.0 mvdan.cc/sh/v3@v3.12.0; do
  (cd "$WEB/apkc" && go mod download "$module")
  cp "$GOMODCACHE/$module/LICENSE" "$OUT/licenses/${module##*/}.txt"
done
python3 - "$LAB" "$OUT" <<'PY'
import hashlib, html, json, pathlib, sys
lab, out = map(pathlib.Path, sys.argv[1:])
def adapt(src, dest, replacements):
    text = src.read_text()
    for old, new in replacements:
        n = text.count(old)
        if n != 1:
            raise ValueError(f'{src.name}: expected one {old!r}, found {n}')
        text = text.replace(old, new)
    dest.write_text(text)
adapt(lab/'index.html', out/'android/index.html', [
    ('<a class="previa-control" href="./java-desktop/">Java de escritorio</a>',
     '<a class="previa-control" href="../">Inicio</a>'),
    ('href="./java-preview.html"', 'href="../java/"'),
    ('<script type="module" src="app.js"></script>',
     '<script type="module" src="app.js"></script><script type="module" src="isolate.js"></script>'),
])
adapt(lab/'java-preview.html', out/'java/index.html', [('href="./index.html"', 'href="../"'),
                                                     ('← Emulador Android', '← APKC Emulador')])
adapt(lab/'vendor/hospedador.js', out/'android/vendor/hospedador.js', [
    ('import("/wasm_exec.js")', 'import("../wasm_exec.js")'),
    ('fetch("/wasm-manifest.json")', 'fetch("../wasm-manifest.json")'),
    ('      { ruta: "/apkc.wasm.gz", comprimido: true, total: manifest && manifest.gzBytes },\n', ''),
    ('ruta: "/apkc.wasm"', 'ruta: "../apkc.wasm"'),
])
wasm = out/'android/apkc.wasm'
raw = wasm.read_bytes()
(out/'android/wasm-manifest.json').write_text(json.dumps({'bytes': len(raw),
    'sha256': hashlib.sha256(raw).hexdigest()})+'\n')
for file in sorted(out.rglob('*.wasm')):
    assert 1024 < file.stat().st_size < 100*1024*1024 and file.open('rb').read(4) == b'\0asm', file
licenses = out/'licenses'
links = ''.join(f'<li><a href="./{html.escape(p.name)}">{html.escape(p.name)}</a></li>'
                for p in sorted(licenses.glob('*.txt')))
(licenses/'index.html').write_text('<!doctype html><html lang="es"><meta charset="utf-8">'
    '<meta name="viewport" content="width=device-width,initial-scale=1"><title>Licencias APKC</title>'
    '<link rel="stylesheet" href="../home.css"><main><a href="../">← Inicio</a>'
    '<h1>Licencias y procedencia</h1><p>Esta versión no incluye el SDK, discos de OpenJDK, '
    'archivos APK/JAR ni recortes de pantalla de terceros.</p><ul>'+links+'</ul></main></html>\n')
PY
