//go:build js && wasm

package main

import (
	"bytes"
	"errors"
	"syscall/js"

	"github.com/Leonisaurov/apkc-emulador/javase"
	"github.com/Leonisaurov/apkc-emulador/javase/internal/browserx11"
)

func view(v javase.SwingView) map[string]any {
	return map[string]any{"title": v.Title, "button": v.Button, "interactive": v.Interactive, "checkbox": v.Checkbox, "selected": v.Selected, "slider": v.Slider, "textField": v.TextField, "text": v.Text, "columns": int(v.Columns), "minimum": int(v.Minimum), "maximum": int(v.Maximum), "value": int(v.Value), "width": int(v.Width), "height": int(v.Height)}
}

func x11view(v browserx11.Frame) map[string]any {
	rr := make([]any, len(v.Rects))
	for i, r := range v.Rects {
		rr[i] = []any{r.X, r.Y, r.W, r.H, int(r.Color)}
	}
	t := v.Text
	return map[string]any{"title": v.Title, "width": v.Width, "height": v.Height, "rects": rr, "wire": int(v.Wire),
		"text": []any{t.X, t.Y, t.W, t.Label, int(t.Color), int(t.Background)}}
}

func main() {
	var session *javase.SwingSession
	var localX11 *browserx11.Session
	run := js.FuncOf(func(_ js.Value, args []js.Value) any {
		if len(args) != 2 || args[1].Type() != js.TypeBoolean || !args[0].InstanceOf(js.Global().Get("Uint8Array")) {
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
				if args[1].Bool() {
					x, v, e := browserx11.New(s, initial)
					if e != nil {
						return map[string]any{"error": e.Error()}
					}
					localX11 = x
					return map[string]any{"x11": x11view(v), "interactive": initial.Interactive, "checkbox": initial.Checkbox, "selected": initial.Selected, "slider": initial.Slider, "minimum": int(initial.Minimum), "maximum": int(initial.Maximum), "value": int(initial.Value)}
				}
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
	click := js.FuncOf(func(_ js.Value, args []js.Value) any {
		if localX11 != nil {
			if len(args) != 3 || args[0].Type() != js.TypeString || args[1].Type() != js.TypeNumber || args[2].Type() != js.TypeNumber {
				return map[string]any{"error": "Evento X11 inválido."}
			}
			v, e := localX11.Input(args[0].String(), args[1].Int(), args[2].Int())
			if e != nil {
				localX11 = nil
				return map[string]any{"error": e.Error()}
			}
			if v == nil {
				return map[string]any{"x11idle": true}
			}
			snapshot := localX11.View()
			return map[string]any{"x11": x11view(*v), "interactive": snapshot.Interactive, "checkbox": snapshot.Checkbox, "selected": snapshot.Selected, "slider": snapshot.Slider, "minimum": int(snapshot.Minimum), "maximum": int(snapshot.Maximum), "value": int(snapshot.Value)}
		}
		if session == nil {
			return map[string]any{"error": "No hay una ventana Swing activa."}
		}
		var snapshot javase.SwingView
		var err error
		if len(args) == 2 && args[0].Type() == js.TypeString && args[1].Type() == js.TypeBoolean {
			snapshot, err = session.EditText(args[0].String(), args[1].Bool())
		} else if len(args) == 1 && args[0].Type() == js.TypeNumber {
			n := args[0].Float()
			if n < -2147483648 || n > 2147483647 || n != float64(int32(n)) {
				return map[string]any{"error": "Valor JSlider inválido."}
			}
			snapshot, err = session.SetValue(int32(n))
		} else if len(args) == 0 {
			snapshot, err = session.Click()
		} else {
			return map[string]any{"error": "Evento Swing inválido."}
		}
		if err != nil {
			session = nil
			return map[string]any{"error": err.Error()}
		}
		return map[string]any{"swing": view(snapshot)}
	})
	defer click.Release()
	js.Global().Call("runJavaSEPreview", run, click)
	if session != nil || localX11 != nil {
		select {} // Tied to the dedicated Worker, terminated by the page.
	}
}
