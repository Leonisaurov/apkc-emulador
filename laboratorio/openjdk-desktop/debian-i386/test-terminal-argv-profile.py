"""The loopback server advertises CLI argv only for the matching PTY disk."""
import hashlib
import json
from pathlib import Path
import subprocess
import sys
import tempfile
from urllib.request import urlopen

SERVER = Path(__file__).resolve().parents[2] / 'servir.py'
with tempfile.TemporaryDirectory() as work:
    base = Path(work) / 'java-desktop'
    base.mkdir()
    for name in ('index.html', 'guest-kernel', 'guest-initrd', 'guest-disk',
                 'libv86.js', 'v86.wasm', 'seabios.bin', 'vgabios.bin'):
        (base / name).write_bytes(b'apkc-test')
    sha = hashlib.sha256(b'apkc-test').hexdigest() + '\n'
    terminal = base / 'terminal-profile.sha256'
    profile = base / 'terminal-argv-profile.sha256'
    proc = subprocess.Popen([sys.executable, str(SERVER), work, '--java-desktop-only', '--port', '0'],
                            stdout=subprocess.PIPE, stderr=subprocess.DEVNULL, text=True)
    try:
        url = proc.stdout.readline().strip()
        assert url.startswith('http://127.0.0.1:')
        def sizes():
            with urlopen(url + 'sizes', timeout=5) as response:
                return json.load(response)
        profile.write_text(sha)
        assert 'ttyArgvVersion' not in sizes(), 'an argv pin alone must not enable terminal'
        terminal.write_text(sha)
        profile.unlink()
        assert sizes()['ttyVersion'] == 1 and 'ttyArgvVersion' not in sizes()
        profile.write_text(sha)
        assert sizes()['ttyArgvVersion'] == 1
        terminal.write_text('0' * 64 + '\n')
        assert 'ttyArgvVersion' not in sizes()
        terminal.write_text(sha)
        mixed = base / 'mixed-x11-profile.sha256'
        mixed_argv = base / 'mixed-x11-argv-profile.sha256'
        mixed_argv.write_text(sha)
        assert 'mixedX11ArgvVersion' not in sizes(), 'an argv pin alone does not enable mixed'
        mixed_argv.unlink()
        mixed.write_text(sha)
        assert sizes()['mixedX11Version'] == 1 and 'mixedX11ArgvVersion' not in sizes()
        mixed_argv.write_text('0' * 64 + '\n')
        assert 'mixedX11ArgvVersion' not in sizes(), 'wrong mixed argv image'
        mixed_argv.write_text(sha)
        assert sizes()['mixedX11ArgvVersion'] == 1
        profile.unlink()
        assert 'mixedX11ArgvVersion' not in sizes(), 'both argv capabilities required'
        profile.write_text(sha)
        (base / 'guest-disk').write_bytes(b'otherdisk')
        assert 'ttyArgvVersion' not in sizes(), 'a stale pin must not enable argv'
        assert 'mixedX11ArgvVersion' not in sizes(), 'disk changed underneath both pins'
    finally:
        proc.terminate()
        proc.wait(timeout=5)
print('APKC_TERMINAL_ARGV_PROFILE_MATCH_REQUIRED_OK')
