"""Patch a trusted native-X11 lab guest in a disposable ext2 copy with Debian twm."""
import argparse
import hashlib
from pathlib import Path
import shutil
import subprocess
import tempfile

HERE = Path(__file__).resolve().parent
# Debian bookworm signed main/binary-i386/Packages entry.
TWM_HASH = "baa13f9e011315585b942b4f087c08c3d07c7ab8ea1f608fdeccc52ba6b9954e"
TWM_BYTES = 123_412


def main():
    ap = argparse.ArgumentParser(description=__doc__)
    ap.add_argument("native", type=Path)
    ap.add_argument("twm", type=Path)
    ap.add_argument("output", type=Path)
    ap.add_argument("--debugfs", default="debugfs")
    ap.add_argument("--dialog", type=Path, help="authored build-i386.sh fixture")
    a = ap.parse_args()
    if (a.twm.stat().st_size != TWM_BYTES or
            hashlib.sha256(a.twm.read_bytes()).hexdigest() != TWM_HASH):
        ap.error("twm does not match the Debian i386 package pin")
    if not a.native.is_file() or a.output.exists():
        ap.error("trusted native image must exist; output must not exist")
    with tempfile.TemporaryDirectory(prefix="apkc-twm-stage-", dir="/tmp") as tmp:
        d = Path(tmp)
        subprocess.run(["dpkg-deb", "-x", str(a.twm), str(d)], check=True)
        init = d / "init"
        shutil.copy2(HERE / "guest-init-twm.sh", init)
        init.chmod(0o755)
        config = d / "twmrc"
        shutil.copyfile(HERE / "twmrc", config)
        source = {"/init": init, "/usr/bin/twm": d / "usr/bin/twm", "/opt/apkc-test-twmrc": config}
        if a.dialog:
            fixture = d / "native-dialog"
            shutil.copy2(a.dialog, fixture)
            # Only the fixed i386 fixture path is mounted; browser chooses no binaries.
            header = fixture.read_bytes()[:20]
            if not header.startswith(b"\x7fELF\x01\x01") or header[18:20] != b"\x03\x00":
                ap.error("expected an i386 ELF from the authored fixture recipe")
            fixture.chmod(0o755)
            source["/opt/apkc-native-dialog"] = fixture
        commands = d / "commands"
        commands.write_text("rm /init\n" + "".join(
            f"write {file} {target}\n" for target,file in source.items()))
        subprocess.run(["cp", "--sparse=always", str(a.native), str(a.output)], check=True)
        subprocess.run([a.debugfs, "-w", "-f", str(commands), str(a.output)], check=True)
        for target,file in source.items():
            buf = subprocess.run([a.debugfs, "-R", f"cat {target}", str(a.output)],
                                 check=True,capture_output=True).stdout
            if buf != file.read_bytes():
                a.output.unlink()
                raise RuntimeError("staged guest file mismatch: " + target)


if __name__ == "__main__":
    main()
