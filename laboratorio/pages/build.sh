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
cp "$LAB/pages/"{index.html,home.css,workspace.js} "$OUT/"
cp "$LAB/pages/workspace-sw.js" "$OUT/isolate-sw.js"
cp "$LAB/"{style.css,app.js,host.js,perfil-invitado.mjs,preflight-perfil-invitado.mjs,interaccion.js,campo-editable.js,archivo-compartido.mjs,panel-archivo-compartido.mjs,instaladas.mjs,locale-app.js,shared-emulator.mjs,android-reproductor.mjs,android-session.mjs,android-superficie.mjs,desplazamiento-guardado.mjs,marco-guardado.mjs,permisos-simulados.mjs,pantalla-marco.js,menu-app.js,metodo-exacto.js,metodos-dex.mjs} "$OUT/android/"
cp "$LAB/pages/"{isolate.js,isolate-sw.js,panel-link.js} "$OUT/android/"
# Public consumer entry point, not an authoring UI in the running emulator.
mkdir "$OUT/android/android-diseno"
cp "$LAB/android-diseno/LICENCIA.md" "$OUT/android/android-diseno/"
for componente in index vista-xml layout-editor xml-editor autocompletado-datos geometria; do
  cp "$LAB/android-diseno/$componente.mjs" "$OUT/android/android-diseno/"
done
cp "$LAB/pages/panel-link.js" "$OUT/java/"
cp "$LAB/vendor/"{fs-fragmento.js,lienzo.js,vista-previa.js} "$OUT/android/vendor/"
cp "$LAB/"{java-preview.css,java-preview-worker.js} "$OUT/java/"
GOROOT=$(go env GOROOT)
cp "$GOROOT/lib/wasm/wasm_exec.js" "$OUT/android/"
cp "$GOROOT/lib/wasm/wasm_exec.js" "$OUT/java/"
cp "$LAB/vendor/LICENSE" "$OUT/licenses/android-browser-MIT.txt"
cp "$LAB/vendor/NOTICE-AOSP-ICONO.txt" "$OUT/licenses/android-15-icono-Apache-2.0.txt"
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
     '<a data-pages-nav class="previa-control" href="../#android">Inicio</a>'),
    ('href="./java-preview.html"', 'data-pages-nav href="../#java"'),
    ('<script type="module" src="app.js"></script>',
     '<script type="module" src="app.js"></script><script type="module" src="isolate.js"></script><script type="module" src="panel-link.js"></script>'),
])
adapt(lab/'java-preview.html', out/'java/index.html', [
    ('<a href="./index.html">← Emulador Android</a>', '<a data-pages-nav href="../#java">← APKC Emulador</a>'),
    ('<script type="module" src="./java-preview.js"></script>', '<script type="module" src="./java-preview.js"></script><script type="module" src="./panel-link.js"></script>'),
    ('Ejecuta un JAR Java 8 compatible. El archivo no sale de tu navegador. Admite consola, una imagen simple y una ventana Swing experimental con un control. El modo X11 experimental abre una pantalla local sin servidor externo. No admite Swing completo ni bibliotecas nativas.',
     'Abre un archivo JAR Java 8 compatible. Se ejecuta dentro del navegador y no se sube. El modo gráfico es una demostración; no es OpenJDK de escritorio.'),
    ('Usar pantalla X11 local', 'Usar pantalla gráfica experimental'),
])
adapt(lab/'java-preview.js', out/'java/java-preview.js', [
    ('Ejecutando localmente…', 'Abriendo el JAR en el motor del navegador…'),
])
with (out/'java/java-preview.css').open('a') as css:
    css.write('\n[data-pages-nav][hidden]{display:none} .pages-panel main{margin:1.1rem auto}\n')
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
