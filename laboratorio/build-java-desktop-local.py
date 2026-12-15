#!/usr/bin/env python3
"""Build a local mixed Java desktop distribution from verified public inputs."""
import argparse
from concurrent.futures import ThreadPoolExecutor
import hashlib
import json
import os
import shutil
from pathlib import Path
import subprocess
import sys
import tarfile
import tempfile
from urllib.parse import urlparse

from desktop_pins import TINYCORE_ISO, V86

LAB = Path(__file__).resolve().parent
DESKTOP = LAB / "openjdk-desktop/debian-i386"
NPM = "https://registry.npmjs.org/v86/-/v86-0.5.494.tgz"
BIOS = "https://raw.githubusercontent.com/copy/v86/3d290f2fcdde31e41a70374fc87fc6ba19bc6849/bios/"
ISO = "https://i.copy.sh/TinyCore-11.0.iso"


def valid(path, digest, size=None):
    if not path.is_file() or path.is_symlink() or size is not None and path.stat().st_size != size:
        return False
    with path.open("rb") as stream:
        return hashlib.file_digest(stream, "sha256").hexdigest() == digest


def curl(url, destination, limit):
    # Do not follow redirects or use an unreviewed replacement mirror.
    subprocess.run(["curl", "--disable", "--fail", "--silent", "--show-error",
                    "--proto", "=https", "--tlsv1.2", "--max-time", "120", "--retry", "2",
                    "--max-filesize", str(limit), "--output", destination, url], check=True)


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
            fetch(cache / name, url, row["SHA256"], row["Size"])
    with ThreadPoolExecutor(max_workers=4) as workers:
        for _ in workers.map(prepare, rows):
            pass


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("dist", type=Path, help="new output directory, must not exist")
    parser.add_argument("--cache", type=Path, required=True, help="contains v86/ and debs/")
    parser.add_argument("--offline", action="store_true", help="use only cached exact inputs")
    args = parser.parse_args()
    dist, cache = args.dist.absolute(), args.cache.resolve()
    if dist.exists() or dist.is_symlink() or not dist.parent.is_dir():
        parser.error("dist must not exist and its parent directory must exist")
    for command in ("java", "go", "dpkg-deb", "mke2fs", *(() if args.offline else ("curl",))):
        if not shutil.which(command):
            parser.error(f"missing build tool: {command}")
    go = subprocess.run(["go", "version"], capture_output=True, text=True, env={**os.environ, "GOTOOLCHAIN": "local"})
    if go.returncode or not go.stdout.startswith("go version go"):
        parser.error("Go compiler not found; put the Go toolchain bin directory first in PATH")
    for name in ("v86", "debs"):
        if not args.offline:
            (cache / name).mkdir(parents=True, exist_ok=True)
    try:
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
            run(DESKTOP / "stage.py", "--offline", "--local-jar-loader", "--local-x11-wide",
                cache / "debs", bridge, artifacts)
            subprocess.run(["sh", LAB / "preparar-java-desktop-ui.sh", root / "dist"], check=True)
            run(LAB / "preparar-java-desktop.py", root / "dist", cache / "v86", kernel, artifacts)
            run(LAB / "verify-java-desktop-dist.py", root / "dist")
            (root / "dist").rename(dist)
    except (KeyError, OSError, RuntimeError, subprocess.CalledProcessError, tarfile.TarError) as error:
        parser.exit(1, f"No se pudo preparar APKC Java: {error}\n")
    print(f'Distribución local preparada: {dist}')


if __name__ == "__main__":
    main()
