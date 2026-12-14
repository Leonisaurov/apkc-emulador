"""Serve small synthetic inputs only; no VM, network outside loopback, or disk image."""
import functools
import hashlib
import importlib.util
import json
from pathlib import Path
from tempfile import TemporaryDirectory
from threading import Thread
from urllib.request import urlopen

serving = Path(__file__).resolve().parents[4] / 'servir.py'
spec = importlib.util.spec_from_file_location('laboratorio', serving)
app = importlib.util.module_from_spec(spec)
spec.loader.exec_module(app)

with TemporaryDirectory() as directory:
    base = Path(directory) / 'java-desktop'
    base.mkdir()
    for name in ('guest-kernel', 'guest-initrd', 'guest-disk', 'libv86.js',
                 'v86.wasm', 'seabios.bin', 'vgabios.bin'):
        (base / name).write_bytes(b'test')
    sidecar = base / 'x11-tall-profile.sha256'
    wide = base / 'x11-wide-profile.sha256'
    handler = functools.partial(app.Handler, directory=directory)
    with app.ThreadingHTTPServer(('127.0.0.1', 0), handler) as server:
        thread = Thread(target=server.serve_forever)
        thread.start()
        try:
            def sizes():
                with urlopen(f'http://127.0.0.1:{server.server_port}/java-desktop/sizes') as response:
                    return json.load(response)
            assert 'x11TallVersion' not in sizes()
            sidecar.write_text('0' * 64 + '\n')
            assert 'x11TallVersion' not in sizes()
            sidecar.write_text(hashlib.sha256(b'test').hexdigest() + '\n')
            assert sizes()['x11TallVersion'] == 1
            assert 'x11WideVersion' not in sizes()
            wide.write_text('0' * 64 + '\n')
            assert 'x11WideVersion' not in sizes()
            wide.write_bytes(sidecar.read_bytes())
            assert sizes()['x11WideVersion'] == sizes()['x11TallVersion'] == 1
            pin = sidecar.read_bytes()
            mixed = base / 'mixed-x11-profile.sha256'
            mixed_wide = base / 'mixed-x11-wide-profile.sha256'
            terminal = base / 'terminal-profile.sha256'
            mixed.write_bytes(pin)
            terminal.write_bytes(pin)
            assert sizes()['mixedX11Version'] == 1
            assert 'mixedX11WideVersion' not in sizes()
            mixed_wide.write_bytes(b'0' * 64 + b'\n')
            assert 'mixedX11WideVersion' not in sizes()
            mixed_wide.write_bytes(pin)
            assert sizes()['mixedX11WideVersion'] == 1
            wide.unlink()
            assert 'mixedX11WideVersion' not in sizes()
            wide.write_bytes(pin)
            (base / 'guest-disk').write_bytes(b'other')
            assert 'x11WideVersion' not in sizes()
            assert 'x11TallVersion' not in sizes()
            assert 'mixedX11WideVersion' not in sizes()
        finally:
            server.shutdown()
            thread.join()
print('APKC_TALL_PROFILE_SIDECAR_MATCH_AND_REPLACEMENT_OK')
