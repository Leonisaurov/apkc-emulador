#!/bin/sh
# Verifica distribución real, más un adaptador de entrada sin modificar la biblioteca.
set -eu
here=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
lib=$(realpath -- "${1:?Uso: check-luaj.sh luaj-jse-3.0.1.jar [directorio-nuevo-de-exportación]}")
dest=${2:-}
case "$dest" in ""|/*) ;; *) dest="$PWD/$dest";; esac
test "$(sha256sum -- "$lib" | cut -d' ' -f1)" = 9b1f0a3e8f68427c6d74c2bf00ae0e6dbfce35994d3001fed4cef6ecda50be55
W=$(mktemp -d)
trap 'rm -rf -- "$W"' EXIT
cd "$W"
mkdir home built media guard untouched
J=$(command -v java)
offline() {
    timeout 35s unshare -Urn -- env -i HOME="$W/home" PATH=/usr/bin:/bin LANG=C.UTF-8 "$@"
}
test "$(readlink /proc/self/ns/net)" != "$(offline /usr/bin/readlink /proc/self/ns/net)"
input() {
    printf '%s\n' \
        'print("APKC-LUA-COROUTINE", coroutine.resume(coroutine.create(function() return 6*7 end)))' \
        'print(("lua"):upper(), string.reverse("abc"))' \
        'os.exit(0)'
}
# Author-documented class and normal interactive mode, not a fake Lua program.
input | offline "$J" -Xmx96m -cp "$lib" lua -i > official.txt
grep -Eq '^> APKC-LUA-COROUTINE[[:space:]]+true[[:space:]]+42' official.txt
grep -Eq '^> LUA[[:space:]]+cba' official.txt
offline "$J" -Xmx128m -m jdk.compiler/com.sun.tools.javac.Main -source 8 -target 8 -cp "$lib" -d built "$here/LuaEntry.java"
cp -- "$lib" media/luaj.jar
cp -- "$lib" untouched/app.jar
python3 - <<'PY'
from zipfile import ZipFile,ZipInfo,ZIP_DEFLATED
from pathlib import Path
with ZipFile('media/app.jar','x',compression=ZIP_DEFLATED) as archive:
    archive.writestr(ZipInfo('META-INF/MANIFEST.MF'),b'Manifest-Version: 1.0\r\nMain-Class: LuaEntry\r\nClass-Path: luaj.jar\r\n\r\n')
    archive.writestr(ZipInfo('LuaEntry.class'),Path('built/LuaEntry.class').read_bytes())
PY
offline "$J" -Xmx128m -m jdk.compiler/com.sun.tools.javac.Main -source 17 -target 17 -d guard \
    "$here/../../openjdk-desktop/debian-i386/LocalJarGuard.java" "$here/GuardReceipt.java"
offline "$J" -Xmx96m -cp guard GuardReceipt untouched module
offline "$J" -Xmx96m -cp guard GuardReceipt media one-library
input | offline "$J" -Xmx96m -jar media/app.jar > adapted.txt
cmp -- official.txt adapted.txt
cat adapted.txt
printf '\nAPKC_LUAJ_REAL_HOST_CLI_EXACT_ADAPTED_MATCH\n'
if test -n "$dest"; then
    mkdir -- "$dest"
    cp -- media/app.jar media/luaj.jar "$dest/"
fi
