"""Check real loopback HTTP discovery without starting v86."""
from functools import partial
from http.server import ThreadingHTTPServer
import hashlib
import importlib.util
import json
from pathlib import Path
import tempfile
from threading import Thread
from urllib.request import urlopen

source = Path(__file__).resolve().parents[3] / "servir.py"
spec = importlib.util.spec_from_file_location("apkc_http", source)
app = importlib.util.module_from_spec(spec)
spec.loader.exec_module(app)

with tempfile.TemporaryDirectory() as tmp:
    assets = Path(tmp) / "java-desktop"
    assets.mkdir()
    for item in ("guest-disk", "guest-kernel", "guest-initrd", "libv86.js", "v86.wasm", "seabios.bin", "vgabios.bin"):
        (assets / item).write_bytes(b"asset")
    disk, fx = assets / "guest-disk", assets / "javafx-profile.sha256"
    with ThreadingHTTPServer(("127.0.0.1", 0), partial(app.Handler, directory=tmp)) as server:
        thread = Thread(target=server.serve_forever, daemon=True)
        thread.start()
        url = f"http://127.0.0.1:{server.server_port}/java-desktop/sizes"

        def sizes():
            with urlopen(url) as response:
                return json.load(response)

        try:
            assert "javafxSha256" not in sizes()
            fx.write_text("bad\n")
            assert "javafxSha256" not in sizes()
            digest = hashlib.sha256(disk.read_bytes()).hexdigest()
            expected = "a" * 64
            fx.write_text(digest + "\n" + expected + "\n")
            (assets / "terminal-profile.sha256").write_text(digest + "\n")
            assert sizes()["javafxSha256"] == expected and "ttyVersion" not in sizes()
            disk.write_bytes(b"sames")
            assert "javafxSha256" not in sizes()
        finally:
            server.shutdown()
            thread.join()
print("APKC_JAVAFX_HTTP_PROFILE_DISK_BINDING_OK")
