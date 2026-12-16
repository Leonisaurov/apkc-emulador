#!/usr/bin/env bash
# Verify both /dev/kvm presence and real KVM API access before SDK provisioning.
# Exit 20 is an infrastructure block, never an application failure.
set -uo pipefail

KVM_DEVICE="${APKC_KVM_DEVICE:-/dev/kvm}"
LOG="${APKC_KVM_LOG:-}"
if [[ -n "$LOG" ]]; then
  mkdir -p "$(dirname "$LOG")"
  exec > >(tee "$LOG") 2>&1
fi

no_exec() {
  printf '[NO EJECUTABLE] %s\n' "$*"
  printf 'KVM_PREFLIGHT=NO_EJECUTABLE\n'
  exit 20
}

printf '=== KVM PREFLIGHT (before Android SDK provisioning) ===\n'
printf 'utc=%s\n' "$(date -u '+%Y-%m-%dT%H:%M:%SZ')"
printf 'device=%s\n' "$KVM_DEVICE"

if [[ -e "$KVM_DEVICE" ]]; then
  printf '[PASS] KVM_DEVICE_EXISTS: %s\n' "$KVM_DEVICE"
else
  no_exec "KVM_DEVICE_MISSING: $KVM_DEVICE does not exist"
fi

if [[ ! -c "$KVM_DEVICE" ]]; then
  no_exec "KVM_DEVICE_NOT_CHAR_DEVICE: $KVM_DEVICE exists but is not a character device"
fi

# Permission bits alone are insufficient. Open the device and issue KVM_GET_API_VERSION.
if command -v python3 >/dev/null 2>&1; then
  python3 - "$KVM_DEVICE" <<'PY'
import fcntl
import os
import sys

path = sys.argv[1]
fd = None
try:
    fd = os.open(path, os.O_RDWR | getattr(os, "O_CLOEXEC", 0))
    # _IO(KVMIO, 0x00), KVM_GET_API_VERSION. A usable KVM API returns 12.
    api = fcntl.ioctl(fd, 0xAE00, 0)
    if api != 12:
        raise RuntimeError(f"unexpected KVM API version {api!r}; expected 12")
    print(f"[PASS] KVM_DEVICE_OPEN_IOCTL: opened read/write; KVM API version={api}")
except Exception as exc:
    print(f"[NO EJECUTABLE] KVM_DEVICE_ACCESS_FAILED: {type(exc).__name__}: {exc}")
    sys.exit(20)
finally:
    if fd is not None:
        os.close(fd)
PY
  rc=$?
  if ((rc != 0)); then
    printf 'KVM_PREFLIGHT=NO_EJECUTABLE\n'
    exit 20
  fi
else
  no_exec 'python3 unavailable; cannot perform real KVM open/ioctl access check'
fi

printf 'KVM_PREFLIGHT=PASS\n'
