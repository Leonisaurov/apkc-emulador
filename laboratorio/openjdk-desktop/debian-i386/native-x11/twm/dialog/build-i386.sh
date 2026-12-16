#!/bin/sh
# Build only the authored fixture; reuse the same verified Debian i386 packages as the guest.
set -eu
here=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
sysroot=$(CDPATH= cd -- "${1:?path to extracted guest libraries}" && pwd)
out=${2:?output executable}
libc="$sysroot/lib/i386-linux-gnu"
xlib="$sysroot/usr/lib/i386-linux-gnu"
test -f "$libc/libc.so.6" && test -f "$xlib/libX11.so.6"
"${CC:-gcc}" -m32 -Os -fno-stack-protector -fno-pie -no-pie -nostdlib -Wall -Wextra -Werror \
  -Wl,-z,now,-z,relro,--dynamic-linker=/lib/ld-linux.so.2 \
  -Wl,-rpath-link,"$libc:$xlib" -Wl,--enable-new-dtags \
  "$here/start-i386.S" "$here/dialog.c" "$xlib/libX11.so.6" "$libc/libc.so.6" -o "$out"
