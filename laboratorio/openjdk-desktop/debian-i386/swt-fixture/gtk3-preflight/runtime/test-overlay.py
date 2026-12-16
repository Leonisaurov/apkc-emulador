#!/usr/bin/env python3
"""Check exact Debian add-ons and one disposable ext2 copy, without booting it."""
import argparse
import hashlib
import json
from pathlib import Path
import shutil
import subprocess
import sys
import tempfile

HERE = Path(__file__).resolve().parent

def sha(path):
    with path.open('rb') as stream:
        return hashlib.file_digest(stream, 'sha256').hexdigest()

def debugfs(tool, disk, *args):
    return subprocess.run([tool, *args, str(disk)], check=True, capture_output=True).stdout

parser = argparse.ArgumentParser(description=__doc__)
parser.add_argument('addons', type=Path)
parser.add_argument('desktop', type=Path)
parser.add_argument('--debugfs', default='debugfs')
args = parser.parse_args()
manifest = HERE.parent / 'manifest.json'
rows = [p for p in json.loads(manifest.read_bytes())['packages'] if p['role'] == 'addon']
original = sha(args.desktop)
with tempfile.TemporaryDirectory(prefix='apkc-swt-overlay-test.') as work:
    work = Path(work)
    init = work / 'init'
    init.write_bytes(debugfs(args.debugfs, args.desktop, '-R', 'cat /init'))
    assert init.read_bytes().startswith(b'#!/bin/busybox sh'), 'use a prepared i386 APKC disk'
    init.chmod(0o755)
    packages = work / 'addons'
    packages.mkdir()
    for row in rows:
        src = args.addons / (row['package'] + '.deb')
        shutil.copyfile(src, packages / src.name)
    corrupt = packages / (rows[-1]['package'] + '.deb')
    with corrupt.open('r+b') as stream:
        first = stream.read(1)
        stream.seek(0)
        stream.write(bytes([first[0] ^ 1]))
    overlay = work / 'overlay'
    command = [sys.executable, '-O', str(HERE / 'overlay.py'), str(manifest),
               str(packages), str(overlay), str(init)]
    bad = subprocess.run(command, capture_output=True)
    assert bad.returncode != 0 and b'wrong SHA-256' in bad.stderr and not bad.stdout
    assert not overlay.exists(), 'wrong last package must not create unrelated output'
    shutil.copyfile(args.addons / corrupt.name, corrupt)

    commands = work / 'debug.cmd'
    commands.write_bytes(subprocess.run(command, check=True, capture_output=True).stdout)
    assert commands.stat().st_size > 0
    disk = work / 'copy.ext2'
    shutil.copyfile(args.desktop, disk)
    debugfs(args.debugfs, disk, '-w', '-f', str(commands))
    for wanted, dest in (
        (init, '/init'),
        (overlay / 'usr/lib/i386-linux-gnu/libgtk-3.so.0.2406.32',
         '/usr/lib/i386-linux-gnu/libgtk-3.so.0.2406.32'),
        (overlay / 'usr/lib/i386-linux-gnu/libgdk-3.so.0.2406.32',
         '/usr/lib/i386-linux-gnu/libgdk-3.so.0.2406.32'),
        (overlay / 'usr/share/glib-2.0/schemas/gschemas.compiled',
         '/opt/apkc-gtk3-schemas/gschemas.compiled'),
    ):
        assert debugfs(args.debugfs, disk, '-R', f'cat {dest}') == wanted.read_bytes(), dest
    assert b'libgtk-3.so.0.2406.32' in debugfs(
        args.debugfs, disk, '-R', 'stat /usr/lib/i386-linux-gnu/libgtk-3.so.0')
    assert sha(args.desktop) == original and sha(disk) != original

print('APKC_SWT_GTK3_WRONG_SHA_RETRY_AND_DISPOSABLE_EXT2_BYTES_OK')
