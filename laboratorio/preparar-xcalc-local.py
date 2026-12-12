#!/usr/bin/env python3
"""Prepare the XCalc desktop from local, hash-pinned resources without APKC Web."""
import argparse
import hashlib
import json
import os
import shlex
from pathlib import Path
import subprocess
import sys
import tempfile

from desktop_pins import KERNEL, TINYCORE_ISO, V86, XCALC_DEB_SHA256, XCALC_DEB_SIZE

LAB = Path(__file__).resolve().parent
DESKTOP = LAB / "openjdk-desktop/debian-i386"


def check_local_inputs(args):
    """Collect all missing/changed inputs without invoking the toolchain."""
    rows = json.loads((DESKTOP / "packages.lock.json").read_text(encoding="utf-8"))
    inputs = [(args.debs / f'{r["Package"]}.deb', r["SHA256"], r["Size"], r["URL"])
              for r in rows]
    inputs += [(args.v86 / name, digest, None, None) for name, digest in V86.items()]
    inputs += [(args.xcalc_deb, XCALC_DEB_SHA256, XCALC_DEB_SIZE,
                "https://deb.debian.org/debian/pool/main/x/x11-apps/x11-apps_7.7+9_i386.deb")]
    inputs += [(args.kernel, KERNEL, None, None)] if args.kernel else [
               (args.tinycore_iso, TINYCORE_ISO, None, None)]
    problems = []
    for path, expected, size, origin in inputs:
        try:
            if not path.is_file():
                reason = "falta o no es un archivo"
            else:
                actual_size = path.stat().st_size
                if (size is not None and actual_size != size) or not 0 < actual_size <= 512 * 1024 * 1024:
                    reason = f"tamaño incorrecto ({actual_size})"
                else:
                    with path.open("rb") as file:
                        actual = hashlib.file_digest(file, "sha256").hexdigest()
                    if actual == expected:
                        continue
                    reason = "SHA-256 no coincide"
        except OSError as error:
            reason = f"no se pudo leer ({error.strerror or error})"
        details = f"{path}: {reason}. SHA-256 esperado: {expected}"
        problems.append(details + (f"\n  Fuente registrada: {origin}" if origin else ""))
    return len(inputs), problems


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("output", nargs="?", type=Path, help="new directory outside the repository")
    parser.add_argument("--check", action="store_true", help="verify all local inputs, without building or serving")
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
    if args.check and (args.output is not None or args.serve):
        parser.error("usa --check sin destino ni --serve")
    if not args.check:
        if args.output is None:
            parser.error("indica un directorio de salida o usa --check")
        # Do not overwrite previous distributions or place bulky artifacts among source.
        target = args.output.absolute()
        if os.path.lexists(target) or target.resolve().is_relative_to(LAB.parent):
            parser.error("elige un directorio nuevo, fuera del repositorio")
        if not target.parent.is_dir():
            parser.error("el directorio padre de la salida debe existir")
        if not 0 <= args.port <= 65535:
            parser.error("puerto inválido")
    count, problems = check_local_inputs(args)
    if problems:
        print(f"XCalc: {len(problems)} de {count} recursos pendientes; no se inició la construcción.",
              file=sys.stderr)
        print("\n".join(problems), file=sys.stderr)
        raise SystemExit(2)
    print(f"XCalc: {count} recursos locales verificados.", flush=True)
    if args.check:
        return

    with tempfile.TemporaryDirectory(prefix=".apkc-xcalc-build-", dir=target.parent) as work:
        work = Path(work)
        # Keep extraction of the i386 root out of an unrelated, often small /tmp.
        env = dict(os.environ, TMPDIR=str(work))

        def python(script, *values):
            subprocess.run([sys.executable, str(script), *map(str, values)], check=True, env=env)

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
