#!/usr/bin/env python3
"""Verify the GTK3 add-ons, compile schemas, emit a debugfs script (no disk write)."""
import argparse
import hashlib
import json
import os
from pathlib import Path
import re
import subprocess
import tempfile

PKGS = frozenset(('libgtk-3-0', 'libgtk-3-common', 'libatk-bridge2.0-0', 'libatspi2.0-0',
                  'libcairo-gobject2', 'libcolord2', 'libepoxy0', 'libwayland-client0',
                  'libwayland-cursor0', 'libwayland-egl1', 'libxkbcommon0'))
SAFE_PATH = re.compile(r'[A-Za-z0-9./_+@~-]+')


def require(condition, message):
    # Package identity and debugfs token checks must survive python -O.
    if not condition:
        raise ValueError(message)


def checked_path(path):
    require(SAFE_PATH.fullmatch(os.fspath(path)), f'path not usable in debugfs: {path}')
    return path


def verify_packages(manifest, addons):
    require(manifest.stat().st_size <= 1024 * 1024, 'manifest exceeds 1 MiB')
    rows = [row for row in json.loads(manifest.read_bytes())['packages'] if row['role'] == 'addon']
    require(len(rows) == len(PKGS) and {r['package'] for r in rows} == PKGS,
            'unexpected GTK3 addon package set')
    for row in rows:
        name, size, pin = row['package'], int(row['size']), row['sha256']
        require(0 < size <= 8 * 1024 * 1024 and re.fullmatch(r'[0-9a-f]{64}', pin),
                f'invalid package pin: {name}')
        package = addons / (name + '.deb')
        require(package.is_file() and not package.is_symlink() and package.stat().st_size == size,
                f'wrong size or missing package: {name}')
        with package.open('rb') as stream:
            require(hashlib.file_digest(stream, 'sha256').hexdigest() == pin,
                    f'wrong SHA-256 for package: {name}')
    return rows


def prepare(manifest, addons, destination, init):
    overlay = checked_path(destination.absolute())
    init = checked_path(init.resolve(strict=True))
    require(init.is_file() and init.stat().st_mode & 0o111, 'init must be executable')
    require(not os.path.lexists(overlay), f'overlay path already exists: {overlay}')
    rows = verify_packages(manifest, addons)

    with tempfile.TemporaryDirectory(prefix='.gtk3-', dir=overlay.parent) as building:
        source = Path(building) / 'overlay'
        source.mkdir()
        for row in rows:
            name = row['package']
            # Freeze each exact package privately before dpkg-deb opens it.
            # The alternate check catches source files replaced after preflight.
            path = addons / (name + '.deb')
            private = Path(building) / (name + '.deb')
            size, pin = int(row['size']), row['sha256']
            with path.open('rb') as stream:
                data = stream.read(size + 1)
            require(len(data) == size and hashlib.sha256(data).hexdigest() == pin,
                    f'addon changed after validation: {name}')
            private.write_bytes(data)
            subprocess.run(['dpkg-deb', '-x', str(private), str(source)], check=True)
        schemas = source / 'usr/share/glib-2.0/schemas'
        subprocess.run(['glib-compile-schemas', '--strict', str(schemas)], check=True)
        commands = ['rm /init', f'write {init} /init', 'mkdir /opt/apkc-gtk3-schemas']
        for prefix in ('etc/gtk-3.0', 'usr/share/gtk-3.0', 'usr/lib/i386-linux-gnu'):
            if prefix != 'usr/lib/i386-linux-gnu':
                commands.append('mkdir /' + prefix)
            for path in sorted((source / prefix).rglob('*')):
                relative = path.relative_to(source)
                if relative.as_posix().startswith('usr/lib/i386-linux-gnu/libgtk-3-0/'):
                    continue
                final = checked_path(overlay / relative)
                target = '/' + relative.as_posix()
                if path.is_symlink():
                    link = checked_path(os.readlink(path))
                    commands.append(f'symlink {target} {link}')
                elif path.is_dir():
                    commands.append(f'mkdir {target}')
                elif path.is_file():
                    commands.append(f'write {final} {target}')
        for path in sorted(schemas.glob('*')):
            require(path.is_file() and not path.is_symlink(), f'invalid schema member: {path}')
            final = checked_path(overlay / path.relative_to(source))
            commands.append(f'write {final} /opt/apkc-gtk3-schemas/{path.name}')
        required = ('/init', '/usr/lib/i386-linux-gnu/libgtk-3.so.0.2406.32',
                    '/usr/lib/i386-linux-gnu/libgtk-3.so.0', '/opt/apkc-gtk3-schemas/gschemas.compiled')
        for target in required[1:]:
            require(any(cmd.endswith(' ' + target) or cmd.startswith(f'symlink {target} ')
                        for cmd in commands), f'prepared overlay lacks {target}')
        commands.extend(f'stat {target}' for target in required)
        require(not os.path.lexists(overlay), f'overlay path already exists: {overlay}')
        source.rename(overlay)
        return commands


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    for arg in ('manifest', 'addons', 'overlay', 'init'):
        parser.add_argument(arg, type=Path)
    args = parser.parse_args()
    try:
        commands = prepare(args.manifest, args.addons, args.overlay, args.init)
    except (KeyError, OSError, ValueError, TypeError, subprocess.CalledProcessError) as error:
        parser.error(str(error))
    print('\n'.join(commands))
