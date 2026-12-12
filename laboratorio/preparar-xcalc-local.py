#!/usr/bin/env python3
"""Prepare the XCalc desktop from local, hash-pinned resources without APKC Web."""
import argparse
import os
import shlex
from pathlib import Path
import subprocess
import sys
import tempfile

LAB = Path(__file__).resolve().parent
DESKTOP = LAB / "openjdk-desktop/debian-i386"


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("output", type=Path, help="new directory outside the repository")
    parser.add_argument("--debs", required=True, type=Path, help="existing Debian i386 guest cache")
    parser.add_argument("--xcalc-deb", required=True, type=Path, help="official x11-apps_7.7+9_i386.deb")
    parser.add_argument("--v86", required=True, type=Path, help="directory containing the four pinned v86 assets")
    kernel = parser.add_mutually_exclusive_group(required=True)
    kernel.add_argument("--kernel", type=Path, help="already extracted pinned TinyCore kernel")
    kernel.add_argument("--tinycore-iso", type=Path, help="local pinned TinyCore 11.0 ISO")
    parser.add_argument("--mke2fs", default="mke2fs")
    parser.add_argument("--serve", action="store_true", help="start the isolated local server after preparation")
    parser.add_argument("--port", type=int, default=8765)
    args = parser.parse_args()
    # Do not overwrite previous distributions or place bulky artifacts among source.
    target = args.output.absolute()
    if os.path.lexists(target) or target.resolve().is_relative_to(LAB.parent):
        parser.error("elige un directorio nuevo, fuera del repositorio")
    if not target.parent.is_dir():
        parser.error("el directorio padre de la salida debe existir")
    for path in (args.debs, args.v86):
        if not path.is_dir():
            parser.error(f"no existe el directorio local {path}")
    for path in (args.xcalc_deb, args.kernel or args.tinycore_iso):
        if not path.is_file():
            parser.error(f"no existe el archivo local {path}")
    if not 0 <= args.port <= 65535:
        parser.error("puerto inválido")

    def python(script, *values):
        subprocess.run([sys.executable, str(script), *map(str, values)], check=True)

    with tempfile.TemporaryDirectory(prefix=".apkc-xcalc-build-", dir=target.parent) as work:
        work = Path(work)
        vmlinuz = args.kernel
        if args.tinycore_iso:
            vmlinuz = work / "vmlinuz"
            python(DESKTOP / "extract-tinycore-kernel.py", args.tinycore_iso, vmlinuz)
        bridge, guest, dist = work / "bridge.jar", work / "guest", work / "dist"
        python(DESKTOP / "compile-bridge.py", bridge)
        python(DESKTOP / "stage.py", "--offline", "--local-jar-loader", "--local-x11-xcalc",
               args.xcalc_deb, "--mke2fs", args.mke2fs, args.debs, bridge, guest)
        subprocess.run(["sh", LAB / "preparar-java-desktop-ui.sh", dist], check=True)
        python(LAB / "preparar-java-desktop.py", dist, args.v86, vmlinuz, guest)
        (dist / "index.html").write_text(
            '<!doctype html><html lang="es"><meta charset="utf-8"><meta name="viewport" '
            'content="width=device-width, initial-scale=1"><title>Java de escritorio · APKC</title>'
            '<main><h1>Java de escritorio</h1>'
            '<p><a href="./java-desktop/">Volver al escritorio local</a></p></main></html>\n',
            encoding="utf-8")
        # Refuse even a newly created destination rather than replacing data.
        target.mkdir()
        try:
            dist.rename(target)
        except OSError:
            target.rmdir()
            raise
    if args.serve:
        os.execv(sys.executable, [sys.executable, str(LAB / "servir.py"), str(target),
                                 "--java-desktop-only", "--port", str(args.port)])
    print("XCalc listo. Sirve con: python3 laboratorio/servir.py --java-desktop-only " + shlex.quote(str(target)))


if __name__ == "__main__":
    main()
