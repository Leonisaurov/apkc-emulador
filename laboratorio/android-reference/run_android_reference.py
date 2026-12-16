#!/usr/bin/env python3
"""Collect reference evidence from an already-running, standard Android Emulator.

This script never edits APKs, creates accounts, changes app code, or claims PASS based
only on process launch. It captures two clean starts by default and leaves interpretation
of screenshots/log evidence explicit for review.
"""
from __future__ import annotations
import argparse, hashlib, json, os, re, subprocess, sys, time
from pathlib import Path
import xml.etree.ElementTree as ET

APPS = {
    "fdroid": {
        "package": "org.fdroid.fdroid",
        "component": "org.fdroid.fdroid/org.fdroid.IconActivity",
        "sha256": "dac55a0d17b1edf7e7286b48cfbd70c7c52fbb32a00af062c68830a437c47959",
        "supported_abis": ["arm64-v8a", "armeabi-v7a", "x86", "x86_64"],
        "gesture": "vertical swipe in the main content area",
        "logs": r"Room|SQLite|WorkManager|WM-|JobScheduler|AndroidRuntime|FATAL EXCEPTION|org\.fdroid",
        "collect_jobs": True,
    },
    "godot": {
        "package": "com.yepgoryo.EggReturnsHome",
        "component": "com.yepgoryo.EggReturnsHome/com.godot.game.GodotAppLauncher",
        "sha256": "74220e46faec9517e49d4472720577904ed80152d6d757d83bfd66a8ed4801b9",
        "supported_abis": ["arm64-v8a"],
        "gesture": "single tap at the center of the display",
        "logs": r"Godot|Vulkan|OpenGL|GLES|EGL|RenderDevice|Renderer|Surface|AndroidRuntime|FATAL EXCEPTION",
        "collect_jobs": False,
    },
}


def run(cmd, *, check=True, timeout=60, text=True):
    p = subprocess.run(cmd, stdout=subprocess.PIPE, stderr=subprocess.STDOUT,
                       timeout=timeout, check=False, text=text)
    out = p.stdout if text else p.stdout
    if check and p.returncode != 0:
        shown = out if text else repr(out[:500])
        raise RuntimeError(f"command failed ({p.returncode}): {' '.join(cmd)}\n{shown}")
    return p.returncode, out


def write_text(path: Path, content: str):
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_text(content, encoding="utf-8")


def adb(serial, *args, check=True, timeout=60, text=True):
    cmd = ["adb"]
    if serial:
        cmd += ["-s", serial]
    cmd += list(args)
    return run(cmd, check=check, timeout=timeout, text=text)


def shell(serial, command, check=True, timeout=60):
    return adb(serial, "shell", command, check=check, timeout=timeout)[1].strip()


def get_uptime(serial):
    s = shell(serial, "cat /proc/uptime", check=False)
    try:
        return float(s.split()[0])
    except Exception:
        return None


def get_prop(serial, key):
    return shell(serial, f"getprop {key}", check=False)


def get_serial(requested):
    _, out = run(["adb", "devices", "-l"])
    active = []
    for line in out.splitlines()[1:]:
        bits = line.split()
        if len(bits) >= 2 and bits[1] == "device":
            active.append(bits[0])
    if requested:
        if requested not in active:
            raise RuntimeError(f"ADB serial {requested!r} is not in device state; devices:\n{out}")
        return requested, out
    if len(active) != 1:
        raise RuntimeError(f"expected exactly one ready Android device; found {len(active)}; devices:\n{out}")
    return active[0], out


def parse_size(text):
    matches = re.findall(r"(?:Physical|Override) size:\s*(\d+)x(\d+)", text)
    if matches:
        w, h = matches[-1]
        return int(w), int(h)
    raise RuntimeError(f"could not read real display resolution from `wm size`: {text!r}")


def capture(serial, path: Path):
    rc, data = adb(serial, "exec-out", "screencap", "-p", check=False, timeout=30, text=False)
    if rc == 0 and data and data.startswith(b"\x89PNG\r\n\x1a\n") and len(data) >= 24:
        path.parent.mkdir(parents=True, exist_ok=True)
        path.write_bytes(data)
        width, height = int.from_bytes(data[16:20], "big"), int.from_bytes(data[20:24], "big")
        return {"path": str(path), "bytes": len(data), "width": width, "height": height,
                "sha256": hashlib.sha256(data).hexdigest(), "valid_png": True}
    return {"error": "screencap failed or invalid PNG signature", "returncode": rc,
            "valid_png": False, "bytes": len(data) if data else 0}


def read_ui(serial, outdir, tag):
    """Read actual Android UI hierarchy, with bounded commands and raw evidence."""
    target = "/data/local/tmp/apkc-reference-window.xml"
    try:
        adb(serial, "shell", "rm", "-f", target, check=False, timeout=10)
        rc, result = adb(serial, "shell", "uiautomator", "dump", target,
                         check=False, timeout=30)
        write_text(outdir / f"{tag}-dump.txt", result)
        if rc != 0:
            return None
        rc, xml = adb(serial, "shell", "cat", target, check=False, timeout=10)
        write_text(outdir / f"{tag}.xml", xml)
        return ET.fromstring(xml) if rc == 0 else None
    except (subprocess.TimeoutExpired, ET.ParseError) as e:
        write_text(outdir / f"{tag}-error.txt", str(e))
        return None


def bounds_center(node):
    if node is None:
        return None
    v = re.fullmatch(r"\[(\d+),(\d+)\]\[(\d+),(\d+)\]", node.get("bounds", ""))
    if not v:
        return None
    x1, y1, x2, y2 = map(int, v.groups())
    if x2 <= x1 or y2 <= y1:
        return None
    return (x1 + x2) // 2, (y1 + y2) // 2


def resolve_fdroid_notification_dialog(serial, outdir):
    """Keep the original first-launch prompt, then deny only notification permission."""
    result = {"choice": "deny notifications only", "status": "NOT_PRESENT_OR_UNCONFIRMED"}
    try:
        _, activity = adb(serial, "shell", "dumpsys", "activity", "activities",
                          check=False, timeout=15)
        write_text(outdir / "activity-before-permission-choice.txt", activity)
        resumed = "\n".join(l for l in activity.splitlines() if "ResumedActivity" in l)
        if "permissioncontroller" not in resumed or "GrantPermissionsActivity" not in resumed:
            return result
        capture(serial, outdir / "screen-notification-prompt.png")
        ui = read_ui(serial, outdir, "notification-prompt-ui")
        if ui is None:
            result["status"] = "UI_HIERARCHY_UNAVAILABLE"
            return result
        labels = " ".join(n.get("text", "") + " " + n.get("content-desc", "") for n in ui.iter("node"))
        # Only the observed, English notification prompt; never click another permission.
        if "notification" not in labels.lower() or "f-droid" not in labels.lower():
            result["status"] = "UNRECOGNIZED_PERMISSION_DIALOG"
            return result
        node = next((n for n in ui.iter("node") if
                     "permissioncontroller" in n.get("package", "") and
                     n.get("resource-id", "").endswith(":id/permission_deny_button")), None)
        point = bounds_center(node)
        if point is None:
            result["status"] = "DENY_CONTROL_UNCONFIRMED"
            return result
        rc, msg = adb(serial, "shell", "input", "tap", str(point[0]), str(point[1]),
                      check=False, timeout=15)
        result.update({"tap": list(point), "tap_rc": rc, "tap_output": msg})
        time.sleep(2)
        result["after"] = capture(serial, outdir / "screen-after-notification-choice.png")
        _, after = adb(serial, "shell", "dumpsys", "activity", "activities",
                       check=False, timeout=15)
        write_text(outdir / "activity-after-permission-choice.txt", after)
        resumed_after = "\n".join(l for l in after.splitlines() if "ResumedActivity" in l)
        result["resumed_after"] = resumed_after
        result["status"] = "FDROID_FOREGROUND" if rc == 0 and "org.fdroid.fdroid/" in resumed_after else "CHOICE_NOT_CONFIRMED"
        return result
    except (subprocess.TimeoutExpired, RuntimeError) as e:
        result.update({"status": "CHOICE_ERROR", "error": str(e)})
        return result
    finally:
        write_text(outdir / "notification-choice.json", json.dumps(result, indent=2) + "\n")


def fdroid_search_navigation(serial, outdir):
    """Try Search only when its actual UI element and app foreground are confirmed."""
    result = {"status": "NOT_CONFIRMED"}
    try:
        _, activity = adb(serial, "shell", "dumpsys", "activity", "activities",
                          check=False, timeout=15)
        resumed = "\n".join(l for l in activity.splitlines() if "ResumedActivity" in l)
        if "org.fdroid.fdroid/" not in resumed:
            result["status"] = "FDROID_NOT_FOREGROUND"
            return result
        ui = read_ui(serial, outdir, "before-search-ui")
        if ui is None:
            result["status"] = "UI_HIERARCHY_UNAVAILABLE"
            return result
        node = next((n for n in ui.iter("node") if n.get("package") == "org.fdroid.fdroid" and
                     (n.get("text", "").strip().lower() == "search" or
                      n.get("content-desc", "").strip().lower() == "search") and bounds_center(n)), None)
        point = bounds_center(node)
        if point is None:
            result["status"] = "SEARCH_CONTROL_UNCONFIRMED"
            return result
        result["before"] = capture(serial, outdir / "screen-before-search.png")
        rc, msg = adb(serial, "shell", "input", "tap", str(point[0]), str(point[1]),
                      check=False, timeout=15)
        time.sleep(2)
        result["after"] = capture(serial, outdir / "screen-after-search.png")
        after = read_ui(serial, outdir, "after-search-ui")
        result.update({"tap": list(point), "tap_rc": rc, "tap_output": msg,
                       "after_ui_available": after is not None,
                       "status": "TAP_COLLECTED_REVIEW_REQUIRED" if rc == 0 else "TAP_FAILED"})
        return result
    except (subprocess.TimeoutExpired, RuntimeError) as e:
        result.update({"status": "NAVIGATION_ERROR", "error": str(e)})
        return result
    finally:
        write_text(outdir / "search-navigation.json", json.dumps(result, indent=2) + "\n")


def process_logs(serial, package, outdir, app_name):
    pids = shell(serial, f"pidof {package}", check=False).split()
    logs = []
    for pid in pids:
        rc, out = adb(serial, "logcat", "-d", "-v", "threadtime", "--pid", pid,
                      check=False, timeout=45)
        if rc == 0:
            logs.append(f"===== PID {pid} =====\n{out}")
    if not logs:
        _, out = adb(serial, "logcat", "-d", "-v", "threadtime", check=False, timeout=45)
        # Fallback is visibly marked: it is not a strict PID-only capture.
        logs.append("===== FALLBACK: full buffer, grep package/tag =====\n" +
                    "\n".join(line for line in out.splitlines()
                              if package in line or re.search(APPS[app_name]["logs"], line, re.I)))
    raw = "\n".join(logs)
    write_text(outdir / "logcat-process-filtered.txt", raw)
    relevant = "\n".join(line for line in raw.splitlines()
                         if re.search(APPS[app_name]["logs"], line, re.I))
    write_text(outdir / "logcat-relevant-tags.txt", relevant)
    return {"pids": pids, "strict_pid_filter": bool(pids),
            "lines": len(raw.splitlines()), "relevant_lines": len(relevant.splitlines())}


def collect_surfaceflinger(serial, package, outdir, launch_device_uptime):
    _, listing = adb(serial, "shell", "dumpsys", "SurfaceFlinger", "--list", check=False, timeout=45)
    write_text(outdir / "surfaceflinger-layers.txt", listing)
    layers = [line.strip() for line in listing.splitlines() if package in line]
    latency_records = []
    first_ms = None
    for i, layer in enumerate(layers):
        safe = re.sub(r"[^A-Za-z0-9_.-]+", "_", layer)[:90]
        cmd = f"dumpsys SurfaceFlinger --latency '{layer}'"
        _, latency = adb(serial, "shell", cmd, check=False, timeout=45)
        write_text(outdir / f"surfaceflinger-latency-{i}-{safe}.txt", latency)
        nums = []
        for line in latency.splitlines()[1:]:
            vals = re.findall(r"\d+", line)
            if len(vals) >= 2:
                try:
                    actual = int(vals[1])
                    if 0 < actual < 9223372036854775807:
                        nums.append(actual)
                except ValueError:
                    pass
        if nums and launch_device_uptime is not None:
            # SurfaceFlinger --latency columns are desiredPresentTime, actualPresentTime,
            # frameReadyTime. Select the earliest actual presentation at/after launch,
            # not the oldest entry in the ring buffer (which may predate this run).
            after_launch = [stamp for stamp in nums if stamp / 1e9 >= launch_device_uptime]
            if after_launch:
                candidate = min(after_launch)
                delta = candidate / 1e9 - launch_device_uptime
                if first_ms is None or delta * 1000 < first_ms:
                    first_ms = delta * 1000
        latency_records.append({"layer": layer, "nonzero_actual_present_timestamps": len(nums)})
    return {"matching_layers": layers, "latency": latency_records,
            "first_surfaceflinger_present_after_launch_ms": first_ms,
            "measurement_note": "Estimate from SurfaceFlinger actual-present timestamps and a host-monotonic/device-/proc/uptime bracket; earliest timestamp at/after launch is selected. Retain raw files; this is not a certified exact frame-time unless clock-domain alignment is independently confirmed."}


def run_one(serial, app_name, app, run_index, root, width, height):
    pkg = app["package"]
    outdir = root / f"{app_name}-run-{run_index}"
    outdir.mkdir(parents=True, exist_ok=True)
    run_meta = {"run": run_index, "clean_data_reset": True, "status": "COLLECTED_REVIEW_REQUIRED"}

    clear_rc, clear = adb(serial, "shell", "pm", "clear", pkg, check=False)
    write_text(outdir / "pm-clear.txt", clear)
    if clear_rc != 0 or "Success" not in clear:
        raise RuntimeError(f"clean-start precondition failed: pm clear did not report Success: {clear}")
    adb(serial, "shell", "am", "force-stop", pkg, check=False)
    adb(serial, "logcat", "-c", check=False)
    capture(serial, outdir / "screen-before-launch.png")

    # Bracket /proc/uptime with host monotonic time to estimate a device clock offset.
    h0 = time.monotonic()
    u = get_uptime(serial)
    h1 = time.monotonic()
    offset = (u - (h0 + h1) / 2) if u is not None else None
    launch_host = time.monotonic()
    launch_device = launch_host + offset if offset is not None else None
    rc, start_out = adb(serial, "shell", "am", "start", "-W", "-n", app["component"],
                        check=False, timeout=120)
    launch_elapsed = (time.monotonic() - launch_host) * 1000
    write_text(outdir / "am-start-W.txt", start_out)
    run_meta["am_start_returncode"] = rc
    run_meta["host_elapsed_am_start_ms"] = round(launch_elapsed, 2)
    m = re.search(r"TotalTime:\s*(\d+)", start_out)
    run_meta["am_start_total_time_ms"] = int(m.group(1)) if m else None
    m = re.search(r"WaitTime:\s*(\d+)", start_out)
    run_meta["am_start_wait_time_ms"] = int(m.group(1)) if m else None
    run_meta["device_launch_uptime_estimate_s"] = launch_device
    time.sleep(1.0)
    run_meta["screen_1s"] = capture(serial, outdir / "screen-1s.png")
    run_meta["screen_1s"]["elapsed_since_launch_ms"] = round((time.monotonic() - launch_host) * 1000, 2)
    if app_name == "fdroid":
        run_meta["notification_choice"] = resolve_fdroid_notification_dialog(serial, outdir)
    run_meta["surfaceflinger_at_1s"] = collect_surfaceflinger(
        serial, pkg, outdir / "first-frame-1s", launch_device)
    time.sleep(3.0)
    run_meta["screen_4s"] = capture(serial, outdir / "screen-4s.png")
    run_meta["screen_4s"]["elapsed_since_launch_ms"] = round((time.monotonic() - launch_host) * 1000, 2)
    run_meta["surfaceflinger_at_4s"] = collect_surfaceflinger(
        serial, pkg, outdir / "first-frame-4s", launch_device)
    time.sleep(6.0)
    run_meta["screen_10s"] = capture(serial, outdir / "screen-10s.png")
    run_meta["screen_10s"]["elapsed_since_launch_ms"] = round((time.monotonic() - launch_host) * 1000, 2)
    time.sleep(20.0)
    run_meta["screen_30s"] = capture(serial, outdir / "screen-30s.png")
    run_meta["screen_30s"]["elapsed_since_launch_ms"] = round((time.monotonic() - launch_host) * 1000, 2)
    _, initial_activity = adb(serial, "shell", "dumpsys", "activity", "activities", check=False)
    write_text(outdir / "activity-before-gesture.txt", initial_activity)

    if app_name == "godot":
        x, y = width // 2, height // 2
        gesture = f"adb shell input tap {x} {y}"
        _, gesture_out = adb(serial, "shell", "input", "tap", str(x), str(y), check=False)
    else:
        x = width // 2
        y1, y2 = int(height * 0.76), int(height * 0.30)
        gesture = f"adb shell input swipe {x} {y1} {x} {y2} 350"
        _, gesture_out = adb(serial, "shell", "input", "swipe", str(x), str(y1), str(x), str(y2), "350", check=False)
    write_text(outdir / "gesture.txt", gesture + "\n" + gesture_out +
               "\nGesture semantics must be reviewed against the before/after screenshots.\n")
    time.sleep(1.0)
    run_meta["screen_after_gesture"] = capture(serial, outdir / "screen-after-gesture.png")
    if app_name == "fdroid":
        run_meta["search_navigation"] = fdroid_search_navigation(serial, outdir)

    _, activity = adb(serial, "shell", "dumpsys", "activity", "activities", check=False)
    write_text(outdir / "activity-activities.txt", activity)
    _, gfx = adb(serial, "shell", "dumpsys", "gfxinfo", pkg, "framestats", check=False)
    write_text(outdir / "gfxinfo-framestats.txt", gfx)
    _, sf = adb(serial, "shell", "dumpsys", "SurfaceFlinger", check=False, timeout=60)
    write_text(outdir / "surfaceflinger.txt", sf)
    run_meta["surfaceflinger_after_gesture"] = collect_surfaceflinger(
        serial, pkg, outdir / "after-gesture", launch_device)
    run_meta["logs"] = process_logs(serial, pkg, outdir, app_name)

    if app["collect_jobs"]:
        _, jobs = adb(serial, "shell", "dumpsys", "jobscheduler", check=False, timeout=60)
        write_text(outdir / "jobscheduler-full.txt", jobs)
        lines = jobs.splitlines()
        selected = []
        for i, line in enumerate(lines):
            if pkg in line:
                selected.extend(lines[max(0, i-3):min(len(lines), i+4)])
        write_text(outdir / "jobscheduler-package-filtered.txt",
                   "\n".join(dict.fromkeys(selected)) if selected else
                   "No package-scoped JobScheduler lines in this snapshot. This does not prove that no WorkManager work exists.\n")
        _, package_dump = adb(serial, "shell", "dumpsys", "package", pkg, check=False, timeout=45)
        write_text(outdir / "package-dump.txt", package_dump)

    run_meta["capture_timing_note"] = "Nominal screenshot filenames retain legacy labels; actual elapsed_since_launch_ms is recorded for timed screenshots."
    run_meta["renderer_evidence_file"] = "surfaceflinger.txt and logcat-relevant-tags.txt"
    run_meta["interpretation"] = "Not automatically PASS. Review real screenshots, process logs, backend evidence and frame timestamps."
    write_text(outdir / "run-manifest.json", json.dumps(run_meta, indent=2, ensure_ascii=False) + "\n")
    adb(serial, "shell", "am", "force-stop", pkg, check=False)
    return run_meta


def main():
    ap = argparse.ArgumentParser(description=__doc__)
    ap.add_argument("--app", choices=sorted(APPS), required=True)
    ap.add_argument("--apk", required=True, type=Path)
    ap.add_argument("--out", required=True, type=Path)
    ap.add_argument("--serial", default=os.environ.get("ANDROID_SERIAL"))
    ap.add_argument("--aapt2", default="aapt2")
    ap.add_argument("--runs", type=int, default=2)
    args = ap.parse_args()
    app = APPS[args.app]
    apk = args.apk.resolve()
    args.out.mkdir(parents=True, exist_ok=True)
    digest = hashlib.sha256(apk.read_bytes()).hexdigest()
    if digest != app["sha256"]:
        raise SystemExit(f"FAIL: APK SHA-256 mismatch: got {digest}, expected {app['sha256']}")
    _, badging = run([args.aapt2, "dump", "badging", str(apk)])
    write_text(args.out / "apk-badging.txt", badging)
    if f"name='{app['package']}'" not in badging:
        raise SystemExit("FAIL: package name does not match the pinned original")
    if args.app == "fdroid":
        required_badging = ["versionCode='2000053'", "versionName='2.0.3'", "targetSdkVersion:'37'", "'x86_64'"]
        missing_badging = [item for item in required_badging if item not in badging]
        if missing_badging:
            raise SystemExit(f"FAIL: pinned F-Droid metadata mismatch in aapt2 badging: {missing_badging}")

    serial, devices = get_serial(args.serial)
    write_text(args.out / "adb-devices.txt", devices)
    props = {k: get_prop(serial, k) for k in [
        "ro.build.fingerprint", "ro.build.version.release", "ro.build.version.sdk",
        "ro.product.cpu.abi", "ro.product.cpu.abilist", "ro.hardware",
        "ro.hardware.egl", "ro.opengles.version", "ro.hardware.vulkan", "ro.vulkan.version",
        "ro.product.manufacturer", "ro.product.model", "ro.boot.hardware"]}
    abilist = [x.strip() for x in props["ro.product.cpu.abilist"].split(",") if x.strip()]
    if not abilist and props["ro.product.cpu.abi"]:
        abilist = [props["ro.product.cpu.abi"]]
    missing = [x for x in app["supported_abis"] if x in abilist]
    if args.app == "godot" and "arm64-v8a" not in abilist:
        raise SystemExit(f"NO_EJECUTABLE: Godot requires arm64-v8a; device ABI list is {abilist}")
    if args.app == "fdroid" and not missing:
        raise SystemExit(f"NO_EJECUTABLE: F-Droid has no matching ABI for device {abilist}")
    api = int(props["ro.build.version.sdk"] or 0)
    if api < 24:
        raise SystemExit(f"NO_EJECUTABLE: Android API {api} is below APK minSdk 24")
    write_text(args.out / "device-properties.json", json.dumps(props, indent=2, ensure_ascii=False) + "\n")
    _, wm_size = adb(serial, "shell", "wm", "size", check=False)
    _, wm_density = adb(serial, "shell", "wm", "density", check=False)
    width, height = parse_size(wm_size)
    if width <= 0 or height <= 0:
        raise RuntimeError(f"invalid guest display resolution: {width}x{height}")
    write_text(args.out / "display.txt", wm_size + "\n" + wm_density + "\n")
    _, sf_start = adb(serial, "shell", "dumpsys", "SurfaceFlinger", check=False, timeout=60)
    write_text(args.out / "surfaceflinger-device-baseline.txt", sf_start)
    _, connectivity = adb(serial, "shell", "dumpsys", "connectivity", check=False, timeout=45)
    write_text(args.out / "connectivity.txt", connectivity)
    write_text(args.out / "device-summary.txt",
               f"serial={serial}\nabi={','.join(abilist)}\napi={api}\nfingerprint={props['ro.build.fingerprint']}\n"+
               f"resolution={width}x{height}\nrenderer_properties=ro.hardware={props['ro.hardware']}; ro.hardware.egl={props['ro.hardware.egl']}; ro.opengles.version={props['ro.opengles.version']}\n")

    _, install = adb(serial, "install", "-r", str(apk), check=False, timeout=180)
    write_text(args.out / "install.txt", install)
    if "Success" not in install:
        raise SystemExit("FAIL: adb install did not report Success; inspect install.txt")
    results = []
    for i in range(1, args.runs + 1):
        results.append(run_one(serial, args.app, app, i, args.out, width, height))
    manifest = {
        "app": args.app, "package": app["package"], "component": app["component"],
        "apk": str(apk), "sha256": digest, "device_serial": serial,
        "device": props, "abi_match": missing, "resolution": [width, height],
        "requested_clean_starts": args.runs, "runs": results,
        "overall_status": "COLLECTED_REVIEW_REQUIRED",
        "note": "This harness records evidence; it does not promote an app to PASS without visual/log review."
    }
    write_text(args.out / "manifest.json", json.dumps(manifest, indent=2, ensure_ascii=False) + "\n")
    print(json.dumps({"status": manifest["overall_status"], "runs": len(results),
                      "out": str(args.out), "abi": missing}, ensure_ascii=False))

if __name__ == "__main__":
    main()
