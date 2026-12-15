#!/usr/bin/env python3
"""Build-boundary tests; no Java or VM execution."""
import importlib.util
from pathlib import Path
import subprocess
import sys
import tempfile

path = Path(__file__).resolve().with_name('prepare-local.py')
spec = importlib.util.spec_from_file_location('prepare_local', path)
prepare = importlib.util.module_from_spec(spec)
spec.loader.exec_module(prepare)
init = (path.parents[2] / 'guest-init-local-jar.sh').read_text()
modified = prepare.make_init(init)
subprocess.run(['sh', '-n'], input=modified, text=True, check=True)
assert modified.count(prepare.FIXTURE[1]) == 1
assert modified.index('LocalJarGuard') < modified.index(prepare.FIXTURE[1])
assert modified.index('set -- -jar /mnt/apkc-input/app.jar') < modified.index(prepare.FIXTURE[1])
assert prepare.ANCHOR in modified
for wrong in ('#!/bin/sh\n', modified, init + prepare.ANCHOR):
    try:
        prepare.make_init(wrong)
    except ValueError:
        pass
    else:
        raise RuntimeError('unknown or already patched init accepted')

with tempfile.TemporaryDirectory() as temp:
    d = Path(temp)
    dummy = d / 'untrusted.zip'
    dummy.write_bytes(b'not the reviewed SWT archive')
    base = d / 'base.ext2'
    base.write_bytes(b'placeholder used only to reach archive verification')
    import hashlib

    pin = hashlib.sha256(base.read_bytes()).hexdigest()
    for value, reason in (('0' * 64, 'wrong sha256: base.ext2'), (pin, 'wrong sha512: Eclipse SWT ZIP')):
        checked = subprocess.run([sys.executable, '-O', path, dummy, d, base, d, d / 'output',
                                  '--base-sha256', value], capture_output=True, text=True)
        assert checked.returncode == 2 and reason in checked.stderr, checked
        assert not (d / 'output').exists()
        assert sorted(p.name for p in d.iterdir()) == ['base.ext2', 'untrusted.zip']
print('APKC_SWT_GTK3_LOCAL_PREPARATION_FAIL_CLOSED_OK')
