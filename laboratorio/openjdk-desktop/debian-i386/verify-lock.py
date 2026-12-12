"""Verify the frozen i386 archive lock against the original, signed Debian metadata."""
from datetime import datetime, timezone
from email.utils import parsedate_to_datetime
import hashlib
import json
import lzma
from pathlib import Path
import subprocess
import sys
import tempfile

HERE = Path(__file__).resolve().parent
SNAPSHOT_DATE = datetime(2026, 12, 12, 4, 26, tzinfo=timezone.utc)
REPOS = [
    ("bookworm", "bookworm", "debian", "B8B80B5B623EAB6AD8775C45B7C5D7D6350947F8"),
    ("security", "bookworm-security", "debian-security", "05AB90340C0C5E797F44A8C8254CF3B5AEC0A8F0"),
]

def paragraphs(body):
    for raw in body.split("\n\n"):
        yield dict(line.split(": ", 1) for line in raw.splitlines()
                   if line and not line[0].isspace() and ": " in line)

def read_index(directory, item):
    prefix, codename, pool, signer = item
    signed = directory / (prefix + ".InRelease")
    compressed = (directory / (prefix + ".Packages.xz")).read_bytes()
    with tempfile.TemporaryDirectory(prefix="debian-keyring-audit-") as home:
        p = subprocess.run([
            "gpg", "--batch", "--no-auto-key-retrieve", "--homedir", home,
            "--no-default-keyring", "--keyring", "/usr/share/keyrings/debian-archive-keyring.gpg",
            "--status-fd", "2", "--decrypt", str(signed),
        ], stdout=subprocess.PIPE, stderr=subprocess.PIPE, check=True)
    matches = [line.split() for line in p.stderr.decode().splitlines()
               if line.startswith("[GNUPG:] VALIDSIG ")]
    if not any(fields[-1] == signer for fields in matches):
        raise ValueError("unexpected signer for " + codename)
    release = p.stdout.decode()
    meta = next(paragraphs(release))
    if meta.get("Origin") != "Debian" or meta.get("Codename") != codename:
        raise ValueError("unexpected Debian Release record")
    if parsedate_to_datetime(meta["Date"]) > SNAPSHOT_DATE:
        raise ValueError("release newer than lock")
    if codename.endswith("-security") and parsedate_to_datetime(meta["Valid-Until"]) < SNAPSHOT_DATE:
        raise ValueError("expired security metadata at snapshot date")
    rows = release.split("\nSHA256:\n")[1].split("\nSHA512:")[0].splitlines()
    (expected, length, _), = [line.split() for line in rows
                             if line.endswith(" main/binary-i386/Packages.xz")]
    if hashlib.sha256(compressed).hexdigest() != expected or len(compressed) != int(length):
        raise ValueError("package index failed signed size/hash check")
    print("DEBIAN_I386_SIGNED_INDEX", codename, expected)
    for row in paragraphs(lzma.decompress(compressed).decode()):
        if row.get("Architecture") not in ("i386", "all"):
            continue
        yield dict(Package=row["Package"], Version=row["Version"], Architecture=row["Architecture"],
                   Size=int(row["Size"]), SHA256=row["SHA256"],
                   URL="https://deb.debian.org/" + pool + "/" + row["Filename"])

if len(sys.argv) != 2:
    sys.exit("usage: verify-lock.py saved-original-debian-metadata-dir")
lock = json.loads((HERE / "packages.lock.json").read_text())
if len({row["Package"] for row in lock}) != len(lock):
    sys.exit("duplicate package in lock")
records = {tuple(sorted(row.items())) for item in REPOS for row in read_index(Path(sys.argv[1]).resolve(), item)}
for row in lock:
    if tuple(sorted(row.items())) not in records:
        sys.exit("locked archive not present in a signed package index: " + row["Package"])
print("DEBIAN_I386_LOCK_AUTHENTICATED", len(lock))
