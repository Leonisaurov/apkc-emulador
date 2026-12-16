#!/usr/bin/env python3
"""Read-only, fixed-file overlay for a private trace fixture; no image copy."""
import hashlib, io, re, subprocess, zipfile

PATHS = ("/init", "/opt/swing-frame.jar")
BLOCK = 4096

def debugfs(cmd, disk, executable):
    proc = subprocess.run([executable, "-R", cmd, str(disk)], check=True, capture_output=True)
    return proc.stdout

def replacement_init(original):
    anchor = b'-Djava.awt.headless=false  -jar /opt/swing-frame.jar'
    assert original.count(anchor) == 1
    text = original.replace(anchor, b'-Djava.awt.headless=false -Dapkc.fixture.pointerTrace=true -jar /opt/swing-frame.jar')
    # Remove only full shell comment lines (but never the shebang).
    lines = text.splitlines(keepends=True)
    while sum(map(len, lines)) > len(original):
        row = next(i for i in range(1, len(lines)) if lines[i].lstrip().startswith(b'#'))
        del lines[row]
    updated = b''.join(lines)
    return updated + b'\n' * (len(original) - len(updated))

def replacement_bridge(original, compiled):
    opt = io.BytesIO()
    with zipfile.ZipFile(io.BytesIO(original)) as old, zipfile.ZipFile(compiled) as new:
        names = set(old.namelist())
        updated = {n for n in new.namelist() if n.startswith("SwingGuestSerialDisplay") and n.endswith(".class")}
        assert updated - names == {"SwingGuestSerialDisplay$ClickTrace.class"}
        assert {n for n in names if n.startswith("SwingGuestSerialDisplay")} <= updated
        with zipfile.ZipFile(opt, "w", zipfile.ZIP_DEFLATED, compresslevel=9) as dest:
            for n in sorted(names | updated):
                value = new.read(n) if n in updated else old.read(n)
                dest.writestr(zipfile.ZipInfo(n, (2026, 1, 1, 0, 0, 0)), value,
                              compress_type=zipfile.ZIP_DEFLATED)
            side = opt.tell()
    extra = len(original) - len(opt.getvalue())
    assert side > 0 and 0 <= extra <= 65535
    with zipfile.ZipFile(opt, "a") as dest:
        dest.comment = b" " * extra
    final = opt.getvalue()
    assert len(final) == len(original)
    with zipfile.ZipFile(io.BytesIO(final)) as materialized:
        for n in names:
            with zipfile.ZipFile(io.BytesIO(original)) as source:
                if n not in updated:
                    assert source.read(n) == materialized.read(n), n
        assert materialized.testzip() is None
    return final

class Overlay:
    def __init__(self, disk, compiled, executable, original_sha):
        self.disk = disk
        self.size = disk.stat().st_size
        self.patches = []
        with disk.open("rb") as handle:
            assert hashlib.file_digest(handle, "sha256").hexdigest() == original_sha
        assert re.search(rb"Block size:\s+4096\s", debugfs("stats", disk, executable))
        with disk.open("rb") as handle:
            for path in PATHS:
                raw = debugfs(f"cat {path}", disk, executable)
                ids = debugfs(f"blocks {path}", disk, executable).split()
                assert ids and all(x.isdigit() for x in ids)
                assert len(ids) == (len(raw) + BLOCK - 1) // BLOCK <= 16
                replacement = replacement_init(raw) if path == "/init" else replacement_bridge(raw, compiled)
                assert len(replacement) == len(raw)
                for i, block in enumerate(map(int, ids)):
                    offset = block * BLOCK
                    a = raw[i*BLOCK:(i+1)*BLOCK]
                    b = replacement[i*BLOCK:(i+1)*BLOCK]
                    assert 0 < offset < self.size - BLOCK
                    handle.seek(offset)
                    assert handle.read(len(a)) == a
                    self.patches.append((offset, b))
        self.patches.sort()
        assert all(a + len(v) <= b for (a, v), (b, _) in zip(self.patches, self.patches[1:]))
        assert sum(len(v) for _, v in self.patches) <= 65536

    def read(self, handle, start, size):
        handle.seek(start)
        end = start + size
        data = bytearray(handle.read(size))
        assert len(data) == size
        for offset, replacement in self.patches:
            a, b = max(start, offset), min(end, offset + len(replacement))
            if a < b:
                data[a-start:b-start] = replacement[a-offset:b-offset]
        return data

    def digest(self):
        h = hashlib.sha256()
        with self.disk.open("rb") as file:
            for i in range(0, self.size, 1024 * 1024):
                h.update(self.read(file, i, min(1024 * 1024, self.size-i)))
        return h.hexdigest()
