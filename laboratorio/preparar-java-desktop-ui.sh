#!/bin/sh
# Copia la interfaz de escritorio (no construye APKC Web ni Java Preview).
set -eu
LAB=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
mkdir -p "${1:?directorio de salida}"
DIST=$(CDPATH= cd -- "$1" && pwd)
case "$DIST/" in "$LAB/"*) echo 'La salida debe estar fuera de laboratorio/' >&2; exit 2;; esac
mkdir -p "$DIST/java-desktop"
DESKTOP="$LAB/openjdk-desktop/debian-i386"
cp "$DESKTOP/local-jar-view.html" "$DIST/java-desktop/index.html"
for f in local-jar-view.js local-jar-iso.js local-jar.css desktop-session.js desktop-panel.js gamepad-input.js; do
  cp "$DESKTOP/$f" "$DIST/java-desktop/"
done
mkdir -p "$DIST/java-desktop/terminal"
for f in model.mjs view.mjs wire.mjs image-geometry.mjs sixel.mjs iterm-image.mjs iterm-multipart.mjs kitty-image.mjs kitty-multipart.mjs terminal.css; do
  cp "$LAB/terminal/$f" "$DIST/java-desktop/terminal/"
done
