"""Failures for the dedicated local build and serve paths; never starts a guest."""
from pathlib import Path
import os
import subprocess
import sys
import tempfile

lab = Path(__file__).resolve().parents[3]
builder = lab / "build-java-desktop-local.py"


def call(*argv, env=None):
    return subprocess.run([sys.executable, "-O", builder, *argv], capture_output=True, text=True, env=env)


with tempfile.TemporaryDirectory() as work:
    root = Path(work)
    output = root / "no-output"
    empty = root / "empty-cache"
    empty.mkdir()
    base = [output, "--cache", empty, "--javafx-cache", empty]
    result = call(*base)
    assert result.returncode == 2 and "requires --offline" in result.stderr
    result = call(*base, "--offline", "--c1")
    assert result.returncode == 2 and "cannot be combined" in result.stderr

    # Availability only: no shim is invoked before OpenJFX validation.
    tools = root / "tools"
    tools.mkdir()
    for name in ("java", "javac", "jar", "dpkg-deb", "mke2fs"):
        f = tools / name
        f.write_text("#!/bin/sh\nexit 41\n")
        f.chmod(0o755)
    result = call(*base, "--offline", "--serve", env={**os.environ, "PATH": str(tools)})
    assert result.returncode == 1 and "libopenjfx-java_11.0.11+1-3_all.deb" in result.stderr
    assert "Abre en este equipo" not in result.stdout
    assert not output.exists()
    assert list(empty.iterdir()) == []
print("APKC_JAVAFX_BUILD_CLI_OFFLINE_FAIL_CLOSED_OK")
