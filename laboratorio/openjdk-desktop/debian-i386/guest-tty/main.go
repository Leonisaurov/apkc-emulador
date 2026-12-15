// The trusted, guest-only Linux PTY broker. It takes no command, paths or
// environment from the browser, only explicit optional application arguments. The JVM receives only the slave PTY.
package main

import (
	"bufio"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode"
	"unicode/utf8"
	"unsafe"
)

const (
	maxRead       = 256
	maxInput      = 192
	maxOutput     = 256 * 1024
	maxInputTotal = 64 * 1024
)

type size struct{ rows, cols, x, y uint16 }

func ioctl(file *os.File, request uintptr, ptr unsafe.Pointer) error {
	_, _, err := syscall.Syscall(syscall.SYS_IOCTL, file.Fd(), request, uintptr(ptr))
	if err != 0 {
		return err
	}
	return nil
}

func openPTY() (master, slave *os.File, err error) {
	master, err = os.OpenFile("/dev/ptmx", os.O_RDWR|syscall.O_NOCTTY, 0)
	if err != nil {
		return
	}
	defer func() {
		if err != nil {
			master.Close()
		}
	}()
	var unlock int32
	if err = ioctl(master, syscall.TIOCSPTLCK, unsafe.Pointer(&unlock)); err != nil {
		return
	}
	var n uint32
	if err = ioctl(master, syscall.TIOCGPTN, unsafe.Pointer(&n)); err != nil {
		return
	}
	slave, err = os.OpenFile("/dev/pts/"+strconv.FormatUint(uint64(n), 10), os.O_RDWR|syscall.O_NOCTTY, 0)
	return
}

// Fresh Linux N_TTY already supplies the cooked sane control characters,
// canonical editing, echo, signals and CR/LF translation. Its initial
// input flags omit these two bits that stty sane enables. Set them once
// on the slave before exec; the application owns later termios changes.
func initialSane(slave *os.File) error {
	var settings syscall.Termios
	if err := ioctl(slave, syscall.TCGETS, unsafe.Pointer(&settings)); err != nil {
		return err
	}
	settings.Iflag |= syscall.BRKINT | syscall.IMAXBEL
	return ioctl(slave, syscall.TCSETS, unsafe.Pointer(&settings))
}

type framed struct {
	mu    sync.Mutex
	dest  io.Writer
	ended bool
}

func (f *framed) line(format string, args ...any) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if !f.ended {
		fmt.Fprintf(f.dest, format+"\n", args...)
	}
}
func (f *framed) end(format string, args ...any) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if !f.ended {
		fmt.Fprintf(f.dest, format+"\n", args...)
		f.ended = true
	}
}
func boundedSize(row, col string) (size, bool) {
	r, e1 := strconv.Atoi(row)
	c, e2 := strconv.Atoi(col)
	return size{uint16(r), uint16(c), 0, 0}, e1 == nil && e2 == nil && r >= 8 && r <= 80 && c >= 16 && c <= 240
}

func processInput(control io.Reader, master *os.File) string {
	input := bufio.NewScanner(control)
	input.Buffer(make([]byte, 320), 320)
	total, resizeCount := 0, 0
	for input.Scan() {
		parts := strings.Split(input.Text(), " ")
		switch {
		case len(parts) == 1 && parts[0] == "C":
			return "closed"
		case len(parts) == 2 && parts[0] == "I":
			data, err := base64.StdEncoding.Strict().DecodeString(parts[1])
			total += len(data)
			if err != nil || len(data) == 0 || len(data) > maxInput || total > maxInputTotal {
				return "input-limit"
			}
			if n, err := master.Write(data); err != nil || n != len(data) {
				return "pty-input"
			}
		case len(parts) == 3 && parts[0] == "R":
			resizeCount++
			if resizeCount > 1024 {
				return "resize-limit"
			}
			value, ok := boundedSize(parts[1], parts[2])
			if !ok {
				return "bad-resize"
			}
			if err := ioctl(master, syscall.TIOCSWINSZ, unsafe.Pointer(&value)); err != nil {
				return "pty-resize"
			}
		default:
			return "bad-command"
		}
	}
	if input.Err() != nil {
		return "input-limit"
	}
	return "closed"
}

func relayOutput(master *os.File, framed *framed) string {
	chunk := make([]byte, maxRead)
	total := 0
	for {
		n, err := master.Read(chunk)
		if n > 0 {
			total += n
			if total > maxOutput {
				return "output-limit"
			}
			framed.line("APKC_TTY_DATA %s", base64.StdEncoding.EncodeToString(chunk[:n]))
		}
		if err != nil {
			if errors.Is(err, io.EOF) || errors.Is(err, syscall.EIO) || errors.Is(err, os.ErrClosed) {
				return ""
			}
			return "pty-output"
		}
	}
}

func run(control io.Reader, dest io.Writer, cmd *exec.Cmd, deadline time.Duration) {
	wire := &framed{dest: dest}
	master, slave, err := openPTY()
	if err != nil {
		wire.end("APKC_TTY_ERROR open-pty")
		return
	}
	defer master.Close()
	defer slave.Close()
	if err = initialSane(slave); err != nil {
		wire.end("APKC_TTY_ERROR pty-termios")
		return
	}
	initial := size{24, 80, 0, 0}
	if err = ioctl(master, syscall.TIOCSWINSZ, unsafe.Pointer(&initial)); err != nil {
		wire.end("APKC_TTY_ERROR pty-resize")
		return
	}
	cmd.Stdin, cmd.Stdout, cmd.Stderr = slave, slave, slave
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true, Setctty: true, Ctty: 0}
	if err = cmd.Start(); err != nil {
		wire.end("APKC_TTY_ERROR launch")
		return
	}
	_ = slave.Close()
	wire.line("APKC_TTY_READY 24 80")
	waiting := make(chan error, 1)
	go func() { waiting <- cmd.Wait() }()
	inputs := make(chan string, 1)
	go func() { inputs <- processInput(control, master) }()
	outputs := make(chan string, 1)
	go func() { outputs <- relayOutput(master, wire) }()
	timer := time.NewTimer(deadline)
	defer timer.Stop()
	var reason string
	var exit error
	select {
	case reason = <-inputs:
	case reason = <-outputs:
		if reason == "" {
			// Slave EOF can precede Wait by one scheduling turn.
			select {
			case exit = <-waiting:
			case <-time.After(2 * time.Second):
				reason = "pty-closed"
			}
		}
	case exit = <-waiting:
		// Never report exit before draining terminal output.
		select {
		case reason = <-outputs:
		case <-time.After(2 * time.Second):
			reason = "pty-drain-timeout"
		}
	case <-timer.C:
		reason = "session-timeout"
	}
	if reason != "" {
		_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) // only this new guest foreground session
		_ = master.Close()
		if reason == "closed" {
			wire.end("APKC_TTY_EXIT 130")
		} else {
			wire.end("APKC_TTY_ERROR %s", reason)
		}
		return
	}
	code := 0
	var ee *exec.ExitError
	if errors.As(exit, &ee) {
		code = ee.ExitCode()
		if code < 0 {
			status, ok := ee.Sys().(syscall.WaitStatus)
			if ok && status.Signaled() {
				code = 128 + int(status.Signal())
			} else {
				code = 1
			}
		}
	} else if exit != nil {
		code = 1
	}
	wire.end("APKC_TTY_EXIT %d", code)
}

func javaArgs(jar string, module ...string) []string {
	return javaDisplayArgs(jar, false, module...)
}

func javaDisplayArgs(jar string, mixed bool, module ...string) []string {
	headless := "-Djava.awt.headless=true"
	if mixed {
		headless = "-Djava.awt.headless=false"
	}
	base := []string{"-Xint", "-XX:ActiveProcessorCount=1", "-Xmx96m", headless,
		"-Dfile.encoding=UTF-8", "-Dsun.stdout.encoding=UTF-8", "-Dsun.stderr.encoding=UTF-8"}
	if len(module) == 1 {
		return append(base, "--module-path", jar, "--module", module[0])
	}
	return append(base, "-jar", jar)
}

func validAppModule(argv []string) bool {
	return len(argv) == 0 || (len(argv) == 1 && len(argv[0]) <= 128 &&
		regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*(\.[A-Za-z_][A-Za-z0-9_]*)*$`).MatchString(argv[0]))
}

func admittedJavaArgs(argv []string) ([]string, bool) {
	if len(argv) == 1 && argv[0] == "--pinned-d8" {
		// Only the dedicated boot path may supply this constant, after
		// verifying the immutable official JAR. No inputs or flags from UART.
		return []string{"-Xint", "-XX:ActiveProcessorCount=1", "-Xmx160m", "-Djava.awt.headless=true",
			"-cp", "/opt/apkc-d8/witness.jar:/opt/apkc-d8/r8lib.jar", "D8GuestWitness"}, true
	}
	if !validAppModule(argv) {
		return nil, false
	}
	return javaArgs("/mnt/apkc-input/app.jar", argv...), true
}

const terminalArgvPath = "/mnt/apkc-input/apkcargv.bin"

func parseTerminalArgv(raw []byte) ([]string, bool) {
	if len(raw) < 8 || len(raw) > 1024 || string(raw[:5]) != "ARGV1" || raw[5] < 1 || raw[5] > 8 {
		return nil, false
	}
	argc := int(raw[5])
	raw = raw[6:]
	args := make([]string, 0, argc)
	for i := 0; i < argc; i++ {
		if len(raw) < 2 {
			return nil, false
		}
		n := int(binary.BigEndian.Uint16(raw[:2]))
		raw = raw[2:]
		if n > 192 || len(raw) < n || !utf8.Valid(raw[:n]) {
			return nil, false
		}
		arg := string(raw[:n])
		for _, r := range arg {
			if unicode.IsControl(r) {
				return nil, false
			}
		}
		args = append(args, arg)
		raw = raw[n:]
	}
	if len(raw) != 0 {
		return nil, false
	}
	return args, true
}

func terminalCommand(argv []string) ([]string, bool) {
	if len(argv) == 0 || argv[0] != "--terminal-argv" {
		return admittedJavaArgs(argv)
	}
	argv = argv[1:]
	if len(argv) > 0 && argv[0] == "--pinned-d8" {
		return nil, false
	}
	args, ok := admittedJavaArgs(argv)
	if !ok {
		return nil, false
	}
	return readTerminalJavaArgs(args)
}

func readTerminalJavaArgs(args []string) ([]string, bool) {
	file, err := os.OpenFile(terminalArgvPath, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, false
	}
	defer file.Close()
	st, err := file.Stat()
	if err != nil || !st.Mode().IsRegular() || st.Size() < 8 || st.Size() > 1024 {
		return nil, false
	}
	raw, err := io.ReadAll(io.LimitReader(file, 1025))
	if err != nil {
		return nil, false
	}
	return appendTerminalJavaArgs(args, raw)
}

func appendTerminalJavaArgs(fixed []string, raw []byte) ([]string, bool) {
	app, ok := parseTerminalArgv(raw)
	if !ok {
		return nil, false
	}
	// OpenJDK's launcher stops preprocessing after the already-admitted
	// -jar/--module target (libjli/args.c, JLI_PreprocessArg). Do not use
	// --disable-@files: the pinned Debian OpenJDK 17 rejects that flag.
	return append(append([]string(nil), fixed...), app...), true
}

// Both paths are fixed in production. An older, missing or damaged profile
// deliberately falls back to the identity clients already use.
const terminfoPath = "/opt/apkc-terminfo"

func isOwnedBy(info os.FileInfo, owner uint32) bool {
	st, ok := info.Sys().(*syscall.Stat_t)
	return ok && st.Uid == owner
}

func readTerminfoFile(path string, max int64, owner uint32) ([]byte, bool) {
	file, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, false
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm() != 0444 ||
		!isOwnedBy(info, owner) || info.Size() < 1 || info.Size() > max {
		return nil, false
	}
	raw, err := io.ReadAll(io.LimitReader(file, max+1))
	return raw, err == nil && int64(len(raw)) == info.Size()
}

func terminalTypeEnv(root string, owner uint32, pinnedD8 bool) []string {
	legacy := []string{"TERM=xterm"}
	if pinnedD8 {
		return legacy
	}
	dir := filepath.Join(root, "a")
	for _, path := range []string{root, dir} {
		info, err := os.Lstat(path)
		if err != nil || !info.IsDir() || info.Mode().Perm() != 0555 || !isOwnedBy(info, owner) {
			return legacy
		}
	}
	receipt, ok := readTerminfoFile(filepath.Join(root, "v1.sha256"), 65, owner)
	if !ok {
		return legacy
	}
	raw, ok := readTerminfoFile(filepath.Join(dir, "apkc-256color"), 4096, owner)
	if !ok || len(raw) < 2 || raw[0] != 0x1e || raw[1] != 0x02 ||
		string(receipt) != fmt.Sprintf("%x\n", sha256.Sum256(raw)) {
		return legacy
	}
	return []string{"TERM=apkc-256color", "TERMINFO=" + root}
}

// The production image does not stage this marker yet. An eventually pinned
// C1 image must make the token immutable under the admitted guest UID.
const mixedC1Marker = "apkc-mixed-x11-c1-v1"

func mixedC1Enabled(root string, owner uint32) bool {
	dir, err := os.Lstat(root)
	if err != nil || !dir.IsDir() || !isOwnedBy(dir, owner) ||
		(dir.Mode().Perm() != 0755 && dir.Mode().Perm() != 0555) {
		return false
	}
	marker, ok := readTerminfoFile(filepath.Join(root, mixedC1Marker), 2, owner)
	return ok && string(marker) == "1\n"
}

func launchConfig(argv []string) (args []string, mixed bool, ok bool) {
	return launchConfigWithC1(argv, func() bool { return mixedC1Enabled("/opt", 0) })
}

func launchConfigWithC1(argv []string, c1Available func() bool) (args []string, mixed bool, ok bool) {
	if len(argv) > 0 && argv[0] == "--mixed-x11-c1" {
		// A distinct internal preset, never derived from media or UART input.
		// Keep caller-provided Java flags and the untested argv mode out.
		app := argv[1:]
		if !validAppModule(app) || !c1Available() {
			return nil, true, false
		}
		fixed := javaDisplayArgs("/mnt/apkc-input/app.jar", true, app...)
		return append([]string{"-Xmixed", "-XX:TieredStopAtLevel=1", "-XX:CICompilerCount=1",
			"-XX:ReservedCodeCacheSize=16m"}, fixed[1:]...), true, true
	}

	if len(argv) > 0 && argv[0] == "--mixed-x11" {
		app := argv[1:]
		withArgs := len(app) > 0 && app[0] == "--terminal-argv"
		if withArgs {
			app = app[1:]
		}
		if !validAppModule(app) {
			return nil, true, false
		}
		fixed := javaDisplayArgs("/mnt/apkc-input/app.jar", true, app...)
		if withArgs {
			args, ok := readTerminalJavaArgs(fixed)
			return args, true, ok
		}
		return fixed, true, true
	}
	args, ok = terminalCommand(argv)
	return args, false, ok
}

func launchEnvironment(mixed, pinnedD8 bool) []string {
	env := []string{"PATH=/usr/sbin:/usr/bin:/sbin:/bin", "HOME=/tmp/apkc-user", "TMPDIR=/tmp/apkc-user",
		"LANG=C.UTF-8", "LC_ALL=C.UTF-8"}
	if st, err := os.Stat("/opt/apkc-locale/C.utf8"); err == nil && st.IsDir() {
		env = append(env, "LOCPATH=/opt/apkc-locale")
	}
	if mixed {
		env = append(env, "DISPLAY=:81", "XAUTHORITY=/tmp/apkc-user/.Xauthority")
	}
	return append(env, terminalTypeEnv(terminfoPath, 0, pinnedD8)...)
}

func main() {
	// No arbitrary executable or flags. env is preselected, and the only
	// executable JAR path was admitted by the existing root bootstrap.
	args, mixed, ok := launchConfig(os.Args[1:])
	if !ok {
		reason := "module"
		if len(os.Args) > 1 && os.Args[1] == "--mixed-x11-c1" {
			reason = "mixed-c1"
		}
		if len(os.Args) > 1 && (os.Args[1] == "--terminal-argv" ||
			len(os.Args) > 2 && os.Args[1] == "--mixed-x11" && os.Args[2] == "--terminal-argv") {
			reason = "argv"
		}
		fmt.Println("APKC_TTY_ERROR " + reason)
		return
	}
	cmd := exec.Command("/usr/lib/jvm/java-17-openjdk-i386/bin/java", args...)
	cmd.Dir = "/tmp/apkc-user"
	pinnedD8 := len(os.Args) == 2 && os.Args[1] == "--pinned-d8"
	cmd.Env = launchEnvironment(mixed, pinnedD8)
	run(os.Stdin, os.Stdout, cmd, 10*time.Minute)
}
