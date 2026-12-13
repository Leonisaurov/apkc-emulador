#!/bin/busybox sh
set -e
B=/bin/busybox
echo DEBIAN_I386_INIT_START
$B mount -t proc proc /proc || true
$B mount -t sysfs sysfs /sys || true
$B mount -t devtmpfs devtmpfs /dev || true
for spec in null:1:3 zero:1:5 random:1:8 urandom:1:9 tty:5:0 console:5:1 ttyS0:4:64 ttyS1:4:65; do
 name=${spec%%:*}; pair=${spec#*:}
 [ -c "/dev/$name" ] || $B mknod "/dev/$name" c "${pair%:*}" "${pair#*:}"
done
$B mkdir -p /dev/pts /dev/shm /tmp/.X11-unix /tmp/runtime /tmp/cache /var/cache/fontconfig /run
$B mount -t devpts devpts /dev/pts || true
$B mount -t tmpfs tmpfs /dev/shm || true
$B chmod 1777 /tmp /tmp/.X11-unix
$B chmod 700 /tmp/runtime
export PATH=/usr/sbin:/usr/bin:/sbin:/bin
export HOME=/tmp XDG_RUNTIME_DIR=/tmp/runtime XDG_CACHE_HOME=/tmp/cache DISPLAY=:81 XAUTHORITY=/tmp/xauth
export LANG=C.UTF-8 LC_ALL=C.UTF-8
export FONTCONFIG_FILE=/etc/fonts/fonts.conf FONTCONFIG_PATH=/etc/fonts
JAVA=/usr/lib/jvm/java-17-openjdk-i386/bin/java
$B uname -m
"$JAVA" -Xint -XX:ActiveProcessorCount=1 -Xmx144m -version
echo DEBIAN_I386_OPENJDK17_VM_READY
/usr/bin/fc-cache -f || true
/usr/bin/mkfontdir /usr/share/fonts/X11/misc || true
: > "$XAUTHORITY"
/usr/bin/xauth -f "$XAUTHORITY" add "$DISPLAY" MIT-MAGIC-COOKIE-1 "$($B hexdump -v -n 16 -e '1/1 "%02x"' /dev/urandom)"
/usr/bin/Xvfb "$DISPLAY" -auth "$XAUTHORITY" -noreset -nolisten tcp -extension GLX -screen 0 640x480x24 > /tmp/xserver.log 2>&1 &
xvfb=$!
i=0
until [ -S /tmp/.X11-unix/X81 ]; do
 i=$((i+1))
 if [ "$i" -gt 50 ] || ! $B kill -0 "$xvfb"; then $B cat /tmp/xserver.log; exit 6; fi
 $B sleep 1
done
echo DEBIAN_I386_XVFB_SOCKET_READY
choice=0
case " $($B cat /proc/cmdline) " in *" apkc.x11-choice=1 "*) choice=1 ;; esac
if [ "$choice" = 1 ]; then
 [ -e /sys/class/net/lo ] && [ -r /proc/net/route ] &&
  [ "$($B wc -l < /proc/net/route)" -le 1 ] || exit 8
 for iface in /sys/class/net/*; do
  [ ! -e "$iface/device" ] || exit 8
 done
 echo GUEST_X11_CHOICE_NIC_FREE
fi
(
 set +e
 if [ "$choice" = 1 ]; then
  /usr/bin/xmessage -title "Guest Xmessage" -geometry 230x110+35+35 \
   -buttons Cancel:17,Approve:37 -default Cancel -print 'Choose an X11 action'
 else
  /usr/bin/xmessage -title "Guest Xmessage" -geometry 230x110+35+35 -buttons Close:17 -default Close 'Stock Debian xmessage client'
 fi
 rc=$?
 echo "GUEST_XMESSAGE_EXIT $rc"
 if [ "$rc" -eq 17 ] || { [ "$choice" = 1 ] && [ "$rc" -eq 37 ]; }; then
  echo GUEST_XEV_REMAINING_BOUNDS
  /usr/bin/xwininfo -name "Guest Xev"
 fi
) &
/usr/bin/xev -name "Guest Xev" -geometry 190x130+340+180 -event button -event keyboard -event focus > /dev/ttyS0 2>&1 &
n=0
while ! /usr/bin/xwininfo -root -tree | $B grep -q 'Guest Xmessage'; do
 n=$((n+1))
 [ "$n" -lt 20 ] || exit 7
 $B sleep 1
done
/usr/bin/xwininfo -root -tree
echo GUEST_STOCK_X11_CLIENTS_READY
$B stty -F /dev/ttyS1 raw -echo ispeed 115200 ospeed 115200
"$JAVA" -Xint -XX:ActiveProcessorCount=1 -Xmx144m -Djava.awt.headless=false -jar /opt/native-x11-frame.jar < /dev/ttyS1
exec $B sleep 3600
