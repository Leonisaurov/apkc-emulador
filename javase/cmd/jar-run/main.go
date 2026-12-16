package main

import (
	"fmt"
	"github.com/Leonisaurov/apkc-emulador/javase"
	"os"
)

func run() error {
	if len(os.Args) != 2 {
		return fmt.Errorf("usage: jar-run app.jar")
	}
	f, err := os.Open(os.Args[1])
	if err != nil {
		return err
	}
	defer f.Close()
	stat, err := f.Stat()
	if err != nil {
		return err
	}
	if !stat.Mode().IsRegular() {
		return fmt.Errorf("expected a regular JAR file")
	}
	out, err := javase.RunConsole(f, stat.Size())
	if err != nil {
		return err
	}
	_, err = fmt.Print(out)
	return err
}
func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
