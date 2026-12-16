#!/usr/bin/env python3
"""Build a disposable offline QA bridge that halts on its first negotiated click.
Do not include this artifact in a distributed browser build.
"""
from pathlib import Path
import shutil
import subprocess
import sys
import tempfile

fixtures = Path(__file__).resolve().parent
src = fixtures.parent
out = Path(sys.argv[1]).resolve()
with tempfile.TemporaryDirectory(prefix="apkc-qa-recovery-") as directory:
    temp = Path(directory)
    shutil.copytree(src, temp / "bridge", ignore=shutil.ignore_patterns("__pycache__"))
    bridge = temp / "bridge"
    shutil.copyfile(src.parent / "OpenJdkSwingDesktop.java", temp / "OpenJdkSwingDesktop.java")
    root_source = bridge / "SwingGuestSerialDisplay.java"
    code = root_source.read_text(encoding="utf-8")
    first = '                    case "C2": {'
    anchor = "                        int receipt = clickReceipt(line);"
    if code.count(first) != 1 or code.count(anchor) != 1 or code.index(first) > code.index(anchor):
        raise SystemExit("Capture bridge changed; inspect the fixture hook")
    # Use an ordinary allowed touch on the real canvas after reading the first
    # frame. This differs only in the isolated test bridge, not in production.
    inject = """
                        if (receipt > 0) {
                            System.out.println("APKC_QA_CAPTURE_HALT_73");
                            System.out.flush();
                            Runtime.getRuntime().halt(73);
                        }
"""
    root_source.write_text(code.replace(anchor, anchor + inject), encoding="utf-8")
    subprocess.run([sys.executable, str(bridge / "compile-bridge.py"), str(out)], check=True)
