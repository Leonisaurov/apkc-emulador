#!/bin/sh
# Uso: sh preparar-java.sh /ruta/dist (fuera de laboratorio/)
set -eu
LAB=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
mkdir -p "${1:?directorio de salida}"
DIST=$(CDPATH= cd -- "$1" && pwd)
case "$DIST/" in "$LAB/"*) echo 'La salida debe estar fuera de laboratorio/' >&2; exit 2;; esac
(cd "$LAB/../javase" && GOOS=js GOARCH=wasm CGO_ENABLED=0 go build -buildvcs=false -trimpath -o "$DIST/java-preview.wasm" ./cmd/jar-browser)
sh "$LAB/preparar-java-desktop-ui.sh" "$DIST"
cp "$LAB/java-preview.html" "$LAB/java-preview.css" "$LAB/java-preview.js" "$LAB/java-preview-worker.js" "$DIST/"
cp "$(go env GOROOT)/lib/wasm/wasm_exec.js" "$DIST/"
