#!/bin/sh
# Uso: sh preparar.sh /ruta/apkc-web /ruta/dist (fuera de la fuente)
set -eu
LAB=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
WEB=$(CDPATH= cd -- "${1:?ruta de apkc-web}" && pwd)
mkdir -p "${2:?directorio de salida}"
DIST=$(CDPATH= cd -- "$2" && pwd)
case "$DIST/" in "$LAB/"*) echo 'La salida debe estar fuera de laboratorio/' >&2; exit 2;; esac
sh "$LAB/materializar-preview.sh" "$(dirname "$LAB")" "$WEB"
(cd "$WEB/apkc" && GOOS=js GOARCH=wasm CGO_ENABLED=0 go build -trimpath -o "$DIST/apkc.wasm" .)
cp "$LAB/index.html" "$LAB/style.css" "$LAB/app.js" "$LAB/host.js" "$LAB/interaccion.js" "$LAB/campo-editable.js" "$LAB/archivo-compartido.mjs" "$LAB/panel-archivo-compartido.mjs" "$LAB/instaladas.mjs" "$LAB/shared-emulator.mjs" "$LAB/android-reproductor.mjs" "$LAB/locale-app.js" "$LAB/permisos-simulados.mjs" "$LAB/pantalla-marco.js" "$LAB/menu-app.js" "$LAB/metodo-exacto.js" "$DIST/"
mkdir -p "$DIST/vendor"; cp "$LAB/vendor/"* "$DIST/vendor/"
sh "$LAB/preparar-java.sh" "$DIST"
python3 - "$DIST" <<'PY'
import pathlib,sys,hashlib,json
p=pathlib.Path(sys.argv[1]); b=(p/'apkc.wasm').read_bytes()
(p/'wasm-manifest.json').write_text(json.dumps({'bytes':len(b),'sha256':hashlib.sha256(b).hexdigest()})+'\n')
PY
printf 'Laboratorio listo: %s\n' "$DIST"
