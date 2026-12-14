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
        (base / 'guest-disk').write_bytes(b'otherdisk')
        assert 'ttyArgvVersion' not in sizes(), 'a stale pin must not enable argv'
    finally:
        proc.terminate()
        proc.wait(timeout=5)
print('APKC_TERMINAL_ARGV_PROFILE_MATCH_REQUIRED_OK')
