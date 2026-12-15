package main

import (
	"archive/zip"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestOptionalC1ExactArgsAndDefault(t *testing.T) {
	permit, deny := func() bool { return true }, func() bool { return false }
	args, mixed, ok := launchConfigWithC1([]string{"--mixed-x11-c1"}, permit)
	want := []string{"-Xmixed", "-XX:TieredStopAtLevel=1", "-XX:CICompilerCount=1",
		"-XX:ReservedCodeCacheSize=16m", "-XX:ActiveProcessorCount=1", "-Xmx96m", "-Djava.awt.headless=false",
		"-Dfile.encoding=UTF-8", "-Dsun.stdout.encoding=UTF-8", "-Dsun.stderr.encoding=UTF-8",
		"-jar", "/mnt/apkc-input/app.jar"}
	if !ok || !mixed || !slices.Equal(args, want) {
		t.Fatalf("C1 launch = %#v, mixed %t, ok %t", args, mixed, ok)
	}
	args, mixed, ok = launchConfigWithC1([]string{"--mixed-x11-c1", "example.valid"}, permit)
	wantModule := append(append([]string(nil), want[:len(want)-2]...),
		"--module-path", "/mnt/apkc-input/app.jar", "--module", "example.valid")
	if !ok || !mixed || !slices.Equal(args, wantModule) {
		t.Fatalf("C1 module = %#v, mixed %t, ok %t", args, mixed, ok)
	}
	if args, _, ok := launchConfigWithC1([]string{"--mixed-x11-c1"}, deny); ok || args != nil {
		t.Fatal("missing marker fell through to launch")
	}
	for _, cli := range [][]string{nil, {"--mixed-x11"}, {"--pinned-d8"}} {
		args, _, ok := launchConfigWithC1(cli, func() bool { t.Fatal("default asked for C1"); return false })
		if !ok || args[0] != "-Xint" {
			t.Fatalf("default changed: %v => %v", cli, args)
		}
	}
}

func TestOptionalC1RejectsMixedFlagsAndInheritedEnvironment(t *testing.T) {
	for _, cli := range [][]string{
		{"--mixed-x11-c1", "--terminal-argv"}, {"--mixed-x11-c1", "--pinned-d8"},
		{"--mixed-x11-c1", "--mixed-x11-c1"}, {"--mixed-x11-c1", "-Xmx900m"},
		{"--mixed-x11-c1", "-Djava.home=/tmp"}, {"--mixed-x11-c1", "-javaagent:/tmp/x.jar"},
		{"--mixed-x11-c1", "@argfile"}, {"--mixed-x11-c1", "/tmp/elsewhere.jar"},
		{"--mixed-x11-c1", "example.valid", "app-owned"},
		{"--mixed-x11", "--mixed-x11-c1"}, {"--terminal-argv", "--mixed-x11-c1"},
		{"--pinned-d8", "--mixed-x11-c1"},
	} {
		if args, _, ok := launchConfigWithC1(cli, func() bool { return true }); ok || args != nil {
			t.Fatalf("unexpected launch for %q: %q", cli, args)
		}
	}
	for _, key := range []string{"JDK_JAVA_OPTIONS", "_JAVA_OPTIONS", "JAVA_TOOL_OPTIONS", "CLASSPATH",
		"LD_PRELOAD", "DISPLAY", "XAUTHORITY", "HOME", "TERMINFO", "USER"} {
		t.Setenv(key, "unsafe-environment-not-inherited")
	}
	for _, entry := range launchEnvironment(true, false) {
		if strings.Contains(entry, "unsafe-environment-not-inherited") {
			t.Fatalf("inherited %q", entry)
		}
	}
}

func TestOptionalC1NeedsExactProtectedMarker(t *testing.T) {
	for _, variant := range []string{"exact", "absent", "wrong-owner", "writable-parent",
		"symlink-parent", "symlink-marker", "writable-marker", "not-regular", "fifo",
		"wrong-token", "trailing", "short"} {
		t.Run(variant, func(t *testing.T) {
			root := t.TempDir()
			owner := uint32(os.Getuid())
			marker := filepath.Join(root, mixedC1Marker)
			must := func(err error) {
				t.Helper()
				if err != nil {
					t.Fatal(err)
				}
			}
			must(os.Chmod(root, 0755))
			switch variant {
			case "absent":
			case "not-regular":
				must(os.Mkdir(marker, 0555))
			case "fifo":
				must(syscall.Mkfifo(marker, 0444))
			case "symlink-marker":
				target := filepath.Join(root, "target")
				must(os.WriteFile(target, []byte("1\n"), 0444))
				must(os.Symlink(target, marker))
			default:
				raw := "1\n"
				if variant == "wrong-token" {
					raw = "2\n"
				}
				if variant == "trailing" {
					raw = "1\nx"
				}
				if variant == "short" {
					raw = "1"
				}
				must(os.WriteFile(marker, []byte(raw), 0444))
			}
			if variant == "wrong-owner" {
				owner++
			}
			if variant == "writable-parent" {
				must(os.Chmod(root, 0777))
			}
			if variant == "writable-marker" {
				must(os.Chmod(marker, 0644))
			}
			if variant == "symlink-parent" {
				link := filepath.Join(t.TempDir(), "opt")
				must(os.Symlink(root, link))
				root = link
			}
			if got := mixedC1Enabled(root, owner); got != (variant == "exact") {
				t.Fatalf("marker %s accepted=%t", variant, got)
			}
		})
	}
}

// Only the executable and app path are substituted with local trusted fixtures.
// This exercises argument interpretation, not Chrome or Debian i386 isolation.
func TestOptionalC1HostOpenJDK(t *testing.T) {
	java := os.Getenv("APKC_TTY_TEST_JAVA")
	if java == "" {
		t.Skip("set host OpenJDK path")
	}
	d := t.TempDir()
	cmd := exec.Command(java, "-m", "jdk.compiler/com.sun.tools.javac.Main", "-d", d, "fixtures/BoundedC1.java")
	cmd.Env = []string{"PATH=/usr/bin:/bin", "LANG=C.UTF-8"}
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("compile: %v %s", err, out)
	}
	app := filepath.Join(d, "fixture.jar")
	f, err := os.Create(app)
	if err != nil {
		t.Fatal(err)
	}
	z := zip.NewWriter(f)
	manifest, err := z.Create("META-INF/MANIFEST.MF")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := manifest.Write([]byte("Manifest-Version: 1.0\r\nMain-Class: BoundedC1\r\n\r\n")); err != nil {
		t.Fatal(err)
	}
	content, err := os.ReadFile(filepath.Join(d, "BoundedC1.class"))
	if err != nil {
		t.Fatal(err)
	}
	class, err := z.Create("BoundedC1.class")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := class.Write(content); err != nil {
		t.Fatal(err)
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"JDK_JAVA_OPTIONS", "_JAVA_OPTIONS", "JAVA_TOOL_OPTIONS"} {
		t.Setenv(key, "-invalid-option-that-must-not-reach-Java")
	}
	args, mixed, ok := launchConfigWithC1([]string{"--mixed-x11-c1"}, func() bool { return true })
	if !ok || !mixed || args[len(args)-1] != "/mnt/apkc-input/app.jar" {
		t.Fatal("fixture did not obtain the guest preset")
	}
	args[len(args)-1] = app
	cmd = exec.Command(java, args...)
	cmd.Dir = d
	cmd.Env = launchEnvironment(mixed, false)
	p := startTestPeer(t, cmd, 10*time.Second)
	if frame := p.next(t); frame != "APKC_TTY_READY 24 80" {
		t.Fatal(frame)
	}
	p.expect(t, "APKC_OPTIONAL_C1_FIXED_VM_OPTIONS_PTY_OK")
	p.exit(t, "APKC_TTY_EXIT 0")
}
