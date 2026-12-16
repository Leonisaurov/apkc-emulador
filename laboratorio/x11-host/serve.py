"""Optional local viewer for an existing, dedicated X server. No guest socket."""
import argparse
import ctypes as C
import hmac
import json
import os
from pathlib import Path
import re
import secrets
import stat
import subprocess
from http.server import BaseHTTPRequestHandler, HTTPServer

HERE = Path(__file__).resolve().parent
CSP = "default-src 'none'; script-src 'self'; connect-src 'self'; img-src blob:; frame-ancestors 'none'; base-uri 'none'"


class Display:
    def __init__(self, name):
        self.x = C.CDLL("libX11.so.6")
        self.test = C.CDLL("libXtst.so.6")
        self.x.XOpenDisplay.argtypes = [C.c_char_p]
        self.x.XOpenDisplay.restype = C.c_void_p
        self.d = self.x.XOpenDisplay(name.encode())
        if not self.d:
            raise RuntimeError("No se pudo abrir el display X11 privado.")
        for fn in ("XDefaultScreen", "XSync", "XKeysymToKeycode", "XCloseDisplay"):
            getattr(self.x, fn).argtypes = [C.c_void_p] + {
                "XSync": [C.c_int], "XKeysymToKeycode": [C.c_ulong],
            }.get(fn, [])
        self.x.XKeysymToKeycode.restype = C.c_ubyte
        self.x.XStringToKeysym.argtypes = [C.c_char_p]
        self.x.XStringToKeysym.restype = C.c_ulong
        for fn in ("XDisplayWidth", "XDisplayHeight"):
            getattr(self.x, fn).argtypes = [C.c_void_p, C.c_int]
        screen = self.x.XDefaultScreen(self.d)
        self.width = self.x.XDisplayWidth(self.d, screen)
        self.height = self.x.XDisplayHeight(self.d, screen)
        if not 1 <= self.width <= 1600 or not 1 <= self.height <= 1200:
            raise RuntimeError("Tamaño de pantalla fuera del límite 1600×1200.")
        self.test.XTestQueryExtension.argtypes = [C.c_void_p] + [C.POINTER(C.c_int)] * 4
        versions = [C.c_int() for _ in range(4)]
        if not self.test.XTestQueryExtension(self.d, *(C.byref(n) for n in versions)):
            raise RuntimeError("El display X11 privado no ofrece XTEST.")
        self.test.XTestFakeMotionEvent.argtypes = [C.c_void_p, C.c_int, C.c_int, C.c_int, C.c_ulong]
        self.test.XTestFakeButtonEvent.argtypes = [C.c_void_p, C.c_uint, C.c_int, C.c_ulong]
        self.test.XTestFakeKeyEvent.argtypes = [C.c_void_p, C.c_uint, C.c_int, C.c_ulong]
        self.env = {"DISPLAY": name, "XAUTHORITY": os.environ["XAUTHORITY"],
                    "PATH": "/usr/bin:/bin", "LANG": "C"}

    def frame(self):
        return subprocess.run(["/usr/bin/import", "-limit", "memory", "32MiB",
                               "-silent", "-window", "root", "png:-"],
                              env=self.env, timeout=3, check=True,
                              stdout=subprocess.PIPE, stderr=subprocess.DEVNULL).stdout

    def send(self, event):
        if not isinstance(event, dict):
            raise ValueError("evento no válido")
        kind = event.get("kind")
        if kind == "click":
            x, y = event.get("x"), event.get("y")
            if type(x) is not int or type(y) is not int or not 0 <= x < self.width or not 0 <= y < self.height:
                raise ValueError("coordenadas no válidas")
            self.test.XTestFakeMotionEvent(self.d, -1, x, y, 0)
            self.test.XTestFakeButtonEvent(self.d, 1, 1, 0)
            self.test.XTestFakeButtonEvent(self.d, 1, 0, 0)
        elif kind == "key":
            key = event.get("key")
            if not isinstance(key, str) or not re.fullmatch(r"([A-Za-z0-9]|Return|space|BackSpace|Escape|Tab|Left|Right|Up|Down)", key):
                raise ValueError("tecla no válida")
            code = self.x.XKeysymToKeycode(self.d, self.x.XStringToKeysym(key.encode()))
            if not code:
                raise ValueError("tecla no disponible")
            upper = len(key) == 1 and key.isupper()
            shift = self.x.XKeysymToKeycode(self.d, 0xFFE1)
            if upper:
                self.test.XTestFakeKeyEvent(self.d, shift, 1, 0)
            self.test.XTestFakeKeyEvent(self.d, code, 1, 0)
            self.test.XTestFakeKeyEvent(self.d, code, 0, 0)
            if upper:
                self.test.XTestFakeKeyEvent(self.d, shift, 0, 0)
        else:
            raise ValueError("evento no compatible")
        self.x.XSync(self.d, 0)


def run():
    parser = argparse.ArgumentParser()
    parser.add_argument("--display", required=True)
    parser.add_argument("--xauthority", required=True)
    parser.add_argument("--dedicated-display", action="store_true", required=True)
    args = parser.parse_args()
    if not re.fullmatch(r"(?:(?:127\.0\.0\.1)?:)(?:[1-9][0-9]{0,3})(?:\.0)?", args.display):
        parser.error("use solamente un display local privado, por ejemplo :174")
    authority = Path(args.xauthority).resolve()
    info = authority.stat()
    if not stat.S_ISREG(info.st_mode) or info.st_uid != os.getuid() or info.st_mode & 0o077:
        parser.error("la autoridad X11 debe ser un archivo privado del usuario (0600)")
    os.environ["XAUTHORITY"] = str(authority)
    display = Display(args.display)
    token = secrets.token_urlsafe(32).encode()
    html = (HERE / "viewer.html").read_bytes()
    script = (HERE / "viewer.js").read_bytes()

    class Handler(BaseHTTPRequestHandler):
        def log_message(self, *_): pass

        def setup(self):
            self.request.settimeout(3)
            super().setup()

        def respond(self, status, content=b"", ct="text/plain; charset=utf-8"):
            self.send_response(status)
            self.send_header("Content-Type", ct)
            self.send_header("Content-Length", str(len(content)))
            self.send_header("Cache-Control", "no-store")
            self.send_header("Content-Security-Policy", CSP)
            self.send_header("Referrer-Policy", "no-referrer")
            self.send_header("X-Content-Type-Options", "nosniff")
            self.send_header("Connection", "close")
            self.end_headers()
            self.close_connection = True
            if content:
                self.wfile.write(content)

        def valid_host(self):
            return self.headers.get_all("Host") == [host]

        def valid_token(self):
            got = self.headers.get_all("Authorization", [])
            return len(got) == 1 and hmac.compare_digest(got[0].encode(), b"Bearer " + token)

        def do_GET(self):
            if not self.valid_host(): return self.respond(403)
            if self.path == "/": return self.respond(200, html, "text/html; charset=utf-8")
            if self.path == "/viewer.js": return self.respond(200, script, "text/javascript; charset=utf-8")
            if self.path != "/frame": return self.respond(404)
            if not self.valid_token(): return self.respond(403)
            try:
                frame = display.frame()
            except (OSError, subprocess.SubprocessError):
                return self.respond(503)
            if len(frame) > 8 << 20:
                return self.respond(503)
            self.respond(200, frame, "image/png")

        def do_POST(self):
            if (not self.valid_host() or self.headers.get_all("Origin") != [origin] or
                    not self.valid_token() or self.headers.get("Content-Type") != "application/json"):
                return self.respond(403)
            if self.path != "/input": return self.respond(404)
            try:
                n, = self.headers.get_all("Content-Length")
                n = int(n)
                if not 1 <= n <= 128 or "Transfer-Encoding" in self.headers:
                    raise ValueError()
                display.send(json.loads(self.rfile.read(n)))
            except (ValueError, TypeError, OSError):
                return self.respond(400)
            self.respond(204)

    with HTTPServer(("127.0.0.1", 0), Handler) as server:
        host = f"127.0.0.1:{server.server_port}"
        origin = "http://" + host
        print(f"{origin}/#{token.decode()}", flush=True)
        try:
            server.serve_forever()
        except KeyboardInterrupt:
            pass
        finally:
            display.x.XCloseDisplay(display.d)


if __name__ == "__main__":
    run()
