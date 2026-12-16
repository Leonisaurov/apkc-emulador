#!/usr/bin/env bash
set -euo pipefail
if [[ $# -ne 2 ]]; then
  echo "Usage: $0 /path/to/f-droid-2.0.3.apk /path/to/aapt2" >&2
  exit 2
fi
APK="$1"
AAPT2="$2"
EXPECTED='dac55a0d17b1edf7e7286b48cfbd70c7c52fbb32a00af062c68830a437c47959'
ACTUAL="$(sha256sum "$APK" | awk '{print $1}')"
[[ "$ACTUAL" == "$EXPECTED" ]] || { echo "FAIL: SHA-256 mismatch: $ACTUAL" >&2; exit 1; }
printf '%s  %s\n' "$EXPECTED" "$APK" | sha256sum -c -
"$AAPT2" dump badging "$APK" > fdroid-aapt2-badging.txt
grep -Fq "name='org.fdroid.fdroid'" fdroid-aapt2-badging.txt
grep -Fq "versionCode='2000053'" fdroid-aapt2-badging.txt
grep -Fq "versionName='2.0.3'" fdroid-aapt2-badging.txt
grep -Fq "targetSdkVersion:'37'" fdroid-aapt2-badging.txt
grep -Fq "'x86_64'" fdroid-aapt2-badging.txt
echo 'FDROID_ORIGINAL=PASS'
