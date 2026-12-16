#!/usr/bin/env python3
"""Exercise the exact mixed-only shell supervisor with bounded, synthetic child exits."""
from pathlib import Path
import os
import signal
import subprocess
import tempfile

here = Path(__file__).resolve().parent
source = (here / "guest-init-local-jar.sh").read_text(encoding="utf-8")
function = source[source.index("watch_mixed_capture() {"):source.index("prepare_terminal_terminfo() {")]
prefix = "B=/usr/bin/env\n" + function + '\nwatch_mixed_capture "$@" 9<&0\n'
receipt = "\nAPKC_LOCAL_JAR_DISPLAY_FAILED\n"

with tempfile.TemporaryDirectory(prefix="apkc-mixed-cap.") as temporary:
    stop = Path(temporary) / "closing"
    for status in ("0", "1", "76"):
        out = subprocess.run(["sh", "-c", prefix, "bridge", str(stop), "sh", "-c", "exit " + status],
                             capture_output=True, text=True, timeout=2)
        assert out.stdout == receipt and out.returncode == 0, out
    out = subprocess.run(["sh", "-c", prefix, "bridge", str(stop), "sh", "-c",
                          "printf SWING_FRAME_PNG-incomplete; exit 1"], capture_output=True, text=True, timeout=2)
    assert out.stdout.splitlines() == ["SWING_FRAME_PNG-incomplete", receipt.strip()], out
    # Production passes the UART reader separately from the shell stdin;
    # the supervised async process must not substitute /dev/null.
    out = subprocess.run(["sh", "-c", prefix, "bridge", str(stop), "sh", "-c",
                          'read -r message; printf "%s\\n" "$message"'],
                         input="S3 1 0\n", capture_output=True, text=True, timeout=2)
    assert out.stdout.splitlines() == ["S3 1 0", "", receipt.strip()], out
    stop.touch()
    out = subprocess.run(["sh", "-c", prefix, "bridge", str(stop), "sh", "-c", "exit 76"],
                         capture_output=True, text=True, timeout=2)
    assert out.stdout == "" and out.returncode == 0, out
    # Real child receives TERM on explicit shutdown and does not leak the
    # observer's descriptor, which would block communicate().
    process = subprocess.Popen(["sh", "-c", prefix, "bridge", str(stop), "sh", "-c",
                                'echo "$$"; exec sleep 30'], stdout=subprocess.PIPE, stderr=subprocess.PIPE, text=True)
    try:
        child = int(process.stdout.readline())
        process.send_signal(signal.SIGTERM)
        out, err = process.communicate(timeout=2)
        assert process.returncode == 0 and out == "", (process.returncode, out, err)
        try:
            os.kill(child, 0)
            raise AssertionError("sleep child should be reaped")
        except ProcessLookupError:
            pass
    finally:
        if process.poll() is None:
            process.kill()
            process.communicate(timeout=2)
print("APKC_MIXED_CAPTURE_SUPERVISOR_REPORTS_UNEXPECTED_EXIT_AND_REAPS_EXPECTED_SHUTDOWN_OK")
