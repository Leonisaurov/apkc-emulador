#!/usr/bin/env python3
"""Exercise the exact shell admission stanza with synthetic, fixed-profile marker files."""
from pathlib import Path
import subprocess
import tempfile

HERE = Path(__file__).resolve().parent
source = (HERE / "guest-init-local-jar.sh").read_text(encoding="utf-8")
gate = source[source.index('case "$cmdline" in\n *" apkc.mixed=1 "*'):source.index("d8_profile=")]
screen = source[source.index("screen_bridge=\n"):source.index('case "$cmdline" in\n *" apkc.terminal=1 "*)\n  if')]
with tempfile.TemporaryDirectory(prefix="apkc-mixed-gate.") as work:
    wd = Path(work)
    opt = wd / "opt"
    opt.mkdir()
    (opt / "apkc-mixed-x11-v1").write_text("1\n", encoding="ascii")
    (opt / "apkc-x11-screen-wide-v1").write_text("1024x768\n", encoding="ascii")
    (opt / "apkc-tty").touch(mode=0o700)
    marker = opt / "apkc-mixed-x11-wide-v1"
    # Rewrite only the synthetic root and process exits, not admission conditions.
    code = (gate + screen).replace("/opt/", str(opt) + "/")
    code = code.replace("exec $B sleep 3600", "exit 7")
    prefix = 'B=/usr/bin/env; cmdline=" $1 "; mixed=0; native=0; javafx=0; reject_mixed(){ exit 8; };\n'
    suffix = '\nprintf "%s:%s:%s\\n" "$mixed" "$screen_bridge" "$geometry"\n'

    def run(arg):
        return subprocess.run(["sh", "-c", prefix + code + suffix, "profile", arg],
                              check=False, text=True, capture_output=True, timeout=2)

    def admit(arg, geometry):
        out = run(arg)
        assert out.returncode == 0 and out.stdout.strip() == geometry, (arg, out)

    def reject(arg):
        out = run(arg)
        assert out.returncode in (7, 8), (arg, out)

    standard = "apkc.mixed=1"
    wide = standard + " apkc.x11-screen=1024x768"
    admit(standard, "1::640x480x24")
    admit("", "0::640x480x24")
    admit("apkc.terminal=1", "0::640x480x24")
    admit("apkc.x11-screen=1024x768", "0:--external-wide:1024x768x24")
    reject(wide)
    marker.write_text("800x600\n", encoding="ascii")
    reject(wide)
    marker.unlink()
    marker.symlink_to(opt / "apkc-x11-screen-wide-v1")
    reject(wide)
    marker.unlink()
    marker.write_text("1024x768\n", encoding="ascii")
    admit(wide, "1:--external-wide:1024x768x24")
    for invalid in ("apkc.x11-screen=800x600", "apkc.x11-screen=4096x4096", "apkc.x11-screen=1024x768"):
        reject(wide + " " + invalid)
    # Mixed argv admission is checked later by test-terminal-argv-profile.py.
    for invalid in ("apkc.javafx=1", "apkc.xcalc=1", "apkc.d8=1", "apkc.terminal=1",
                    "apkc.x11-screen=800x600"):
        reject(standard + " " + invalid)
    (opt / "apkc-x11-screen-wide-v1").unlink()
    reject(wide)
print("APKC_X11_MIXED_WIDE_SEPARATE_PROFILE_MARKERS_AND_LEGACY_CLI_OK")
