//go:build js && wasm

package main

import (
	"bytes"
	"syscall/js"

	"github.com/Leonisaurov/apkc-emulador/javase"
)

func main() {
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
			return map[string]any{"error": err.Error()}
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
	js.Global().Call("runJavaSEPreview", run)
}
