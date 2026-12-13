#!/usr/bin/env bash
# Deterministic local fault-injection tests. These do NOT start Android or run an APK.
set -euo pipefail
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
SCRIPTS="$ROOT/laboratorio/android-reference"
TMP="$(mktemp -d)"
cleanup() {
  while read -r pid; do kill "$pid" 2>/dev/null || true; done < "$TMP/pids"
  rm -rf "$TMP"
}
trap cleanup EXIT
mkdir -p "$TMP/bin" "$TMP/evidence"
: > "$TMP/pids"

cat > "$TMP/bin/adb" <<'ADB'
#!/usr/bin/env bash
set -euo pipefail
args="$*"
mode="${APKC_TEST_ADB_MODE:-success}"
case "$args" in
  *"start-server"*) echo 'fake adb server started'; exit 0 ;;
  *"wait-for-device"*)
    if [[ "$mode" == hang_wait || "$mode" == emulator_dies_during_wait ]]; then exec sleep 30; fi
    echo 'fake device available'; exit 0 ;;
  *"get-state"*) echo device; exit 0 ;;
  *"getprop sys.boot_completed"*)
    if [[ "$mode" == hang_query ]]; then exec sleep 30; fi
    echo 1; exit 0 ;;
esac
echo "unexpected fake adb command: $args" >&2
exit 2
ADB
chmod +x "$TMP/bin/adb"

pass_count=0
fail_count=0
assert_contains() {
  local file="$1" needle="$2"
  if ! grep -Fq "$needle" "$file"; then
    echo "FAIL: expected '$needle' in $file" >&2
    cat "$file" >&2 || true
    exit 1
  fi
}
new_live_pid() {
  sleep 60 >/dev/null 2>&1 &
  local pid=$!
  echo "$pid" >> "$TMP/pids"
  printf '%s' "$pid"
}
new_dead_pid() {
  sleep 0.05 >/dev/null 2>&1 &
  local pid=$!
  wait "$pid"
  printf '%s' "$pid"
}
run_boot() {
  local label="$1" pid="$2" mode="$3" expected_rc="$4" expected_log="$5"
  local dir="$TMP/$label"
  mkdir -p "$dir"
  printf '%s\n' "$pid" > "$dir/emulator.pid"
  set +e
  PATH="$TMP/bin:$PATH" \
  ANDROID_SERIAL=emulator-5554 \
  APKC_EMULATOR_PID_FILE="$dir/emulator.pid" \
  APKC_EMULATOR_LOG="$dir/emulator.log" \
  APKC_BOOT_LOG="$dir/avd-boot-status.txt" \
  APKC_ADB_START_TIMEOUT_SECONDS=1 \
  APKC_ADB_WAIT_TIMEOUT_SECONDS=1 \
  APKC_ADB_QUERY_TIMEOUT_SECONDS=1 \
  APKC_BOOT_MAX_ATTEMPTS=3 \
  APKC_BOOT_POLL_INTERVAL_SECONDS=0.01 \
  APKC_EMULATOR_MONITOR_INTERVAL_SECONDS=0.02 \
  APKC_TEST_ADB_MODE="$mode" \
    bash "$SCRIPTS/boot-avd-bounded.sh" > "$dir/stdout.txt" 2>&1
  local rc=$?
  set -e
  if [[ "$rc" != "$expected_rc" ]]; then
    echo "FAIL: $label expected rc=$expected_rc got rc=$rc" >&2
    cat "$dir/stdout.txt" >&2 || true
    exit 1
  fi
  assert_contains "$dir/avd-boot-status.txt" "$expected_log"
  echo "PASS: $label (rc=$rc; $expected_log)"
  pass_count=$((pass_count + 1))
}

# 1. ADB wait-for-device hangs: GNU timeout must bound it and classify infra exit 20.
pid="$(new_live_pid)"
run_boot adb-wait-hangs "$pid" hang_wait 20 'ADB_WAIT_FOR_DEVICE_TIMEOUT'

# 2. Emulator process is already dead before ADB starts.
dead="$(new_dead_pid)"
run_boot emulator-already-dead "$dead" success 20 'EMULATOR_PROCESS_DIED'

# 3. Emulator dies while ADB wait-for-device is still blocked; monitor must catch it.
sleep 0.12 >/dev/null 2>&1 &
dying_pid=$!
echo "$dying_pid" >> "$TMP/pids"
run_boot emulator-dies-during-wait "$dying_pid" emulator_dies_during_wait 20 'EMULATOR_PROCESS_DIED_DURING_ADB_WAIT'

# 4. ADB answers wait/get-state but hangs on sys.boot_completed; each query is bounded.
pid="$(new_live_pid)"
run_boot adb-boot-query-hangs "$pid" hang_query 20 'ADB_BOOT_QUERY_TIMEOUT'

# 5. Correct deterministic boot path. This is only a mocked protocol test, not Android.
pid="$(new_live_pid)"
run_boot successful-mocked-boot "$pid" success 0 'AVD_BOOT=PASS'

# 6. Missing KVM device must be distinct from a present-but-inaccessible device.
set +e
APKC_KVM_DEVICE="$TMP/no-such-kvm" \
  bash "$SCRIPTS/kvm-preflight.sh" > "$TMP/kvm-absent.log" 2>&1
kvm_rc=$?
set -e
if [[ "$kvm_rc" != 20 ]]; then
  echo "FAIL: KVM missing expected rc=20 got $kvm_rc" >&2
  cat "$TMP/kvm-absent.log" >&2
  exit 1
fi
assert_contains "$TMP/kvm-absent.log" 'KVM_DEVICE_MISSING'
echo 'PASS: kvm-device-absent (rc=20; KVM_DEVICE_MISSING)'
pass_count=$((pass_count + 1))

# /dev/null is a real character device that opens, but does not implement the KVM ioctl.
# This proves existence and usable access are not conflated.
set +e
APKC_KVM_DEVICE=/dev/null \
  bash "$SCRIPTS/kvm-preflight.sh" > "$TMP/kvm-present-inaccessible.log" 2>&1
kvm_inaccessible_rc=$?
set -e
if [[ "$kvm_inaccessible_rc" != 20 ]]; then
  echo "FAIL: existing-but-inaccessible KVM test expected rc=20 got $kvm_inaccessible_rc" >&2
  cat "$TMP/kvm-present-inaccessible.log" >&2
  exit 1
fi
assert_contains "$TMP/kvm-present-inaccessible.log" 'KVM_DEVICE_EXISTS'
assert_contains "$TMP/kvm-present-inaccessible.log" 'KVM_DEVICE_ACCESS_FAILED'
echo 'PASS: kvm-present-but-ioctl-inaccessible (existence PASS; access NO EJECUTABLE)'
pass_count=$((pass_count + 1))

printf '\nFAULT_INJECTION_TESTS=PASS\nCASES=%s\nANDROID_EMULATOR_BOOTED=NO\nAPK_EXECUTED=NO\n' "$pass_count"
