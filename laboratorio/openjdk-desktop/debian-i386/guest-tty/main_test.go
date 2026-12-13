package main

import (
	"bufio"
	"encoding/base64"
	"fmt"
	"io"
	"os"
	"os/exec"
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
