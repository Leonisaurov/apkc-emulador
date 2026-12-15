#!/usr/bin/env python3
"""Check a mixed or dedicated Java desktop distribution over the actual loopback HTTP handler."""
import argparse
import hashlib
import re
from collections import Counter
from functools import partial
from html.parser import HTMLParser
import json
import threading
from urllib.error import HTTPError
from urllib.request import Request, urlopen

from desktop_pins import SWT_PROBE, SWT_PROBE_SHA256, SWT_PROFILE
from servir import Handler, ThreadingHTTPServer
from pathlib import Path


def require(ok, message):
    if not ok:
        raise SystemExit(message)


class DesktopElementIds(HTMLParser):
    def __init__(self):
        super().__init__()
        self.ids = Counter()

    def handle_starttag(self, _tag, attrs):
        self.ids.update(value for name, value in attrs if name == "id" and value)


def verify_desktop_markup(html, script):
    # Catch old HTML paired with newer JS before startup trips on null controls.
    ids = DesktopElementIds()
    ids.feed(html)
    ids.close()
    referenced = set(re.findall(
        r"""document\.getElementById\(\s*["']([a-zA-Z0-9_-]+)["']\s*\)""", script))
    invalid = sorted(name for name in referenced if ids.ids[name] != 1)
    require(referenced and not invalid,
            "La página y el código de escritorio no coinciden: " + ", ".join(invalid))


def verify_swt(dist, sizes):
    marker, probe = dist / SWT_PROFILE, dist / SWT_PROBE
    disk = dist / "java-desktop" / "guest-disk"
    require(all(path.is_file() and not path.is_symlink() for path in (marker, probe, disk))
            and marker.stat().st_size == 65 and 4 < probe.stat().st_size <= 1 << 20,
            "SWT: faltan los archivos locales del perfil dedicado.")
    require(not any(name in sizes for name in
                    ("javafxSha256", "mixedX11Version", "ttyVersion", "elfSha256", "xcalcBuiltIn",
                     "jarIntakeVersion", "x11TallVersion", "x11WideVersion")),
            "SWT: el perfil dedicado no debe anunciar otros perfiles.")
    for path, pin in ((disk, marker.read_bytes().rstrip(b"\n")),
                      (probe, SWT_PROBE_SHA256.encode("ascii"))):
        with path.open("rb") as stream:
            require(hashlib.file_digest(stream, "sha256").hexdigest().encode("ascii") == pin,
                    f"SWT: no coincide el archivo fijado: {path.name}.")


def check(dist, expect_jar_intake_v2=False, expect_swt=False):
    root = dist / "java-desktop"
    with ThreadingHTTPServer(
        ("127.0.0.1", 0), partial(Handler, directory=str(dist))
    ) as server:
        worker = threading.Thread(target=server.serve_forever, daemon=True)
        worker.start()

        def get(path, headers=None):
            url = f"http://127.0.0.1:{server.server_port}/java-desktop/{path}"
            return urlopen(Request(url, headers=headers or {}), timeout=30)

        try:
            with get("sizes") as response:
                sizes = json.load(response)
            swt = expect_swt or any((dist / name).exists() or (dist / name).is_symlink()
                                    for name in (SWT_PROFILE, SWT_PROBE))
            marker = root / "javafx-profile.sha256"
            javafx = marker.exists() or marker.is_symlink() or "javafxSha256" in sizes
            intake_pin = root / "jar-intake-v2.sha256"
            if (expect_jar_intake_v2 or intake_pin.exists() or intake_pin.is_symlink()
                    or "jarIntakeVersion" in sizes):
                c1_pin = root / "mixed-x11-c1-profile.sha256"
                require(not javafx and not (c1_pin.exists() or c1_pin.is_symlink())
                        and intake_pin.is_file() and not intake_pin.is_symlink()
                        and sizes.get("jarIntakeVersion") == 2,
                        "JAR v2: falta el pin exacto del disco o hay perfiles incompatibles.")
            if swt:
                require(not javafx and not expect_jar_intake_v2,
                        "SWT: no se puede verificar junto con un perfil incompatible.")
                verify_swt(dist, sizes)
                for name in (SWT_PROFILE, SWT_PROBE):
                    try:
                        with get("../" + name):
                            raise SystemExit("El perfil SWT debe conservar sus archivos en el host.")
                    except HTTPError as error:
                        require(error.code == 404, f"Respuesta inesperada: HTTP {error.code}.")
                        error.close()
            elif javafx:
                demo_pin = sizes.get("javafxSha256", "")
                length = sizes.get("javafxDemoSize")
                require(isinstance(demo_pin, str) and re.fullmatch(r"[0-9a-f]{64}", demo_pin)
                        and isinstance(length, int) and 4 <= length <= 1024 * 1024,
                        "OpenJFX: el servidor no valida el disco y el demo fijados.")
                require(not any(name in sizes for name in
                                ("mixedX11Version", "ttyVersion", "elfSha256", "xcalcBuiltIn")),
                        "OpenJFX: el perfil dedicado no debe anunciar consola ni ejecutables nativos.")
                with get("fxcolor.jar") as response:
                    data = response.read(length + 1)
                    require(response.status == 200 and len(data) == length
                            and hashlib.sha256(data).hexdigest() == demo_pin,
                            "OpenJFX: el demo servido no coincide con su pin.")
            else:
                require(sizes.get("mixedX11Version") == 1 and sizes.get("ttyVersion") == 1,
                        "La distribución no anuncia consola y X11 mixtos.")
            for key, name in (("kernel", "guest-kernel"), ("boot", "guest-initrd"), ("disk", "guest-disk")):
                require(sizes[key] == (root / name).stat().st_size > 0, f"Tamaño incorrecto: {name}.")
            with get("guest-disk", {"Range": "bytes=0-511"}) as response:
                wanted = f"bytes 0-511/{sizes['disk']}"
                require(response.status == 206 and response.headers.get("Content-Range") == wanted,
                        "El disco invitado no admite rangos HTTP.")
                with (root / "guest-disk").open("rb") as disk:
                    require(response.read(513) == disk.read(512), "Datos de disco incorrectos.")
            try:
                with get("guest-disk", {"Range": f"bytes={sizes['disk']}-{sizes['disk']}"}):
                    raise SystemExit("El servidor aceptó un rango fuera del disco.")
            except HTTPError as error:
                require(error.code == 416, f"Respuesta inesperada: HTTP {error.code}.")
                error.close()
            with get("index.html") as response:
                html = response.read(1 << 20).decode("utf-8")
            with get("local-jar-view.js") as response:
                script = response.read(1 << 20).decode("utf-8")
            verify_desktop_markup(html, script)
            for name in ("desktop-panel.js", "terminal/model.mjs", "terminal/view.mjs", "terminal/wire.mjs"):
                with get(name) as response:
                    require(response.status == 200 and bool(response.read(1)), f"Falta {name}.")
        finally:
            server.shutdown()
            worker.join()
    profile = "SWT_GTK3" if swt else "JAVAFX" if javafx else "MIXED"
    print(f"APKC_DESKTOP_{profile}_HTTP_RANGE_CHECKS_OK (no guest boot)")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("dist", type=Path)
    parser.add_argument("--expect-jar-intake-v2", action="store_true",
                        help="require the installed exact v2 disk pin and HTTP advertisement")
    parser.add_argument("--expect-swt-gtk3", action="store_true",
                        help="require the dedicated legacy SWT profile and local pinned probe")
    options = parser.parse_args()
    check(options.dist.resolve(), options.expect_jar_intake_v2, options.expect_swt_gtk3)
