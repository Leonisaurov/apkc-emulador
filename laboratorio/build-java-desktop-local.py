#!/usr/bin/env python3
"""Build a local Java desktop distribution from verified public inputs."""
import argparse
from concurrent.futures import ThreadPoolExecutor
import hashlib
import json
import os
import re
import shutil
from pathlib import Path
import subprocess
import sys
import tarfile
import tempfile
from urllib.parse import urlparse

from desktop_pins import SWT_PROBE, SWT_PROFILE, TINYCORE_ISO, V86

LAB = Path(__file__).resolve().parent
DESKTOP = LAB / "openjdk-desktop/debian-i386"
NPM = "https://registry.npmjs.org/v86/-/v86-0.5.494.tgz"
BIOS = "https://raw.githubusercontent.com/copy/v86/3d290f2fcdde31e41a70374fc87fc6ba19bc6849/bios/"
ISO = "https://i.copy.sh/TinyCore-11.0.iso"
SNAPSHOT = "https://snapshot.debian.org/file/"
SWT = DESKTOP / "swt-fixture"


def sha(path, algorithm="sha256"):
    with path.open("rb") as stream:
        return hashlib.file_digest(stream, algorithm).hexdigest()


class DownloadError(RuntimeError):
    def __init__(self, url, status, code):
        self.status = status
        super().__init__(f"descarga fallida (HTTP {status or 'sin respuesta'}, curl {code}): {url}")


def valid(path, digest, size=None):
    if not path.is_file() or path.is_symlink() or size is not None and path.stat().st_size != size:
        return False
    return sha(path) == digest


def curl(url, destination, limit):
    # Do not follow redirects or use an unreviewed replacement mirror.
    result = subprocess.run(["curl", "--disable", "--fail", "--silent", "--show-error",
                    "--proto", "=https", "--tlsv1.2", "--max-time", "120", "--retry", "2",
                    "--max-filesize", str(limit), "--output", destination,
                    "--write-out", "%{http_code}", url], stdout=subprocess.PIPE, text=True)
    status = result.stdout if re.fullmatch(r"[1-5][0-9]{2}", result.stdout) else None
    if result.returncode or status != "200":
        raise DownloadError(url, status, result.returncode)


def fetch(destination, url, digest, size=None, limit=64 << 20):
    if valid(destination, digest, size):
        return
    with tempfile.TemporaryDirectory(prefix=".fetch-", dir=destination.parent) as work:
        path = Path(work) / "payload"
        curl(url, path, size if size is not None else limit)
        if not valid(path, digest, size):
            raise RuntimeError(f"no coincide el archivo fijado: {destination.name}")
        path.replace(destination)


def prepare_v86(cache, offline):
    for name, digest in {**V86, "TinyCore-11.0.iso": TINYCORE_ISO}.items():
        if offline and not valid(cache / name, digest):
            raise RuntimeError(f"caché ausente o inválida: {cache / name}")
    if offline:
        return
    names = ("libv86.js", "v86.wasm")
    missing = [name for name in names if not valid(cache / name, V86[name])]
    if missing:
        with tempfile.TemporaryDirectory(prefix=".v86-", dir=cache) as work:
            package = Path(work) / "package.tgz"
            curl(NPM, package, 32 << 20)
            with tarfile.open(package, "r:gz") as archive:
                for name in missing:
                    member = archive.getmember("package/build/" + name)
                    if not member.isfile() or not 0 < member.size <= 8 << 20:
                        raise RuntimeError(f"entrada v86 no válida: {name}")
                    path = Path(work) / name
                    with archive.extractfile(member) as stream:
                        path.write_bytes(stream.read(member.size + 1))
                    if not valid(path, V86[name], member.size):
                        raise RuntimeError(f"no coincide el archivo v86 fijado: {name}")
                    path.replace(cache / name)
    for name in ("seabios.bin", "vgabios.bin"):
        fetch(cache / name, BIOS + name, V86[name], limit=1 << 20)
    fetch(cache / "TinyCore-11.0.iso", ISO, TINYCORE_ISO)


def prepare_debs(cache, offline):
    rows = json.loads((DESKTOP / "packages.lock.json").read_text())
    # SHA-1 is only the archive's file locator. The existing signed-index
    # size and SHA-256 remain the only admission checks.
    locators = {} if offline else json.loads((DESKTOP / "snapshot-locators.json").read_text())
    def prepare(row):
        name = row["Package"] + ".deb"
        url = row["URL"]
        address = urlparse(url)
        if (Path(name).name != name or row["Architecture"] not in ("i386", "all")
                or address.scheme != "https" or address.netloc != "deb.debian.org"
                or not address.path.startswith(("/debian/pool/", "/debian-security/pool/"))):
            raise RuntimeError(f"entrada Debian no válida: {name}")
        if offline:
            if not valid(cache / name, row["SHA256"], row["Size"]):
                raise RuntimeError(f"caché ausente o inválida: {cache / name}")
        else:
            try:
                fetch(cache / name, url, row["SHA256"], row["Size"])
            except DownloadError as initial:
                locator = locators.get(row["SHA256"], "")
                if initial.status not in ("404", "410") or not re.fullmatch(r"[0-9a-f]{40}", locator):
                    raise
                print(f"{name}: el mirror no conserva la versión; consultando Debian Snapshot.",
                      file=sys.stderr, flush=True)
                try:
                    fetch(cache / name, SNAPSHOT + locator, row["SHA256"], row["Size"])
                except DownloadError as error:
                    raise RuntimeError(f"{name}: no se encontró la copia fijada; restaura una caché exacta. {error}") from error
    with ThreadPoolExecutor(max_workers=4) as workers:
        for _ in workers.map(prepare, rows):
            pass


def verify_javafx_cache(cache):
    for row in (DESKTOP / "javafx-fixture/debs.lock").read_text().splitlines():
        _name, _version, _arch, url, size, digest = row.split("\t")
        filename = Path(url).name
        if not valid(cache / filename, digest, int(size)):
            raise RuntimeError(f"OpenJFX: falta o no coincide {filename} en {cache}; "
                               "usa el archivo exacto del manifiesto javafx-fixture/debs.lock")


def verify_swt_cache(cache):
    pins = json.loads((SWT / "gtk3-preflight/manifest.json").read_text())
    zip_pin = pins["eclipse"]
    archive = cache / Path(zip_pin["url"]).name
    if (not archive.is_file() or archive.is_symlink()
            or archive.stat().st_size != zip_pin["zip_bytes"]
            or sha(archive, "sha512") != zip_pin["sha512"]):
        raise RuntimeError(f"SWT: falta o no coincide el ZIP oficial exacto: {archive}")
    addons = cache / "addons"
    for row in pins["packages"]:
        if row["role"] != "addon":
            continue
        path = addons / (row["package"] + ".deb")
        if not valid(path, row["sha256"], int(row["size"])):
            raise RuntimeError(f"SWT: falta o no coincide el DEB fijado: {path}")
    return archive, addons


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("dist", type=Path, help="new output directory, or prepared directory with --reuse")
    parser.add_argument("--cache", type=Path, help="contains v86/ and debs/; required for a new build")
    parser.add_argument("--offline", action="store_true", help="use only cached exact inputs")
    parser.add_argument("--c1", action="store_true", help="prepare a dedicated disk with an optional fixed C1 profile; default launches remain interpreted")
    parser.add_argument("--terminfo", action="store_true",
                        help="include the optional APKC-specific PTY terminfo entry (requires host tic)")
    parser.add_argument("--jar-intake-v2", action="store_true",
                        help="prepare the reviewed mixed profile for main JARs up to 2 MiB")
    parser.add_argument("--javafx-cache", type=Path, metavar="DIRECTORY",
                        help="prepare only the pinned offline OpenJFX desktop demo from two cached DEBs")
    parser.add_argument("--swt-cache", type=Path, metavar="DIRECTORY",
                        help="prepare the pinned offline SWT 4.9 GTK3 probe (official ZIP and addons/)")
    parser.add_argument("--swt-jdk", type=Path, metavar="DIRECTORY",
                        help="JDK used to compile the exact SWT probe (21.0.13.1)")
    parser.add_argument("--serve", action="store_true", help="after verification, run the Java desktop server in the foreground on loopback")
    parser.add_argument("--port", type=int, help="local port with --serve (8765 by default, 0 chooses a free port)")
    parser.add_argument("--reuse", action="store_true", help="verify and serve an existing build without touching its files or cache")
    args = parser.parse_args()
    if args.port is not None and (not args.serve or not 0 <= args.port <= 65535):
        parser.error("--port requires --serve and a value from 0 to 65535")
    if args.javafx_cache is not None and (not args.offline or args.c1):
        parser.error("--javafx-cache requires --offline and cannot be combined with --c1")
    if args.javafx_cache is not None and args.terminfo:
        parser.error("--terminfo is not available in the dedicated JavaFX profile")
    if args.jar_intake_v2 and (args.c1 or args.javafx_cache is not None):
        parser.error("--jar-intake-v2 cannot be combined with --c1 or the dedicated JavaFX profile")
    if (args.swt_cache is None) != (args.swt_jdk is None):
        parser.error("--swt-cache and --swt-jdk are required together")
    if args.swt_cache is not None and (not args.offline or args.javafx_cache is not None
                                      or args.c1 or args.terminfo or args.jar_intake_v2):
        parser.error("--swt-cache requires --offline and cannot be combined with other profiles")
    port = args.port if args.port is not None else 8765
    dist = args.dist.absolute()

    def serve():
        print("Abre en este equipo la URL que imprime el servidor. Ctrl+C para detenerlo.", flush=True)
        os.execv(sys.executable, [sys.executable, str(LAB / "servir.py"), str(dist),
                                  "--java-desktop-only", "--port", str(port)])

    if args.reuse:
        if (not args.serve or args.cache is not None or args.offline or args.c1
                or args.terminfo or args.jar_intake_v2 or args.javafx_cache is not None
                or args.swt_cache is not None):
            parser.error("--reuse requires --serve and does not accept build options")
        if not dist.is_dir() or dist.is_symlink():
            parser.error("--reuse requires an existing distribution directory (not a symlink)")
        result = subprocess.run([sys.executable, LAB / "verify-java-desktop-dist.py", dist])
        if result.returncode:
            parser.exit(1, "La distribución existente no pasó la verificación; no se inició el servidor.\n")
        serve()
    if args.cache is None:
        parser.error("--cache is required for a new build")
    cache = args.cache.resolve()
    if dist.exists() or dist.is_symlink() or not dist.parent.is_dir():
        parser.error("dist must not exist and its parent directory must exist")
    tools = ["java", "dpkg-deb", "mke2fs"]
    if args.javafx_cache is None:
        tools.append("go")
    else:
        tools.extend(("javac", "jar"))
    if args.c1 or args.swt_cache is not None:
        tools.append("debugfs")
    if args.swt_cache is not None:
        tools.append("glib-compile-schemas")
        args.swt_jdk = args.swt_jdk.resolve()
        for command in ("javac", "jar"):
            executable = args.swt_jdk / "bin" / command
            if not executable.is_file() or not os.access(executable, os.X_OK):
                parser.error(f"--swt-jdk lacks executable {executable}")
    if args.terminfo:
        tools.append("tic")
    if not args.offline:
        tools.append("curl")
    for command in tools:
        if not shutil.which(command):
            parser.error(f"missing build tool: {command}")
    if args.javafx_cache is None:
        go = subprocess.run(["go", "version"], capture_output=True, text=True, env={**os.environ, "GOTOOLCHAIN": "local"})
        if go.returncode or not go.stdout.startswith("go version go"):
            parser.error("Go compiler not found; put the Go toolchain bin directory first in PATH")
    for name in ("v86", "debs"):
        if not args.offline:
            (cache / name).mkdir(parents=True, exist_ok=True)
    try:
        fx_cache = None
        if args.javafx_cache is not None:
            fx_cache = args.javafx_cache.resolve()
            verify_javafx_cache(fx_cache)
        swt_cache = verify_swt_cache(args.swt_cache.resolve()) if args.swt_cache is not None else None
        prepare_v86(cache / "v86", args.offline)
        prepare_debs(cache / "debs", args.offline)
        with tempfile.TemporaryDirectory(prefix=".apkc-build-", dir=dist.parent) as work:
            root = Path(work)
            kernel, bridge, artifacts = (root / name for name in ("vmlinuz", "bridge.jar", "guest"))
            def run(tool, *parameters):
                subprocess.run([sys.executable, tool, *parameters], check=True, env={
                    **os.environ, "GOTOOLCHAIN": "local", "GOPROXY": "off", "GOSUMDB": "off",
                })
            run(DESKTOP / "extract-tinycore-kernel.py", cache / "v86/TinyCore-11.0.iso", kernel)
            run(DESKTOP / "compile-bridge.py", bridge)
            profile = (["--local-javafx-packages", fx_cache] if fx_cache is not None
                       else ["--legacy-java-views"] if swt_cache is not None
                       else ["--local-x11-wide", *(["--local-mixed-c1"] if args.c1 else []),
                             *(["--local-tty-terminfo"] if args.terminfo else []),
                             *(["--local-jar-v2"] if args.jar_intake_v2 else [])])
            run(DESKTOP / "stage.py", "--offline", "--local-jar-loader",
                *profile, cache / "debs", bridge, artifacts)
            if swt_cache is not None:
                # Use only the compiled fixture and the verified overlay,
                # never the source ZIP/JAR as input to the browser chooser.
                overlay = root / "swt"
                base = artifacts / "desktop.ext2"
                base_pin = sha(base)
                run(SWT / "gtk3-dialog/prepare-local.py", *swt_cache, base, args.swt_jdk,
                    overlay, "--base-sha256", base_pin)
                if sha(base) != base_pin:
                    raise RuntimeError("SWT: el disco base cambió durante la preparación")
                shutil.copyfile(artifacts / "boot.gz", overlay / "boot.gz")
                base.unlink()  # Owned temporary image; avoid a third full disk copy.
                artifacts = overlay
            subprocess.run(["sh", LAB / "preparar-java-desktop-ui.sh", root / "dist"], check=True)
            run(LAB / "preparar-java-desktop.py", root / "dist", cache / "v86", kernel, artifacts)
            if swt_cache is not None:
                (artifacts / SWT_PROBE).rename(root / "dist" / SWT_PROBE)
                disk_pin = sha(root / "dist" / "java-desktop" / "guest-disk")
                (root / "dist" / SWT_PROFILE).write_text(disk_pin + "\n", encoding="ascii")
            run(LAB / "verify-java-desktop-dist.py", root / "dist",
                *(["--expect-jar-intake-v2"] if args.jar_intake_v2 else []),
                *(["--expect-swt-gtk3"] if swt_cache is not None else []))
            (root / "dist").rename(dist)
    except (KeyError, OSError, RuntimeError, subprocess.CalledProcessError, tarfile.TarError) as error:
        parser.exit(1, f"No se pudo preparar APKC Java: {error}\n")
    print(f'Distribución local preparada: {dist}', flush=True)
    if args.swt_cache is not None:
        print(f'Fixture SWT para el selector local: {dist / SWT_PROBE}', flush=True)
    if args.serve:
        serve()


if __name__ == "__main__":
    main()
