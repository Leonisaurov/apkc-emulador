"""Pack the authored Swing class in an exact 1 or 2 MiB JAR without executing it."""
import argparse
from pathlib import Path
from zipfile import ZIP_STORED, ZipFile, ZipInfo

parser = argparse.ArgumentParser(description=__doc__)
parser.add_argument("class_file", type=Path)
parser.add_argument("jar_file", type=Path)
parser.add_argument("mib", choices=(1, 2), type=int)
args = parser.parse_args()
target = args.mib * 1024 * 1024
with ZipFile(args.jar_file, "x", compression=ZIP_STORED) as bundle:
    bundle.writestr(ZipInfo("META-INF/MANIFEST.MF"),
                    b"Manifest-Version: 1.0\r\nMain-Class: proof.intake.LargePainter\r\n\r\n")
    bundle.writestr(ZipInfo("proof/intake/LargePainter.class"), args.class_file.read_bytes())
    receipt = b"apkc-owned-resource-after-the-padding"
    # ZIP_STORED: fixed local headers + central-directory records + EOCD.
    old = bundle.fp.tell()
    names = [i.filename for i in bundle.infolist()] + ["padding.bin", "far-receipt.txt"]
    overhead = old + 30 * 2 + len(names[-2]) + len(names[-1]) + len(receipt)
    overhead += sum(46 + len(name) for name in names) + 22
    bundle.writestr(ZipInfo("padding.bin"), bytes(target - overhead))
    bundle.writestr(ZipInfo("far-receipt.txt"), receipt)
assert args.jar_file.stat().st_size == target
with ZipFile(args.jar_file) as bundle:
    assert bundle.getinfo("far-receipt.txt").header_offset > target - 512
print(f"APKC_AUTHORED_SWING_FIXTURE_{args.mib}_MIB_EXACT_FAR_RESOURCE_OK")
