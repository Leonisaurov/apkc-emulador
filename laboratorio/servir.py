#!/usr/bin/env python3
"""Sirve exclusivamente una distribución preparada, en loopback."""
import argparse
import hashlib
import json
import re
from functools import lru_cache, partial
from http.server import SimpleHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path

C1_PROFILE = 'mixed-x11-c1-profile.sha256'
C1_REQUIRES = ('terminal-profile.sha256', 'mixed-x11-profile.sha256')
C1_EXCLUDES = ('terminal-argv-profile.sha256', 'mixed-x11-argv-profile.sha256',
               'jar-intake-v2.sha256', 'javafx-profile.sha256',
               'native-profile.sha256', 'xcalc-profile.sha256')

@lru_cache(maxsize=4)
def disk_sha256(path, fingerprint):
    with path.open('rb') as handle:
        return hashlib.file_digest(handle, 'sha256').hexdigest()


class Handler(SimpleHTTPRequestHandler):
    def send_head(self):
        # The desktop hard disk is accessed in bounded, same-origin Range GETs.
        if self.path == '/java-desktop/sizes':
            base = Path(self.directory) / 'java-desktop'
            try:
                sizes = {key: (base / name).stat().st_size for key, name in
                         [('kernel', 'guest-kernel'), ('boot', 'guest-initrd'), ('disk', 'guest-disk')]}
                if not all((base / n).is_file() for n in ('libv86.js', 'v86.wasm', 'seabios.bin', 'vgabios.bin')):
                    raise FileNotFoundError()
            except OSError:
                self.send_error(404, 'Java desktop assets not prepared')
                return None
            profile = base / 'native-profile.sha256'
            try:
                if profile.is_file() and profile.stat().st_size == 65:
                    pin = profile.read_text(encoding='ascii')
                    if re.fullmatch(r'[0-9a-f]{64}\n', pin):
                        sizes['elfSha256'] = pin.strip()
            except (OSError, UnicodeError):
                pass  # The optional profile must not disable ordinary JARs.
            xcalc = base / 'xcalc-profile.sha256'
            try:
                if (sizes.get('elfSha256') == 'da07d780ffa8bd651d7ccfb3b8523233f7fd636c7bd9f121c8646ce7ab325362'
                        and xcalc.is_file() and xcalc.stat().st_size == 65):
                    disk = base / 'guest-disk'
                    stat = disk.stat()
                    fingerprint = (stat.st_dev, stat.st_ino, stat.st_size, stat.st_mtime_ns, stat.st_ctime_ns)
                    if xcalc.read_text(encoding='ascii') == disk_sha256(disk, fingerprint) + '\n':
                        sizes['xcalcBuiltIn'] = 1
            except (OSError, UnicodeError):
                pass
            terminal = base / 'terminal-profile.sha256'
            try:
                if (terminal.is_file() and terminal.stat().st_size == 65
                        and re.fullmatch(r'[0-9a-f]{64}\n', terminal.read_text(encoding='ascii'))):
                    sizes['ttyVersion'] = 1
            except (OSError, UnicodeError):
                pass
            tty_argv = base / 'terminal-argv-profile.sha256'
            try:
                if sizes.get('ttyVersion') == 1 and tty_argv.is_file() and tty_argv.stat().st_size == 65:
                    disk = base / 'guest-disk'
                    stat = disk.stat()
                    fingerprint = (stat.st_dev, stat.st_ino, stat.st_size, stat.st_mtime_ns, stat.st_ctime_ns)
                    matched = disk_sha256(disk, fingerprint) + '\n'
                    if (tty_argv.read_text(encoding='ascii') == matched
                            and terminal.read_text(encoding='ascii') == matched):
                        sizes['ttyArgvVersion'] = 1
            except (OSError, UnicodeError):
                pass
            fx = base / 'javafx-profile.sha256'
            try:
                if fx.is_file() and fx.stat().st_size == 130:
                    pins = fx.read_text(encoding='ascii')
                    if re.fullmatch(r'(?:[0-9a-f]{64}\n){2}', pins):
                        disk_pin, demo_pin = pins.splitlines()
                        disk = base / 'guest-disk'
                        stat = disk.stat()
                        fingerprint = (stat.st_dev, stat.st_ino, stat.st_size, stat.st_mtime_ns, stat.st_ctime_ns)
                        if disk_pin == disk_sha256(disk, fingerprint):
                            sizes['javafxSha256'] = demo_pin
                            sizes.pop('elfSha256', None)
                            sizes.pop('xcalcBuiltIn', None)
                            sizes.pop('ttyVersion', None)
                            sizes.pop('ttyArgvVersion', None)
                            # An older prepared disk may legitimately lack the
                            # local demo asset. Keep its manual chooser.
                            demo = base / 'fxcolor.jar'
                            demo_stat = demo.stat()
                            if demo.is_file() and 4 <= demo_stat.st_size <= 1024 * 1024:
                                demo_fingerprint = (demo_stat.st_dev, demo_stat.st_ino, demo_stat.st_size,
                                                    demo_stat.st_mtime_ns, demo_stat.st_ctime_ns)
                                if demo_pin == disk_sha256(demo, demo_fingerprint):
                                    sizes['javafxDemoSize'] = demo_stat.st_size
            except (OSError, UnicodeError):
                pass
            intake = base / 'jar-intake-v2.sha256'
            try:
                if 'javafxSha256' not in sizes and intake.is_file() and intake.stat().st_size == 65:
                    disk = base / 'guest-disk'
                    stat = disk.stat()
                    fingerprint = (stat.st_dev, stat.st_ino, stat.st_size, stat.st_mtime_ns, stat.st_ctime_ns)
                    if intake.read_text(encoding='ascii') == disk_sha256(disk, fingerprint) + '\n':
                        sizes['jarIntakeVersion'] = 2
            except (OSError, UnicodeError):
                pass
            for suffix, key in (('tall', 'x11TallVersion'), ('wide', 'x11WideVersion')):
                screen = base / f'x11-{suffix}-profile.sha256'
                try:
                    if 'javafxSha256' not in sizes and screen.is_file() and screen.stat().st_size == 65:
                        disk = base / 'guest-disk'
                        stat = disk.stat()
                        fingerprint = (stat.st_dev, stat.st_ino, stat.st_size, stat.st_mtime_ns, stat.st_ctime_ns)
                        if screen.read_text(encoding='ascii') == disk_sha256(disk, fingerprint) + '\n':
                            sizes[key] = 1
                except (OSError, UnicodeError):
                    pass
            mixed = base / 'mixed-x11-profile.sha256'
            try:
                if 'javafxSha256' not in sizes and mixed.is_file() and mixed.stat().st_size == 65:
                    disk = base / 'guest-disk'
                    stat = disk.stat()
                    fingerprint = (stat.st_dev, stat.st_ino, stat.st_size, stat.st_mtime_ns, stat.st_ctime_ns)
                    if mixed.read_text(encoding='ascii') == disk_sha256(disk, fingerprint) + '\n':
                        sizes['mixedX11Version'] = 1
                        mixed_argv = base / 'mixed-x11-argv-profile.sha256'
                        if (sizes.get('ttyArgvVersion') == 1 and mixed_argv.is_file()
                                and mixed_argv.stat().st_size == 65
                                and mixed_argv.read_text(encoding='ascii') == mixed.read_text(encoding='ascii')):
                            sizes['mixedX11ArgvVersion'] = 1
                        mixed_wide = base / 'mixed-x11-wide-profile.sha256'
                        if (sizes.get('x11WideVersion') == 1 and sizes.get('ttyVersion') == 1
                                and mixed_wide.is_file() and mixed_wide.stat().st_size == 65
                                and mixed_wide.read_text(encoding='ascii') == mixed.read_text(encoding='ascii')):
                            sizes['mixedX11WideVersion'] = 1
            except (OSError, UnicodeError):
                pass
            if sizes.get('mixedX11Version') == 1 and sizes.get('ttyVersion') == 1:
                try:
                    disk = base / 'guest-disk'
                    pins = (base / C1_PROFILE, *(base / name for name in C1_REQUIRES))
                    if (not disk.is_symlink()
                            and not any(path.exists() or path.is_symlink()
                                        for path in (base / name for name in C1_EXCLUDES))
                            and all(path.is_file() and not path.is_symlink() and path.stat().st_size == 65
                                    and path.read_text(encoding='ascii') == disk_sha256(disk, fingerprint) + '\n'
                                    for path in pins)):
                        sizes['mixedX11C1Version'] = 1
                except (OSError, UnicodeError):
                    pass
            data = json.dumps(sizes).encode()
            self.send_response(200)
            self.send_header('Content-Type', 'application/json')
            self.send_header('Content-Length', str(len(data)))
            self.end_headers()
            if self.command != 'HEAD':
                self.wfile.write(data)
            return None
        if Path(self.translate_path(self.path)).name in (C1_PROFILE, "swt-probe.jar", "swt-gtk3-profile.sha256"):
            self.send_error(404)
            return None
        if self.path.split('?', 1)[0] != '/java-desktop/guest-disk':
            return super().send_head()
        path = Path(self.directory) / 'java-desktop/guest-disk'
        try:
            size = path.stat().st_size
        except OSError:
            self.send_error(404)
            return None
        match = re.fullmatch(r'bytes=(\d{1,10})-(\d{1,10})', self.headers.get('Range', ''))
        if not match:
            self.send_error(416, 'Bounded Range required')
            return None
        start, end = map(int, match.groups())
        if not 0 <= start <= end < size or end - start + 1 > 1024 * 1024:
            self.send_error(416, 'Invalid Range')
            return None
        self.send_response(206)
        self.send_header('Content-Type', 'application/octet-stream')
        self.send_header('Accept-Ranges', 'bytes')
        self.send_header('Content-Range', f'bytes {start}-{end}/{size}')
        self.send_header('Content-Length', str(end - start + 1))
        self.end_headers()
        if self.command != 'HEAD':
            with path.open('rb') as file:
                file.seek(start)
                self.wfile.write(file.read(end - start + 1))
        return None

    def end_headers(self):
        self.send_header('Cross-Origin-Opener-Policy', 'same-origin')
        self.send_header('Cross-Origin-Embedder-Policy', 'require-corp')
        self.send_header('Cache-Control', 'no-store')
        super().end_headers()

if __name__ == '__main__':
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument('dist', type=Path)
    p.add_argument('--port', type=int, default=8765)
    p.add_argument('--java-desktop-only', action='store_true',
                   help='serve a Java desktop distribution without an Android build')
    a = p.parse_args(); d = a.dist.resolve()
    if a.java_desktop_only:
        required = ('index.html', 'guest-kernel', 'guest-initrd', 'guest-disk',
                    'libv86.js', 'v86.wasm', 'seabios.bin', 'vgabios.bin')
        if not all((d / 'java-desktop' / name).is_file() for name in required):
            p.error('falta un recurso de escritorio; ejecuta preparar-java-desktop.py')
    else:
        for name in ('index.html', 'apkc.wasm', 'wasm_exec.js', 'wasm-manifest.json'):
            if not (d / name).is_file(): p.error(f'falta {name}; ejecuta preparar.sh')
    with ThreadingHTTPServer(('127.0.0.1', a.port), partial(Handler, directory=str(d))) as server:
        page = 'java-desktop/' if a.java_desktop_only else ''
        print(f'http://127.0.0.1:{server.server_port}/{page}', flush=True)
        server.serve_forever()
