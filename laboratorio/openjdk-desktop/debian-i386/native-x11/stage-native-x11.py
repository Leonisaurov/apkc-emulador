"""Copy a trusted ext2 guest and stage two hash-pinned native X11 clients."""
import argparse
import hashlib
from pathlib import Path
import shutil
import subprocess
import tempfile

HERE = Path(__file__).resolve().parent
# Debian signed bookworm main/binary-i386 Packages entry, x11-utils 7.7+5.
PACKAGE_SHA = "a8e8b8b62ae5b0876d877c09844ae3e72c8d0948f27fd04c8338baa3904ef822"
PACKAGE_BYTES = 207_756
SHAPE_SHA = "ad40c70d6578d1c2517f07d91aad293a54b73f93a3fa5d7fc2227ad9bff188a4"
SHAPE_BYTES = 105_976


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("base", type=Path)
    parser.add_argument("x11_utils", type=Path)
    parser.add_argument("xcb_shape", type=Path)
    parser.add_argument("fixture", type=Path,
                        help="trusted NativeX11SerialDisplay JAR built from project source")
    parser.add_argument("output", type=Path)
    parser.add_argument("--debugfs", default="debugfs")
    args = parser.parse_args()
    if (args.x11_utils.stat().st_size != PACKAGE_BYTES or
            hashlib.sha256(args.x11_utils.read_bytes()).hexdigest() != PACKAGE_SHA):
        parser.error("x11-utils does not match the Debian i386 package pin")
    if (args.xcb_shape.stat().st_size != SHAPE_BYTES or
            hashlib.sha256(args.xcb_shape.read_bytes()).hexdigest() != SHAPE_SHA):
        parser.error("libxcb-shape0 does not match the Debian i386 package pin")
    if not args.base.is_file() or not args.fixture.is_file() or args.output.exists():
        parser.error("trusted base and fixture must exist; output must not exist")
    with tempfile.TemporaryDirectory(prefix="apkc-x11-stage-", dir="/tmp") as directory:
        scratch = Path(directory)
        package = scratch / "package"
        subprocess.run(["dpkg-deb", "-x", str(args.x11_utils), str(package)], check=True)
        shape = scratch / "shape"
        subprocess.run(["dpkg-deb", "-x", str(args.xcb_shape), str(shape)], check=True)
        shutil.copyfile(shape / "usr/lib/i386-linux-gnu/libxcb-shape.so.0", scratch / "shape.so")
        shutil.copy2(HERE / "guest-init-native-x11.sh", scratch / "init")
        (scratch / "init").chmod(0o755)
        shutil.copyfile(args.fixture, scratch / "bridge.jar")
        source = {
            "/init": scratch / "init",
            "/usr/lib/i386-linux-gnu/libxcb-shape.so.0": scratch / "shape.so",
            "/opt/native-x11-frame.jar": scratch / "bridge.jar",
            **{"/usr/bin/" + bin: package / "usr/bin" / bin
               for bin in ("xmessage", "xev", "xwininfo")},
        }
        commands = scratch / "commands"
        commands.write_text("rm /init\n" + "".join(
            f"write {file} {target}\n" for target, file in source.items()))
        # Preserve sparse holes; never mutate the supplied ext2.
        subprocess.run(["cp", "--sparse=always", str(args.base), str(args.output)], check=True)
        subprocess.run([args.debugfs, "-w", "-f", str(commands), str(args.output)], check=True)
        for target, file in source.items():
            stored = subprocess.run([args.debugfs, "-R", f"cat {target}", str(args.output)],
                                    check=True, capture_output=True).stdout
            if stored != file.read_bytes():
                args.output.unlink()
                raise RuntimeError("staged guest file mismatch: " + target)


if __name__ == "__main__":
    main()
