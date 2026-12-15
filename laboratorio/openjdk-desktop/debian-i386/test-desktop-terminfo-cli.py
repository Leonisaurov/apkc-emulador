"""One-command profile routing and fail-closed preflight, without a VM or downloads."""
from pathlib import Path
import os
import runpy
import subprocess
import sys
import tempfile
from unittest.mock import patch

lab = Path(__file__).resolve().parents[2]
builder = lab / "build-java-desktop-local.py"


def cli(*args, env=None):
    return subprocess.run([sys.executable, "-O", builder, *args], check=False,
                          capture_output=True, text=True, env=env)


with tempfile.TemporaryDirectory() as work:
    root = Path(work)
    cache = root / "cache"
    cache.mkdir()
    dest = root / "never"
    r = cli(dest, "--reuse", "--serve", "--terminfo")
    assert r.returncode == 2 and "--reuse" in r.stderr and "build options" in r.stderr
    r = cli(dest, "--cache", cache, "--offline", "--javafx-cache", cache, "--terminfo")
    assert r.returncode == 2 and "dedicated JavaFX" in r.stderr
    tools = root / "tools"
    tools.mkdir()
    for name in ("java", "dpkg-deb", "mke2fs", "go"):
        cmd = tools / name
        cmd.write_text("#!/bin/sh\nexit 41\n")
        cmd.chmod(0o755)
    r = cli(dest, "--cache", cache, "--offline", "--terminfo", "--serve",
            env={**os.environ, "PATH": str(tools)})
    assert r.returncode == 2 and "missing build tool: tic" in r.stderr
    assert not dest.exists() and list(cache.iterdir()) == []
    assert "Abre en este equipo" not in r.stdout

    sys.path.insert(0, str(lab))
    main = runpy.run_path(builder)["main"]
    for number, (argv, stage_flags) in enumerate((
        ([], []), (["--terminfo"], ["--local-tty-terminfo"]),
        (["--c1"], ["--local-mixed-c1"]),
        (["--c1","--terminfo"], ["--local-mixed-c1","--local-tty-terminfo"]),
    )):
        out = root / f"build-{number}"
        invocations = []
        def execute(cmd, **kwargs):
            invocations.append([str(word) for word in cmd])
            if Path(cmd[1]).name == "preparar-java-desktop-ui.sh":
                Path(cmd[2]).mkdir()
            return subprocess.CompletedProcess(cmd, 0, stdout="go version go1.24.0 linux/amd64\n")
        with patch.object(sys,"argv",[str(builder),str(out),"--cache",str(cache),"--offline",*argv]), \
             patch("shutil.which",return_value="/stub"), patch("subprocess.run",side_effect=execute), \
             patch.dict(main.__globals__,{"prepare_v86":lambda *args: None,"prepare_debs":lambda *args: None}):
            main()
        stage = [cmd[2:-3] for cmd in invocations if Path(cmd[1]).name=="stage.py"]
        assert stage==[["--offline","--local-jar-loader","--local-x11-wide",*stage_flags]]
        assert out.is_dir()
print("APKC_DESKTOP_TERMINFO_CLI_ROUTING_REUSE_JAVAFX_AND_TIC_PREFLIGHT_OK")
