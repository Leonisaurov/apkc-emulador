#!/usr/bin/env python3
"""Mutate only our compiled synthetic class fixture's one constant payload."""
import pathlib as P, sys, zipfile

src=P.Path(sys.argv[1]);out=P.Path(sys.argv[2])
data=src.read_bytes()
marker=b'MUTF8_TARGET'
prefix=b'\x01'+len(marker).to_bytes(2,'big')
needle=prefix+marker
assert data.count(needle)==1, "expected unique CONSTANT_Utf8 marker"
variants={
    'RawNul': b'\0',
    'InvalidContinuation': b'\xc2A',
    'Overlong': b'\xc0\x81',
    'StandardFourBytes': b'\xf0\x9f\x99\x82',
    'Truncated': b'A'*(len(marker)-1)+b'\xe2',
}
out.mkdir(parents=True,exist_ok=True)
for name,bad in variants.items():
    payload=bad+b'A'*(len(marker)-len(bad))
    assert len(payload)==len(marker)
    corrupted=data.replace(needle,prefix+payload)
    with zipfile.ZipFile(out/('JavaPreviewModifiedUTF8'+name+'.jar'),'w') as jar:
        jar.writestr('META-INF/MANIFEST.MF','Manifest-Version: 1.0\r\nMain-Class: JavaPreviewModifiedUTF8Malformed\r\n\r\n')
        jar.writestr('JavaPreviewModifiedUTF8Malformed.class',corrupted)
