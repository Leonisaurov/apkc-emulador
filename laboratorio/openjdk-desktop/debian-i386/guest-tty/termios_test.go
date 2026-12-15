//go:build linux

package main

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"os/exec"
	"syscall"
	"testing"
	"time"
	"unsafe"
)

func TestGuestPTYLineDiscipline(t *testing.T) {
	stty, err := exec.LookPath("stty")
	if err != nil {
		t.Skip("host stty unavailable")
	}
	cmd := exec.Command(os.Args[0], "-test.run=^TestPTYLineDisciplineChild$")
	cmd.Env = append(os.Environ(), "APKC_TTY_STTY_TEST_CHILD="+stty)
	p := startTestPeer(t, cmd, 15*time.Second)
	if got := p.next(t); got != "APKC_TTY_READY 24 80" {
		t.Fatal(got)
	}
	p.expect(t, "COOKED-READY\r\n")
	p.send("holax\x7f!\r")
	p.expect(t, "COOKED=686f6c61210a\r\n")
	p.expect(t, "RAW-READY\n")
	p.send("\x1b[A\r\x03\x04\x00\x80")
	p.expect(t, "RAW=1b5b410d03040080\n")
	p.expect(t, "CBREAK-READY\r\n")
	p.send("s")
	p.expect(t, "CBREAK=73\r\n")
	p.expect(t, "ECHO-READY\r\n")
	p.send("con eco\r")
	p.expect(t, "con eco\r\nECHO=636f6e2065636f0a\r\n")
	p.exit(t, "APKC_TTY_EXIT 0")
	if bytes.Count([]byte(p.bytes.String()), []byte("con eco\r\n")) != 1 {
		t.Fatalf("echo not exactly once: %q", p.bytes.String())
	}
}

func TestPTYLineDisciplineChild(t *testing.T) {
	stty := os.Getenv("APKC_TTY_STTY_TEST_CHILD")
	if stty == "" {
		t.Skip("test subprocess only")
	}
	tty, err := os.OpenFile("/dev/tty", os.O_RDWR, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer tty.Close()
	state := func() syscall.Termios {
		var value syscall.Termios
		if err := ioctl(tty, syscall.TCGETS, unsafe.Pointer(&value)); err != nil {
			t.Fatal(err)
		}
		return value
	}
	configure := func(args ...string) {
		cmd := exec.Command(stty, args...)
		cmd.Stdin = tty
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("stty %v: %v: %s", args, err, out)
		}
	}
	read := func(label string, length int) {
		fmt.Println(label + "-READY")
		b := make([]byte, length)
		if _, err := io.ReadFull(os.Stdin, b); err != nil {
			t.Fatal(err)
		}
		fmt.Printf("%s=%x\n", label, b)
	}
	initial := state()
	configure("sane")
	sane := state()
	if initial != sane || sane.Lflag&(syscall.ICANON|syscall.ECHO|syscall.ISIG) != syscall.ICANON|syscall.ECHO|syscall.ISIG {
		t.Fatalf("startup not sane: input flags %#x vs %#x", initial.Iflag, sane.Iflag)
	}
	read("COOKED", 6)
	configure("raw", "-echo")
	raw := state()
	if raw.Lflag&(syscall.ICANON|syscall.ECHO|syscall.ISIG) != 0 || raw.Cc[syscall.VMIN] != 1 {
		t.Fatalf("unexpected raw mode: %+v", raw)
	}
	read("RAW", 8)
	configure("sane", "-icanon", "-echo", "min", "1", "time", "0")
	cbreak := state()
	if cbreak.Lflag&(syscall.ICANON|syscall.ECHO|syscall.ISIG) != syscall.ISIG || cbreak.Iflag&syscall.ICRNL == 0 {
		t.Fatalf("unexpected cbreak mode: %+v", cbreak)
	}
	read("CBREAK", 1)
	configure("sane")
	if state().Lflag != sane.Lflag {
		t.Fatal("stty sane did not restore canonical mode, echo and signals")
	}
	// stty sane does not necessarily restore flags such as IXON after raw.
	// Applications can restore every field from their saved termios.
	if err := ioctl(tty, syscall.TCSETS, unsafe.Pointer(&initial)); err != nil || state() != initial {
		t.Fatalf("could not restore saved termios: %v", err)
	}
	read("ECHO", 8)
	// Exit without the Go test runner's extra success line on the PTY.
	os.Exit(0)
}
