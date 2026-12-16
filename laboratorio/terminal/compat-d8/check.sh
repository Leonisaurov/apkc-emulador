#!/bin/sh
# Host-side compatibility witness. No APKC guest, SDK install or network execution.
here=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
set -eu
jar=$(realpath -- "${1:?Uso: check.sh R8-8.3.37.jar}")
test -f "$jar"
W=$(mktemp -d)
trap 'rm -rf -- "$W"' EXIT
cd "$W"
mkdir home out classes badout
expected=59753e70a74f918389cc87f1b7d66b5c0862932559167425708ded159e3de439
test "$(sha256sum -- "$jar" | cut -d' ' -f1)" = "$expected"
J=$(command -v java)
test -x "$J"
python3 - "$jar" <<'PY'
import os,sys,zipfile
p=sys.argv[1]
with zipfile.ZipFile(p) as z:
    assert os.path.getsize(p)==16_628_796
    assert len(z.infolist())==6528
    assert b"Main-Class: com.android.tools.r8.SwissArmyKnife" in z.read("META-INF/MANIFEST.MF")
    assert "com/android/tools/r8/SwissArmyKnife.class" not in z.namelist()
    assert z.read("com/android/tools/r8/D8.class")[:8]==bytes.fromhex("cafebabe00000037")
    print("D8_APKC_ARCHIVE_REJECT_EXPECTED bytes=16628796 entries=6528 classfile-major=55")
PY
cat >Hello.java <<'JAVA'
package witness;
public final class Hello {
    public static int answer(int n) { return n * 3 + 4; }
}
JAVA
offline() {
    timeout 45s unshare -Urn -- env -i HOME="$W/home" PATH=/usr/bin:/bin LANG=C.UTF-8 "$@"
}
# Refuse to run Java unless we actually obtained an isolated network namespace.
host_net=$(readlink /proc/self/ns/net)
proof_net=$(offline /usr/bin/readlink /proc/self/ns/net)
test "$host_net" != "$proof_net"
offline "$J" -Xmx128m -m jdk.compiler/com.sun.tools.javac.Main -source 8 -target 8 -d classes Hello.java
offline "$J" -Xmx192m -cp "$jar" com.android.tools.r8.D8 --version | grep -E '^D8 8\.3\.37([[:space:]]|$)'
offline "$J" -Xmx192m -cp "$jar" com.android.tools.r8.D8 --min-api 21 --output out classes/witness/Hello.class
printf 'not a class\n' >Broken.class
if offline "$J" -Xmx192m -cp "$jar" com.android.tools.r8.D8 --min-api 21 --output badout Broken.class >negative.log 2>&1; then
    echo "D8 aceptó la entrada negativa" >&2
    exit 1
fi
grep -Fq 'Compilation failed' negative.log
test ! -e badout/classes.dex
python3 - <<'PY'
import hashlib,pathlib,struct,zlib
p=pathlib.Path("out/classes.dex")
d=p.read_bytes()
u32=lambda at: struct.unpack_from("<I",d,at)[0]
assert d[:8]==b"dex\n035\0" and len(d)==u32(32) and u32(36)==112 and u32(40)==0x12345678
assert hashlib.sha1(d[32:]).digest()==d[12:32]
assert zlib.adler32(d[12:])==u32(8)
assert u32(96)==1 and b"Lwitness/Hello;\0" in d and b"answer\0" in d
print("D8_HOST_OFFLINE_CLASS_TO_VALID_DEX",len(d),"sha256="+hashlib.sha256(d).hexdigest())
PY
mkdir guard media
offline "$J" -Xmx128m -m jdk.compiler/com.sun.tools.javac.Main -source 17 -target 17 -d guard \
    "$here/../../openjdk-desktop/debian-i386/LocalJarGuard.java" "$here/GuardReceipt.java"
cp -- "$jar" media/app.jar
offline "$J" -Xmx96m -cp guard GuardReceipt media media-file
offline "$J" -Xmx96m -cp guard GuardReceipt media media-file wide
