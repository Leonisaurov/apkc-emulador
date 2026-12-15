#!/usr/bin/env python3
"""Executes exact experiment gate with only synthetic filesystem/exit substitutions."""
import os
from pathlib import Path
import subprocess
import tempfile

HERE = Path(__file__).resolve().parent
text = (HERE / "gate.sh").read_text(encoding="ascii")
with tempfile.TemporaryDirectory(prefix="apkc-c1-gate.") as tmp:
    opt = Path(tmp, "opt")
    opt.mkdir(mode=0o755)
    profile = opt / "apkc-mixed-x11-c1-v1"
    uid, gid = os.getuid(), os.getgid()
    gate = (text.replace("/opt", str(opt))
                .replace("= 0:0:", f"= {uid}:{gid}:")
                .replace("exec $B sleep 3600", "exit 7"))
    part = ('B=/usr/bin/env; cmdline=" $1 "; mixed="$2";\n' + gate +
            'printf "selected=%s\\n" "$mixed_c1"')

    def verify(cli: str, chosen: int, mixed=1) -> None:
        result = subprocess.run(["sh", "-c", part, "sentinel", cli, str(mixed)],
                                capture_output=True, text=True, timeout=2, check=False)
        assert result.stderr == "", result
        if chosen == -1:
            assert result.returncode == 7 and result.stdout == "APKC_LOCAL_MIXED_C1_REJECTED\n", result
        else:
            assert result.returncode == 0 and result.stdout == f"selected={chosen}\n", result

    called = "apkc.mixed=1 apkc.mixed-c1=1"
    verify("apkc.mixed=1", 0)
    verify(called, -1)
    profile.write_bytes(b"1\n")
    profile.chmod(0o444)
    verify("apkc.mixed=1", 0)
    verify(called, 1)
    verify(called, -1, mixed=0)
    for argument in ("apkc.terminal-argv=1", "apkc.jar-intake=2", "apkc.javafx=1", "apkc.xcalc=1",
                     "apkc.d8=1", "apkc.terminal=1", "apkc.mixed-c1=1", "apkc.mixed-c1=0"):
        verify(called + " " + argument, -1)
    for wrong in ("apkc.mixed-c1=", "apkc.mixed-c1=0", "apkc.mixed-c1=01", "apkc.mixed-c1=2",
                  "apkc.mixed-c1=1x", "apkc.mixed-c1=1;anything"):
        verify("apkc.mixed=1 " + wrong, -1)
    profile.chmod(0o644)
    verify(called, -1)
    profile.unlink()
    other = opt / "other"
    other.write_bytes(b"1\n")
    other.chmod(0o444)
    profile.symlink_to(other)
    verify(called, -1)
    profile.unlink()
    os.mkfifo(profile, mode=0o444)
    verify(called, -1)
    profile.unlink()
    for malformed in (b"1", b"1\r", b"2\n", b"1\nx"):
        profile.write_bytes(malformed)
        profile.chmod(0o444)
        verify(called, -1)
        profile.unlink()
    profile.write_bytes(b"1\n")
    profile.chmod(0o444)
    opt.chmod(0o775)
    verify(called, -1)
    opt.chmod(0o755)
    verify(called, 1)
print("APKC_MIXED_C1_GATE_DEFAULT_AND_MISMATCHES_OK")
