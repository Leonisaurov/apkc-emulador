package main

import (
	"encoding/json"
	"fmt"
	"github.com/Leonisaurov/apkc-emulador/javase"
	"os"
)

func run() error {
	if len(os.Args) != 2 {
		return fmt.Errorf("usage: jar-inspect app.jar")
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
	plan, err := javase.InspectJar(f, stat.Size())
	if err != nil {
		return err
	}
	return json.NewEncoder(os.Stdout).Encode(plan)
}
func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
