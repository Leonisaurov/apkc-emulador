//go:build !js || !wasm

package main

// Adaptador nativo de la misma sesión: una orden JSON por línea por stdin,
// una respuesta JSON por stdout. No abre sockets ni crea procesos.
import (
	"bufio"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
)

func leerAPKInstalado(ruta string) ([]byte, error) {
	raiz := os.Getenv("APKC_INSTALADAS_ROOT")
	if raiz == "" {
		return os.ReadFile(ruta) // comportamiento previo de la CLI nativa
	}
	rel, ok := strings.CutPrefix(ruta, "/sdk/instaladas/")
	if !ok || rel == "" {
		return nil, fmt.Errorf("ruta de APK fuera de instaladas")
	}
	root, err := os.OpenRoot(raiz)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	f, err := root.Open(rel)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return io.ReadAll(f)
}

func previewSesion() {
	set := flag.NewFlagSet("preview --sesion", flag.ContinueOnError)
	id := set.String("sesion", "", "id de sesión")
	rom := set.String("rom", "", "ROM con registro de APK")
	locale := set.String("locale", "", "idioma")
	var permisos []string
	set.Var(listaDePermisos{destino: &permisos}, "permiso", "permiso concedido")
	if err := set.Parse(os.Args[2:]); err != nil || *id == "" || *id != os.Getenv("APKC_SESION_ID") || set.NArg() != 1 {
		fmt.Fprintln(os.Stderr, "preview --sesion: id o argumentos inválidos")
		os.Exit(2)
	}
	datos, err := os.ReadFile(set.Arg(0))
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	s, err := nuevaSesionPreviewDelEntornoConOpciones(datos, opcionesPreview{rom: *rom, locale: *locale, permisos: permisos})
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	aplicaPermisos(s.m.romActiva(), permisos)
	scanner := bufio.NewScanner(os.Stdin)
	scanner.Buffer(make([]byte, 4096), 256<<10)
	enc := json.NewEncoder(os.Stdout)
	for scanner.Scan() {
		var orden struct {
			ID   uint64   `json:"id"`
			Argv []string `json:"argv"`
		}
		if err := json.Unmarshal(scanner.Bytes(), &orden); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(2)
		}
		// Las órdenes del escritorio solo entregan eventos y bloques del puente;
		// no pueden cargar rutas del host, reemplazar dex ni escribir ROM.
		valida := len(orden.Argv) == 0
		if len(orden.Argv) > 0 {
			switch orden.Argv[0] {
			case "--pulsar", "--escribir", "--avanzar", "--marcar", "--desmarcar":
				valida = len(orden.Argv) == 2
			case "--menu":
				valida = len(orden.Argv) == 1
			case leerArchivoCompartido:
				valida = len(orden.Argv) == 3
			case retirarArchivoCompartido:
				valida = len(orden.Argv) == 2
			}
		}
		var salida json.RawMessage
		codigo := 2
		if valida {
			codigo = s.ejecutaOrden(orden.ID, orden.Argv, func(linea string) { salida = json.RawMessage(linea) })
		} else {
			salida = json.RawMessage(`{"error":"orden no permitida por el adaptador nativo"}`)
		}
		if err := enc.Encode(struct {
			ID     uint64          `json:"id"`
			Codigo int             `json:"codigo"`
			Modelo json.RawMessage `json:"modelo"`
		}{orden.ID, codigo, salida}); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(2)
		}
	}
	if err := scanner.Err(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
}
