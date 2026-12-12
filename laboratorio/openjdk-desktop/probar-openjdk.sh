#!/bin/sh
# Compile and exercise only the repository-owned desktop fixture.
# Requires a full desktop JDK >= 17, xauth, Xvfb, and timeout on Linux.
set -eu

LAB=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT HUP INT TERM
jdk=${JAVA_HOME:+${JAVA_HOME%/}/bin/}
"${jdk}javac" --release 17 -encoding UTF-8 -d "$work" "$LAB/OpenJdkSwingDesktop.java"
"${jdk}jar" cfe "$work/swing-desktop.jar" OpenJdkSwingDesktop -C "$work" OpenJdkSwingDesktop.class
mkdir -p "$work/cache"
export XDG_CACHE_HOME="$work/cache"
# Use Xvfb when no intentionally isolated display was provisioned for this test.
case "${APKC_ISOLATED_X11:-}" in
  '') timeout 30 xvfb-run -a -s '-screen 0 1024x768x24 -nolisten tcp' "${jdk}java"         -Djava.awt.headless=false -jar "$work/swing-desktop.jar" --robot-proof ;;
  1)
    : "${DISPLAY:?isolated DISPLAY required}"
    : "${XAUTHORITY:?isolated XAUTHORITY required}"
    test -r "$XAUTHORITY"
    timeout 30 "${jdk}java" -Djava.awt.headless=false -jar "$work/swing-desktop.jar" --robot-proof ;;
  *) echo 'APKC_ISOLATED_X11 must be 1 or omitted' >&2; exit 2 ;;
esac
