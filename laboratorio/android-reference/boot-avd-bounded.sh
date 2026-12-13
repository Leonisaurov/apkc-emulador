#!/usr/bin/env bash
# Bounded ADB/AVD boot gate. It only reports Android boot after bounded ADB probes.
# Any ADB hang/no-response or emulator process death is infrastructure NO EJECUTABLE (20).
set -uo pipefail

SERIAL="${ANDROID_SERIAL:-emulator-5554}"
PID_FILE="${APKC_EMULATOR_PID_FILE:-evidence/emulator.pid}"
LOG="${APKC_BOOT_LOG:-evidence/avd-boot-status.txt}"
WAIT_TIMEOUT="${APKC_ADB_WAIT_TIMEOUT_SECONDS:-120}"
QUERY_TIMEOUT="${APKC_ADB_QUERY_TIMEOUT_SECONDS:-5}"
START_TIMEOUT="${APKC_ADB_START_TIMEOUT_SECONDS:-30}"
MAX_ATTEMPTS="${APKC_BOOT_MAX_ATTEMPTS:-180}"
POLL_INTERVAL="${APKC_BOOT_POLL_INTERVAL_SECONDS:-2}"
MONITOR_INTERVAL="${APKC_EMULATOR_MONITOR_INTERVAL_SECONDS:-1}"

LOG_DIR="$(dirname "$LOG")"
mkdir -p "$LOG_DIR"
exec > >(tee "$LOG") 2>&1

no_exec() {
  printf '[NO EJECUTABLE] %s\n' "$*"
  printf 'AVD_BOOT=NO_EJECUTABLE\n'
  exit 20
}

if ! command -v adb >/dev/null 2>&1; then
  no_exec 'ADB_NOT_FOUND: adb is not installed or not in PATH'
fi
if ! command -v timeout >/dev/null 2>&1; then
  no_exec 'TIMEOUT_NOT_FOUND: GNU timeout is required to bound ADB calls'
fi
if [[ ! -s "$PID_FILE" ]]; then
  no_exec "EMULATOR_PID_FILE_MISSING: $PID_FILE"
fi
EMU_PID="$(tr -d '[:space:]' < "$PID_FILE")"
if [[ ! "$EMU_PID" =~ ^[0-9]+$ ]]; then
  no_exec "EMULATOR_PID_INVALID: $EMU_PID"
fi

emulator_alive() {
  kill -0 "$EMU_PID" 2>/dev/null || return 1
  local state
  state="$(ps -o stat= -p "$EMU_PID" 2>/dev/null | tr -d '[:space:]' || true)"
  [[ -n "$state" && "$state" != Z* && "$state" != X* ]]
}

check_emulator_alive() {
  emulator_alive || no_exec "EMULATOR_PROCESS_DIED: pid=$EMU_PID; see ${APKC_EMULATOR_LOG:-evidence/emulator.log}"
}

printf '=== BOUNDED ANDROID AVD BOOT ===\n'
printf 'utc=%s\nserial=%s\nemulator_pid=%s\nwait_timeout_seconds=%s\nquery_timeout_seconds=%s\n' \
  "$(date -u '+%Y-%m-%dT%H:%M:%SZ')" "$SERIAL" "$EMU_PID" "$WAIT_TIMEOUT" "$QUERY_TIMEOUT"
check_emulator_alive

# ADB server startup is bounded as well; a wedged server must not stall the job.
set +e
timeout --foreground --signal=TERM --kill-after=5s "${START_TIMEOUT}s" \
  adb start-server > "$LOG_DIR/adb-start-server.txt" 2>&1
start_rc=$?
set -e
check_emulator_alive
if ((start_rc != 0)); then
  cat "$LOG_DIR/adb-start-server.txt" 2>/dev/null || true
  no_exec "ADB_START_SERVER_NO_RESPONSE: adb start-server rc=$start_rc (limit ${START_TIMEOUT}s)"
fi

# Monitor the bounded wait in parallel so a dead emulator is detected promptly,
# rather than waiting for the full ADB timeout to expire.
wait_log="$(dirname "$LOG")/adb-wait-for-device.txt"
set +e
timeout --signal=TERM --kill-after=5s "${WAIT_TIMEOUT}s" \
  adb -s "$SERIAL" wait-for-device > "$wait_log" 2>&1 &
wait_pid=$!
while kill -0 "$wait_pid" 2>/dev/null; do
  if ! emulator_alive; then
    kill "$wait_pid" 2>/dev/null || true
    wait "$wait_pid" 2>/dev/null
    cat "$wait_log" 2>/dev/null || true
    no_exec "EMULATOR_PROCESS_DIED_DURING_ADB_WAIT: pid=$EMU_PID"
  fi
  sleep "$MONITOR_INTERVAL"
done
wait "$wait_pid"
wait_rc=$?
set -e
check_emulator_alive
if ((wait_rc != 0)); then
  cat "$wait_log" 2>/dev/null || true
  if ((wait_rc == 124 || wait_rc == 137)); then
    no_exec "ADB_WAIT_FOR_DEVICE_TIMEOUT: exceeded ${WAIT_TIMEOUT}s (rc=$wait_rc)"
  fi
  no_exec "ADB_WAIT_FOR_DEVICE_NO_RESPONSE: adb wait-for-device rc=$wait_rc"
fi
printf '[PASS] ADB_WAIT_FOR_DEVICE completed within %ss\n' "$WAIT_TIMEOUT"

# Verify the bridge answers, and bound every sys.boot_completed query individually.
state_log="$(dirname "$LOG")/adb-get-state.txt"
set +e
timeout --foreground --signal=TERM --kill-after=3s "${QUERY_TIMEOUT}s" \
  adb -s "$SERIAL" get-state > "$state_log" 2>&1
state_rc=$?
set -e
check_emulator_alive
if ((state_rc != 0)) || ! grep -qx 'device' "$state_log"; then
  cat "$state_log" 2>/dev/null || true
  no_exec "ADB_GET_STATE_NO_RESPONSE: rc=$state_rc (limit ${QUERY_TIMEOUT}s)"
fi

booted=''
for attempt in $(seq 1 "$MAX_ATTEMPTS"); do
  check_emulator_alive
  query_log="$(dirname "$LOG")/adb-boot-query-${attempt}.txt"
  set +e
  timeout --foreground --signal=TERM --kill-after=3s "${QUERY_TIMEOUT}s" \
    adb -s "$SERIAL" shell getprop sys.boot_completed > "$query_log" 2>&1
  query_rc=$?
  set -e
  check_emulator_alive
  if ((query_rc != 0)); then
    cat "$query_log" 2>/dev/null || true
    if ((query_rc == 124 || query_rc == 137)); then
      no_exec "ADB_BOOT_QUERY_TIMEOUT: attempt=$attempt exceeded ${QUERY_TIMEOUT}s"
    fi
    no_exec "ADB_BOOT_QUERY_NO_RESPONSE: attempt=$attempt adb rc=$query_rc"
  fi
  booted="$(tr -d '\r[:space:]' < "$query_log")"
  if [[ "$booted" == '1' ]]; then
    printf '[PASS] sys.boot_completed=1 after bounded query %s/%s\n' "$attempt" "$MAX_ATTEMPTS"
    printf 'AVD_BOOT=PASS\n'
    exit 0
  fi
  sleep "$POLL_INTERVAL"
done

no_exec "ANDROID_BOOT_NOT_COMPLETED: sys.boot_completed did not become 1 after ${MAX_ATTEMPTS} bounded queries"
