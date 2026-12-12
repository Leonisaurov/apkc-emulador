//go:build js && wasm

package main

import (
	"bytes"
	"errors"
	"syscall/js"

	"github.com/Leonisaurov/apkc-emulador/javase"
)

func view(v javase.SwingView) map[string]any {
	return map[string]any{"title": v.Title, "button": v.Button, "interactive": v.Interactive, "width": int(v.Width), "height": int(v.Height)}
}

func main() {
	var session *javase.SwingSession
	run := js.FuncOf(func(_ js.Value, args []js.Value) any {
		if len(args) != 1 || !args[0].InstanceOf(js.Global().Get("Uint8Array")) {
			return map[string]any{"error": "Se esperaban los bytes del JAR."}
		}
		size := args[0].Length()
		if size < 1 || size > javase.MaxJarBytes {
			return map[string]any{"error": "El tamaño del JAR está fuera del límite."}
		}
		b := make([]byte, size)
		js.CopyBytesToGo(b, args[0])
		output, frame, err := javase.RunPreview(bytes.NewReader(b), int64(size))
		if err != nil {
			s, initial, swingErr := javase.StartSwing(bytes.NewReader(b), int64(size))
			if swingErr == nil {
				if initial.Interactive {
					session = s
				}
				return map[string]any{"swing": view(initial)}
			}
			if errors.Is(swingErr, javase.ErrNotSwing) {
				return map[string]any{"error": err.Error()}
			}
			return map[string]any{"error": swingErr.Error()}
		}
		result := map[string]any{"output": output}
		if frame != nil {
			rgba := js.Global().Get("Uint8ClampedArray").New(len(frame.RGBA))
			js.CopyBytesToJS(rgba, frame.RGBA)
			result["frame"] = map[string]any{"width": frame.Width, "height": frame.Height, "rgba": rgba}
		}
		return result
	})
	defer run.Release()
	click := js.FuncOf(func(_ js.Value, _ []js.Value) any {
		if session == nil {
			return map[string]any{"error": "No hay una ventana Swing activa."}
		}
		snapshot, err := session.Click()
		if err != nil {
			session = nil
			return map[string]any{"error": err.Error()}
		}
		return map[string]any{"swing": view(snapshot)}
	})
	defer click.Release()
	js.Global().Call("runJavaSEPreview", run, click)
	if session != nil {
		select {} // Tied to the dedicated Worker, terminated by the page.
	}
}
