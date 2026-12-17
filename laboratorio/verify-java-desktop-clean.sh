#!/usr/bin/env bash
# Fresh standard desktop from pinned inputs, then a real Chromium/v86 replay.
set -euo pipefail
lab=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)
fixture="$lab/openjdk-desktop/debian-i386/mixed-x11"
for tool in python3 curl node javac jar go dpkg-deb mke2fs sha256sum timeout; do
  command -v "$tool" >/dev/null || { printf 'missing build tool: %s\n' "$tool" >&2; exit 1; }
done

work=$(mktemp -d "${RUNNER_TEMP:-${TMPDIR:-/tmp}}/apkc-desktop-clean.XXXXXXXX")
server_pid=
cleanup() {
  if [[ -n "$server_pid" ]]; then
    kill "$server_pid" 2>/dev/null || true
    wait "$server_pid" 2>/dev/null || true
  fi
  rm -rf -- "$work"
}
trap cleanup EXIT
trap 'exit 130' INT
trap 'exit 143' TERM
export PYTHONDONTWRITEBYTECODE=1

# No cache and no staged disk are carried into this verification.
python3 "$lab/build-java-desktop-local.py" "$work/dist" --cache "$work/cache"
sha256sum "$work/dist/java-desktop/guest-disk" > "$work/disk.sha256"

# Reopen the exact freshly built distribution, using the user-facing command.
python3 "$lab/build-java-desktop-local.py" "$work/dist" --reuse --serve --port 0 \
  > "$work/server.log" 2>&1 &
server_pid=$!
origin=
for ((attempt=0; attempt<90; attempt++)); do
  origin=$(sed -nE 's@^(http://127\.0\.0\.1:[0-9]+)/java-desktop/$@\1@p' "$work/server.log" | head -n 1)
  if [[ -n "$origin" ]]; then
    break
  fi
  kill -0 "$server_pid" 2>/dev/null || break
  sleep 1
done
if [[ -z "$origin" ]]; then
  tail -n 20 "$work/server.log" >&2
  exit 1
fi

mkdir "$work/classes"
javac --release 17 -d "$work/classes" "$fixture/MixedModeProbe.java"
jar --create --file "$work/mixed.jar" --main-class MixedModeProbe -C "$work/classes" .
for variant in gui cli; do
  MIXED_PROGRESS=1 timeout 360s node "$fixture/verify-chromium.cjs" \
    "$origin" "$work/mixed.jar" "$variant"
done
# Also exercise the static readiness route without publishing the guest.
# Capture the Debian notices omitted from the slim guest. The check is
# offline and leaves every guest/runtime byte unchanged.
python3 "$lab/collect-java-desktop-notices.py" "$work/cache/debs" "$work/dist"
python3 "$lab/collect-java-desktop-notices.py" "$work/cache/debs" "$work/dist" --verify
python3 "$lab/preparar-java-desktop-estatico.py" "$work/dist"
node "$lab/test-java-desktop-estatico.cjs" "$work/dist"
sha256sum --check "$work/disk.sha256"
printf '%s\n' 'APKC_JAVA_DESKTOP_CLEAN_BUILD_AND_REAL_GUEST_OK'
