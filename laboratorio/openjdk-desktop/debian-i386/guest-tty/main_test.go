package main

import (
	"bufio"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

type testPeer struct {
	in     *io.PipeWriter
	frames chan string
	bytes  strings.Builder
}

func startTestPeer(t *testing.T, cmd *exec.Cmd, limit time.Duration) *testPeer {
	t.Helper()
	control, in := io.Pipe()
	wire, output := io.Pipe()
	peer := &testPeer{in: in, frames: make(chan string, 64)}
	t.Cleanup(func() { in.Close(); wire.Close() })
	go func() { run(control, output, cmd, limit); output.Close(); control.Close() }()
	go func() {
		s := bufio.NewScanner(wire)
		for s.Scan() {
			peer.frames <- s.Text()
		}
		close(peer.frames)
	}()
	return peer
}

func (p *testPeer) next(t *testing.T) string {
	t.Helper()
	select {
	case m, ok := <-p.frames:
		if !ok {
			t.Fatal("unexpected end of framed stream")
		}
		if strings.HasPrefix(m, "APKC_TTY_DATA ") {
			plain, err := base64.StdEncoding.Strict().DecodeString(strings.TrimPrefix(m, "APKC_TTY_DATA "))
			if err != nil || len(plain) == 0 || len(plain) > maxRead {
				t.Fatalf("bad chunk %q: %v", m, err)
			}
			p.bytes.Write(plain)
		}
		return m
	case <-time.After(20 * time.Second):
		t.Fatal("PTY timeout")
	}
	return ""
}
func (p *testPeer) expect(t *testing.T, s string) {
	t.Helper()
	for !strings.Contains(p.bytes.String(), s) {
		if m := p.next(t); strings.HasPrefix(m, "APKC_TTY_ERROR") || strings.HasPrefix(m, "APKC_TTY_EXIT") {
			t.Fatalf("missing %q: %q (%s)", s, p.bytes.String(), m)
		}
	}
}
func (p *testPeer) send(b string) {
	fmt.Fprintf(p.in, "I %s\n", base64.StdEncoding.EncodeToString([]byte(b)))
}
func (p *testPeer) exit(t *testing.T, want string) {
	t.Helper()
	for {
		m := p.next(t)
		if strings.HasPrefix(m, "APKC_TTY_DATA") {
			continue
		}
		if m != want {
			t.Fatalf("got %q; want %q", m, want)
		}
		return
	}
}

func testJar(t *testing.T, env string) *exec.Cmd {
	t.Helper()
	java, path := os.Getenv("APKC_TTY_TEST_JAVA"), os.Getenv(env)
	if java == "" || path == "" {
		t.Skip("set authored OpenJDK fixture paths")
	}
	cmd := exec.Command(java, javaArgs(path)...)
	cmd.Env = append(os.Environ(), "LANG=C", "LC_ALL=C")
	return cmd
}

func TestReadLineOpenJDK(t *testing.T) {
	p := startTestPeer(t, testJar(t, "APKC_TTY_TEST_LINE"), 30*time.Second)
	if m := p.next(t); m != "APKC_TTY_READY 24 80" {
		t.Fatal(m)
	}
	p.expect(t, "Nombre: ")
	p.send("Martín\n")
	p.expect(t, "Hola, Martín\r\n")
	p.exit(t, "APKC_TTY_EXIT 0")
}

func TestAnsiTUIOpenJDK(t *testing.T) {
	p := startTestPeer(t, testJar(t, "APKC_TTY_TEST_TUI"), 30*time.Second)
	if m := p.next(t); m != "APKC_TTY_READY 24 80" {
		t.Fatal(m)
	}
	p.expect(t, "\x1b[2J\x1b[HAPKC-TUI:0\x1b[2;3H")
	p.send("\x1b[A")
	p.expect(t, "APKC-TUI:1")
	fmt.Fprintln(p.in, "R 34 111")
	p.send("r")
	p.expect(t, "APKC-SIZE:34 111")
	p.send("q")
	p.expect(t, "APKC-TUI-FIN")
	p.exit(t, "APKC_TTY_EXIT 0")
}

func TestControlAndBadFrames(t *testing.T) {
	t.Run("interrupt", func(t *testing.T) {
		p := startTestPeer(t, testJar(t, "APKC_TTY_TEST_LINE"), 30*time.Second)
		p.expect(t, "Nombre:")
		p.send("\x03")
		p.exit(t, "APKC_TTY_EXIT 130")
	})
	t.Run("bad-size", func(t *testing.T) {
		p := startTestPeer(t, testJar(t, "APKC_TTY_TEST_LINE"), 30*time.Second)
		p.expect(t, "Nombre:")
		fmt.Fprintln(p.in, "R 0 700")
		p.exit(t, "APKC_TTY_ERROR bad-resize")
	})
	t.Run("bad-input", func(t *testing.T) {
		p := startTestPeer(t, testJar(t, "APKC_TTY_TEST_LINE"), 30*time.Second)
		p.expect(t, "Nombre:")
		fmt.Fprintln(p.in, "I !!!")
		p.exit(t, "APKC_TTY_ERROR input-limit")
	})
}

func TestBoundedOutputDoesNotForgeProtocol(t *testing.T) {
	p := startTestPeer(t, exec.Command("/bin/sh", "-c",
		"printf 'APKC_TTY_EXIT 99\n'; head -c 300000 /dev/zero"), 10*time.Second)
	p.expect(t, "APKC_TTY_EXIT 99\r\n")
	p.exit(t, "APKC_TTY_ERROR output-limit")
	if p.bytes.Len() > maxOutput {
		t.Fatalf("unbounded output size %d", p.bytes.Len())
	}
	if extra, ok := <-p.frames; ok {
		t.Fatalf("data after terminal close: %q", extra)
	}
}

func TestNamedModulePTY(t *testing.T) {
	java, path := os.Getenv("APKC_TTY_TEST_JAVA"), os.Getenv("APKC_TTY_TEST_MODULE")
	if java == "" || path == "" {
		t.Skip("set the authored JPMS fixture paths")
	}
	p := startTestPeer(t, exec.Command(java, javaArgs(path, "example.commandline")...), 30*time.Second)
	if marker := p.next(t); marker != "APKC_TTY_READY 24 80" {
		t.Fatal(marker)
	}
	p.expect(t, "JPMS> ")
	p.send("qué\n")
	p.expect(t, "example.commandline  qué")
	p.exit(t, "APKC_TTY_EXIT 0")
}

func TestPinnedD8HasNoUserArguments(t *testing.T) {
	args, ok := admittedJavaArgs([]string{"--pinned-d8"})
	if !ok || strings.Join(args[len(args)-3:], " ") != "-cp /opt/apkc-d8/witness.jar:/opt/apkc-d8/r8lib.jar D8GuestWitness" {
		t.Fatalf("unexpected fixed Java command %v", args)
	}
	for _, bad := range [][]string{{"--pinned-d8", "anything"}, {"--pinned-d8="}, {"../foo"}, {"foo.jar", "--class-path"}} {
		if _, ok := admittedJavaArgs(bad); ok {
			t.Fatalf("unexpected arbitrary arguments: %v", bad)
		}
	}
	if args, ok := admittedJavaArgs(nil); !ok ||
		strings.Join(args[len(args)-2:], " ") != "-jar /mnt/apkc-input/app.jar" {
		t.Fatalf("ordinary intake changed %v", args)
	}
	if args, ok := admittedJavaArgs([]string{"sample.mod"}); !ok ||
		strings.Join(args[len(args)-4:], " ") != "--module-path /mnt/apkc-input/app.jar --module sample.mod" {
		t.Fatalf("module intake changed %v", args)
	}
}

func TestTerminalArgv(t *testing.T) {
	frame := func(args ...string) []byte {
		raw := append([]byte("ARGV1"), byte(len(args)))
		for _, a := range args {
			raw = append(raw, byte(len(a)>>8), byte(len(a)))
			raw = append(raw, []byte(a)...)
		}
		return raw
	}
	want := []string{"--help", "", "@file", " two words ", "México🙂", strings.Repeat("x", 192), "$(echo not-shell)", "-Xmx1g"}
	got, ok := parseTerminalArgv(frame(want...))
	if !ok || len(got) != len(want) {
		t.Fatalf("valid ARGV1 refused: %q", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("argument %d changed: %q != %q", i, got[i], want[i])
		}
	}
	controls := [][]byte{nil, frame(), frame("\n"), frame("\x00"), frame("\u0085"),
		frame("\xff"), frame("\xed\xa0\x80"), frame(strings.Repeat("x", 193)), frame("x")[:8],
		append(frame("x"), 0), frame("", "", "", "", "", "", "", "", ""),
		frame(strings.Repeat("x", 192), strings.Repeat("x", 192), strings.Repeat("x", 192),
			strings.Repeat("x", 192), strings.Repeat("x", 192), strings.Repeat("x", 192))}
	for i, raw := range controls {
		if _, ok := parseTerminalArgv(raw); ok {
			t.Fatalf("bad frame %d admitted", i)
		}
	}
	if _, ok := terminalCommand([]string{"--terminal-argv", "--pinned-d8"}); ok {
		t.Fatal("arguments accepted by dedicated D8")
	}
}

// Optional host witness: unchanged Maven artifact, no v86 or browser evidence.
func TestTerminalArgvNeverChangesJavaPrefix(t *testing.T) {
	for _, form := range []struct {
		mixed  bool
		module []string
	}{
		{false, nil}, {false, []string{"proof.named"}}, {true, nil}, {true, []string{"proof.named"}},
	} {
		prefix := javaDisplayArgs("/mnt/apkc-input/app.jar", form.mixed, form.module...)
		raw := []byte{'A', 'R', 'G', 'V', '1', 2, 0, 2, '@', 'x', 0, 2, '-', 'X'}
		got, ok := appendTerminalJavaArgs(prefix, raw)
		if !ok || len(got) != len(prefix)+2 || strings.Join(got[:len(prefix)], "|") != strings.Join(prefix, "|") ||
			got[len(prefix)] != "@x" || got[len(prefix)+1] != "-X" {
			t.Fatalf("launcher boundary changed: %q", got)
		}
	}
}

func TestPicocliArgvThroughPTY(t *testing.T) {
	java, jar := os.Getenv("APKC_TTY_TEST_JAVA"), os.Getenv("APKC_TTY_TEST_PICOCLI")
	if java == "" || jar == "" {
		t.Skip("set OpenJDK and pinned Picocli paths")
	}
	info, err := os.Stat(jar)
	if err != nil || info.Size() != 417640 {
		t.Fatal("unexpected Picocli size")
	}
	contents, err := os.ReadFile(jar)
	if err != nil || fmt.Sprintf("%x", sha256.Sum256(contents)) != "f86e30fffd10d2b13b8caa8d4b237a7ee61f2ffccf5b1941de718b765d235bf8" {
		t.Fatal("unexpected Picocli digest")
	}
	for _, test := range []struct {
		name        string
		args        []string
		wantMissing bool
	}{
		{"no-argv", javaArgs(jar), true},
		{"help", nil, false},
		{"literal-space", nil, true},
	} {
		t.Run(test.name, func(t *testing.T) {
			args := test.args
			if args == nil {
				arg := "--help"
				if test.name == "literal-space" {
					arg += " extra"
				}
				wire := append([]byte("ARGV1\x01\x00"), byte(len(arg)))
				var ok bool
				args, ok = appendTerminalJavaArgs(javaArgs(jar), append(wire, arg...))
				if !ok {
					t.Fatal("valid frame rejected")
				}
			}
			dir := t.TempDir()
			cmd := exec.Command(java, args...)
			cmd.Dir = dir
			cmd.Env = []string{"PATH=/usr/bin:/bin", "HOME=" + dir, "TMPDIR=" + dir, "LANG=C.UTF-8", "TERM=xterm"}
			p := startTestPeer(t, cmd, 10*time.Second)
			if m := p.next(t); m != "APKC_TTY_READY 24 80" {
				t.Fatal(m)
			}
			p.expect(t, "Generates a bash completion script for the specified command class.")
			p.exit(t, "APKC_TTY_EXIT 0")
			if got := strings.Contains(p.bytes.String(), "Missing required parameter: '<commandLineFQCN>'"); got != test.wantMissing {
				t.Fatalf("argument distinction missing=%v, output=%q", got, p.bytes.String())
			}
			files, err := os.ReadDir(dir)
			if err != nil || len(files) != 0 {
				t.Fatal("CLI emitted files")
			}
		})
	}
}

func TestOptionalTerminfoProfile(t *testing.T) {
	for _, name := range []string{"valid", "absent", "missing-marker", "bad-digest", "bad-data",
		"writable-marker", "writable-data", "writable-directory", "linked-marker", "linked-data",
		"linked-directory", "wrong-owner", "oversize-data", "pinned-D8"} {
		t.Run(name, func(t *testing.T) {
			root := filepath.Join(t.TempDir(), "apkc-terminfo")
			owner := uint32(os.Getuid())
			pinned := name == "pinned-D8"
			want := []string{"TERM=xterm"}
			if name == "valid" {
				want = []string{"TERM=apkc-256color", "TERMINFO=" + root}
			}
			if name != "absent" {
				dir := filepath.Join(root, "a")
				if err := os.MkdirAll(dir, 0755); err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() {
					os.Chmod(root, 0755)
					os.Chmod(dir, 0755)
				})
				data := filepath.Join(dir, "apkc-256color")
				marker := filepath.Join(root, "v1.sha256")
				raw := []byte{0x1e, 0x02, 0x03} // fixture shape only; native tic tested separately
				if name == "bad-data" {
					raw[0] = 0
				}
				if name == "oversize-data" {
					raw = append(raw, make([]byte, 4096)...)
				}
				receipt := fmt.Sprintf("%x\n", sha256.Sum256(raw))
				if name == "bad-digest" {
					receipt = strings.Repeat("0", 64) + "\n"
				}
				write := func(path string, bytes []byte, mode os.FileMode, link bool) {
					t.Helper()
					target := path
					if link {
						target = path + ".target"
					}
					if err := os.WriteFile(target, bytes, mode); err != nil {
						t.Fatal(err)
					}
					if link {
						if err := os.Symlink(target, path); err != nil {
							t.Fatal(err)
						}
					}
				}
				dataMode, markerMode := os.FileMode(0444), os.FileMode(0444)
				if name == "writable-data" {
					dataMode = 0644
				}
				if name == "writable-marker" {
					markerMode = 0644
				}
				write(data, raw, dataMode, name == "linked-data")
				if name != "missing-marker" {
					write(marker, []byte(receipt), markerMode, name == "linked-marker")
				}
				if name == "linked-directory" {
					if err := os.Rename(dir, dir+".target"); err != nil {
						t.Fatal(err)
					}
					if err := os.Symlink(dir+".target", dir); err != nil {
						t.Fatal(err)
					}
				}
				if name != "writable-directory" {
					if err := os.Chmod(dir, 0555); err != nil {
						t.Fatal(err)
					}
				}
				if err := os.Chmod(root, 0555); err != nil {
					t.Fatal(err)
				}
				if name == "wrong-owner" {
					owner++
				}
			}
			if got := terminalTypeEnv(root, owner, pinned); !slices.Equal(got, want) {
				t.Fatalf("terminal env = %q, want %q", got, want)
			}
		})
	}
}

func TestMixedX11LaunchIsExplicitAndFixed(t *testing.T) {
	t.Setenv("DISPLAY", "hostile:42")
	t.Setenv("XAUTHORITY", "/arbitrary-host-file")
	ordinary, mixed, ok := launchConfig(nil)
	if !ok || mixed || !slices.Contains(ordinary, "-Djava.awt.headless=true") {
		t.Fatalf("ordinary PTY changed: %t %t %v", mixed, ok, ordinary)
	}
	args, mixed, ok := launchConfig([]string{"--mixed-x11"})
	want := []string{"-Xint", "-XX:ActiveProcessorCount=1", "-Xmx96m", "-Djava.awt.headless=false",
		"-Dfile.encoding=UTF-8", "-Dsun.stdout.encoding=UTF-8", "-Dsun.stderr.encoding=UTF-8",
		"-jar", "/mnt/apkc-input/app.jar"}
	if !ok || !mixed || !slices.Equal(args, want) {
		t.Fatalf("unexpected mixed JVM invocation: %v", args)
	}
	args, mixed, ok = launchConfig([]string{"--mixed-x11", "example.valid"})
	if !ok || !mixed || !slices.Equal(args[len(args)-4:], []string{"--module-path",
		"/mnt/apkc-input/app.jar", "--module", "example.valid"}) {
		t.Fatalf("unexpected mixed module invocation: %v", args)
	}
	for _, argv := range [][]string{{"--mixed-x11", "--pinned-d8"}, {"--mixed-x11", "--terminal-argv", "--pinned-d8"},
		{"--mixed-x11", "--terminal-argv", "--terminal-argv"},
		{"--mixed-x11", "-Djava.home=/tmp"}, {"--mixed-x11", "/tmp/path.jar"},
		{"--mixed-x11", "one.module", "other.module"}, {"--terminal-argv", "--mixed-x11"}} {
		if _, _, ok := launchConfig(argv); ok {
			t.Fatalf("unsafe mixed argument accepted: %q", argv)
		}
	}
	mixedEnv, ordinaryEnv := launchEnvironment(true, false), launchEnvironment(false, false)
	for _, value := range []string{"DISPLAY=:81", "XAUTHORITY=/tmp/apkc-user/.Xauthority"} {
		if !slices.Contains(mixedEnv, value) || slices.Contains(ordinaryEnv, value) {
			t.Fatalf("incorrect X11 mode env: %s", value)
		}
	}
	for _, entries := range [][]string{mixedEnv, ordinaryEnv} {
		for _, env := range entries {
			if strings.Contains(env, "hostile") || strings.Contains(env, "arbitrary-host") {
				t.Fatal("inherited untrusted display")
			}
		}
	}
}
