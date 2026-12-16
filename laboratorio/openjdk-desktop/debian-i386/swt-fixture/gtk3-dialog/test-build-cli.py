"""Test offline SWT profile routing and the dedicated verification, without booting a VM."""
import hashlib
from pathlib import Path
import runpy
import subprocess
import sys
import tempfile
from unittest.mock import patch

lab = Path(__file__).resolve().parents[4]
sys.path.insert(0, str(lab))
builder = lab / "build-java-desktop-local.py"
verify_main = lab / "verify-java-desktop-dist.py"
from desktop_pins import SWT_PROBE, SWT_PROFILE


def cli(*args):
    return subprocess.run([sys.executable, "-O", builder, *args], check=False,
                          capture_output=True, text=True)


with tempfile.TemporaryDirectory() as work:
    root = Path(work)
    target, cache, jdk = root / "dist", root / "cache", root / "jdk"
    swt = ["--swt-cache", str(cache), "--swt-jdk", str(jdk)]
    for argv, text in (
        (swt, "requires --offline"),
        (swt[:2] + ["--offline"], "are required together"),
        (swt[-2:] + ["--offline"], "are required together"),
        (swt + ["--offline", "--c1"], "cannot be combined"),
        (swt + ["--offline", "--terminfo"], "cannot be combined"),
        (swt + ["--offline", "--jar-intake-v2"], "cannot be combined"),
        (swt + ["--offline", "--javafx-cache", str(cache)], "cannot be combined"),
        (swt + ["--offline", "--reuse", "--serve"], "does not accept build options"),
    ):
        result = cli(target, *argv)
        assert result.returncode == 2 and text in result.stderr, result.stderr
        assert not target.exists()

    (jdk / "bin").mkdir(parents=True)
    for tool in ("javac", "jar"):
        (jdk / "bin" / tool).touch(mode=0o755)

    main = runpy.run_path(builder)["main"]
    inputs = (cache / "eclipse.zip", cache / "addons")
    witness = b"fixture"
    final_disk = bytes(513)
    trace = []
    def execute(command, **kwargs):
        trace.append([str(value) for value in command])
        tool = Path(command[1]).name
        if tool == "stage.py":
            out = Path(command[-1])
            out.mkdir()
            (out / "desktop.ext2").write_bytes(b"legacy")
            (out / "boot.gz").write_bytes(b"boot")
        if tool == "prepare-local.py":
            assert tuple(command[2:4]) == inputs
            assert list(command[7:]) == ["--base-sha256", hashlib.sha256(b"legacy").hexdigest()]
            out = Path(command[6])
            out.mkdir()
            (out / "desktop.ext2").write_bytes(final_disk)
            (out / SWT_PROBE).write_bytes(witness)
        if tool == "preparar-java-desktop-ui.sh":
            (Path(command[2]) / "java-desktop").mkdir(parents=True)
        if tool == "preparar-java-desktop.py":
            profile = Path(command[-1])
            assert not (profile.parent / "guest" / "desktop.ext2").exists()
            frontend = Path(command[2]) / "java-desktop"
            (frontend / "guest-disk").write_bytes((profile / "desktop.ext2").read_bytes())
        return subprocess.CompletedProcess(command, 0, stdout="go version go1.24.0 linux/amd64\n")

    with patch.object(sys, "argv", [str(builder), str(target), "--cache", str(cache), "--offline", *swt]), \
         patch("shutil.which", return_value="/stub"), patch("subprocess.run", side_effect=execute), \
         patch.dict(main.__globals__, {"prepare_v86": lambda *args: None, "prepare_debs": lambda *args: None,
                                      "verify_swt_cache": lambda *args: inputs}):
        main()
    staged = [cmd[2:-3] for cmd in trace if Path(cmd[1]).name == "stage.py"]
    assert staged == [["--offline", "--local-jar-loader", "--legacy-java-views"]]
    checks = [cmd[3:] for cmd in trace if Path(cmd[1]).name == verify_main.name]
    assert checks == [["--expect-swt-gtk3"]]
    assert (target / SWT_PROBE).read_bytes() == witness
    pin = hashlib.sha256(final_disk).hexdigest() + "\n"
    assert (target / SWT_PROFILE).read_text() == pin

    def rejected(fn, text):
        try:
            fn()
        except SystemExit as error:
            assert text in str(error), str(error)
        else:
            raise AssertionError("unexpected admission")

    verifier = runpy.run_path(verify_main)["verify_swt"]
    with patch.dict(verifier.__globals__, {"SWT_PROBE_SHA256": hashlib.sha256(witness).hexdigest()}):
        verifier(target, {})
        for capability in ("ttyVersion", "x11WideVersion", "javafxSha256"):
            rejected(lambda: verifier(target, {capability: 1}), "no debe anunciar")
        (target / SWT_PROFILE).write_text("0" * 64 + "\n")
        rejected(lambda: verifier(target, {}), "guest-disk")
        (target / SWT_PROFILE).write_text(pin)
        (target / SWT_PROBE).write_bytes(witness.upper())
        rejected(lambda: verifier(target, {}), SWT_PROBE)
print("APKC_DESKTOP_SWT_OFFLINE_ROUTING_AND_PROFILE_PIN_CHECKS_OK")
