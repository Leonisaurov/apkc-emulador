#!/usr/bin/env bash
# Usage: trusted APKC CLI, verified API 34 jar, fixture output directory.
set -euo pipefail
BASE=$(cd "$(dirname "$0")" && pwd)
APKC=$(realpath "${1:?}"); JAR=$(realpath "${2:?}"); OUT=$(realpath -m "${3:?}")
mkdir -p "$OUT"
TEMP=$(mktemp -d)
trap 'rm -rf "$TEMP"' EXIT
"$APKC" debug-keystore --out "$TEMP/key" --storepass android --keyalias androiddebugkey
for modo in original recursos codigo manifiesto paquete; do
  cp -r "$BASE/../fixtures/contador" "$TEMP/$modo"
  (
    cd "$TEMP/$modo"
    case "$modo" in
      recursos) sed -i 's/SUMAR/CONTAR AHORA/' res/layout/main.xml ;;
      codigo) sed -i 's/n++/n+=7/' src/com/apkc/lab/MainActivity.java ;;
      manifiesto) sed -i 's/Contador de prueba/Distinta etiqueta/' AndroidManifest.xml ;;
      paquete)
        sed -i 's/com.apkc.lab/com.apkc.otra/' AndroidManifest.xml src/com/apkc/lab/MainActivity.java
        mv src/com/apkc/lab src/com/apkc/otra ;;
    esac
    "$APKC" build --compiler go --linker go --android-jar "$JAR" --sdk-version 34 --codename 14       --keystore "$TEMP/key" --storepass android --keyalias androiddebugkey
    cp build/app.apk "$OUT/$modo.apk"
  )
done
