#!/usr/bin/env python3
"""Static contract checks for the portable Android reference workflow; no dispatch."""
from pathlib import Path

root = Path(__file__).resolve().parents[1]
workflow = (root / ".github/workflows/android-reference-fdroid.yml").read_text()
boot = (root / "laboratorio/android-reference/boot-avd-bounded.sh").read_text()
kvm = (root / "laboratorio/android-reference/kvm-preflight.sh").read_text()
manifest = (root / "manifest-portable.json").read_text()
preflight = (root / "laboratorio/android-reference/preflight.sh").read_text()

prepare = (root / "laboratorio/android-reference/prepare-github-kvm.sh").read_text()
checks = {
    "AVD manager and emulator share explicit isolated home": 'export ANDROID_AVD_HOME="$ANDROID_USER_HOME/avd"' in workflow and '--path "$ANDROID_AVD_HOME/APKC_FDroid_Reference_x86_64.avd"' in workflow,
    "AVD discovery checked before boot": workflow.index("emulator -list-avds") < workflow.index("emulator -avd APKC_FDroid_Reference_x86_64") and "grep -Fxq APKC_FDroid_Reference_x86_64" in workflow,
    "emulator log printed on bounded boot failure": "tail -100 evidence/emulator.log" in workflow,
    "push scoped to dedicated reference branch": "branches: [chatgpt/android-reference-fdroid]" in workflow and "refs/heads/chatgpt/android-reference-fdroid" in workflow,
    "push API defaults to 35": "inputs.api_level || '35'" in workflow,
    "public repository guard": "github.event.repository.private == false" in workflow,
    "classification reflected after artifact upload": workflow.index("Reflect the collected classification") > workflow.index("Upload Android reference evidence"),
    "hosted KVM preparation precedes KVM gate and SDK": workflow.index("id: prepare_kvm") < workflow.index("id: kvm_gate") < workflow.index("id: sdk"),
    "KVM recipe guarded to GitHub-hosted Linux": "github-hosted" in prepare and "GITHUB_ACTIONS" in prepare and "RUNNER_OS" in prepare and '[[ -c /dev/kvm ]]' in prepare,
    "udev preparation followed by real KVM ioctl gate": "udevadm trigger --name-match=kvm" in prepare and 'kvm-preflight.sh' in prepare,
    "MobileLab runtime library install before SDK": workflow.index("id: runtime_libraries") < workflow.index("id: sdk"),
    "API35 explicitly selected by default": "default: '35'" in workflow,

    "KVM gate precedes SDK package discovery": workflow.index("KVM gate before any Android SDK package query or download") < workflow.index('"$SDKMANAGER" --list'),
    "workflow invokes KVM preflight": "bash laboratorio/android-reference/kvm-preflight.sh" in workflow,
    "workflow invokes bounded boot helper": "bash laboratorio/android-reference/boot-avd-bounded.sh" in workflow,
    "no unbounded inline adb wait-for-device": 'adb -s "$ANDROID_SERIAL" wait-for-device' not in workflow,
    "wait-for-device has 120-second workflow budget": "APKC_ADB_WAIT_TIMEOUT_SECONDS=120" in workflow and '"${WAIT_TIMEOUT}s"' in boot,
    "each boot query is individually bounded": '"${QUERY_TIMEOUT}s"' in boot and "ADB_BOOT_QUERY_TIMEOUT" in boot,
    "emulator PID is monitored": "EMULATOR_PROCESS_DIED_DURING_ADB_WAIT" in boot and "check_emulator_alive" in boot,
    "KVM existence and ioctl access are distinct": "KVM_DEVICE_EXISTS" in kvm and "KVM_DEVICE_ACCESS_FAILED" in kvm and "KVM_GET_API_VERSION" in kvm,
    "emulator accel-check preserved": "emulator -accel-check" in workflow,
    "guest requires a verified GLES renderer": "GLES_RENDERER_EVIDENCE=PASS" in preflight and "no se permite declarar PASS" in preflight,
    "Vulkan result is explicitly recorded": "VULKAN_PROBE=RESPONDED" in preflight and "VULKAN_PROBE=NOT_EXPOSED" in preflight,
    "summary always executes": "- name: Classify without turning infrastructure blocks into app failures\n        if: always()" in workflow,
    "evidence upload always executes": "- name: Upload Android reference evidence (no APK binary)\n        if: always()" in workflow,
    "exact F-Droid SHA remains pinned": "dac55a0d17b1edf7e7286b48cfbd70c7c52fbb32a00af062c68830a437c47959" in workflow and "dac55a0d17b1edf7e7286b48cfbd70c7c52fbb32a00af062c68830a437c47959" in manifest,
    "Godot remains excluded": '"godot_included": false' in manifest and "Godot APK" in workflow,
}
for label, ok in checks.items():
    print(f"{'PASS' if ok else 'FAIL'}: {label}")
if not all(checks.values()):
    raise SystemExit(1)
print(f"WORKFLOW_CONTRACT=PASS ({len(checks)} checks)")
