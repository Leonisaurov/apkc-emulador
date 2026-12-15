#!/usr/bin/env python3
"""Check actual prepared C1 kernel/marker/broker admission without booting another VM."""
import hashlib
import os
from pathlib import Path
import subprocess
import sys
import tempfile

HERE = Path(__file__).resolve().parent
src = (HERE / "guest-init-local-jar.sh").read_text(encoding="utf-8")
gate = src[src.index("mixed_c1=0"):src.index("d8_profile=")]
selection = src[src.index(" if [ \"$mixed_c1\" = 1 ]; then\n  echo APKC_LOCAL_MIXED_C1_PROFILE_V1"):
                src.index(' if [ -n "$terminal_argv" ]; then set -- "$@" --terminal-argv; fi')]
with tempfile.TemporaryDirectory(prefix="apkc-prepared-c1-gate.") as wd:
    work = Path(wd)
    opt = work / "opt"
    opt.mkdir(mode=0o755)
    marker = opt / "apkc-mixed-x11-c1-v1"
    checksum = opt / "apkc-mixed-x11-c1-broker.sha256"
    broker = opt / "apkc-tty"
    binary = b"owned pinned broker\n"
    pin = hashlib.sha256(binary).hexdigest().encode() + b"\n"

    def regular(path, data, mode):
        path.unlink(missing_ok=True)
        path.write_bytes(data)
        path.chmod(mode)

    def prepare():
        regular(marker, b"1\n", 0o444)
        regular(checksum, pin, 0o444)
        regular(broker, binary, 0o555)

    def verify(flags, expected, mixed=1, owner=os.getuid()):
        # Replace only path, synthetic owner and process exits; use exact conditionals.
        synt = (gate.replace("/opt", str(opt)).replace("= 0:0:", f"= {owner}:{os.getgid()}:")
                    .replace("exec $B sleep 3600", "exit 7"))
        sh = 'B=/usr/bin/env; cmdline=" $1 "; mixed="$2";\n' + synt + selection + 'printf "%s\\n" "$#" "$1"'
        result = subprocess.run(["sh", "-c", sh, "prepared-c1", flags, str(mixed)],
                                capture_output=True, text=True, timeout=2)
        assert result.stderr == "", (flags, result)
        if expected == "reject":
            assert result.returncode == 7 and result.stdout == "APKC_LOCAL_MIXED_C1_REJECTED\n", (flags, result)
        elif expected == "c1":
            assert result.returncode == 0 and result.stdout == "APKC_LOCAL_MIXED_C1_PROFILE_V1\n1\n--mixed-x11-c1\n", result
        else:
            assert result.returncode == 0 and result.stdout == "1\n--mixed-x11\n", result

    normal = "apkc.mixed=1"
    c1 = normal + " apkc.mixed-c1=1"
    verify(normal, "normal")
    verify(c1, "reject")
    prepare()
    verify(normal, "normal")
    verify(c1, "c1")
    verify(c1, "reject", mixed=0)
    verify(c1, "reject", owner=os.getuid()+1)
    for option in ("apkc.mixed-c1=1", "apkc.mixed-c1=0", "apkc.terminal-argv=1", "apkc.jar-intake=2",
                   "apkc.d8=1", "apkc.xcalc=1", "apkc.javafx=1", "apkc.terminal=1"):
        verify(c1 + " " + option, "reject")
    for token in ("", "0", "2", "01", "1a", "1;next"):
        verify(normal + " apkc.mixed-c1=" + token, "reject")
    for path, replacement, mode in ((marker, b"1", 0o444), (marker, b"1\r", 0o444),
                                    (marker, b"2\n", 0o444), (marker, b"1\n", 0o644),
                                    (checksum, pin[:-1], 0o444), (checksum, b"g"*64 + b"\n", 0o444),
                                    (checksum, b"0"*64 + b"\n", 0o444), (checksum, pin, 0o644),
                                    (broker, binary + b"corrupt", 0o555), (broker, binary, 0o755)):
        prepare()
        regular(path, replacement, mode)
        verify(c1, "reject")
    for path in (marker, checksum, broker):
        prepare()
        path.unlink()
        verify(c1, "reject")
        other = opt / "target"
        regular(other, b"1\n", 0o444)
        path.symlink_to(other)
        verify(c1, "reject")
        path.unlink()
        os.mkfifo(path, 0o444)
        verify(c1, "reject")
        path.unlink()
    prepare()
    opt.chmod(0o775)
    verify(c1, "reject")
    opt.chmod(0o755)
    verify(c1, "c1")
    verify(normal, "normal")

    for excluded in (("--legacy-java-views",), ("--local-jar-v2",), ("--local-x11-fixture",),
                     ("--builtin-d8-proof", "dummy.jar"), ("--local-javafx-packages", "dummy-fx"),
                     ("--local-x11-xcalc", "dummy.deb")):
        out = subprocess.run([sys.executable, str(HERE / "stage.py"), "--offline", "--local-jar-loader",
                              "--local-mixed-c1", *excluded, str(work / "cache"), "missing.jar",
                              str(work / "unused")], capture_output=True, text=True, timeout=5)
        assert out.returncode == 2 and "requires the standard offline mixed" in out.stderr, (excluded, out)
        assert not (work / "unused").exists()
print("APKC_PREPARED_C1_DEFAULT_PROFILE_INTEGRITY_AND_CONFLICTS_OK")
