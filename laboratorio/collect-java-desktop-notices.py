#!/usr/bin/env python3
"""Preserve and verify Debian notices next to an exact standard Java desktop guest."""
import argparse
import hashlib
import json
from pathlib import Path, PurePosixPath
import posixpath
import re
import subprocess
import tarfile
import tempfile
from urllib.parse import quote

from desktop_pins import KERNEL, V86

LOCK = Path(__file__).parent / "openjdk-desktop/debian-i386/packages.lock.json"
DESTINATION = "java-desktop-notices"
NOTICE_SIZE_MAX = 2 << 20
NOTICE_TOTAL_MAX = 32 << 20
NOTICE_FILE = re.compile(r"(?i)(?:copyright|copying|licenses?|notices?)(?:[._-][a-z0-9._-]+)?")
PACKAGE = re.compile(r"[a-z0-9][a-z0-9.+-]*")
VERSION = re.compile(r"[A-Za-z0-9.+:~_-]+")
COMMON = re.compile(rb"/usr/share/common-licenses/([a-zA-Z0-9.+_-]+)")
STANDARD_MARKERS = ("mixed-x11-profile.sha256", "terminal-profile.sha256")
NONSTANDARD_MARKERS = (
    "native-profile.sha256", "xcalc-profile.sha256", "javafx-profile.sha256",
    "jar-intake-v2.sha256", "mixed-x11-c1-profile.sha256",
)


def digest(path, max_bytes):
    if path.is_symlink() or not path.is_file() or not 0 < path.stat().st_size <= max_bytes:
        raise ValueError(f"archivo ausente o inválido: {path.name}")
    with path.open("rb") as stream:
        return hashlib.file_digest(stream, "sha256").hexdigest()


def checked_guest(dist):
    base = dist / "java-desktop"
    if dist.is_symlink() or base.is_symlink() or not base.is_dir():
        raise ValueError("se necesita una distribución mixta estándar, sin enlaces simbólicos")
    if any((base / n).exists() or (base / n).is_symlink() for n in NONSTANDARD_MARKERS) or any(
        (dist / n).exists() or (dist / n).is_symlink() for n in ("swt-probe.jar", "swt-gtk3-profile.sha256")
    ):
        raise ValueError("solo se admite el perfil mixto estándar")
    pins = {}
    for name in ("guest-disk", "guest-initrd", "guest-kernel", *V86):
        sha = digest(base / name, 512 << 20)
        expected = {"guest-kernel": KERNEL, **V86}.get(name)
        if expected and sha != expected:
            raise ValueError(f"binario no coincide con su pin: {name}")
        pins[name] = {"sha256": sha, "size": (base / name).stat().st_size}
    expected_marker = (pins["guest-disk"]["sha256"] + "\n").encode("ascii")
    for name in STANDARD_MARKERS:
        marker = base / name
        if (marker.is_symlink() or not marker.is_file() or marker.stat().st_size != len(expected_marker)
                or marker.read_bytes() != expected_marker):
            raise ValueError(f"el perfil no corresponde al disco: {name}")
    return pins


def debian_control(package, row):
    raw = subprocess.check_output(
        ["dpkg-deb", "--field", str(package), "Package", "Version", "Architecture", "Source"],
        text=True, encoding="utf-8", timeout=15,
    )
    fields = dict(line.split(": ", 1) for line in raw.splitlines())
    for key in ("Package", "Version", "Architecture"):
        if fields.get(key) != row[key]:
            raise ValueError(f"el control de {package.name} no coincide: {key}")
    source = re.fullmatch(r"([a-z0-9][a-z0-9.+-]*)(?: \(([A-Za-z0-9.+:~_-]+)\))?",
                          fields.get("Source", row["Package"]))
    if not source:
        raise ValueError(f"identidad de fuente inválida: {package.name}")
    if not source.group(2) and re.search(r"\+b[0-9]+$", row["Version"]):
        raise ValueError(f"falta la versión de fuente para una reconstrucción binaria: {package.name}")
    name, version = source.group(1), source.group(2) or row["Version"]
    return {"name": name, "version": version,
            "reference": f"https://snapshot.debian.org/package/{quote(name)}/{quote(version, safe='')}/",
            "sourceArchiveVerified": False}


def canonical(name):
    pos = PurePosixPath(name)
    if name.startswith("/") or ".." in pos.parts or "\\" in name:
        raise ValueError(f"ruta de archivo inválida: {name!r}")
    return pos.as_posix()


def is_notice(name):
    return (
        (name.startswith(("usr/share/doc/", "usr/lib/jvm/")) and NOTICE_FILE.fullmatch(posixpath.basename(name)))
        or (name.startswith("usr/lib/jvm/") and "/legal/" in name)
        or name.startswith("usr/share/common-licenses/")
    )


def inspect_package(path, package, index, owned, total):
    # Read only metadata and explicitly selected documentation. Never extract
    # files/symlinks onto the machine or execute any maintainer scripts.
    with subprocess.Popen(["dpkg-deb", "--fsys-tarfile", str(path)], stdout=subprocess.PIPE) as process:
        try:
            with tarfile.open(fileobj=process.stdout, mode="r|") as archive:
                for entry in archive:
                    name = canonical(entry.name)
                    doc = name.startswith(("usr/share/doc/", "usr/lib/jvm/", "usr/share/common-licenses/"))
                    if not doc:
                        continue
                    if (entry.issym() or entry.islnk()) and (
                        is_notice(name) or name.count("/") == 3 and name.startswith("usr/share/doc/")
                    ):
                        target = entry.linkname if entry.islnk() or entry.linkname.startswith("/") else (
                            posixpath.join(posixpath.dirname(name), entry.linkname)
                        )
                        target = posixpath.normpath(target.lstrip("/"))
                        target = canonical(target)
                        value = ("link", target, package)
                    elif entry.isfile() and is_notice(name):
                        if not 0 < entry.size <= NOTICE_SIZE_MAX or total + entry.size > NOTICE_TOTAL_MAX:
                            raise ValueError(f"aviso fuera de límite: {name}")
                        with archive.extractfile(entry) as stream:
                            data = stream.read(NOTICE_SIZE_MAX + 1)
                        if len(data) != entry.size:
                            raise ValueError(f"aviso truncado: {name}")
                        total += len(data)
                        value = ("file", data, package)
                    else:
                        continue
                    previous = index.get(name)
                    if previous and value[:2] != previous[:2]:
                        raise ValueError(f"aviso ambiguo entre paquetes: {name}")
                    if not previous:
                        index[name] = value
                    if is_notice(name):
                        owned.append(name)
            if process.wait(timeout=15):
                raise ValueError(f"no pudo leerse el archivo Debian: {path.name}")
        except BaseException:
            if process.poll() is None:
                process.kill()
            raise
    return total


def resolve(name, index):
    seen = set()
    while name not in seen and len(seen) < 20:
        seen.add(name)
        if name in index:
            kind, value, package = index[name]
            if kind == "file":
                return name, value, package
            name = value
            continue
        parts = name.split("/")
        for count in range(len(parts) - 1, 0, -1):
            prefix = "/".join(parts[:count])
            parent = index.get(prefix)
            if parent and parent[0] == "link":
                name = parent[1] + "/" + "/".join(parts[count:])
                break
        else:
            break
    raise ValueError(f"no se pudo resolver el aviso en los archivos fijados: {name}")


def notice_files(cache, dist):
    artifacts = checked_guest(dist)
    raw = LOCK.read_bytes()
    rows = json.loads(raw)
    index, entries, output, external = {}, {}, {}, set()
    total = 0
    for row in sorted(rows, key=lambda r: r["Package"]):
        p = row["Package"]
        if not PACKAGE.fullmatch(p) or p in entries or not VERSION.fullmatch(row["Version"]):
            raise ValueError(f"paquete no válido o repetido: {p}")
        path = cache / (p + ".deb")
        if digest(path, 128 << 20) != row["SHA256"] or path.stat().st_size != row["Size"]:
            raise ValueError(f"pin Debian incorrecto: {path.name}")
        seen = []
        total = inspect_package(path, p, index, seen, total)
        entries[p] = (row, debian_control(path, row), seen)
    packages = []
    for p, (row, source, seen) in entries.items():
        required = f"usr/share/doc/{p}/copyright"
        notices = []
        for requested in sorted(set(seen) | {required}):
            resolved, data, supplier = resolve(requested, index)
            sha = hashlib.sha256(data).hexdigest()
            extension = "gz" if data.startswith(b"\x1f\x8b") else "txt"
            filename = f"texts/{sha}.{extension}"
            output[filename] = data
            external.update(m.decode("ascii").rstrip(".") for m in COMMON.findall(data))
            notices.append({"path": requested, "archivePath": resolved, "archivePackage": supplier,
                            "sha256": sha, "file": filename})
        packages.append({"package": p, "version": row["Version"], "architecture": row["Architecture"],
                         "archive": {"url": row["URL"], "sha256": row["SHA256"], "size": row["Size"]},
                         "source": source, "notices": notices})
    missing = sorted(name for name in external if f"usr/share/common-licenses/{name}" not in index)
    inventory = {"schema": 1, "scope": "locked Debian archives used by the standard mixed guest recipe",
                 "redistributionApproved": False, "debianLockSha256": hashlib.sha256(raw).hexdigest(),
                 "stagedRuntime": artifacts, "packages": packages, "externalCommonLicenses": missing}
    output["inventory.json"] = (json.dumps(inventory, indent=2, sort_keys=True) + "\n").encode("utf-8")
    return output, len(packages), len(missing)


def write_or_verify(base, files, verify):
    if verify:
        expected = set(files) | {"texts"}
        if base.is_symlink() or not base.is_dir() or any(p.is_symlink() for p in base.rglob("*")):
            raise ValueError("el directorio de avisos falta o contiene enlaces")
        if {p.relative_to(base).as_posix() for p in base.rglob("*")} != expected:
            raise ValueError("la lista de avisos no corresponde al inventario")
        for name, data in files.items():
            p = base / name
            if not p.is_file() or p.stat().st_size != len(data) or p.read_bytes() != data:
                raise ValueError(f"aviso alterado: {name}")
    else:
        if base.exists() or base.is_symlink():
            raise ValueError("los avisos ya existen; usa --verify")
        with tempfile.TemporaryDirectory(prefix=".debian-notices-", dir=base.parent) as work:
            stage = Path(work) / DESTINATION
            (stage / "texts").mkdir(parents=True)
            for name, data in sorted(files.items()):
                (stage / name).write_bytes(data)
            stage.rename(base)


def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("debs", type=Path, help="offline directory with the pinned Debian packages")
    p.add_argument("dist", type=Path, help="prepared standard mixed Java desktop distribution")
    p.add_argument("--verify", action="store_true", help="compare against the exact offline inputs")
    args = p.parse_args()
    try:
        files, packages, unresolved = notice_files(args.debs, args.dist)
        write_or_verify(args.dist / DESTINATION, files, args.verify)
    except (KeyError, OSError, ValueError, subprocess.SubprocessError, tarfile.TarError) as exc:
        p.error(str(exc))
    print(f"Debian: {packages} paquetes, {len(files)-1} textos exactos, {unresolved} licencias comunes externas. "
          "No certifica redistribución.")


if __name__ == "__main__":
    main()
