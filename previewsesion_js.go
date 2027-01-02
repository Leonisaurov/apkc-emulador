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
	// La ROM del panel viaja en el ARGV de arranque, igual que en el `preview` de una pasada. Sin
	// registrar la bandera, el FlagSet de la sesión rechazaría el arranque con un flag desconocido.
	romFlag := set.String("rom", "", "fichero JSON de la ROM del arranque")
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
			opcionesPreview{rom: *romFlag, perfilSistema: *perfilSistemaFlag, permisos: permisos}); err != nil {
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
	if os.Getenv("APKC_SESION_RADIO_COOPERATIVO") == "1" && radioVirtualDisponible() {
		s.habilitaRadioCooperativa()
	}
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

// Una sesión virtual recibe el puerto del anfitrión antes de cargar WASM.
// La espera cede al event loop de JavaScript (sin bucle ocupado), y el cliente
// cancela todo el puerto cuando el resultado es incierto o se agota el plazo.
func init() {
	radioVirtualDisponible = func() bool {
		v := js.Global().Get("apkcRadioVirtual")
		return os.Getenv("APKC_SESION_ID") != "" && !v.IsUndefined() && !v.IsNull() && v.Get("rpc").Type() == js.TypeFunction
	}
	radioVirtualInvocar = crearInvocadorRPCJS("apkcRadioVirtual", radioVirtualDisponible, "radio-cerrada")
	redLocalVirtualDisponible = func() bool {
		v := js.Global().Get("apkcRedLocalVirtual")
		return os.Getenv("APKC_SESION_ID") != "" && !v.IsUndefined() && !v.IsNull() && v.Get("rpc").Type() == js.TypeFunction
	}
	redLocalVirtualInvocar = crearInvocadorRPCJS("apkcRedLocalVirtual", redLocalVirtualDisponible, "red-cerrada")
}

func crearInvocadorRPCJS(nombre string, disponible func() bool, cerrado string) func(string, map[string]any) (json.RawMessage, error) {
	return func(op string, args map[string]any) (json.RawMessage, error) {
		if !disponible() {
			return nil, fmt.Errorf("%s", cerrado)
		}
		if args == nil {
			args = map[string]any{}
		}
		b, e := json.Marshal(args)
		if e != nil {
			return nil, e
		}
		type respuesta struct {
			texto string
			err   error
		}
		c := make(chan respuesta, 1)
		bien := js.FuncOf(func(_ js.Value, a []js.Value) any {
			if len(a) != 1 || a[0].Type() != js.TypeString {
				c <- respuesta{err: fmt.Errorf("respuesta-invalida")}
			} else {
				c <- respuesta{texto: a[0].String()}
			}
			return nil
		})
		mal := js.FuncOf(func(_ js.Value, _ []js.Value) any { c <- respuesta{err: fmt.Errorf("%s", cerrado)}; return nil })
		defer bien.Release()
		defer mal.Release()
		js.Global().Get(nombre).Call("rpc", op, string(b)).Call("then", bien, mal)
		r := <-c
		if r.err != nil {
			return nil, r.err
		}
		var envoltorio struct {
			Ok        bool            `json:"ok"`
			Codigo    string          `json:"codigo"`
			Resultado json.RawMessage `json:"resultado"`
		}
		if e := json.Unmarshal([]byte(r.texto), &envoltorio); e != nil {
			return nil, fmt.Errorf("respuesta-invalida")
		}
		if !envoltorio.Ok {
			return nil, fmt.Errorf("%s", envoltorio.Codigo)
		}
		return envoltorio.Resultado, nil
	}
}
