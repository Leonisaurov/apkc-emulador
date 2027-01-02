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
	perfilSistema := set.String("perfil-sistema", "", "perfil ZIP del sistema Android")
	var permisos, caracteristicas []string
	set.Var(listaDePermisos{destino: &permisos}, "permiso", "permiso concedido")
	set.Var(listaDeCaracteristicas{destino: &caracteristicas}, "caracteristica", "función virtual declarada")
	if err := set.Parse(os.Args[2:]); err != nil || *id == "" || *id != os.Getenv("APKC_SESION_ID") || set.NArg() != 1 {
		fmt.Fprintln(os.Stderr, "preview --sesion: id o argumentos inválidos")
		os.Exit(2)
	}
	datos, err := os.ReadFile(set.Arg(0))
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	s, err := nuevaSesionPreviewDelEntornoConOpciones(datos, opcionesPreview{rom: *rom, locale: *locale, perfilSistema: *perfilSistema, permisos: permisos, caracteristicas: caracteristicas})
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	aplicaPermisos(s.m.romActiva(), permisos)
	scanner := bufio.NewScanner(os.Stdin)
	// Un DEX de 2 MiB ocupa hasta 2.67 MiB en base64. El techo de 3 MiB
	// admite solo estas órdenes nuevas; las demás conservan su límite anterior.
	scanner.Buffer(make([]byte, 4096), 3<<20)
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
		// no pueden cargar rutas arbitrarias del host ni escribir ROM.
		valida := ordenNativaValida(orden.Argv)
		if len(scanner.Bytes()) >= 2<<20 && (len(orden.Argv) == 0 || (orden.Argv[0] != banderaMetodoExacto && orden.Argv[0] != banderaListarMetodosExactos)) {
			valida = false
		}
		if len(orden.Argv) > 0 && (orden.Argv[0] == "--intercambiar" || orden.Argv[0] == "--intercambiar-recursos") && os.Getenv("APKC_INTERCAMBIOS_ROOT") == "" {
			valida = false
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
