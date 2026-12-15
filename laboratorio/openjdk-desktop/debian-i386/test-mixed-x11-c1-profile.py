"""Verify optional C1 pin admission through the actual installer and HTTP server."""
import contextlib
from functools import partial
import hashlib
import importlib.util
import io
import json
from pathlib import Path
import sys
import tempfile
import threading
from unittest.mock import patch
from urllib.error import HTTPError
from urllib.request import urlopen

LAB = Path(__file__).resolve().parents[2]
sys.path.insert(0, str(LAB))
from servir import C1_EXCLUDES, C1_PROFILE, C1_REQUIRES, Handler, ThreadingHTTPServer

spec = importlib.util.spec_from_file_location("prepare_java", LAB / "preparar-java-desktop.py")
prepare = importlib.util.module_from_spec(spec)
spec.loader.exec_module(prepare)
assert (prepare.C1_PROFILE, prepare.C1_REQUIRES, prepare.C1_EXCLUDES) == (
    C1_PROFILE, C1_REQUIRES, C1_EXCLUDES)


def digest(path):
    return hashlib.sha256(path.read_bytes()).hexdigest()


with tempfile.TemporaryDirectory() as tmp:
    base = Path(tmp)
    dist, v86, artifacts = (base / n for n in ("dist", "v86", "artifacts"))
    dest = dist / "java-desktop"
    for directory in (dest, v86, artifacts):
        directory.mkdir(parents=True)
    (dest / "index.html").write_text("<!doctype html>")
    for name in prepare.V86:
        (v86 / name).write_text(name)
    kernel = base / "kernel"
    kernel.write_bytes(b"kernel")
    disk = artifacts / "desktop.ext2"
    disk.write_bytes(b"test disk")
    (artifacts / "boot.gz").write_bytes(b"test boot")
    for name in (C1_PROFILE, *C1_REQUIRES):
        (artifacts / name).write_text(digest(disk) + "\n")
    argv = ["prepare", str(dist), str(v86), str(kernel), str(artifacts)]
    with contextlib.ExitStack() as stack:
        stack.enter_context(patch.object(prepare, "KERNEL", digest(kernel)))
        stack.enter_context(patch.object(prepare, "V86", {p.name: digest(p) for p in v86.iterdir()}))
        stack.enter_context(patch.object(sys, "argv", argv))
        stack.enter_context(contextlib.redirect_stdout(io.StringIO()))
        prepare.main()
        assert (dest / C1_PROFILE).read_bytes() == (artifacts / C1_PROFILE).read_bytes()
        initial = {p.name: p.read_bytes() for p in dest.iterdir()}

        def refuse():
            with contextlib.redirect_stderr(io.StringIO()):
                try:
                    prepare.main()
                except SystemExit as exc:
                    assert exc.code == 2
                else:
                    raise AssertionError("C1 install must fail")
            assert {p.name: p.read_bytes() for p in dest.iterdir()} == initial

        pin = artifacts / C1_PROFILE
        pin.write_text("0" * 64 + "\n")
        refuse()
        pin.unlink()
        pin.symlink_to(artifacts / C1_REQUIRES[1])
        refuse()
        pin.unlink()
        pin.symlink_to(artifacts / "missing")
        refuse()
        pin.unlink()
        pin.write_text(digest(disk) + "\n")
        for name in C1_EXCLUDES[:3]:
            excluded = artifacts / name
            excluded.symlink_to(artifacts / "missing")
            refuse()
            excluded.unlink()
        terminal = artifacts / C1_REQUIRES[0]
        terminal.unlink()
        refuse()
        terminal.write_text(digest(disk) + "\n")

        with ThreadingHTTPServer(("127.0.0.1", 0), partial(Handler, directory=str(dist))) as server:
            thread = threading.Thread(target=server.serve_forever, daemon=True)
            thread.start()
            origin = f"http://127.0.0.1:{server.server_port}/java-desktop/"
            def capability(enabled):
                with urlopen(origin + "sizes", timeout=5) as response:
                    sizes = json.load(response)
                    assert digest(disk) not in json.dumps(sizes)
                    assert sizes.get("mixedX11C1Version") == (1 if enabled else None)
            try:
                capability(True)
                for path in (C1_PROFILE, C1_PROFILE.replace(".", "%2e"), C1_PROFILE + "?cache=1"):
                    try:
                        urlopen(origin + path, timeout=5)
                    except HTTPError as exc:
                        assert exc.code == 404
                        exc.close()
                    else:
                        raise AssertionError("C1 digest must not be served")
                receipt = dest / C1_PROFILE
                receipt.write_text("0" * 64 + "\n")
                capability(False)
                receipt.unlink()
                receipt.symlink_to(dest / C1_REQUIRES[1])
                capability(False)
                receipt.unlink()
                receipt.write_text(digest(disk) + "\n")
                for name in C1_EXCLUDES:
                    excluded = dest / name
                    excluded.symlink_to(dest / "missing")
                    capability(False)
                    excluded.unlink()
                served_disk = dest / "guest-disk"
                served_disk.write_bytes(b"new bytes")
                capability(False)
                served_disk.write_bytes(disk.read_bytes())
                capability(True)
                pin.unlink()
                prepare.main()
                assert not receipt.exists()
                capability(False)
            finally:
                server.shutdown()
                thread.join()
print("APKC_C1_INSTALL_AND_HTTP_EXACT_PIN_NO_DIGEST_NO_LEGACY_CHANGE_OK")
