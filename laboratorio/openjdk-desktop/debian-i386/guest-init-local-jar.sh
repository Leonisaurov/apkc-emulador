#!/bin/busybox sh
set -e
B=/bin/busybox
umask 077
echo DEBIAN_I386_INIT_START
$B mount -t proc proc /proc || true
$B mount -t sysfs sysfs /sys || true
$B mount -t devtmpfs devtmpfs /dev || true
for spec in null:1:3 zero:1:5 random:1:8 urandom:1:9 tty:5:0 console:5:1 ttyS1:4:65; do
 name=${spec%%:*}; pair=${spec#*:}
 [ -c "/dev/$name" ] || $B mknod "/dev/$name" c "${pair%:*}" "${pair#*:}"
done
$B chmod 666 /dev/null /dev/zero /dev/random /dev/urandom
$B mkdir -p /dev/pts /dev/shm /tmp/.X11-unix /tmp/runtime /tmp/cache /var/cache/fontconfig /run
$B mount -t devpts devpts /dev/pts || true
$B mount -t tmpfs tmpfs /dev/shm || true
$B chmod 1777 /tmp /tmp/.X11-unix
$B chmod 700 /tmp/runtime
export PATH=/usr/sbin:/usr/bin:/sbin:/bin
export HOME=/tmp XDG_RUNTIME_DIR=/tmp/runtime XDG_CACHE_HOME=/tmp/cache DISPLAY=:81 XAUTHORITY=/tmp/xauth
export LANG=C.UTF-8 LC_ALL=C.UTF-8
if [ -d /opt/apkc-locale/C.utf8 ] && [ ! -L /opt/apkc-locale ] && [ ! -L /opt/apkc-locale/C.utf8 ]; then
 $B chown 0:0 /opt
 $B chmod 0755 /opt
 $B chown -R 0:0 /opt/apkc-locale
 $B chmod -R go-w /opt/apkc-locale
 export LOCPATH=/opt/apkc-locale
fi
export FONTCONFIG_FILE=/etc/fonts/fonts.conf FONTCONFIG_PATH=/etc/fonts
JAVA=/usr/lib/jvm/java-17-openjdk-i386/bin/java
$B uname -m
"$JAVA" -Xint -XX:ActiveProcessorCount=1 -Xmx144m -version
echo DEBIAN_I386_OPENJDK17_VM_READY
# No v86 NIC, relay or 9p. Linux may still create software tunnel interfaces.
# Fail closed on an attached NIC, an IPv4 route, or missing sysfs evidence.
if ! [ -e /sys/class/net/lo ]; then
 echo APKC_LOCAL_JAR_NETWORK_REJECTED; exec $B sleep 3600
fi
for iface in /sys/class/net/*; do
 if [ -e "$iface/device" ]; then
  echo APKC_LOCAL_JAR_NETWORK_REJECTED; exec $B sleep 3600
 fi
done
if ! [ -r /proc/net/route ] || [ "$($B wc -l < /proc/net/route)" -gt 1 ]; then
 echo APKC_LOCAL_JAR_NETWORK_REJECTED; exec $B sleep 3600
fi
echo "APKC_LOCAL_JAR_SOFTWARE_INTERFACES $($B ls /sys/class/net | $B tr '\n' ' ')"
echo APKC_LOCAL_JAR_NIC_FREE
$B mkdir -p /mnt/apkc-input /tmp/apkc-user
$B chmod 755 /mnt /mnt/apkc-input
cmdline=" $($B cat /proc/cmdline) "
as_user() {
 /usr/bin/setpriv --reuid=1000 --regid=1000 --clear-groups --no-new-privs    --inh-caps=-all --ambient-caps=-all --bounding-set=-all "$@"
}
setup_tty() {
  local control="${1:-/dev/ttyS1}"
  $B chown 0:0 /opt /opt/apkc-tty
  $B chmod 0755 /opt
  $B chmod 0555 /opt/apkc-tty
  if ! [ -c /dev/ptmx ]; then
   $B mknod -m 0666 /dev/ptmx c 5 2
  fi
  # Unix TUI libraries open /dev/tty to manage their own controlling PTY,
  # not the UART or another PTY path. Enable only the admitted guest UID.
  if [ ! -L /bin/stty ] || [ "$($B readlink /bin/stty)" != /bin/busybox ] ||
     ! $B --list | $B grep -qx stty ||
     [ "$($B stat -c '%t:%T' /dev/tty)" != 5:0 ]; then
   echo APKC_TTY_ERROR no-controlling-tty
   exec $B sleep 3600
  fi
  $B chown 1000:1000 /dev/tty
  $B chmod 0600 /dev/tty
  $B chown 0:0 "$control" &&
   $B chmod 0600 "$control" &&
   $B stty -F "$control" raw -echo ispeed 115200 ospeed 115200 || return 1
  echo APKC_LOCAL_JAR_CONTROLLING_TTY_READY
  echo APKC_LOCAL_JAR_STARTED_AS_UID_1000
}
watch_mixed_capture() {
  local closing="$1" child= cancelled=0
  shift
  stop_capture() {
    $B kill "$child" 2>/dev/null || true
    wait "$child" 2>/dev/null || true
    exit 0
  }
  trap 'if [ -n "$child" ]; then stop_capture; else cancelled=1; fi' TERM
  # Background launch itself must be checked too (e.g. a JVM cannot start).
  # Explicit stdin avoids the default /dev/null for an async command.
  "$@" <&9 9<&- &
  child=$!
  [ "$cancelled" = 0 ] || stop_capture
  wait "$child" || true
  # A crashed producer can leave a partial frame on UART0.
  [ -f "$closing" ] || printf '\nAPKC_LOCAL_JAR_DISPLAY_FAILED\n'
}
prepare_terminal_terminfo() {
  # mke2fs copies host ownership. Normalize the fixed trusted image paths
  # before starting the JAR (opt and its descendants cannot be JAR input).
  local dir=/opt/apkc-terminfo
  [ ! -L "$dir" ] && [ -d "$dir" ] &&
   [ ! -L "$dir/a" ] && [ -d "$dir/a" ] &&
   [ ! -L "$dir/v1.sha256" ] && [ -f "$dir/v1.sha256" ] &&
   [ ! -L "$dir/a/apkc-256color" ] && [ -f "$dir/a/apkc-256color" ] || return 0
  $B chown 0:0 "$dir" "$dir/a" "$dir/v1.sha256" "$dir/a/apkc-256color" &&
   $B chmod 0555 "$dir" "$dir/a" &&
   $B chmod 0444 "$dir/v1.sha256" "$dir/a/apkc-256color"
}
# Separate build, no user media or dependency/profile widening.
# Mixed mode is explicit and only available on the reviewed standard-JAR disk.
mixed=0
reject_mixed() { echo APKC_LOCAL_JAR_DISPLAY_FAILED; exec $B sleep 3600; }
case "$cmdline" in
 *" apkc.mixed=1 "*)
   case "$cmdline" in
     *" apkc.d8="*|*" apkc.xcalc="*|*" apkc.javafx="*|*" apkc.terminal="*) reject_mixed ;;
     *" apkc.x11-screen="*" apkc.x11-screen="*) reject_mixed ;;
     *" apkc.x11-screen=1024x768 "*)
       [ ! -L /opt/apkc-mixed-x11-wide-v1 ] && [ -f /opt/apkc-mixed-x11-wide-v1 ] &&
        [ "$($B cat /opt/apkc-mixed-x11-wide-v1)" = 1024x768 ] || reject_mixed ;;
     *" apkc.x11-screen="*) reject_mixed ;;
   esac
   [ ! -L /opt/apkc-mixed-x11-v1 ] && [ -f /opt/apkc-mixed-x11-v1 ] &&
    [ "$($B cat /opt/apkc-mixed-x11-v1)" = 1 ] && [ -x /opt/apkc-tty ] || reject_mixed
   mixed=1
   ;;
 *" apkc.mixed="*) reject_mixed ;;
esac
# Prepared opt-in C1 mixed profile. The normal launch remains interpreted.
mixed_c1=0
reject_mixed_c1() { echo APKC_LOCAL_MIXED_C1_REJECTED; exec $B sleep 3600; }
case "$cmdline" in
 *" apkc.mixed-c1="*" apkc.mixed-c1="*) reject_mixed_c1 ;;
 *" apkc.mixed-c1=1 "*)
  [ "$mixed" = 1 ] || reject_mixed_c1
  case "$cmdline" in
   *" apkc.terminal-argv="*|*" apkc.jar-intake="*|*" apkc.javafx="*|*" apkc.xcalc="*|*" apkc.d8="*|*" apkc.terminal="*) reject_mixed_c1 ;;
  esac
  profile=/opt/apkc-mixed-x11-c1-v1
  receipt=/opt/apkc-mixed-x11-c1-broker.sha256
  broker=/opt/apkc-tty
  [ ! -L /opt ] && [ -d /opt ] && [ "$($B stat -c '%u:%g:%a' /opt)" = 0:0:755 ] &&
   [ ! -L "$profile" ] && [ -f "$profile" ] &&
   [ "$($B stat -c '%u:%g:%a:%s' "$profile")" = 0:0:444:2 ] &&
   [ "$($B cat "$profile")" = 1 ] &&
   [ ! -L "$receipt" ] && [ -f "$receipt" ] &&
   [ "$($B stat -c '%u:%g:%a:%s' "$receipt")" = 0:0:444:65 ] &&
   [ ! -L "$broker" ] && [ -f "$broker" ] && [ -x "$broker" ] &&
   [ "$($B stat -c '%u:%g:%a' "$broker")" = 0:0:555 ] || reject_mixed_c1
  expected=$($B cat "$receipt") || reject_mixed_c1
  actual=$($B sha256sum "$broker") || reject_mixed_c1
  printf '%s\n' "$expected" | $B grep -Eq '^[a-f0-9]{64}$' &&
   [ "${actual%% *}" = "$expected" ] || reject_mixed_c1
  mixed_c1=1 ;;
 *" apkc.mixed-c1="*) reject_mixed_c1 ;;
esac
d8_profile=/opt/apkc-d8
reject_d8() { echo APKC_D8_PROFILE_REJECTED; exec $B sleep 3600; }
case "$cmdline" in
 *" apkc.d8=1 "*)
  case "$cmdline" in
   *" apkc.xcalc=1 "*|*" apkc.javafx=1 "*|*" apkc.terminal=1 "*|*" apkc.jar-intake=2 "*|*" apkc.terminal-argv=1 "*) reject_d8 ;;
  esac
  [ ! -L "$d8_profile" ] && [ -d "$d8_profile" ] && [ -x /opt/apkc-tty ] || reject_d8
  for file in r8lib.jar witness.jar Hello.class; do
   [ ! -L "$d8_profile/$file" ] && [ -f "$d8_profile/$file" ] || reject_d8
   $B chown 0:0 "$d8_profile/$file"
   $B chmod 0444 "$d8_profile/$file"
  done
  $B chown 0:0 "$d8_profile"
  $B chmod 0555 "$d8_profile"
  d8_pin=59753e70a74f918389cc87f1b7d66b5c0862932559167425708ded159e3de439
  [ "$($B stat -c '%s' "$d8_profile/r8lib.jar")" = 16628796 ] || reject_d8
  d8_actual=$($B sha256sum "$d8_profile/r8lib.jar") || reject_d8
  [ "${d8_actual%% *}" = "$d8_pin" ] || reject_d8
  $B mount -t tmpfs -o size=8m,mode=0700,uid=1000,gid=1000,nodev,nosuid,noexec tmpfs /tmp/apkc-user || reject_d8
  echo "APKC_D8_PROFILE_SHA256 $d8_pin"
  setup_tty
  as_user /opt/apkc-tty --pinned-d8 < /dev/ttyS1 || echo APKC_TTY_ERROR bridge
  exec $B sleep 3600
  ;;
esac
[ ! -e "$d8_profile" ] && [ ! -L "$d8_profile" ] || reject_d8

builtin_xcalc=0
case "$cmdline" in *" apkc.xcalc=1 "*) builtin_xcalc=1 ;; esac
if [ "$builtin_xcalc" = 0 ]; then
 [ -b /dev/sr0 ] || $B mknod -m 600 /dev/sr0 b 11 0
 if ! $B mount -t iso9660 -o ro,nodev,nosuid,noexec,mode=0444,dmode=0555 /dev/sr0 /mnt/apkc-input; then
  echo APKC_LOCAL_JAR_DISK_REJECTED; exec $B sleep 3600
 fi
 echo APKC_LOCAL_JAR_CD_READ_ONLY
else
 case "$cmdline" in
  *" apkc.javafx=1 "*|*" apkc.terminal=1 "*) echo APKC_LOCAL_ELF_REJECTED; exec $B sleep 3600 ;;
 esac
fi
source=/mnt/apkc-input/app.jar
native=0
native_client=client
native_bridge=--external-native
module=
reject_jar() { echo APKC_LOCAL_JAR_REJECTED bundle; exec $B sleep 3600; }
reject_javafx() { echo APKC_LOCAL_JAVAFX_REJECTED; exec $B sleep 3600; }
fx_profile=/opt/apkc-fx
javafx=0
case "$cmdline" in
 *" apkc.javafx=1 "*) javafx=1 ;;
esac
if [ "$javafx" = 1 ]; then
 [ -f "$fx_profile/demo.sha256" ] && [ ! -e /mnt/apkc-input/app.elf ] || reject_javafx
 case "$cmdline" in *" apkc.terminal=1 "*) reject_javafx ;; esac
 # Keep the pinned runtime and its ancestors non-writable by the demo UID.
 $B chown 0:0 /opt
 $B chmod 0755 /opt
 $B chown -R 0:0 "$fx_profile"
 $B chmod -R go-w "$fx_profile"
elif [ -e "$fx_profile/demo.sha256" ]; then
 # The separate FX disk cannot be used to run a regular or native payload.
 reject_javafx
fi
$B chown 1000:1000 /tmp/apkc-user
$B chmod 700 /tmp/apkc-user
terminal_argv=
case "$cmdline" in
 *" apkc.terminal-argv="*" apkc.terminal-argv="*) reject_jar ;;
 *" apkc.terminal-argv=1 "*)
  if [ "$mixed" = 1 ]; then
   [ -f /opt/apkc-mixed-x11-argv-v1 ] && [ ! -L /opt/apkc-mixed-x11-argv-v1 ] &&
    [ "$($B cat /opt/apkc-mixed-x11-argv-v1)" = 1 ] || reject_jar
  else
   case "$cmdline" in *" apkc.terminal=1 "*) ;; *) reject_jar ;; esac
  fi
  [ "$builtin_xcalc" = 0 ] && [ "$javafx" = 0 ] &&
   [ ! -e /mnt/apkc-input/app.elf ] &&
   [ -f /opt/apkc-terminal-argv-v1 ] && [ ! -L /opt/apkc-terminal-argv-v1 ] &&
   [ "$($B cat /opt/apkc-terminal-argv-v1)" = 1 ] || reject_jar
  terminal_argv=argv ;;
 *" apkc.terminal-argv="*) reject_jar ;;
 *)
  [ ! -e /mnt/apkc-input/apkcargv.bin ] && [ ! -L /mnt/apkc-input/apkcargv.bin ] || reject_jar ;;
esac
reject_native() { echo APKC_LOCAL_ELF_REJECTED; exec $B sleep 3600; }
if [ "$builtin_xcalc" = 1 ] || [ -f /mnt/apkc-input/app.elf ]; then
 native=1
 source=/mnt/apkc-input/app.elf
 [ ! -e /mnt/apkc-input/app.jar ] && [ -f /opt/apkc-native.sha256 ] || reject_native
 if [ "$builtin_xcalc" = 1 ]; then
  source=/opt/apkc-builtin-xcalc
  [ ! -L "$source" ] && [ -f "$source" ] || reject_native
  $B chown 0:0 /opt "$source"
  $B chmod 0755 /opt
  [ "$($B stat -c "%u:%g:%a" "$source")" = 0:0:444 ] &&
   [ "$($B cat /opt/apkc-native.sha256)" = "da07d780ffa8bd651d7ccfb3b8523233f7fd636c7bd9f121c8646ce7ab325362" ] || reject_native
 fi
 len=$($B wc -c < "$source")
 [ "$len" -ge 52 ] && [ "$len" -le 1048576 ] || reject_native
 $B chown 0:0 /opt /opt/apkc-native.sha256
 $B chmod 0755 /opt
 $B chmod 0444 /opt/apkc-native.sha256
 expected=$($B cat /opt/apkc-native.sha256)
 if [ "$expected" = "da07d780ffa8bd651d7ccfb3b8523233f7fd636c7bd9f121c8646ce7ab325362" ]; then
  native_client=xcalc
  native_bridge=--external-xcalc
 fi
 digest=$($B sha256sum "$source") || reject_native
 [ "${digest%% *}" = "$expected" ] || reject_native
 echo "APKC_LOCAL_ELF_SHA256 ${digest%% *}"
 # The optical disk remains noexec. Only a root-owned copy of the pinned
 # bytes can execute; no user path/name is involved and UID 1000 cannot edit it.
 $B mkdir -m 0700 /tmp/apkc-exec
 $B cp "$source" /tmp/apkc-exec/$native_client
 copy_digest=$($B sha256sum /tmp/apkc-exec/$native_client) || reject_native
 [ "${copy_digest%% *}" = "$expected" ] || reject_native
 $B chmod 0555 /tmp/apkc-exec/$native_client /tmp/apkc-exec
 echo APKC_LOCAL_ELF_ADMITTED_PINNED_COPY
 [ "$builtin_xcalc" != 1 ] || echo APKC_LOCAL_XCALC_BUILTIN_VERIFIED
else
 max_jar=1048576
 intake=
 case "$cmdline" in
  *" apkc.jar-intake=2 "*)
   [ "$javafx" = 0 ] && [ "$builtin_xcalc" = 0 ] &&
    [ -f /opt/apkc-jar-intake-v2 ] && [ "$($B cat /opt/apkc-jar-intake-v2)" = 2 ] || reject_jar
   max_jar=2097152
   intake=2 ;;
 esac
 [ -f "$source" ] && [ ! -L "$source" ] || reject_jar
 len=$($B stat -c '%s' "$source") || reject_jar
 [ "$len" -ge 4 ] && [ "$len" -le "$max_jar" ] || reject_jar
 digest=$($B sha256sum "$source") || { echo APKC_LOCAL_JAR_REJECTED; exec $B sleep 3600; }
 echo "APKC_LOCAL_JAR_SHA256 ${digest%% *}"
 if [ "$javafx" = 1 ]; then
  expected_fx=$($B cat "$fx_profile/demo.sha256") || reject_javafx
  [ "${digest%% *}" = "$expected_fx" ] || reject_javafx
 fi
 guard=/tmp/apkc-jar-admission
 if ! as_user "$JAVA" -Xint -XX:ActiveProcessorCount=1 -Xmx64m -cp /opt/swing-frame.jar LocalJarGuard ${intake:+"$intake"} ${terminal_argv:+"$terminal_argv"} > "$guard"; then
  $B cat "$guard"
  exec $B sleep 3600
 fi
 $B cat "$guard"
 if [ -n "$terminal_argv" ]; then
  $B grep -qx APKC_LOCAL_JAR_ARGV_VALIDATED "$guard" || reject_jar
 fi
 if [ -n "$intake" ]; then
  $B grep -qx APKC_LOCAL_JAR_INTAKE_V2 "$guard" || reject_jar
 fi
 module=$($B sed -n 's/^APKC_LOCAL_JAR_MODULE //p' "$guard")
 # Module names are checked again before they become a single JVM argument.
 if [ -n "$module" ]; then
  [ "${#module}" -le 128 ] &&
   printf '%s\n' "$module" | $B grep -Exq '[A-Za-z_][A-Za-z0-9_]*(\.[A-Za-z_][A-Za-z0-9_]*)*' || reject_jar
 fi
fi

screen_bridge=
geometry=640x480x24
case "$cmdline" in
 *" apkc.x11-screen=800x600 "*)
   case "$cmdline" in *" apkc.terminal=1 "*) echo APKC_LOCAL_JAR_DISPLAY_FAILED; exec $B sleep 3600 ;; esac
   [ "$native" = 0 ] && [ "$javafx" = 0 ] &&
    [ -f /opt/apkc-x11-screen-v1 ] &&
    [ "$($B cat /opt/apkc-x11-screen-v1)" = 800x600 ] || {
     echo APKC_LOCAL_JAR_DISPLAY_FAILED; exec $B sleep 3600
   }
   screen_bridge=--external-tall
   geometry=800x600x24 ;;
 *" apkc.x11-screen=1024x768 "*)
   case "$cmdline" in *" apkc.terminal=1 "*) echo APKC_LOCAL_JAR_DISPLAY_FAILED; exec $B sleep 3600 ;; esac
   [ "$native" = 0 ] && [ "$javafx" = 0 ] &&
    [ ! -L /opt/apkc-x11-screen-wide-v1 ] &&
    [ -f /opt/apkc-x11-screen-wide-v1 ] &&
    [ "$($B cat /opt/apkc-x11-screen-wide-v1)" = 1024x768 ] || {
     echo APKC_LOCAL_JAR_DISPLAY_FAILED; exec $B sleep 3600
   }
   screen_bridge=--external-wide
   geometry=1024x768x24 ;;
 *" apkc.x11-screen="*) echo APKC_LOCAL_JAR_DISPLAY_FAILED; exec $B sleep 3600 ;;
esac

case "$cmdline" in
 *" apkc.terminal=1 "*)
  if [ "$native" != 0 ] || [ ! -x /opt/apkc-tty ]; then
   echo APKC_TTY_ERROR no-terminal-profile
   exec $B sleep 3600
  fi
  setup_tty
  prepare_terminal_terminfo || echo APKC_TTY_TERMINFO_UNAVAILABLE
  set --
  if [ -n "$terminal_argv" ]; then set -- --terminal-argv; fi
  if [ -n "$module" ]; then set -- "$@" "$module"; fi
  as_user /opt/apkc-tty "$@" < /dev/ttyS1 || echo APKC_TTY_ERROR bridge
  exec $B sleep 3600
  ;;
esac

/usr/bin/fc-cache -f || true
/usr/bin/mkfontdir /usr/share/fonts/X11/misc || true
: > "$XAUTHORITY"
/usr/bin/xauth -f "$XAUTHORITY" add "$DISPLAY" MIT-MAGIC-COOKIE-1 "$($B hexdump -v -n 16 -e '1/1 "%02x"' /dev/urandom)"
/usr/bin/Xvfb "$DISPLAY" -auth "$XAUTHORITY" -noreset -nolisten tcp -extension GLX -screen 0 "$geometry" > /tmp/xserver.log 2>&1 &
xvfb=$!
i=0
until [ -S /tmp/.X11-unix/X81 ]; do
 i=$((i+1))
 if [ "$i" -gt 50 ] || ! $B kill -0 "$xvfb"; then echo APKC_LOCAL_JAR_DISPLAY_FAILED; exit 6; fi
 $B sleep 1
done
echo DEBIAN_I386_XVFB_SOCKET_READY
if [ "$native" = 1 ] && [ -x /usr/bin/twm ] && [ -f /opt/apkc-test-twmrc ]; then
 /usr/bin/twm -f /opt/apkc-test-twmrc > /tmp/twm.log 2>&1 &
 wm=$!
 $B sleep 2
 if ! $B kill -0 "$wm"; then
  echo APKC_LOCAL_JAR_DISPLAY_FAILED
  exec $B sleep 3600
 fi
 echo APKC_LOCAL_ELF_TWM_STARTED
fi
bridge=--external
[ "$native" = 0 ] || bridge=$native_bridge
[ -z "$screen_bridge" ] || bridge=$screen_bridge
# The same per-session cookie in two private authority files. Never use xhost or TCP.
user_authority=/tmp/apkc-user/.Xauthority
$B cp "$XAUTHORITY" "$user_authority"
$B chmod 600 "$XAUTHORITY" "$user_authority"
$B chown 1000:1000 "$user_authority"
$B chgrp 1000 /tmp/.X11-unix/X81
$B chmod 660 /tmp/.X11-unix/X81
if [ "$mixed" = 1 ]; then
 # COM3 is exclusive to the PTY protocol. Neither client nor X11 reads
 # this device; only the broker inherits one input and one output FD.
 [ "$native" = 0 ] && [ "$javafx" = 0 ] || reject_mixed
 [ "$mixed_c1" = 0 ] || [ -z "$terminal_argv" ] || reject_mixed_c1
 [ -c /dev/ttyS2 ] || $B mknod -m 600 /dev/ttyS2 c 4 66 || reject_mixed
 $B stty -F /dev/ttyS1 raw -echo ispeed 115200 ospeed 115200 || reject_mixed
 setup_tty /dev/ttyS2 || reject_mixed
 prepare_terminal_terminfo || echo APKC_TTY_TERMINFO_UNAVAILABLE
 capture_state=$($B mktemp -d /tmp/apkc-mixed.XXXXXX) || reject_mixed
 echo APKC_LOCAL_JAR_MIXED_X11_V1
 watch_mixed_capture "$capture_state/closing" \
  "$JAVA" -Xint -XX:ActiveProcessorCount=1 -Xmx96m -Djava.awt.headless=false \
  -jar /opt/swing-frame.jar "$bridge" 9< /dev/ttyS1 &
 capture_pid=$!
 if [ "$mixed_c1" = 1 ]; then
  echo APKC_LOCAL_MIXED_C1_PROFILE_V1
  set -- --mixed-x11-c1
 else
  set -- --mixed-x11
 fi
 if [ -n "$terminal_argv" ]; then set -- "$@" --terminal-argv; fi
 if [ -n "$module" ]; then set -- "$@" "$module"; fi
 # Exactly one admitted application launch, by the PTY broker. The bridge
 # above only samples the private display; it never launches the JAR.
 as_user /opt/apkc-tty "$@" < /dev/ttyS2 > /dev/ttyS2 || echo APKC_TTY_ERROR bridge
 : > "$capture_state/closing"
 $B kill "$capture_pid" "$xvfb" 2>/dev/null || true
 wait "$capture_pid" "$xvfb" 2>/dev/null || true
 $B rm -f "$capture_state/closing"
 $B rmdir "$capture_state"
 exec $B sleep 3600
fi
(
 export HOME=/tmp/apkc-user TMPDIR=/tmp/apkc-user XDG_CACHE_HOME=/tmp/apkc-user
 export XAUTHORITY="$user_authority"
 unset XDG_RUNTIME_DIR
 cd /tmp/apkc-user
 result=0
 if [ "$native" = 1 ]; then
  as_user "$B" sh -c '
    B=/bin/busybox
    native_client=$1
    case "$native_client" in client|xcalc) ;; *) exit 126 ;; esac
    uid=$($B awk "/^Uid:/ {print \$2,\$3,\$4,\$5}" /proc/self/status)
    [ "$uid" = "1000 1000 1000 1000" ] || exit 126
    for name in CapInh CapPrm CapEff CapBnd CapAmb; do
     bits=$($B awk -v key="$name:" "\$1 == key {print \$2}" /proc/self/status)
     [ "$bits" = "0000000000000000" ] || exit 126
    done
    nnp=$($B awk "/^NoNewPrivs:/ {print \$2}" /proc/self/status)
    [ "$nnp" = "1" ] || exit 126
    [ ! -w /tmp/apkc-exec/$native_client ] && [ ! -w /tmp/apkc-exec ] &&
      [ ! -w /opt/apkc-native.sha256 ] && [ ! -w /opt ] || exit 126
    echo APKC_LOCAL_ELF_UID_CAPS_GUARD_OK
    exec /tmp/apkc-exec/$native_client </dev/null > /tmp/apkc-user/application.log 2>&1
  ' sh "$native_client" || result=$?
 else
  set -- -jar /mnt/apkc-input/app.jar
  if [ -n "$module" ]; then
   set -- --module-path /mnt/apkc-input/app.jar --module "$module"
  fi
  if [ "$javafx" = 1 ]; then
   fx_modules=javafx.controls
   [ ! -f "$fx_profile/jars/javafx-fxml-11.jar" ] || fx_modules=javafx.controls,javafx.fxml
   set -- --module-path "$fx_profile/jars" --add-modules "$fx_modules" \
      -Djava.library.path="$fx_profile/jni" -Dprism.order=sw -Djdk.gtk.version=2 "$@"
   echo APKC_OPENJFX_PINNED_FIXTURE_SOFTWARE
  fi
  as_user "$JAVA" -Xint -XX:ActiveProcessorCount=1 -Xmx96m -Djava.awt.headless=false \
   "$@" > /tmp/apkc-user/application.log 2>&1 || result=$?
 fi
 echo "APKC_LOCAL_JAR_EXITED $result"
) &
echo APKC_LOCAL_JAR_STARTED_AS_UID_1000
$B stty -F /dev/ttyS1 raw -echo ispeed 115200 ospeed 115200
"$JAVA" -Xint -XX:ActiveProcessorCount=1 -Xmx96m -Djava.awt.headless=false  -jar /opt/swing-frame.jar "$bridge" < /dev/ttyS1
exec $B sleep 3600
