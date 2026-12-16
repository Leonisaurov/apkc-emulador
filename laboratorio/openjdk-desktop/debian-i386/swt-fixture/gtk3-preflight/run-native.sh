#!/usr/bin/env bash
# Executed as an unprivileged user, no browser/VM/distribution install.
set -euo pipefail
if [[ $(id -u) -eq 0 ]]; then echo 'Run as an unprivileged user' >&2; exit 2; fi
[[ $# = 4 ]] || { echo 'manifest cached-debs addon-debs probe-source' >&2; exit 2; }
manifest=$1
cache=$2
addons=$3
src=$4
tmp=$(mktemp -d)
trap 'rm -rf -- "$tmp"' EXIT
root="$tmp/root"; mkdir "$root"
python3 - "$manifest" "$cache" "$addons" "$root" <<'PY'
from pathlib import Path
import hashlib,json,subprocess,sys
m,cache,addons,out=map(Path,sys.argv[1:])
for p in json.loads(m.read_bytes())['packages']:
    name=p['package']
    assert name and all(x.isascii() and (x.islower() or x.isdigit() or x in '.+-') for x in name)
    f=(addons if p['role']=='addon' else cache)/(name+'.deb')
    b=f.read_bytes()
    assert len(b)==int(p['size']) and hashlib.sha256(b).hexdigest()==p['sha256'],name
    subprocess.check_call(['dpkg-deb','-x',str(f),str(out)])
PY
gcc -m32 -ffreestanding -fno-pie -fno-stack-protector -O2 -Wall -Wextra -Werror -c "$src" -o "$tmp/probe.o"
ld -m elf_i386 -e _start -dynamic-linker /lib/ld-linux.so.2   -rpath-link "$root/usr/lib/i386-linux-gnu:$root/lib/i386-linux-gnu"   -o "$root/probe" "$tmp/probe.o" "$root/usr/lib/i386-linux-gnu/libgtk-3.so.0"
readelf -h -d "$root/probe" | grep -E 'ELF32|Intel 80386|\(NEEDED\)'
test -x "$root/lib/i386-linux-gnu/ld-linux.so.2"
readlink "$root/lib/ld-linux.so.2"
outer=$(readlink /proc/self/ns/net)
timeout 30s unshare --user --map-root-user --net --pid --fork --mount /bin/sh -eu -c '
  test "$(readlink /proc/self/ns/net)" != "$1"
  cd "$2"
  exec env -i LD_LIBRARY_PATH=/usr/lib/i386-linux-gnu:/lib/i386-linux-gnu PATH=/usr/sbin:/usr/bin:/sbin:/bin /usr/sbin/chroot . /lib/i386-linux-gnu/ld-linux.so.2 /probe
' apkc-native "$outer" "$root"
