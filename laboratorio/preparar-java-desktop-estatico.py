#!/usr/bin/env python3
"""Freeze Java desktop readiness metadata for a static host. Never copy guest assets."""
import argparse
import hashlib
import json
from pathlib import Path

from desktop_pins import KERNEL, V86

MAX = 512 * (1 << 20)
OPTIONAL = {
    "terminal-argv-profile.sha256": ("ttyArgvVersion", ()),
    "x11-tall-profile.sha256": ("x11TallVersion", ()),
    "x11-wide-profile.sha256": ("x11WideVersion", ()),
    "mixed-x11-argv-profile.sha256": ("mixedX11ArgvVersion", ("ttyArgvVersion",)),
    "mixed-x11-wide-profile.sha256": ("mixedX11WideVersion", ("x11WideVersion",)),
}
REQUIRED = {
    "terminal-profile.sha256": "ttyVersion",
    "mixed-x11-profile.sha256": "mixedX11Version",
}
UI = {
    "index.html", "local-jar-view.js", "local-jar-iso.js", "local-jar.css",
    "desktop-session.js", "desktop-panel.js", "gamepad-input.js", "terminal",
}
GUEST = {"kernel": "guest-kernel", "boot": "guest-initrd", "disk": "guest-disk"}


def checked(path, min_size=1, max_size=MAX):
    if path.is_symlink() or not path.is_file() or not min_size <= path.stat().st_size <= max_size:
        raise ValueError(f"Recurso inválido: {path.name}")
    return path.stat().st_size


def hash_file(path):
    with path.open("rb") as stream:
        return hashlib.file_digest(stream, "sha256").hexdigest()


def build_manifest(base):
    allowed = UI | set(GUEST.values()) | V86.keys() | REQUIRED.keys() | OPTIONAL.keys() | {"sizes.json"}
    if base.is_symlink() or not base.is_dir():
        raise ValueError("Se requiere una carpeta java-desktop real.")
    residue = sorted(p.name for p in base.iterdir() if p.name not in allowed or p.is_symlink())
    if residue:
        raise ValueError("Archivos o perfiles ajenos a la distribución mixta estándar: " + ", ".join(residue))
    if not all((base / file).is_file() for file in UI - {"terminal"}) or not (base / "terminal").is_dir():
        raise ValueError("Falta la interfaz estándar de Java de escritorio.")
    info = {key: checked(base / name, 512 if key == "disk" else 1) for key, name in GUEST.items()}
    for name, pin in {**V86, "guest-kernel": KERNEL}.items():
        checked(base / name)
        if pin != hash_file(base / name):
            raise ValueError(f"SHA-256 inesperado: {name}")
    expected = (hash_file(base / "guest-disk") + "\n").encode("ascii")
    for name, capability in REQUIRED.items():
        p = base / name
        checked(p, 65, 65)
        if p.read_bytes() != expected:
            raise ValueError(f"El perfil no corresponde al disco: {name}")
        info[capability] = 1
    for name, (capability, dependencies) in OPTIONAL.items():
        p = base / name
        if not p.exists():
            continue
        checked(p, 65, 65)
        if p.read_bytes() != expected or not all(d in info for d in dependencies):
            raise ValueError(f"El perfil opcional no corresponde al disco: {name}")
        info[capability] = 1
    return info


def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("dist", type=Path, help="existing, prepared mixed desktop distribution")
    args = p.parse_args()
    base = args.dist / "java-desktop"
    try:
        content = json.dumps(build_manifest(base), sort_keys=True).encode("ascii") + b"\n"
        destination = base / "sizes.json"
        if destination.exists():
            checked(destination, 1, 4096)
            if destination.read_bytes() != content:
                raise ValueError("sizes.json no coincide; usa una distribución nueva.")
        else:
            with destination.open("xb") as stream:
                stream.write(content)
    except (OSError, ValueError) as exc:
        p.error(str(exc))
    print(f"Metadatos estáticos listos: {destination}. No se copió ni publicó ningún binario.")


if __name__ == "__main__":
    main()
