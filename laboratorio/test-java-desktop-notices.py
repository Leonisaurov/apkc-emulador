#!/usr/bin/env python3
"""Offline witnesses for exact notice bytes, source epochs, aliasing and fail-closed staging."""
import hashlib
import importlib.util
import json
from pathlib import Path
import subprocess
import tempfile

module_file = Path(__file__).parent / "collect-java-desktop-notices.py"
spec = importlib.util.spec_from_file_location("desktop_notices", module_file)
collector = importlib.util.module_from_spec(spec)
spec.loader.exec_module(collector)


def sha(data):
    return hashlib.sha256(data).hexdigest()


def rejects(action, text):
    try:
        action()
    except ValueError as error:
        assert text in str(error), error
    else:
        raise AssertionError(f"unexpected success; expected {text}")


with tempfile.TemporaryDirectory() as temp:
    work = Path(temp)
    dist = work / "dist"
    debs = work / "cache"
    desktop = dist / "java-desktop"
    desktop.mkdir(parents=True)
    debs.mkdir()
    initial = {"guest-kernel": b"kernel", "guest-disk": bytes(1024), "guest-initrd": b"boot",
               **{name: name.encode("ascii") for name in collector.V86}}
    for name, data in initial.items():
        (desktop / name).write_bytes(data)
    for name in collector.STANDARD_MARKERS:
        (desktop / name).write_bytes(sha(initial["guest-disk"]).encode("ascii") + b"\n")

    # Override trusted pins only in the isolated unit, not in the real CLI.
    collector.LOCK = work / "packages.lock.json"
    collector.V86 = {name: sha(initial[name]) for name in collector.V86}
    collector.KERNEL = sha(initial["guest-kernel"])
    text = b"Fixture \xc2\xa9\nReview /usr/share/common-licenses/GPL-2.\n"

    def archive(package, version, copyright, alias=None):
        source = work / package
        (source / "DEBIAN").mkdir(parents=True)
        (source / "DEBIAN/control").write_text(
            f"Package: {package}\nVersion: {version}\nArchitecture: all\n"
            "Maintainer: APKC <fixture@example.invalid>\nDescription: source-only QA\n"
            "Source: notices-src (1:1.0-2)\n", encoding="ascii")
        doc = source / "usr/share/doc"
        doc.mkdir(parents=True)
        if alias:
            (doc / package).symlink_to(alias)
        else:
            (doc / package).mkdir()
            (doc / package / "copyright").write_bytes(copyright)
        target = debs / (package + ".deb")
        subprocess.run(["dpkg-deb", "--root-owner-group", "--build", str(source), str(target)],
                       check=True, stdout=subprocess.DEVNULL, timeout=15)
        return {"Package": package, "Version": version, "Architecture": "all",
                "Size": target.stat().st_size, "SHA256": sha(target.read_bytes()),
                "URL": f"https://deb.debian.org/debian/pool/main/f/fixture/{package}.deb"}

    first = archive("sample", "1:1.0-2+b1", text)
    second = archive("sample-extra", "1:1.0-2+b1", b"", alias="sample")
    collector.LOCK.write_text(json.dumps([second, first]), encoding="ascii")
    bundle, count, missing = collector.notice_files(debs, dist)
    assert count == 2 and missing == 1 and len(bundle) == 2
    inventory = json.loads(bundle["inventory.json"])
    assert inventory["redistributionApproved"] is False
    assert inventory["externalCommonLicenses"] == ["GPL-2"]
    owner, alias = inventory["packages"]
    assert alias["notices"][0]["archivePackage"] == owner["package"] == "sample"
    assert alias["notices"][0]["archivePath"] == "usr/share/doc/sample/copyright"
    assert bundle[alias["notices"][0]["file"]] == text
    assert alias["source"]["version"] == "1:1.0-2" and not alias["source"]["sourceArchiveVerified"]
    staged = dist / collector.DESTINATION
    collector.write_or_verify(staged, bundle, verify=False)
    collector.write_or_verify(staged, collector.notice_files(debs, dist)[0], verify=True)
    assert all((desktop / name).read_bytes() == data for name, data in initial.items())

    original = staged / alias["notices"][0]["file"]
    original.write_bytes(text.replace(b"Fixture", b"Changed"))
    rejects(lambda: collector.write_or_verify(staged, bundle, verify=True), "aviso alterado")
    rejects(lambda: collector.write_or_verify(staged, bundle, verify=False), "ya existen")
    (debs / "sample.deb").unlink()
    rejects(lambda: collector.notice_files(debs, dist), "archivo ausente")
    collector.LOCK.write_text(json.dumps([second]), encoding="ascii")
    rejects(lambda: collector.notice_files(debs, dist), "no se pudo resolver el aviso")
    (desktop / collector.STANDARD_MARKERS[0]).write_text("0" * 64 + "\n", encoding="ascii")
    rejects(lambda: collector.notice_files(debs, dist), "el perfil no corresponde al disco")
    rejects(lambda: collector.canonical("../escape"), "ruta de archivo inválida")
    rejects(lambda: collector.resolve("a", {"a": ("link", "b", "pkg"), "b": ("link", "a", "pkg")}),
            "no se pudo resolver el aviso")

print("APKC_DEBIAN_NOTICE_ALIAS_BYTES_PROVENANCE_FAIL_CLOSED_OK")
