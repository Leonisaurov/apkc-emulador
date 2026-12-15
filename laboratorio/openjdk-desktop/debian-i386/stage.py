"""Rebuild a test ext2 disk and boot capsule from hash-locked Debian archives; never run maintainer scripts."""

import argparse
import concurrent.futures
import hashlib
import json
import os
import re
from pathlib import Path
import shutil
import subprocess
import sys
import tempfile
import zipfile
from urllib.parse import urlparse

HERE = Path(__file__).resolve().parent
sys.path.insert(0, str(HERE.parents[1]))
from desktop_pins import XCALC_DEB_SIZE, XCALC_DEB_SHA256

def sha256(path):
    with path.open("rb") as f:
        return hashlib.file_digest(f, "sha256").hexdigest()


C1_MARKER = "/opt/apkc-mixed-x11-c1-v1"
C1_RECEIPT = "/opt/apkc-mixed-x11-c1-broker.sha256"
C1_BROKER = "/opt/apkc-tty"


def seal_mixed_c1(debugfs, disk, broker_digest):
    """mke2fs -d copies host owner IDs; normalize the exact protected guest paths."""
    protected = {
        "/opt": "0040755", "/init": "0100555",
        C1_BROKER: "0100555", C1_MARKER: "0100444", C1_RECEIPT: "0100444",
        "/opt/swing-frame.jar": "0100444", "/opt/apkc-mixed-x11-v1": "0100444",
    }
    commands = "".join(
        f"set_inode_field {path} uid 0\nset_inode_field {path} gid 0\n"
        f"set_inode_field {path} mode {mode}\n" for path, mode in protected.items()
    )
    subprocess.run([debugfs, "-w", "-f", "/dev/stdin", str(disk)], input=commands,
                   check=True, text=True, capture_output=True, timeout=20)

    def read(command):
        return subprocess.run([debugfs, "-R", command, str(disk)], check=True,
                              capture_output=True, timeout=10).stdout

    # debugfs can report an invalid operation and still return 0.
    for path, mode in protected.items():
        info = read("stat " + path).decode("ascii")
        expected_type = "directory" if path == "/opt" else "regular"
        if (not re.search(rf"Type:\s+{expected_type}\s+Mode:\s+{mode[-4:]}\s", info)
                or not re.search(r"User:\s+0\s+Group:\s+0\s", info)):
            raise ValueError(f"C1 image could not seal {path}")
    if (read("cat " + C1_MARKER) != b"1\n"
            or read("cat " + C1_RECEIPT) != (broker_digest + "\n").encode("ascii")
            or hashlib.sha256(read("cat " + C1_BROKER)).hexdigest() != broker_digest):
        raise ValueError("C1 image marker or broker digest is invalid")


def prepare_package(row, cache, offline):
    filename = row["Package"] + ".deb"
    if Path(filename).name != filename or row["Architecture"] not in ("i386", "all"):
        raise ValueError("unexpected package lock entry: " + filename)
    destination = cache / filename

    def verified(path):
        return path.is_file() and path.stat().st_size == row["Size"] and             sha256(path) == row["SHA256"]

    if verified(destination):
        return destination
    if offline:
        raise ValueError("missing or invalid locked file: " + filename)
    address = urlparse(row["URL"])
    if address.scheme != "https" or address.netloc != "deb.debian.org" or             not address.path.startswith(("/debian/pool/", "/debian-security/pool/")):
        raise ValueError("not a Debian archive pool address: " + row["URL"])
    with tempfile.NamedTemporaryFile(prefix=filename, dir=cache) as blob:
        subprocess.run(["curl", "--fail", "--silent", "--show-error",
                        "--proto", "=https", "--tlsv1.2", "--max-time", "120",
                        "--retry", "2", "--output", blob.name, row["URL"]], check=True)
        tmp = Path(blob.name)
        if not verified(tmp):
            raise ValueError("package hash/length mismatch: " + filename)
        shutil.copyfile(tmp, destination)
    return destination


def stage_terminal_terminfo(root):
    """Stage only the compiled APKC data and its receipt, not ncurses tools."""
    source = HERE.parents[1] / "terminal/terminfo/apkc-256color.ti"
    with tempfile.TemporaryDirectory(prefix="apkc-terminfo-build-") as work:
        out = Path(work)
        env = {"PATH": os.environ.get("PATH", os.defpath), "HOME": work, "LC_ALL": "C"}
        subprocess.run(["tic", "-x", "-o", work, str(source)], env=env, check=True)
        entry = out / "a/apkc-256color"
        if ({file.relative_to(out).as_posix() for file in out.rglob("*")} !=
                {"a", "a/apkc-256color"} or (out / "a").is_symlink() or
                entry.is_symlink() or not entry.is_file() or not 2 <= entry.stat().st_size <= 4096 or
                entry.read_bytes()[:2] != b"\x1e\x02"):
            raise ValueError("tic did not produce exactly the intended APKC terminfo record")
        profile = root / "opt/apkc-terminfo"
        profile.mkdir()
        (profile / "a").mkdir()
        staged = profile / "a/apkc-256color"
        shutil.copyfile(entry, staged)
        marker = profile / "v1.sha256"
        marker.write_text(sha256(staged) + "\n", encoding="ascii")
        for file in (staged, marker):
            file.chmod(0o444)
        for directory in (profile / "a", profile):
            directory.chmod(0o555)


def javafx_packages(directory):
    """Resolve only the two archive pins recorded from Debian's signed index."""
    rows = (HERE / "javafx-fixture/debs.lock").read_text().splitlines()
    found = {}
    for line in rows:
        name, version, arch, url, size, digest = line.split("\t")
        archive = directory / Path(url).name
        if (version != "11.0.11+1-3" or not archive.is_file()
                or archive.stat().st_size != int(size) or sha256(archive) != digest):
            raise ValueError(f"OpenJFX package does not match the reviewed Debian pin: {name}")
        found[(name, arch)] = archive
    if set(found) != {("libopenjfx-java", "all"), ("libopenjfx-jni", "i386")}:
        raise ValueError("unexpected OpenJFX package set")
    return tuple(found.values())


def stage_javafx(archives, working, root, javac, output):
    extracted = working / "javafx-debs"
    for archive in archives:
        subprocess.run(["dpkg-deb", "-x", str(archive), str(extracted)], check=True)
    profile = root / "opt/apkc-fx"
    jars, jni = profile / "jars", profile / "jni"
    jars.mkdir(parents=True)
    jni.mkdir()
    modules = ("javafx-base-11.jar", "javafx-graphics-11.jar", "javafx-controls-11.jar", "javafx-fxml-11.jar")
    for name in modules:
        shutil.copyfile(extracted / "usr/share/java" / name, jars / name)
    for name in ("decora_sse", "glass", "glassgtk2", "javafx_font", "javafx_font_freetype",
                 "javafx_font_pango", "javafx_iio", "prism_common", "prism_sw"):
        lib = f"lib{name}.so"
        shutil.copyfile(extracted / "usr/lib/i386-linux-gnu/jni" / lib, jni / lib)
    classes = working / "javafx-classes"
    classes.mkdir()
    subprocess.run([javac, "-source", "11", "-target", "11", "-proc:none",
                    "-cp", os.pathsep.join(str(jars / name) for name in modules),
                    "-d", str(classes), str(HERE / "javafx-fixture/FxColor.java")], check=True)
    for directory in (profile, jars, jni):
        directory.chmod(0o755)
    for file in (*jars.iterdir(), *jni.iterdir()):
        file.chmod(0o644)
    demo = output / "fxcolor.jar"
    with zipfile.ZipFile(demo, "w") as bundle:
        bundle.writestr(zipfile.ZipInfo("META-INF/MANIFEST.MF"),
                        "Manifest-Version: 1.0\r\nMain-Class: FxColor\r\n\r\n")
        for name in ("FxColor.class", "FxColor$Window.class"):
            bundle.writestr(zipfile.ZipInfo(name), (classes / name).read_bytes())
        bundle.writestr(zipfile.ZipInfo("FxColor.fxml"), (HERE / "javafx-fixture/FxColor.fxml").read_bytes())
    pin = sha256(demo)
    (profile / "demo.sha256").write_text(pin + "\n", encoding="ascii")
    (profile / "demo.sha256").chmod(0o644)
    return pin


D8_PIN = "59753e70a74f918389cc87f1b7d66b5c0862932559167425708ded159e3de439"
D8_SIZE = 16_628_796


def d8_matches(path):
    return path.is_file() and not path.is_symlink() and path.stat().st_size == D8_SIZE and sha256(path) == D8_PIN


def stage_d8(archive, base):
    profile = base / "opt/apkc-d8"
    profile.mkdir()
    target = profile / "r8lib.jar"
    shutil.copyfile(archive, target)
    if not d8_matches(target):
        raise ValueError("the staged D8 bytes do not match the source pin")
    comp = [shutil.which("javac")] if shutil.which("javac") else [
        "java", "-m", "jdk.compiler/com.sun.tools.javac.Main"]
    with tempfile.TemporaryDirectory(prefix="d8-compile-") as dest:
        subprocess.run([*comp, "-source", "8", "-target", "8", "-d", dest,
                        str(HERE / "d8-proof/Hello.java")], check=True)
        shutil.copyfile(Path(dest, "witness/Hello.class"), profile / "Hello.class")
        subprocess.run([*comp, "-source", "17", "-target", "17", "-cp", str(target),
                        "-d", dest, str(HERE / "d8-proof/D8GuestWitness.java")], check=True)
        with zipfile.ZipFile(profile / "witness.jar", "x") as out:
            out.writestr(zipfile.ZipInfo("D8GuestWitness.class"), Path(dest, "D8GuestWitness.class").read_bytes())
    for file in profile.iterdir():
        file.chmod(0o444)
    profile.chmod(0o555)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("cache", type=Path)
    parser.add_argument("fixture", type=Path, help="locally compiled trusted OpenJDK Swing fixture JAR")
    parser.add_argument("output", type=Path, help="destination directory for desktop.ext2 and boot.gz")
    parser.add_argument("--mke2fs", default="mke2fs")
    parser.add_argument("--debugfs", default="debugfs", help="metadata tool for the optional sealed C1 disk")
    parser.add_argument("--visible-fixture", action="store_true",
                        help="the supplied trusted JAR is SwingGuestSerialDisplay")
    parser.add_argument("--offline", action="store_true", help="reject missing packages; no download")
    parser.add_argument("--local-jar-loader", action="store_true",
                        help="run a preflight-bounded JAR loaded in the guest optical drive")
    x11 = parser.add_mutually_exclusive_group()
    x11.add_argument("--local-x11-xcalc", type=Path,
                     help="official Debian x11-apps_7.7+9_i386.deb; enable only XCalc")
    x11.add_argument("--local-x11-fixture", action="store_true",
                        help="also approve only the authored libX11 executable for the local selector")
    parser.add_argument("--local-x11-wide", action="store_true",
                        help="allow fixed 1024x768 only for local Java window sessions")
    parser.add_argument("--local-x11-twm", type=Path, help="official Debian i386 twm_1.0.10-1 archive")
    parser.add_argument("--local-tty", action="store_true",
                        help="build the original i386 PTY broker for local JARs")
    java_views = parser.add_mutually_exclusive_group()
    java_views.add_argument("--local-mixed-x11", action="store_true",
                            help="explicitly enable the unified PTY+X11 launcher on a compatible offline disk")
    java_views.add_argument("--legacy-java-views", action="store_true",
                            help="keep the separate launch modes on a standard offline JAR disk")
    parser.add_argument("--local-mixed-c1", action="store_true",
                        help="prepare the optional sealed mixed-X11 C1 preset; leave interpreter as default")
    parser.add_argument("--local-tty-terminfo", action="store_true",
                        help="opt-in APKC terminal capabilities; requires host tic at build time")
    parser.add_argument("--local-javafx-packages", type=Path,
                        help="dedicated FxColor demo image using two pinned offline Debian packages")
    parser.add_argument("--javafx-javac", default="javac", help="compiler for the authored FxColor demo only")
    parser.add_argument("--local-jar-v2", action="store_true",
                        help="advertise 2 MiB main JAR intake for the compiled v2 bridge")
    parser.add_argument("--builtin-d8-proof", type=Path,
                        help="dedicated offline disk for the exact official D8 8.3.37 .class witness")
    args = parser.parse_args()
    standard_java = (args.offline and args.local_jar_loader and not (
        args.local_javafx_packages or args.builtin_d8_proof or
        args.local_x11_fixture or args.local_x11_xcalc))
    if standard_java and not args.legacy_java_views:
        args.local_mixed_x11 = True
        args.local_tty = True
    if args.local_x11_wide and (not args.local_jar_loader or args.local_javafx_packages or args.builtin_d8_proof):
        parser.error("wide X11 requires the local JAR loader, without the isolated JavaFX/D8 profiles")
    if args.local_mixed_x11 and (not (args.local_tty and args.local_jar_loader and args.offline)
            or args.local_javafx_packages or args.builtin_d8_proof
            or args.local_x11_fixture or args.local_x11_xcalc):
        parser.error("mixed X11 requires the offline standard local JAR and PTY, without native ELF, JavaFX or D8")
    if args.local_mixed_c1 and (not args.local_mixed_x11 or not standard_java or args.local_jar_v2):
        parser.error("C1 requires the standard offline mixed local JAR/PTY profile, without JAR intake v2")
    if args.local_mixed_c1 and not shutil.which(args.debugfs):
        parser.error("debugfs is required to seal the optional C1 image")
    if args.local_tty_terminfo and (not args.local_tty or args.builtin_d8_proof or args.local_javafx_packages):
        parser.error("APKC terminfo requires the standard local PTY, without JavaFX or D8")
    if args.builtin_d8_proof:
        if not (args.local_jar_loader and args.local_tty and args.offline) or (
                args.local_javafx_packages or args.local_x11_xcalc or args.local_x11_fixture or args.local_jar_v2):
            parser.error("D8 requires offline local PTY and no other optional profile")
        if not d8_matches(args.builtin_d8_proof):
            parser.error("D8 prebuilt does not match the official 8.3.37 hash/size pin")
    if args.local_jar_v2:
        if not args.local_jar_loader or args.local_javafx_packages:
            parser.error("v2 JAR intake requires --local-jar-loader without a dedicated JavaFX disk")
        try:
            with zipfile.ZipFile(args.fixture) as bridge:
                info = bridge.getinfo("LocalJarGuard.class")
                if not 0 < info.file_size <= 1048576 or b"APKC_LOCAL_JAR_INTAKE_V2" not in bridge.read(info):
                    raise ValueError("v2 guard marker absent")
        except (OSError, KeyError, ValueError, zipfile.BadZipFile):
            parser.error("compile the reviewed v2 bridge before staging v2 JAR intake")

    if args.local_javafx_packages:
        if not args.local_jar_loader or args.local_tty or args.local_x11_xcalc or args.local_x11_fixture:
            parser.error("JavaFX requires a dedicated --local-jar-loader image, without other optional profiles")
        try:
            fx_archives = javafx_packages(args.local_javafx_packages)
        except ValueError as error:
            parser.error(str(error))
    if args.local_tty and not args.local_jar_loader:
        parser.error("the terminal profile requires --local-jar-loader")
    if args.local_x11_twm and not args.local_x11_fixture:
        parser.error("twm requires the exact local X11 fixture profile")
    if args.local_x11_twm and (not args.local_x11_twm.is_file()
            or args.local_x11_twm.stat().st_size != 123_412
            or sha256(args.local_x11_twm) != "baa13f9e011315585b942b4f087c08c3d07c7ab8ea1f608fdeccc52ba6b9954e"):
        parser.error("twm does not match the Debian i386 package pin")
    if args.local_x11_xcalc and (not args.local_x11_xcalc.is_file()
            or args.local_x11_xcalc.stat().st_size != XCALC_DEB_SIZE
            or sha256(args.local_x11_xcalc) != XCALC_DEB_SHA256):
        parser.error("XCalc does not match the Debian i386 package pin")
    if (args.local_x11_fixture or args.local_x11_xcalc) and not args.local_jar_loader:
        parser.error("the local X11 fixture requires --local-jar-loader")
    if args.local_jar_loader and args.visible_fixture:
        parser.error("choose the fixture-only or external-JAR mode")
    args.cache.mkdir(parents=True, exist_ok=True)
    if not args.fixture.is_file() or args.output.exists():
        parser.error("trusted source fixture must exist; output directory must not exist")
    args.output.mkdir(parents=True)
    manifest = json.loads((HERE / "packages.lock.json").read_text())
    with concurrent.futures.ThreadPoolExecutor(max_workers=12) as pool:
        archives = list(pool.map(lambda row: prepare_package(row, args.cache, args.offline), manifest))
    with tempfile.TemporaryDirectory(prefix="debian-jdk-i386-") as working:
        root = Path(working, "root")
        root.mkdir()
        for archive in archives:
            if archive.name == "libc-bin.deb":
                if args.local_jar_loader:
                    # Read the pinned target locale without installing binaries, scripts or config.
                    unpack = Path(working, "locale-only")
                    subprocess.run(["dpkg-deb", "-x", str(archive), str(unpack)], check=True)
                    shutil.copytree(unpack / "usr/lib/locale/C.utf8", root / "opt/apkc-locale/C.utf8")
                continue
            subprocess.run(["dpkg-deb", "-x", str(archive), str(root)], check=True)
        for directory in ("proc", "sys", "dev", "tmp", "run", "opt", "root", "etc/fonts"):
            (root / directory).mkdir(exist_ok=True, parents=True)
        if not (root / "etc/passwd").exists():
            (root / "etc/passwd").write_text("root:x:0:0:root:/root:/bin/sh\n")
        if not (root / "etc/group").exists():
            (root / "etc/group").write_text("root:x:0:\n")
        (root / "etc/hosts").write_text("127.0.0.1 localhost\n")
        (root / "etc/nsswitch.conf").write_text("passwd: files\ngroup: files\nhosts: files\n")
        if not os.path.lexists(root / "bin/sh"):
            (root / "bin/sh").symlink_to("/bin/busybox")
        if args.visible_fixture or args.local_jar_loader:
            shutil.copyfile(args.fixture, root / "opt/swing-frame.jar")
            launcher = "guest-init-local-jar.sh" if args.local_jar_loader else "guest-init-canvas.sh"
            shutil.copyfile(HERE / launcher, root / "init")
            if args.local_jar_v2:
                feature = root / "opt/apkc-jar-intake-v2"
                feature.write_text("2\n", encoding="ascii")
                feature.chmod(0o444)
            if args.local_tty:
                if args.local_mixed_x11:
                    feature = root / "opt/apkc-mixed-x11-v1"
                    feature.write_text("1\n", encoding="ascii")
                    feature.chmod(0o444)
                    if not args.local_mixed_c1:
                        marker = root / "opt/apkc-mixed-x11-argv-v1"
                        marker.write_text("1\n", encoding="ascii")
                        marker.chmod(0o444)
                if args.local_tty_terminfo:
                    stage_terminal_terminfo(root)
                if not args.builtin_d8_proof and not args.local_mixed_c1:
                    marker = root / "opt/apkc-terminal-argv-v1"
                    marker.write_text("1\n", encoding="ascii")
                    marker.chmod(0o444)
                # The only stty staged is the already pinned BusyBox applet.
                # Guest boot checks the applet before advertising it to a JAR.
                stty = root / "bin/stty"
                if os.path.lexists(stty):
                    raise SystemExit("Unexpected pre-existing guest /bin/stty")
                stty.symlink_to("/bin/busybox")
                env = dict(os.environ, CGO_ENABLED="0", GOOS="linux", GOARCH="386", GO386="softfloat")
                subprocess.run(["go", "build", "-trimpath", "-ldflags=-s -w",
                                "-o", str(root / "opt/apkc-tty"), str(HERE / "guest-tty/main.go")],
                               env=env,check=True)
            if args.local_mixed_c1:
                (root / C1_MARKER.removeprefix("/")).write_bytes(b"1\n")
                c1_broker_digest = sha256(root / C1_BROKER.removeprefix("/"))
                (root / C1_RECEIPT.removeprefix("/")).write_text(c1_broker_digest + "\n", encoding="ascii")
            if args.local_x11_wide:
                wide_marker = root / "opt/apkc-x11-screen-wide-v1"
                wide_marker.write_text("1024x768\n", encoding="ascii")
                wide_marker.chmod(0o444)
                if args.local_mixed_x11:
                    combined = root / "opt/apkc-mixed-x11-wide-v1"
                    combined.write_text("1024x768\n", encoding="ascii")
                    combined.chmod(0o444)
            if args.local_x11_xcalc:
                xcalc = Path(working, "xcalc")
                subprocess.run(["dpkg-deb", "-x", str(args.local_x11_xcalc), str(xcalc)], check=True)
                exe = xcalc / "usr/bin/xcalc"
                pin = sha256(exe)
                if pin != "da07d780ffa8bd651d7ccfb3b8523233f7fd636c7bd9f121c8646ce7ab325362":
                    raise ValueError("unexpected XCalc executable hash")
                app_defaults = root / "etc/X11/app-defaults"
                app_defaults.mkdir(parents=True, exist_ok=True)
                for name in ("XCalc", "XCalc-color"):
                    shutil.copyfile(xcalc / "etc/X11/app-defaults" / name, app_defaults / name)
                shutil.copyfile(exe, args.output / "xcalc.elf")
                embedded = root / "opt/apkc-builtin-xcalc"
                shutil.copyfile(exe, embedded)
                embedded.chmod(0o444)  # Only the independently checked copy can execute.
                (root / "opt/apkc-native.sha256").write_text(pin + "\n", encoding="ascii")
                (args.output / "native-profile.sha256").write_text(pin + "\n", encoding="ascii")
            if args.local_x11_fixture:
                exe = args.output / "apkc-native-dialog.elf"
                subprocess.run(["sh", str(HERE / "native-x11/twm/dialog/build-i386.sh"),
                                str(root), str(exe)], check=True)
                if args.local_x11_twm:
                    twm = Path(working, "twm")
                    subprocess.run(["dpkg-deb", "-x", str(args.local_x11_twm), str(twm)], check=True)
                    shutil.copy2(twm / "usr/bin/twm", root / "usr/bin/twm")
                    shutil.copyfile(HERE / "native-x11/twm/twmrc", root / "opt/apkc-test-twmrc")
                pin = sha256(exe) + "\n"
                (root / "opt/apkc-native.sha256").write_text(pin, encoding="ascii")
                (args.output / "native-profile.sha256").write_text(pin, encoding="ascii")
            if args.local_jar_loader:
                with (root / "etc/passwd").open("a") as f:
                    f.write("apkc:x:1000:1000:APKC guest app:/tmp/apkc-user:/bin/sh\n")
                with (root / "etc/group").open("a") as f:
                    f.write("apkc:x:1000:\n")
        else:
            shutil.copyfile(args.fixture, root / "opt/openjdk-swing-desktop.jar")
            shutil.copyfile(HERE / "guest-init.sh", root / "init")
        if args.local_javafx_packages:
            fx_pin = stage_javafx(fx_archives, Path(working), root, args.javafx_javac, args.output)
        if args.builtin_d8_proof:
            stage_d8(args.builtin_d8_proof, root)
        (root / "init").chmod(0o755)
        # No GLX in this Xvfb-only proof: do not stage unused Mesa DRI/LLVM.
        for directory in ("usr/share/doc", "usr/share/man", "usr/share/locale", "usr/lib/i386-linux-gnu/dri"):
            shutil.rmtree(root / directory, ignore_errors=True)
        for pattern in ("libLLVM-15.so*", "libz3.so*"):
            for path in (root / "usr/lib/i386-linux-gnu").glob(pattern):
                path.unlink()
        capsule = Path(working, "boot")
        capsule.mkdir()
        busybox = next(path for path in archives if path.name == "busybox-static.deb")
        subprocess.run(["dpkg-deb", "-x", str(busybox), str(capsule)], check=True)
        (capsule / "dev").mkdir()
        shutil.copyfile(HERE / "disk-bootstrap.sh", capsule / "init")
        (capsule / "init").chmod(0o755)
        subprocess.run([sys.executable, str(HERE / "mkinitrd.py"), str(capsule), str(args.output / "boot.gz")],
                       check=True)
        subprocess.run([args.mke2fs, "-q", "-t", "ext2", "-F", "-b", "4096", "-I", "256", "-m", "0",
                        "-d", str(root), str(args.output / "desktop.ext2"), "114688"], check=True)
    if args.local_mixed_c1:
        seal_mixed_c1(args.debugfs, args.output / "desktop.ext2", c1_broker_digest)
    if args.local_x11_wide:
        (args.output / "x11-wide-profile.sha256").write_text(
            sha256(args.output / "desktop.ext2") + "\n", encoding="ascii")
    if args.local_jar_v2:
        (args.output / "jar-intake-v2.sha256").write_text(
            sha256(args.output / "desktop.ext2") + "\n", encoding="ascii")
    if args.local_x11_xcalc:
        (args.output / "xcalc-profile.sha256").write_text(
            sha256(args.output / "desktop.ext2") + "\n", encoding="ascii")
    if args.local_tty and not args.builtin_d8_proof:
        pin = sha256(args.output / "desktop.ext2") + "\n"
        (args.output / "terminal-profile.sha256").write_text(pin, encoding="ascii")
        if not args.local_mixed_c1:
            (args.output / "terminal-argv-profile.sha256").write_text(pin, encoding="ascii")
    if args.local_mixed_x11:
        pin = sha256(args.output / "desktop.ext2") + "\n"
        (args.output / "mixed-x11-profile.sha256").write_text(pin, encoding="ascii")
        if args.local_mixed_c1:
            (args.output / "mixed-x11-c1-profile.sha256").write_text(pin, encoding="ascii")
        else:
            (args.output / "mixed-x11-argv-profile.sha256").write_text(pin, encoding="ascii")
        if args.local_x11_wide:
            (args.output / "mixed-x11-wide-profile.sha256").write_text(pin, encoding="ascii")
    if args.builtin_d8_proof:
        (args.output / "d8-proof.sha256").write_text(
            sha256(args.output / "desktop.ext2") + "\n" + D8_PIN + "\n", encoding="ascii")
    if args.local_javafx_packages:
        (args.output / "javafx-profile.sha256").write_text(
            sha256(args.output / "desktop.ext2") + "\n" + fx_pin + "\n", encoding="ascii")
    for name in ("boot.gz", "desktop.ext2"):
        path = args.output / name
        print("DEBIAN_I386_STAGED", len(archives), name, path.stat().st_size, sha256(path))


if __name__ == "__main__":
    main()
