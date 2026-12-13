#!/usr/bin/env bash
# Android reference runner preflight. No APKC code is built or modified.
set -uo pipefail

MODE="${1:---host}"
shift || true
SERIAL="${ANDROID_SERIAL:-emulator-5554}"
REPORT="${APKC_PREFLIGHT_REPORT:-}"
API="${ANDROID_API:-35}"
IMAGE="${ANDROID_SYSTEM_IMAGE:-system-images;android-${API};google_apis;x86_64}"
SDK="${ANDROID_HOME:-${ANDROID_SDK_ROOT:-/usr/local/lib/android/sdk}}"
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ADB_TIMEOUT="${APKC_ADB_COMMAND_TIMEOUT_SECONDS:-10}"

while (($#)); do
  case "$1" in
    --serial) SERIAL="$2"; shift 2 ;;
    --report) REPORT="$2"; shift 2 ;;
    --api) API="$2"; shift 2 ;;
    --image) IMAGE="$2"; shift 2 ;;
    --sdk) SDK="$2"; shift 2 ;;
    *) echo "Unknown argument: $1" >&2; exit 2 ;;
  esac
done

SDKMANAGER_DIR="$(find "$SDK/cmdline-tools" -type f -name sdkmanager -perm -u+x 2>/dev/null | sort -V | tail -1 | xargs -r dirname)"
export PATH="$SDK/platform-tools:$SDK/emulator${SDKMANAGER_DIR:+:$SDKMANAGER_DIR}:$PATH"

if [[ -n "$REPORT" ]]; then
  mkdir -p "$(dirname "$REPORT")"
  exec > >(tee "$REPORT") 2>&1
fi

fail=0
note() { printf '[INFO] %s\n' "$*"; }
pass() { printf '[PASS] %s\n' "$*"; }
block() { printf '[NO EJECUTABLE] %s\n' "$*"; fail=1; }
adb_cmd() {
  timeout --foreground --signal=TERM --kill-after=3s "${ADB_TIMEOUT}s" adb "$@"
}

case "$MODE" in
  --kvm)
    bash "$SCRIPT_DIR/kvm-preflight.sh"
    ;;

  --host)
    echo '=== ANDROID REFERENCE HOST PREFLIGHT ==='
    date -u '+utc=%Y-%m-%dT%H:%M:%SZ'
    uname -a
    printf 'host_arch=%s\n' "$(uname -m)"
    printf 'ANDROID_HOME=%s\n' "$SDK"
    printf 'ANDROID_API=%s\n' "$API"
    printf 'ANDROID_SYSTEM_IMAGE=%s\n' "$IMAGE"
    printf 'runner_user=%s\n' "$(id)"
    if [[ "$(uname -m)" == x86_64 ]]; then pass 'host architecture x86_64';
    else block "host architecture must be x86_64 for this F-Droid job, got $(uname -m)"; fi

    for tool in adb emulator sdkmanager avdmanager; do
      if command -v "$tool" >/dev/null 2>&1; then
        printf '%s=%s\n' "$tool" "$(command -v "$tool")"
      else
        case "$tool" in
          adb) candidate="$SDK/platform-tools/adb" ;;
          emulator) candidate="$SDK/emulator/emulator" ;;
          sdkmanager) candidate="$(find "$SDK/cmdline-tools" -type f -name sdkmanager 2>/dev/null | sort -V | tail -1)" ;;
          avdmanager) candidate="$(find "$SDK/cmdline-tools" -type f -name avdmanager 2>/dev/null | sort -V | tail -1)" ;;
        esac
        if [[ -n "$candidate" && -x "$candidate" ]]; then
          printf '%s=%s\n' "$tool" "$candidate"
        else
          block "$tool no está instalado/encontrado"
        fi
      fi
    done

    printf '\n=== KVM EXISTENCE AND REAL ACCESS ===\n'
    if bash "$SCRIPT_DIR/kvm-preflight.sh"; then
      pass 'KVM device exists and KVM_GET_API_VERSION ioctl succeeded'
    else
      block 'KVM existence/access preflight failed'
    fi

    printf '\n=== EMULATOR ACCELERATION ===\n'
    if command -v emulator >/dev/null 2>&1; then
      if emulator -accel-check; then pass 'emulator -accel-check';
      else block 'emulator -accel-check no confirmó aceleración utilizable'; fi
    elif [[ -x "$SDK/emulator/emulator" ]]; then
      if "$SDK/emulator/emulator" -accel-check; then pass 'emulator -accel-check';
      else block 'emulator -accel-check no confirmó aceleración utilizable'; fi
    else
      block 'Android Emulator binary unavailable for -accel-check'
    fi

    printf '\n=== SYSTEM IMAGE ===\n'
    IFS=';' read -r IMAGE_FAMILY IMAGE_API IMAGE_TAG IMAGE_ABI <<< "$IMAGE"
    IMAGE_PATH="$SDK/$IMAGE_FAMILY/$IMAGE_API/$IMAGE_TAG/$IMAGE_ABI"
    if [[ "$IMAGE_ABI" != x86_64 ]]; then block "la imagen seleccionada no es x86_64: $IMAGE"; fi
    if [[ -d "$IMAGE_PATH" ]]; then
      pass "imagen exacta instalada: $IMAGE_PATH"
      find "$IMAGE_PATH" -maxdepth 1 -type f \( -name package.xml -o -name source.properties \) -print -exec sed -n '1,12p' {} \; 2>/dev/null
    else block "no está instalada la imagen exacta seleccionada: $IMAGE_PATH"; fi

    printf '\n=== BUILD TOOLS ===\n'
    AAPT2="$(find "$SDK/build-tools" -type f -name aapt2 -perm -u+x 2>/dev/null | sort -V | tail -1)"
    if [[ -n "$AAPT2" ]]; then printf 'aapt2=%s\n' "$AAPT2"; "$AAPT2" version || true;
    else block 'aapt2 no encontrado en Android Build Tools'; fi

    printf '\n=== ANDROID SDK DNS ===\n'
    if getent ahosts dl.google.com >/dev/null 2>&1; then pass 'dl.google.com DNS resolves';
    else block 'dl.google.com DNS does not resolve; official SDK/image provisioning cannot proceed'; fi

    printf '\n=== HOST GRAPHICS ===\n'
    ls -la /dev/dri 2>&1 || true
    for tool in glxinfo vulkaninfo eglinfo; do command -v "$tool" || true; done
    printf '\n=== RESULT ===\n'
    if ((fail)); then echo 'HOST_PREFLIGHT=NO_EJECUTABLE'; exit 20; fi
    echo 'HOST_PREFLIGHT=PASS'
    ;;

  --device)
    echo '=== ANDROID REFERENCE DEVICE PREFLIGHT ==='
    date -u '+utc=%Y-%m-%dT%H:%M:%SZ'
    printf 'serial=%s\n' "$SERIAL"
    if ! command -v adb >/dev/null 2>&1; then block 'adb no está en PATH'; exit 20; fi
    if ! command -v timeout >/dev/null 2>&1; then block 'GNU timeout no está disponible'; exit 20; fi
    if ! adb_cmd devices -l; then block "ADB devices no respondió en ${ADB_TIMEOUT}s"; exit 20; fi
    STATE="$(adb_cmd -s "$SERIAL" get-state 2>&1)" || { block "ADB get-state no respondió: $STATE"; exit 20; }
    printf 'adb_state=%s\n' "$STATE"
    [[ "$STATE" == 'device' ]] || { block "ADB state is not device: $STATE"; exit 20; }
    prop() {
      local key="$1" output rc
      output="$(adb_cmd -s "$SERIAL" shell getprop "$key" 2>&1)"
      rc=$?
      if ((rc != 0)); then block "ADB getprop $key failed/timed out (rc=$rc): $output"; return 1; fi
      printf '%s' "$output" | tr -d '\r'
    }
    FINGERPRINT="$(prop ro.build.fingerprint)" || true
    RELEASE="$(prop ro.build.version.release)" || true
    SDK_API="$(prop ro.build.version.sdk)" || true
    ABI="$(prop ro.product.cpu.abi)" || true
    ABILIST="$(prop ro.product.cpu.abilist)" || true
    GLES="$(prop ro.opengles.version)" || true
    EGL="$(prop ro.hardware.egl)" || true
    VULKAN_PROP="$(prop ro.hardware.vulkan)" || true
    printf 'fingerprint=%s\nrelease=%s\nsdk_api=%s\nabi=%s\nabilist=%s\n' "$FINGERPRINT" "$RELEASE" "$SDK_API" "$ABI" "$ABILIST"
    printf 'gles_version_hex_or_decimal=%s\negl_hardware=%s\nvulkan_hardware_property=%s\n' "$GLES" "$EGL" "$VULKAN_PROP"
    [[ -n "$FINGERPRINT" ]] || block 'build fingerprint vacío'
    [[ "$SDK_API" == "$API" ]] || block "API invitada $SDK_API no coincide con imagen solicitada $API"
    [[ ",$ABILIST," == *,x86_64,* || "$ABI" == x86_64 ]] || block "la ABI invitada no anuncia x86_64: $ABILIST"
    [[ -n "$GLES" && "$GLES" != 0 ]] || block 'ro.opengles.version ausente/cero'

    OUTDIR="${APKC_GRAPHICS_OUT:-$(dirname "${REPORT:-/tmp/preflight-device.txt}")/graphics}"
    mkdir -p "$OUTDIR"
    if ! adb_cmd -s "$SERIAL" shell dumpsys SurfaceFlinger > "$OUTDIR/surfaceflinger-device.txt" 2>&1; then
      block 'ADB SurfaceFlinger dump failed/timed out'
    fi
    if ! adb_cmd -s "$SERIAL" shell dumpsys SurfaceFlinger --list > "$OUTDIR/surfaceflinger-layers.txt" 2>&1; then
      block 'ADB SurfaceFlinger layer listing failed/timed out'
    fi
    adb_cmd -s "$SERIAL" shell cmd gpu vkjson > "$OUTDIR/vulkan-vkjson.txt" 2>&1
    VK_RC=$?
    if ((VK_RC == 0)); then
      pass 'cmd gpu vkjson respondió; revisar vendor/device/apiVersion en vulkan-vkjson.txt'
      echo 'VULKAN_PROBE=RESPONDED; F-Droid does not require Vulkan' | tee "$OUTDIR/vulkan-probe-status.txt"
    elif ((VK_RC == 124 || VK_RC == 137)); then
      block "ADB Vulkan capability query timed out (rc=${VK_RC})"
      echo "VULKAN_PROBE=ADB_TIMEOUT rc=${VK_RC}" | tee "$OUTDIR/vulkan-probe-status.txt"
    else
      echo "VULKAN_PROBE=NOT_EXPOSED (cmd gpu vkjson rc=${VK_RC}); F-Droid does not require Vulkan" | tee "$OUTDIR/vulkan-probe-status.txt"
    fi
    if grep -Eiq 'GLES:|OpenGL ES|RenderEngine|SwiftShader|ANGLE|renderer' "$OUTDIR/surfaceflinger-device.txt"; then
      pass 'SurfaceFlinger contiene evidencia del render engine/GLES; conservar salida completa'
      grep -Ei 'GLES:|OpenGL ES|RenderEngine|SwiftShader|ANGLE|renderer' "$OUTDIR/surfaceflinger-device.txt" | head -30 || true
      echo 'GLES_RENDERER_EVIDENCE=PASS' | tee "$OUTDIR/gles-renderer-status.txt"
    else
      echo 'GLES_RENDERER_EVIDENCE=NOT_EXPOSED' | tee "$OUTDIR/gles-renderer-status.txt"
      block 'SurfaceFlinger no expuso una cadena verificable del renderer GLES; no se permite declarar PASS'
    fi
    printf '\n=== RESULT ===\n'
    if ((fail)); then echo 'DEVICE_PREFLIGHT=NO_EJECUTABLE'; exit 20; fi
    echo 'DEVICE_PREFLIGHT=PASS (F-Droid ABI/API/GLES preconditions; Vulkan capability separately recorded)'
    ;;

  *) echo "Usage: $0 --host|--device|--kvm [--serial SERIAL] [--report FILE] [--api N] [--image SDK_IMAGE_ID] [--sdk PATH]" >&2; exit 2 ;;
esac
