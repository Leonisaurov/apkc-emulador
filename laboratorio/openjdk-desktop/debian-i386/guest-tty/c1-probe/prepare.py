#!/usr/bin/env python3
"""Patch a reviewed standard disk into a disposable opt-in C1 probe."""
import argparse
import hashlib
from pathlib import Path
import os
import re
import shutil
import subprocess
import tempfile

HERE = Path(__file__).resolve().parent
TOOL = HERE.parent.parent
PINS = ("terminal-profile.sha256", "terminal-argv-profile.sha256", "mixed-x11-profile.sha256",
        "mixed-x11-argv-profile.sha256", "x11-wide-profile.sha256", "mixed-x11-wide-profile.sha256")


def digest(path: Path) -> str:
    with path.open("rb") as file:
        return hashlib.file_digest(file, "sha256").hexdigest()


def init_with_gate(raw: str) -> str:
    anchor = "d8_profile=/opt/apkc-d8\n"
    launch = " set -- --mixed-x11\n"
    native = '[ "$native" = 0 ] && [ "$javafx" = 0 ] || reject_mixed\n'
    assert raw.count(anchor) == raw.count(launch) == raw.count(native) == 1
    gated = raw.replace(anchor, (HERE / "gate.sh").read_text(encoding="ascii") + anchor)
    gated = gated.replace(launch, """ if [ "$mixed_c1" = 1 ]; then
  echo APKC_LOCAL_MIXED_C1_PROFILE_V1
  set -- --mixed-x11-c1
 else
  set -- --mixed-x11
 fi
""")
    return gated


def edit_disk(debugfs: str, disk: Path, path: str, *args: str, raw=False):
    out = subprocess.check_output([debugfs, *args, "-R", path, str(disk)], stderr=subprocess.PIPE)
    return out if raw else out.decode()


def main() -> None:
    ap = argparse.ArgumentParser(description=__doc__)
    ap.add_argument("base", type=Path)
    ap.add_argument("base_sha256")
    ap.add_argument("broker", type=Path)
    ap.add_argument("output", type=Path)
    ap.add_argument("--debugfs", default="debugfs")
    a = ap.parse_args()
    src, target, broker = a.base.resolve() / "java-desktop", a.output.resolve(), a.broker.resolve()
    base_disk = src / "guest-disk"
    assert re.fullmatch("[a-f0-9]{64}", a.base_sha256) and digest(base_disk) == a.base_sha256
    assert all((src / name).read_text(encoding="ascii") == a.base_sha256 + "\n" for name in PINS)
    assert not any((src / name).exists() for name in ("native-profile.sha256", "javafx-profile.sha256",
                                                       "jar-intake-v2.sha256", "mixed-c1-probe.sha256"))
    binary = broker.read_bytes()
    assert binary[:6] == b"\x7fELF\x01\x01" and binary[18:20] == b"\x03\x00"
    expected_init = (TOOL / "guest-init-local-jar.sh").read_bytes()
    assert edit_disk(a.debugfs, base_disk, "cat /init", raw=True) == expected_init
    assert "not found" not in edit_disk(a.debugfs, base_disk, "stat /opt/apkc-tty")
    target.mkdir()
    into = target / "java-desktop"
    # Do not modify the pinned source files. Some can be linked as immutable
    # copies; every modified path is always allocated independently.
    shutil.copytree(src, into, copy_function=os.link, ignore=shutil.ignore_patterns("guest-disk", *PINS))
    disk = into / "guest-disk"
    subprocess.run(["cp", "--reflink=auto", "--sparse=always", str(base_disk), str(disk)], check=True)
    with tempfile.TemporaryDirectory(prefix="apkc-c1-image.") as tmp:
        w = Path(tmp)
        assert not any(ch.isspace() for ch in str(w))
        init = w / "init"
        init.write_text(init_with_gate(expected_init.decode()), encoding="utf-8")
        (w / "broker").write_bytes(binary)
        marker = w / "marker"
        marker.write_bytes(b"1\n")
        actions = ["rm /init", "rm /opt/apkc-tty"]
        for local, guest, mode in ((init, "/init", "0100755"), (w / "broker", "/opt/apkc-tty", "0100555"),
                                  (marker, "/opt/apkc-mixed-x11-c1-v1", "0100444")):
            actions += [f"write {local} {guest}", f"set_inode_field {guest} mode {mode}",
                        f"set_inode_field {guest} uid 0", f"set_inode_field {guest} gid 0"]
        actions += ["set_inode_field /opt uid 0", "set_inode_field /opt gid 0"]
        cmd = w / "debugfs.cmd"
        cmd.write_text("\n".join(actions) + "\n", encoding="ascii")
        subprocess.run([a.debugfs, "-w", "-f", str(cmd), str(disk)], check=True)
        assert edit_disk(a.debugfs, disk, "cat /init", raw=True) == init.read_bytes()
        assert edit_disk(a.debugfs, disk, "cat /opt/apkc-tty", raw=True) == binary
        assert edit_disk(a.debugfs, disk, "cat /opt/apkc-mixed-x11-c1-v1", raw=True) == b"1\n"
        for guest, mode in (("/opt", "0755"), ("/init", "0755"), ("/opt/apkc-tty", "0555"),
                            ("/opt/apkc-mixed-x11-c1-v1", "0444")):
            stats = edit_disk(a.debugfs, disk, f"stat {guest}")
            assert re.search(rf"Mode:\s+{mode}\s", stats) and re.search(r"User:\s+0\s+Group:\s+0\s", stats)
    pin = digest(disk)
    for name in (*PINS, "mixed-c1-probe.sha256"):
        (into / name).write_text(pin + "\n", encoding="ascii")
    assert digest(base_disk) == a.base_sha256
    print("APKC_MIXED_C1_PROBE_DISK_SHA256", pin)


if __name__ == "__main__":
    main()
