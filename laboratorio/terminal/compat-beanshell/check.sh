#!/bin/sh
# Use an already-downloaded official artifact; no networking in the test.
set -eu
here=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
root=$(CDPATH= cd -- "$here/../.." && pwd)
official=$(realpath -- "${1:?Path to official bsh-3.0.0.jar}")
out=$(realpath -- "${2:?New output directory}")
pin=f6f9495bfc8ce9217d7e7c43cb669edc4d16e9837c9a1e0d9997d6aa8760f202
[ "$(sha256sum -- "$official" | cut -d' ' -f1)" = "$pin" ]
mkdir -- "$out"
scratch=$(mktemp -d)
trap 'rm -rf -- "$scratch"' EXIT HUP INT TERM
cp -- "$official" "$out/beanshell.jar"
cat >"$scratch/MANIFEST.MF" <<'MANIFEST'
Manifest-Version: 1.0
Main-Class: apkc.terminal.proof.BeanShellCli
Class-Path: beanshell.jar

MANIFEST
# Some minimal JDK packages have the compiler module but no javac front-end.
java -m jdk.compiler/com.sun.tools.javac.Main -source 8 -target 8 -cp "$out/beanshell.jar" -d "$scratch" "$here/BeanShellCli.java"
python3 - "$scratch" "$out" <<'PY'
from pathlib import Path
import sys
from zipfile import ZipFile, ZipInfo, ZIP_STORED
d, o = map(Path, sys.argv[1:])
with ZipFile(o / "app.jar", "x", ZIP_STORED) as jar:
    for name in ("META-INF/MANIFEST.MF", "apkc/terminal/proof/BeanShellCli.class"):
        input_name = "MANIFEST.MF" if name.startswith("META-INF/") else name
        jar.writestr(ZipInfo(name), (d / input_name).read_bytes())
PY
cat >"$scratch/Check.java" <<'JAVA'
import java.nio.file.Path;
final class Check {
    public static void main(String[] args) throws Exception {
        var result = LocalJarGuard.checkBundle(Path.of(args[0]));
        if (result.libraries() != 1 || !result.module().isEmpty()) throw new AssertionError(result);
        System.out.println("APKC_BEANSHELL_BUNDLE_GUARD_OK");
    }
}
JAVA
java -m jdk.compiler/com.sun.tools.javac.Main -d "$scratch" "$root/openjdk-desktop/debian-i386/LocalJarGuard.java" "$scratch/Check.java"
java -cp "$scratch" Check "$out"
cat >"$scratch/input" <<'BEANSHELL'
int total=0;
for(int i=1;i<=7;i++) total+=i;
print("APKC_BSH_SUM " + total);
int twice(int n) { return n * 2; }
print("APKC_BSH_METHOD " + twice(total));
print("APKC_BSH_UTF8 México");
print("\u001bP7;1q\"1;1;2;2#2;2;100;0;0@@\u001b\\");
exit();
BEANSHELL
cd "$scratch"
timeout 12s env HOME="$scratch" java -Duser.home="$scratch" -Djava.awt.headless=true -Xmx64m -jar "$out/app.jar" <input >log 2>&1
grep -F 'bsh % APKC_BSH_SUM 28' log
grep -F 'bsh % APKC_BSH_METHOD 56' log
grep -F 'bsh % APKC_BSH_UTF8 México' log
python3 - <<'PYTHON'
from pathlib import Path
wire = b'\x1bP7;1q"1;1;2;2#2;2;100;0;0@@\x1b\\'
assert Path("log").read_bytes().count(wire) == 1
PYTHON
printf 'APKC_BEANSHELL_30_REAL_CLI_HOST_OK\n'
