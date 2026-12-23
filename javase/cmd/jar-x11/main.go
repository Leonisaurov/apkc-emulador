//go:build !js && !wasip1

// jar-x11 displays a bounded Java preview on an authenticated local X server.
package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"time"

	"github.com/Leonisaurov/apkc-emulador/javase"
)

func run() error {
	display := flag.Int("display", -1, "local IPv4 TCP X11 display number (required)")
	auth := flag.String("xauthority", "", "explicit Xauthority file for the display (required)")
	swing := flag.Bool("swing", false, "run a bounded Swing window and its Java button listener")
	duration := flag.Duration("duration", 15*time.Second, "time to keep the window open (1s–1m)")
	flag.Parse()
	if *display < 0 || *display > 59535 || *auth == "" || *duration < time.Second || *duration > time.Minute || flag.NArg() != 1 {
		return errors.New("usage: jar-x11 -display N -xauthority FILE [-swing] [-duration 15s] FILE.jar")
	}
	f, err := os.Open(flag.Arg(0))
	if err != nil {
		return err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return err
	}
	if *swing {
		session, view, err := javase.StartSwing(f, st.Size())
		if err != nil {
			return err
		}
		if view.List {
			return errors.New("JList requires HTML or private browser X11 preview")
		}
		if view.Combo {
			return errors.New("JComboBox is supported in HTML preview only")
		}
		if view.TextField {
			return errors.New("JTextField is supported in HTML preview only")
		}
		if view.Slider {
			return errors.New("JSlider is supported in the browser preview only")
		}
		cookie, err := readCookie(*auth, *display)
		if err != nil {
			return err
		}
		return serveSwing(*display, cookie, session, view, *duration)
	}
	out, frame, err := javase.RunPreview(f, st.Size())
	if err != nil {
		return err
	}
	if frame == nil {
		return errors.New("the JAR did not generate a software image")
	}
	cookie, err := readCookie(*auth, *display)
	if err != nil {
		return err
	}
	conn, id, err := present(*display, cookie, frame)
	if err != nil {
		return err
	}
	defer conn.Close()
	fmt.Printf("%sX11 window=0x%08x size=%dx%d\n", out, id, frame.Width, frame.Height)
	time.Sleep(*duration)
	return nil
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
