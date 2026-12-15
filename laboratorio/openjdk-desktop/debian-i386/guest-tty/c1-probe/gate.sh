# COPIED only into the disposable C1 study's /init.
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
  [ ! -L /opt ] && [ -d /opt ] && [ "$($B stat -c '%u:%g:%a' /opt)" = 0:0:755 ] &&
   [ ! -L "$profile" ] && [ -f "$profile" ] &&
   [ "$($B stat -c '%u:%g:%a:%s' "$profile")" = 0:0:444:2 ] &&
   [ "$($B cat "$profile")" = 1 ] || reject_mixed_c1
  mixed_c1=1 ;;
 *" apkc.mixed-c1="*) reject_mixed_c1 ;;
esac
