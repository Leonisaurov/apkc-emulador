#!/bin/busybox sh
set -e
B=/bin/busybox
echo DEBIAN_I386_DISK_BOOTSTRAP
$B mount -t devtmpfs devtmpfs /dev || true
[ -b /dev/sda ] || $B mknod /dev/sda b 8 0
[ -b /dev/hda ] || $B mknod /dev/hda b 3 0
$B mkdir -p /newroot
count=0
while [ "$count" -lt 30 ]; do
 for disk in /dev/sda /dev/hda; do
  if [ -b "$disk" ] && $B mount -t ext2 "$disk" /newroot; then
   echo DEBIAN_I386_ROOT_EXT2_MOUNTED
   exec $B switch_root /newroot /init
  fi
 done
 count=$((count+1))
 $B sleep 1
done
echo DEBIAN_I386_ROOT_EXT2_FAILED
exec $B sleep 3600
