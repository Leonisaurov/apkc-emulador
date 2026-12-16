#!/usr/bin/env python3
from functools import partial
from http.server import ThreadingHTTPServer
import argparse, importlib.util, re
from pathlib import Path
from overlay import Overlay

p = argparse.ArgumentParser()
for name in ("dist", "bridge", "debugfs", "handler", "base_sha"):
    p.add_argument(name)
a = p.parse_args()
root = Path(a.dist).resolve()
path = root / "java-desktop" / "guest-disk"
profiles = path.parent / "x11-tall-profile.sha256"
assert re.fullmatch("[0-9a-f]{64}", a.base_sha) and path.is_symlink()
assert profiles.is_file() and not profiles.is_symlink()
assert profiles.read_text() == a.base_sha+"\n"
overlay = Overlay(path, Path(a.bridge), a.debugfs, a.base_sha)
composite = overlay.digest()
profiles.write_text(composite+"\n",encoding="ascii")
spec = importlib.util.spec_from_file_location("base",a.handler)
app = importlib.util.module_from_spec(spec)
spec.loader.exec_module(app)
base_sha256 = app.disk_sha256
app.disk_sha256 = lambda f,st: composite if f == path else base_sha256(f,st)

class Handler(app.Handler):
    def send_head(self):
        if self.path != "/java-desktop/guest-disk":
            return super().send_head()
        match = re.fullmatch(r"bytes=(\d{1,10})-(\d{1,10})",self.headers.get("Range",""))
        if not match:
            self.send_error(416)
            return None
        start,end=map(int,match.groups())
        if not 0 <= start <= end < overlay.size or end-start+1>1024*1024:
            self.send_error(416)
            return None
        self.send_response(206)
        self.send_header("Content-Type","application/octet-stream")
        self.send_header("Accept-Ranges","bytes")
        self.send_header("Content-Range",f"bytes {start}-{end}/{overlay.size}")
        self.send_header("Content-Length",str(end-start+1))
        self.end_headers()
        if self.command=="GET":
            with path.open("rb") as source:
                self.wfile.write(overlay.read(source,start,end-start+1))
        return None

with ThreadingHTTPServer(("127.0.0.1",0),partial(Handler,directory=str(root))) as server:
    print(f"http://127.0.0.1:{server.server_port}",flush=True)
    print(f"APKC_TRACE_READ_ONLY_OVERLAY {composite} {sum(len(b) for _,b in overlay.patches)}",flush=True)
    server.serve_forever()
