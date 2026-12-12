#!/usr/bin/env python3
"""Sirve exclusivamente una distribución preparada, en loopback."""
import argparse
from functools import partial
from http.server import SimpleHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path

class Handler(SimpleHTTPRequestHandler):
    def end_headers(self):
        self.send_header('Cross-Origin-Opener-Policy', 'same-origin')
        self.send_header('Cross-Origin-Embedder-Policy', 'require-corp')
        self.send_header('Cache-Control', 'no-store')
        super().end_headers()

if __name__ == '__main__':
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument('dist', type=Path)
    p.add_argument('--port', type=int, default=8765)
    a = p.parse_args(); d = a.dist.resolve()
    for name in ('index.html', 'apkc.wasm', 'wasm_exec.js', 'wasm-manifest.json'):
        if not (d / name).is_file(): p.error(f'falta {name}; ejecuta preparar.sh')
    with ThreadingHTTPServer(('127.0.0.1', a.port), partial(Handler, directory=str(d))) as server:
        print(f'http://127.0.0.1:{server.server_port}/', flush=True)
        server.serve_forever()
