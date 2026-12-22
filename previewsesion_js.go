//go:build js && wasm

package main

// El adaptador wasm del bucle de sesión. `siguiente()` del hospedador es síncrono y devuelve "" si
// no hay orden: entre sondeo y sondeo cedemos al event loop con setTimeout(...,0) + un canal, para
// que el worker pueda entregar la orden siguiente. APKC_SESION_OCUPADO=1 sustituye la cesión por un
// bucle ocupado y es la falsación que la sonda node tiene que rechazar con TIMEOUT.

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"syscall/js"
)

type ordenSesionJS struct {
	// el hospedador numera las órdenes con `++siguienteOrden` (hospedador.js:202), así que el id
	// llega como número; se conserva tal cual para que fin-orden devuelva la misma clave.
	ID   any      `json:"id"`
	Argv []string `json:"argv"`
}

func previewSesion() {
	set := flag.NewFlagSet("preview --sesion", flag.ContinueOnError)
	set.SetOutput(os.Stderr)
	idFlag := set.String("sesion", "", "id de la sesión viva del hospedador")
	pantallaDp := set.String("pantalla-dp", "", "medida mdpi experimental al arrancar")
	variantesPantalla := set.Bool("variantes-pantalla", false, "selección acotada de recursos de pantalla al arrancar")
	// La ROM del panel viaja en el ARGV de arranque, igual que en el `preview` de una pasada. Sin
	// registrar la bandera, el FlagSet de la sesión rechazaría el arranque con un flag desconocido.
	romFlag := set.String("rom", "", "fichero JSON de la ROM del arranque")
	iconos := set.String("iconos-locales", "", "identificador efímero de iconos del laboratorio")
	perfilSistemaFlag := set.String("perfil-sistema", "", "paquete ZIP de bibliotecas Android del sistema")
	// Los permisos concedidos viajan en el ARGV de arranque, igual que en el `preview` de una
	// pasada: el hospedador copia la línea clásica aquí y quita solo `--locale`. Sin registrar
	// la bandera, el FlagSet de la sesión rechazaría el arranque con un flag desconocido.
	permisos := []string{}
	set.Var(listaDePermisos{destino: &permisos}, "permiso",
		"permiso concedido a la sesión (repetible); la denegación es el valor por defecto")
	var motivo string
	if err := set.Parse(os.Args[2:]); err != nil {
		motivo = err.Error()
	}
	rutas := set.Args()
	if motivo == "" && (len(rutas) != 1 || *idFlag == "") {
		motivo = "preview --sesion necesita --sesion <id> y la apk del arranque"
	}
	if motivo == "" && os.Getenv("APKC_SESION_ID") != *idFlag {
		motivo = "APKC_SESION_ID no coincide con --sesion"
	}
	var s *sesionPreview
	if motivo == "" {
		datos, err := os.ReadFile(rutas[0])
		if err != nil {
			motivo = err.Error()
		} else if s, err = nuevaSesionPreviewDelEntornoConOpciones(datos,
			opcionesPreview{pantallaDp: *pantallaDp, variantesPantalla: *variantesPantalla, rom: *romFlag, iconosLocales: *iconos, perfilSistema: *perfilSistemaFlag, permisos: permisos}); err != nil {
			motivo = err.Error()
		}
	}
	if motivo != "" {
		fmt.Fprintln(os.Stderr, "preview --sesion:", motivo)
		os.Exit(2)
	}
	// La ROM ya está en la máquina viva: el ARGV de arranque trae la lista COMPLETA, así que
	// sustituye a la anterior aunque llegue vacía. Conceder A y luego arrancar sin permisos tiene
	// que denegar A; usar la misma primitiva que la orden viva evita acumular concesiones.
	aplicaPermisos(s.m.romActiva(), permisos)
	s.salir = os.Exit
	s.publica = func(id any, codigo int) {
		js.Global().Call("postMessage", map[string]any{
			"tipo": "apkc:fin-orden", "id": id, "codigo": codigo,
		})
	}
	bucleSesionJS(s)
}

func bucleSesionJS(s *sesionPreview) {
	ocupado := os.Getenv("APKC_SESION_OCUPADO") == "1"
	despierta := make(chan struct{}, 1)
	cb := js.FuncOf(func(this js.Value, args []js.Value) any {
		select {
		case despierta <- struct{}{}:
		default:
		}
		return nil
	})
	defer cb.Release()
	for {
		if !ocupado {
			js.Global().Call("setTimeout", cb, 0)
			<-despierta
		}
		crudo := js.Global().Get("apkcSesion").Call("siguiente").String()
		if crudo == "" {
			continue
		}
		var orden ordenSesionJS
		if err := json.Unmarshal([]byte(crudo), &orden); err != nil {
			continue
		}
		s.ejecutaOrden(orden.ID, orden.Argv, func(linea string) {
			fmt.Println(linea)
			// sondeo opcional: un hospedador puede pedir la línea sin capturar stdout
			host := js.Global().Get("apkcSesion")
			if !host.IsUndefined() && !host.IsNull() {
				aviso := host.Get("linea")
				if !aviso.IsUndefined() && !aviso.IsNull() {
					aviso.Invoke(linea)
				}
			}
		})
	}
}

// Only a private standalone worker registers the callback. The guest Dalvik
// VM has no direct access to this WebAssembly host interface.
func leeIconoLocalWorker(nonce, sha string, limite int64) []byte {
	if fn := js.Global().Get("apkcIconoLocal"); fn.Type() != js.TypeFunction {
		return nil
	}
	v := js.Global().Call("apkcIconoLocal", nonce, sha)
	if v.Type() != js.TypeObject || !v.InstanceOf(js.Global().Get("Uint8Array")) {
		return nil
	}
	n := v.Length()
	if n <= 0 || int64(n) > limite {
		return nil
	}
	b := make([]byte, n)
	if js.CopyBytesToGo(b, v) != n {
		return nil
	}
	return b
}

func leeRecargaLocalWorker(nonce string) []byte {
	if fn := js.Global().Get("apkcRecargaLocal"); fn.Type() != js.TypeFunction {
		return nil
	}
	v := js.Global().Call("apkcRecargaLocal", nonce)
	if v.Type() != js.TypeObject || !v.InstanceOf(js.Global().Get("Uint8Array")) {
		return nil
	}
	n := v.Length()
	if n <= 0 || n > limiteRecargaLocal {
		return nil
	}
	datos := make([]byte, n)
	if js.CopyBytesToGo(datos, v) != n {
		return nil
	}
	return datos
}
