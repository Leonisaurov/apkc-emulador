#!/bin/sh
# Dalvik owns its inventory; the pinned web assembler is intentionally not edited.
set -eu
export LC_ALL=C
LAB=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
SRC=${1:?emulator source directory}
WEB=${2:?web checkout directory}
[ -d "$SRC" ] && [ -d "$WEB/apkc" ]
TMP=$(mktemp -d)
trap 'rm -rf "$TMP"' EXIT HUP INT TERM
(cd "$SRC"; for f in preview*.go; do [ -f "$f" ] || exit 2; printf '%s\n' "$f"; done) | sort > "$TMP/actual"
# Check exact names, not merely count: swaps and missing tests also fail.
diff -u "$LAB/preview-inventory.txt" "$TMP/actual"
# Refuse stale generated files not in the manifest instead of compiling them.
(cd "$WEB/apkc"; for f in preview*.go; do [ -f "$f" ] || continue; printf '%s\n' "$f"; done) | sort > "$TMP/destination"
# This test belongs to the Web compiler rather than the emulator submodule.
# Only the exact tracked file is exempt; arbitrary generated preview files still fail.
if git -C "$WEB" ls-files --error-unmatch apkc/preview_app_icon_test.go >/dev/null 2>&1; then
  sed '/^preview_app_icon_test\.go$/d' "$TMP/destination" > "$TMP/destination.filtered"
  mv "$TMP/destination.filtered" "$TMP/destination"
fi
comm -23 "$TMP/destination" "$TMP/actual" > "$TMP/stale"
if [ -s "$TMP/stale" ]; then
  printf 'Unexpected generated preview files:\n' >&2
  cat "$TMP/stale" >&2
  exit 2
fi
while IFS= read -r f; do
  cp "$SRC/$f" "$WEB/apkc/$f"
  cmp "$SRC/$f" "$WEB/apkc/$f"
done < "$TMP/actual"
mkdir -p "$WEB/apkc/assets"
cp "$SRC/assets/android-default-app-icon-api34.png" "$WEB/apkc/assets/android-default-app-icon-api34.png"
cmp "$SRC/assets/android-default-app-icon-api34.png" "$WEB/apkc/assets/android-default-app-icon-api34.png"
printf 'Materialized and verified %s preview*.go files\n' "$(wc -l < "$TMP/actual")"
