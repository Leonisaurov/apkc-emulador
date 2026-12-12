"""Extract the Linux kernel, not a disk image or a host runner, from the pinned TinyCore ISO."""
import hashlib
from pathlib import Path
import struct
import sys

SECTOR = 2048
ISO_SHA256 = "778fc3788d9df3de72970827968b2b195aca827401db6f6f9cbdb737d4300bda"
KERNEL_SHA256 = "e44a37f8ba1dcd92faa809469d5fa1ffff7093684380af450c696f2333d37056"

def read_fields(record):
    sector_offset = struct.unpack_from("<I", record, 2)[0]
    size = struct.unpack_from("<I", record, 10)[0]
    name = record[33:33 + record[32]].split(b";", 1)[0].removesuffix(b".")
    return sector_offset, size, name

def find(data, directory, wanted):
    sector_offset, length, _ = read_fields(directory)
    src = data[sector_offset * SECTOR:sector_offset * SECTOR + length]
    pos = 0
    while pos < len(src):
        size = src[pos]
        if not size:
            pos = (pos // SECTOR + 1) * SECTOR
            continue
        record = src[pos:pos + size]
        _, _, name = read_fields(record)
        if name == wanted:
            return record
        pos += size
    raise ValueError("missing " + str(wanted))

if len(sys.argv) != 3:
    sys.exit("usage: extract-tinycore-kernel.py TinyCore-11.0.iso tinycore-vmlinuz")
image = Path(sys.argv[1]).read_bytes()
if hashlib.sha256(image).hexdigest() != ISO_SHA256:
    sys.exit("Pinned TinyCore ISO SHA256 mismatch")
pvd = image[16 * SECTOR:17 * SECTOR]
if pvd[:7] != b"\x01CD001\x01":
    sys.exit("Expected ISO-9660 PVD")
boot = find(image, pvd[156:190], b"BOOT")
kernel = find(image, boot, b"VMLINUZ")
sector, n, _ = read_fields(kernel)
blob = image[sector * SECTOR:sector * SECTOR + n]
if hashlib.sha256(blob).hexdigest() != KERNEL_SHA256:
    sys.exit("Pinned kernel SHA256 mismatch")
with Path(sys.argv[2]).open("xb") as target:
    target.write(blob)
