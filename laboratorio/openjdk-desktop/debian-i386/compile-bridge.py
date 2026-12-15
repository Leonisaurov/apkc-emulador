#!/usr/bin/env python3
"""Create the trusted Java bridge with a deterministic archive and no package downloads."""
import argparse
from pathlib import Path
import shutil
import subprocess
import tempfile
from zipfile import ZipFile, ZipInfo

HERE = Path(__file__).resolve().parent
BRIDGE = (
    'OpenJdkSwingDesktop',
    'SwingGuestSerialDisplay', 'SwingGuestSerialDisplay$1',
    'SwingGuestSerialDisplay$ScreenshotTooLarge',
    'SwingGuestSerialDisplay$ReusableCapture',
    'SwingGuestSerialDisplay$Pointer', 'SwingGuestSerialDisplay$PointerDevice', 'SwingGuestSerialDisplay$ClickTrace',
    'LocalJarGuard', 'LocalJarGuard$Admission', 'LocalJarGuard$CheckedJar', 'LocalJarGuard$IntakeProblem', 'X11VisibleWindow',
)


def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument('output', type=Path)
    args = p.parse_args()
    out = args.output
    if out.exists():
        p.error('choose an unused output path')
    javac = [shutil.which('javac')] if shutil.which('javac') else [
        'java', '-m', 'jdk.compiler/com.sun.tools.javac.Main']
    with tempfile.TemporaryDirectory(prefix='apkc-desktop-bridge-') as work:
        classes = Path(work)
        java = [HERE.parent / 'OpenJdkSwingDesktop.java'] + [
            HERE / (name + '.java') for name in ('SwingGuestSerialDisplay', 'LocalJarGuard', 'X11VisibleWindow')]
        subprocess.run([*javac, '-source', '17', '-target', '17', '-encoding', 'UTF-8',
                        '-d', classes, *java], check=True)
        names = sorted(path.name for path in classes.glob('*.class'))
        if names != sorted(name + '.class' for name in BRIDGE):
            raise SystemExit('Unexpected bridge classes; revise the trusted list.')
        with ZipFile(out, 'x') as z:
            z.writestr(ZipInfo('META-INF/MANIFEST.MF'), b'Manifest-Version: 1.0\r\nMain-Class: SwingGuestSerialDisplay\r\n\r\n')
            for name in names:
                z.writestr(ZipInfo(name), (classes / name).read_bytes())


if __name__ == '__main__':
    main()
