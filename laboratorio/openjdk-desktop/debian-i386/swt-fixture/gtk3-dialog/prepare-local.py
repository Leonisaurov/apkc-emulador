#!/usr/bin/env python3
"""Prepare the exact offline SWT/GTK3 dialog proof from local input files."""
import argparse
import hashlib
import io
import re
from pathlib import Path
import shutil
import subprocess
import sys
import tempfile
import zipfile

ARCHIVE = ('sha512', 'dac3b7199e15e1ee49df39fd0744ccffddfa13bf23cc0e6d0058481fb106b07e493'
                    'b9d97b4158dcaeb8fffa2691cdb7c8f3a9a72683600724c9a28f847ab12f6')
RUNTIME = ('sha256', 'f1bc65241dbb0291d2e5da108943963e88d1e0765703573a5db5e7e368e1dfae')
HERE = Path(__file__).resolve().parent
sys.path.insert(0, str(HERE.parents[3]))
from desktop_pins import SWT_PROBE_SHA256

FIXTURE = ('sha256', SWT_PROBE_SHA256)
GTK = HERE.parent / 'gtk3-preflight'
ANCHOR = '''  as_user "$JAVA" -Xint -XX:ActiveProcessorCount=1 -Xmx96m -Djava.awt.headless=false \\
   "$@" > /tmp/apkc-user/application.log 2>&1 || result=$?
'''
LAUNCH = '''  if [ "${digest%% *}" = "@FIXTURE@" ] && [ "$javafx" = 0 ]; then
   export SWT_GTK3=1 SWT_LIB_VERSIONS=1 GDK_BACKEND=x11 NO_AT_BRIDGE=1
   export GSETTINGS_BACKEND=memory GSETTINGS_SCHEMA_DIR=/opt/apkc-gtk3-schemas
   echo APKC_SWT_PINNED_FIXTURE
   (
    mapped=0; opened=0; reported=0
    for attempt in $($B seq 1 180); do
     if [ "$mapped" = 0 ] && $B grep -q '^APKC_SWT_GTK_OPEN' /tmp/apkc-user/swt.log 2>/dev/null; then
      for process in /proc/[0-9]*; do
       [ -r "$process/cmdline" ] && [ -r "$process/maps" ] || continue
       $B tr '\\000' '\\n' < "$process/cmdline" 2>/dev/null | $B grep -Fxq SwtProbe || continue
       libs=$($B awk '$NF ~ /\\/libgtk-x11-2[.]0[.]so|\\/libgtk-3[.]so|\\/libgdk-3[.]so|\\/libswt-pi3-gtk-4919[.]so/ {print $NF}' "$process/maps" 2>/dev/null | $B sort -u)
       for lib in $libs; do echo "APKC_SWT_MAPPED_GTK $lib"; done
       if [ -n "$libs" ]; then mapped=1; break; fi
      done
     fi
     if [ "$opened" = 0 ] && $B grep -q '^APKC_SWT_GTK_OPEN' /tmp/apkc-user/swt.log 2>/dev/null; then
      $B grep -m1 '^APKC_SWT_GTK_OPEN' /tmp/apkc-user/swt.log
      opened=1
     fi
     diagnostics=$($B grep -c '^APKC_SWT_DIAG ' /tmp/apkc-user/swt.log 2>/dev/null || true)
     if [ -n "$diagnostics" ] && [ "$diagnostics" -gt "$reported" ]; then
      $B grep '^APKC_SWT_DIAG ' /tmp/apkc-user/swt.log | $B tail -n "$((diagnostics-reported))"
      reported=$diagnostics
     fi
     $B grep -q '^APKC_SWT_DIAG MODAL_ACCEPTED' /tmp/apkc-user/swt.log 2>/dev/null && break
     $B sleep 1
    done
   ) &
   as_user "$JAVA" -Xint -XX:ActiveProcessorCount=1 -Xmx96m -Djava.awt.headless=false \\
    -cp /opt/apkc-swt-runtime.jar:/mnt/apkc-input/app.jar SwtProbe </dev/null >/tmp/apkc-user/swt.log 2>&1 || result=$?
  else
'''


def require(ok, detail):
    if not ok:
        raise ValueError(detail)


def verify(path, pin):
    with path.open('rb') as src:
        require(hashlib.file_digest(src, pin[0]).hexdigest() == pin[1],
                f'wrong {pin[0]}: {path.name}')


def unpack(zip_path, target):
    require(zip_path.is_file() and not zip_path.is_symlink() and zip_path.stat().st_size <= 8 * 1024**2,
            'missing official SWT ZIP or invalid size')
    with zip_path.open('rb') as stream:
        data = stream.read(8 * 1024**2 + 1)
    require(len(data) <= 8 * 1024**2, 'SWT ZIP exceeds 8 MiB')
    require(hashlib.sha512(data).hexdigest() == ARCHIVE[1], 'wrong sha512: Eclipse SWT ZIP')
    with zipfile.ZipFile(io.BytesIO(data)) as archive:
        info, = [i for i in archive.infolist() if i.filename == 'swt.jar']
        require(info.file_size == 2151711, 'unexpected swt.jar size')
        target.write_bytes(archive.read(info))
    verify(target, RUNTIME)


def make_init(original):
    require(original.count(ANCHOR) == 1, 'unrecognized guest init: missing unique normal desktop launcher')
    require('APKC_SWT_PINNED_FIXTURE' not in original, 'SWT already installed in base guest')
    return original.replace(ANCHOR, LAUNCH.replace('@FIXTURE@', FIXTURE[1]) + ANCHOR + '  fi\n')


def main(args):
    require(not args.output.exists() and not args.output.is_symlink(), 'output already exists')
    require(args.base.is_file() and not args.base.is_symlink(), 'base must be a local regular ext2 file')
    require(re.fullmatch(r'[0-9a-f]{64}', args.base_sha256), 'expected lowercase base SHA-256')
    verify(args.base, ('sha256', args.base_sha256))
    jdk = args.jdk.resolve(strict=True) / 'bin'
    with tempfile.TemporaryDirectory(prefix='.swt-', dir=args.output.absolute().parent) as temp:
        tmp = Path(temp).resolve()
        require(re.fullmatch(r'/[A-Za-z0-9._/+-]+', str(tmp)), 'unsupported debugfs path')
        out = tmp / 'profile'
        out.mkdir()
        runtime = tmp / 'swt-runtime.jar'
        unpack(args.archive, runtime)
        classes = tmp / 'classes'
        classes.mkdir()
        subprocess.run([jdk / 'javac', '-source', '8', '-target', '8', '-Xlint:-options', '-proc:none',
                        '-classpath', runtime, '-d', classes, HERE / 'SwtProbe.java'], check=True)
        fixture = out / 'swt-probe.jar'
        subprocess.run([jdk / 'jar', '--create', '--file', fixture, '--main-class', 'SwtProbe',
                        '--date=2020-01-01T00:00:00Z', '-C', classes, '.'], check=True)
        verify(fixture, FIXTURE)
        disk = out / 'desktop.ext2'
        shutil.copyfile(args.base, disk)
        verify(disk, ('sha256', args.base_sha256))

        def debug(*flags):
            return subprocess.run([args.debugfs, *flags, disk], check=True, capture_output=True, text=True)

        original = debug('-R', 'cat /init').stdout
        expected_init = (HERE.parents[1] / 'guest-init-local-jar.sh').read_text()
        require(original == expected_init, 'base does not contain this checkout’s reviewed /init')
        init = tmp / 'init'
        init.write_text(make_init(original))
        init.chmod(0o755)
        subprocess.run(['sh', '-n', init], check=True)
        cmd = tmp / 'gtk3.debugfs'
        with cmd.open('w') as f:
            subprocess.run([sys.executable, GTK / 'runtime/overlay.py', GTK / 'manifest.json',
                            args.addons, tmp / 'overlay', init], stdout=f, check=True)
            f.write(f'write {runtime} /opt/apkc-swt-runtime.jar\n')
        debug('-w', '-f', cmd)
        # debugfs may exit 0 despite individual command errors: read back bytes.
        for index, (guest, expected) in enumerate([
            ('/init', init), ('/opt/apkc-swt-runtime.jar', runtime),
            ('/opt/apkc-gtk3-schemas/gschemas.compiled',
             tmp / 'overlay/usr/share/glib-2.0/schemas/gschemas.compiled'),
            ('/usr/lib/i386-linux-gnu/libgtk-3.so.0.2406.32',
             tmp / 'overlay/usr/lib/i386-linux-gnu/libgtk-3.so.0.2406.32'),
            ('/usr/lib/i386-linux-gnu/libgdk-3.so.0.2406.32',
             tmp / 'overlay/usr/lib/i386-linux-gnu/libgdk-3.so.0.2406.32')]):
            recovered = tmp / f'guest-{index}'
            debug('-R', f'dump {guest} {recovered}')
            require(recovered.read_bytes() == expected.read_bytes(), f'ext2 readback differs: {guest}')
        require(not args.output.exists() and not args.output.is_symlink(), 'output already exists')
        out.rename(args.output)
    print('APKC_SWT_GTK3_LOCAL_PROFILE_VERIFIED')


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    for field in ('archive', 'addons', 'base', 'jdk', 'output'):
        parser.add_argument(field, type=Path)
    parser.add_argument('--base-sha256', required=True, metavar='HEX')
    parser.add_argument('--debugfs', default='debugfs')
    try:
        main(parser.parse_args())
    except (OSError, ValueError, zipfile.BadZipFile, subprocess.CalledProcessError) as e:
        parser.error(str(e))
