#!/usr/bin/env python3
"""Build a disposable terminal-only v86 QA disk with two pinned public RPG data files."""
from argparse import ArgumentParser
from hashlib import file_digest
from pathlib import Path
from tempfile import TemporaryDirectory
import os
import shutil
import subprocess
import sys

HERE = Path(__file__).resolve().parent
TOOL = HERE.parent
PINS = {
    "TerminalRPGEngine.jar": "734383bd25e79d8a05720cedde0a14810f8e029ed3073445c7cf9a6b910d5b65",
    "example-entities.dot": "297bc3301325c6d59bd1f26a29eff7a3bc01c814a41ea377a890f2f98efe4dd7",
    "example-actions.xml": "42d3f74f3c9c0105be14671a9fc20a447f435eba65d9b43f9346893fc2a4aca9",
}


def insert(p, anchor, text):
    source = p.read_text(encoding="utf-8")
    if source.count(anchor) != 1:
        raise ValueError(f"unreviewed QA insertion point: {p.name}")
    p.write_text(source.replace(anchor, text), encoding="utf-8")


p = ArgumentParser(description=__doc__)
p.add_argument("assets", type=Path)
p.add_argument("cache", type=Path)
p.add_argument("bridge_jar", type=Path)
p.add_argument("output", type=Path)
p.add_argument("--mke2fs", default="mke2fs")
a = p.parse_args()
assets = a.assets.resolve()
for name, digest in PINS.items():
    f = assets / name
    if not f.is_file() or f.is_symlink() or f.stat().st_size > 128 * 1024:
        p.error(f"missing or invalid QA asset: {name}")
    with f.open("rb") as stream:
        if file_digest(stream, "sha256").hexdigest() != digest:
            p.error(f"wrong hash: {name}")

with TemporaryDirectory(prefix="apkc-rpg-fixture-") as work:
    # Copy, never mutate the production stage or boot scripts.
    lab = Path(work) / "laboratorio"
    fixture = lab / "openjdk-desktop/debian-i386"
    shutil.copytree(TOOL, fixture, ignore=shutil.ignore_patterns("__pycache__", "rpg-fixture"))
    shutil.copyfile(TOOL.parents[1] / "desktop_pins.py", lab / "desktop_pins.py")
    stage = fixture / "stage.py"
    init = fixture / "guest-init-local-jar.sh"
    point = '            shutil.copyfile(HERE / launcher, root / "init")'
    insert(stage, point, point + '''
            assets = Path(os.environ["APKC_RPG_TEST_ASSETS"])
            profile = root / "opt/apkc-rpg-test"
            profile.mkdir()
            for name in ("example-entities.dot", "example-actions.xml"):
                shutil.copyfile(assets / name, profile / name)
                (profile / name).chmod(0o444)
''')
    header = "screen_bridge=\n"
    block = '''# QA-only and after ordinary admission. These two local data files only.
if [ "$native" = 0 ] && [ "$mixed" = 0 ] &&
   [ "${digest%% *}" = __JAR_PIN__ ]; then
 case "$cmdline" in
 *" apkc.terminal=1 "*)
  profile=/opt/apkc-rpg-test
  $B chown 0:0 /opt "$profile" "$profile/example-entities.dot" "$profile/example-actions.xml"
  $B chmod 0755 /opt
  $B chmod 0555 "$profile"
  $B chmod 0444 "$profile/example-entities.dot" "$profile/example-actions.xml"
  $B mkdir /tmp/apkc-user/config
  $B cp "$profile/example-entities.dot" "$profile/example-actions.xml" /tmp/apkc-user/config/
  $B chmod 0555 /tmp/apkc-user/config
  $B chmod 0444 /tmp/apkc-user/config/example-entities.dot /tmp/apkc-user/config/example-actions.xml
  echo APKC_RPG_TEST_ASSETS ;;
 esac
fi

'''.replace("__JAR_PIN__", PINS["TerminalRPGEngine.jar"])
    insert(init, header, block + header)
    subprocess.run(["sh", "-n", str(init)], check=True)
    subprocess.run([
        sys.executable, "-B", str(stage), "--offline", "--local-jar-loader",
        "--legacy-java-views", "--local-tty", "--mke2fs", a.mke2fs,
        str(a.cache.resolve()), str(a.bridge_jar.resolve()), str(a.output.resolve()),
    ], check=True, env={**os.environ, "APKC_RPG_TEST_ASSETS": str(assets)})
