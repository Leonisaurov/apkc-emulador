"""Prepare a synthetic pinned distribution through the actual installer."""
import contextlib
import hashlib
import importlib.util
import io
from pathlib import Path
import sys
import tempfile
from unittest.mock import patch

lab = Path(__file__).resolve().parents[3]
sys.path.insert(0, str(lab))
spec = importlib.util.spec_from_file_location("prepare_java", lab / "preparar-java-desktop.py")
prepare = importlib.util.module_from_spec(spec)
spec.loader.exec_module(prepare)

def digest(data):
    return hashlib.sha256(data).hexdigest()

with tempfile.TemporaryDirectory() as tmp:
    root = Path(tmp)
    dist, v86, artifacts = (root / name for name in ("dist", "v86", "artifacts"))
    served = dist / "java-desktop"
    for path in (served, v86, artifacts):
        path.mkdir(parents=True)
    (served / "index.html").write_text("<!doctype html>")
    kernel = root / "kernel"
    kernel.write_bytes(b"kernel")
    for asset in prepare.V86:
        (v86 / asset).write_bytes(asset.encode("ascii"))
    disk = artifacts / "desktop.ext2"
    disk.write_bytes(b"disk fixture")
    (artifacts / "boot.gz").write_bytes(b"boot fixture")
    demo = artifacts / "fxcolor.jar"
    pinned = b"PK\x03\x04authored fixture"
    demo.write_bytes(pinned)
    marker = artifacts / "javafx-profile.sha256"
    marker.write_text(digest(disk.read_bytes()) + "\n" + digest(pinned) + "\n")
    args = ["prepare", str(dist), str(v86), str(kernel), str(artifacts)]

    with contextlib.ExitStack() as stack:
        stack.enter_context(patch.object(prepare, "KERNEL", digest(kernel.read_bytes())))
        stack.enter_context(patch.object(prepare, "V86", {p.name: digest(p.read_bytes()) for p in v86.iterdir()}))
        stack.enter_context(patch.object(sys, "argv", args))
        prepare.main()
        assert (served / "fxcolor.jar").read_bytes() == pinned
        assert (served / marker.name).read_bytes() == marker.read_bytes()

        demo.write_bytes(b"PK\x03\x04changed fixture")
        with contextlib.redirect_stderr(io.StringIO()) as failure:
            try:
                prepare.main()
            except SystemExit as exc:
                assert exc.code == 2 and "el perfil JavaFX no corresponde" in failure.getvalue()
            else:
                raise AssertionError("mismatched prepared demo accepted")
        assert (served / "fxcolor.jar").read_bytes() == pinned, "invalid rebuild cannot replace verified output"

        marker.unlink()
        disk.write_bytes(b"ordinary fixture")
        prepare.main()
        assert not (served / "fxcolor.jar").exists() and not (served / marker.name).exists()
        assert (served / "guest-disk").read_bytes() == disk.read_bytes()

print("APKC_JAVAFX_PREPARE_COPIES_ONLY_PINNED_DEMO_AND_CLEARS_STALE_ASSET_OK")
