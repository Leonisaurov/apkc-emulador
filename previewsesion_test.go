package main

// Las pruebas de la sesión viva: una sola máquina, una sola orden por entrega, sin replay. El
// proveedor del wasm se sustituye por llamadas directas a ejecutaOrden, que es puro y no sale.

import (
	"archive/zip"
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const claseListenerContador = "Lcom/hola/contador/MainActivity$1;"

func dexDelContadorCon(t *testing.T, incremento string) []byte {
	t.Helper()
	r := rContador(t)
	fuente := strings.Replace(fuenteContadorStudio, "pulsos + 1", "pulsos + "+incremento, 1)
	if fuente == fuenteContadorStudio {
		t.Fatal("la fuente del contador no trae el sumador que se va a cambiar")
	}
	return dexDeFuentes(t,
		fuenteJava{nombre: "R.java", contenido: r},
		fuenteJava{nombre: "MainActivity.java", contenido: fuente})
}

func fuenteContadorConLog(incremento string) string {
	return strings.Replace(fuenteContadorStudio,
		"pulsos = pulsos + 1;",
		"android.util.Log.d(\"Contador\", \"clic\"); pulsos = pulsos + "+incremento+";", 1)
}

func dexDelContadorConLog(t *testing.T, incremento string) []byte {
	t.Helper()
	return dexDeFuentes(t,
		fuenteJava{nombre: "R.java", contenido: rContador(t)},
		fuenteJava{nombre: "MainActivity.java", contenido: fuenteContadorConLog(incremento)})
}

func sesionDelContador(t *testing.T) *sesionPreview {
	t.Helper()
	apk := apkDelContador(t, fuentesDelContador(t)...)
	s, err := nuevaSesionPreview(apk, "", "")
	if err != nil {
		t.Fatalf("la sesión no arrancó: %v", err)
	}
	return s
}

// ordenSwap escribe el dex nuevo donde el parser de --intercambiar puede leerlo y devuelve el argv.
func ordenSwap(t *testing.T, dex []byte) []string {
	t.Helper()
	ruta := filepath.Join(t.TempDir(), "nuevo.dex")
	if err := os.WriteFile(ruta, dex, 0o644); err != nil {
		t.Fatalf("el dex nuevo no se escribió: %v", err)
	}
	return []string{"--intercambiar", claseListenerContador + "/onClick(Landroid/view/View;)V=" + ruta}
}

func entrega(t *testing.T, s *sesionPreview, id string, argv []string) (string, int) {
	t.Helper()
	var linea string
	codigo := s.ejecutaOrden(id, argv, func(l string) { linea = l })
	if linea == "" {
		t.Fatalf("la orden %s no publicó una línea JSON", id)
	}
	return linea, codigo
}

func TestExtraeOrdenesPTYPreservesBinaryInput(t *testing.T) {
	want := []byte{'p', 'w', 'd', '\r', '\n', 0x7f, 0}
	encoded := base64.StdEncoding.EncodeToString(want)
	argv, events, err := extraeOrdenesPTY([]string{
		"--pulsar", "id/new_session_button", "--pty-escribir", "64:1000:" + encoded,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(argv) != 2 || argv[0] != "--pulsar" || argv[1] != "id/new_session_button" {
		t.Fatalf("remaining preview argv=%v, want the unrelated click", argv)
	}
	if len(events) != 1 || events[0].Tipo != ordenEscribirPTYTipo || events[0].PTYFD != 64 || events[0].PTYPID != 1000 ||
		!bytes.Equal(events[0].PTYBytes, want) {
		t.Fatalf("decoded PTY events=%+v, want fd 64 pid 1000 and bytes %v", events, want)
	}
}

func TestExtraeOrdenesPTYRejectsMalformedDescriptorsAndBase64(t *testing.T) {
	for _, payload := range []string{"missing-separator", "x:1:YQ==", "64:-1:YQ==", "64:1:%%%", "64:1"} {
		t.Run(payload, func(t *testing.T) {
			if _, _, err := extraeOrdenesPTY([]string{"--pty-escribir", payload}); err == nil {
				t.Fatalf("accepted malformed PTY payload %q", payload)
			}
		})
	}
}

func TestExtraeOrdenesPTYParsesResizeAndRejectsInvalidDimensions(t *testing.T) {
	argv, events, err := extraeOrdenesPTY([]string{
		"--pty-redimensionar", "64:1000:31:97:776:496", "--pty-escribir=64:1000:cHdkDQ==",
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(argv) != 0 || len(events) != 2 {
		t.Fatalf("remaining argv=%v events=%+v", argv, events)
	}
	resize := events[0]
	if resize.Tipo != ordenRedimensionarPTYTipo || resize.PTYFD != 64 || resize.PTYPID != 1000 ||
		resize.PTYRows != 31 || resize.PTYCols != 97 || resize.PTYXPx != 776 || resize.PTYYPx != 496 {
		t.Fatalf("resize event=%+v", resize)
	}
	if events[1].Tipo != ordenEscribirPTYTipo || string(events[1].PTYBytes) != "pwd\r" {
		t.Fatalf("write event after resize=%+v", events[1])
	}
	for _, payload := range []string{"64:1000:0:97:776:496", "64:1000:31:0:776:496", "64:1000:31:65536:776:496", "64:1000:31:97:x:496", "64:-1:31:97:776:496"} {
		t.Run(payload, func(t *testing.T) {
			if _, _, err := extraeOrdenesPTY([]string{"--pty-redimensionar=" + payload}); err == nil {
				t.Fatalf("accepted invalid resize payload %q", payload)
			}
		})
	}
}

func TestTextoTerminalPreservesInvalidUTF8AsBase64(t *testing.T) {
	input := []byte{'o', 'k', 0xff, 0}
	text, encoded := textoTerminal(input)
	if text != "" || encoded != base64.StdEncoding.EncodeToString(input) {
		t.Fatalf("binary PTY output became text=%q base64=%q", text, encoded)
	}
	text, encoded = textoTerminal([]byte("Termux\r\n"))
	if text != "Termux\r\n" || encoded != "" {
		t.Fatalf("UTF-8 PTY output=%q base64=%q", text, encoded)
	}
}

// totalDe lee el último texto del TextView del contador del modelo que publicó la orden.
func totalDe(t *testing.T, linea string) string {
	t.Helper()
	var modelo struct {
		Ejecucion struct {
			Capturas []struct {
				ID    string `json:"id"`
				Texto string `json:"texto"`
			} `json:"capturas"`
		} `json:"ejecucion"`
	}
	if err := json.Unmarshal([]byte(linea), &modelo); err != nil {
		t.Fatalf("el modelo no se lee: %v", err)
	}
	for i := len(modelo.Ejecucion.Capturas) - 1; i >= 0; i-- {
		if modelo.Ejecucion.Capturas[i].ID == "id/total" {
			return modelo.Ejecucion.Capturas[i].Texto
		}
	}
	return ""
}

func TestLaSesionAplicaSoloLaOrdenNueva(t *testing.T) {
	s := sesionDelContador(t)
	publicadas := []string{}
	s.publica = func(id any, codigo int) {
		if codigo != 0 {
			t.Errorf("la orden %s devolvió código %d", id, codigo)
		}
		publicadas = append(publicadas, fmt.Sprint(id))
	}
	timeline := []string{"Pulsos: 0"}
	for n := 1; n <= 4; n++ {
		linea, _ := entrega(t, s, "clic-"+string(rune('0'+n)), []string{"--pulsar", "id/pulsar"})
		timeline = append(timeline, totalDe(t, linea))
	}
	linea, _ := entrega(t, s, "swap", ordenSwap(t, dexDelContadorCon(t, "5")))
	timeline = append(timeline, totalDe(t, linea))
	linea, _ = entrega(t, s, "clic-5", []string{"--pulsar", "id/pulsar"})
	timeline = append(timeline, totalDe(t, linea))
	quiero := []string{"Pulsos: 0", "Pulsos: 1", "Pulsos: 2", "Pulsos: 3", "Pulsos: 4",
		"Pulsos: 4", "Pulsos: 9"}
	if strings.Join(timeline, "|") != strings.Join(quiero, "|") {
		t.Fatalf("timeline = %v y se esperaba %v", timeline, quiero)
	}
	if got, want := strings.Join(publicadas, ","), "clic-1,clic-2,clic-3,clic-4,swap,clic-5"; got != want {
		t.Fatalf("fin-orden = %q y se esperaba %q", got, want)
	}
}

func TestLaSesionConservaElModeloAcumulado(t *testing.T) {
	// esta fuente sí escribe en la consola, para que el modelo acumule algo más que el texto
	apk := apkDelContador(t,
		fuenteJava{nombre: "R.java", contenido: rContador(t)},
		fuenteJava{nombre: "MainActivity.java", contenido: fuenteContadorConLog("1")})
	var err error
	s, err := nuevaSesionPreview(apk, "", "")
	if err != nil {
		t.Fatalf("la sesión no arrancó: %v", err)
	}
	entrega(t, s, "a", []string{"--pulsar", "id/pulsar"})
	entrega(t, s, "b", []string{"--pulsar", "id/pulsar"})
	if got := len(s.res.Pulsaciones); got != 2 {
		t.Fatalf("Pulsaciones = %v y se esperaban 2: la sesión replayó", s.res.Pulsaciones)
	}
	if len(s.res.Capturas) == 0 || len(s.res.Consola) == 0 || len(s.res.Oyentes) == 0 {
		t.Fatalf("el modelo acumulado está vacío: capturas=%d consola=%d oyentes=%d",
			len(s.res.Capturas), len(s.res.Consola), len(s.res.Oyentes))
	}
	entrega(t, s, "swap", ordenSwap(t, dexDelContadorConLog(t, "5")))
	if got := len(s.res.Intercambios); got != 1 {
		t.Fatalf("Intercambios = %d y se esperaba 1", got)
	}
	if got := len(s.res.Pulsaciones); got != 2 {
		t.Fatalf("el swap repitió los clics: Pulsaciones = %v", s.res.Pulsaciones)
	}
}

func TestLaSesionPublicaCortesYDiagnosticosDeLaMaquinaActiva(t *testing.T) {
	s := sesionDelContador(t)
	s.m.metodoActual = "com.hola.contador.MainActivity.onCreate()V"
	s.m.avisaConCategoria("api-no-soportada", "stub-no-encontrado", "android.widget.Toast.show()V",
		"API sin stub: android.widget.Toast.show()V")
	s.m.registraIntentoCargaNativa("loadLibrary", "motor")
	s.m.agregaCorte(corteEjecucion{Tipo: "limite_pantallas", Actividad: "com.hola.contador.MainActivity",
		Destino: "com.hola.contador.MainActivity", Ejecutados: pantallasMaximas, Limite: pantallasMaximas,
		Detalle: "startActivity a MainActivity no se abrió: el tope de 1024 pantallas"})
	s.actualizaRes()

	publicado, err := json.Marshal(s.res)
	if err != nil {
		t.Fatalf("marshalar la sesión: %v", err)
	}
	var res resultadoEjecucion
	if err := json.Unmarshal(publicado, &res); err != nil {
		t.Fatalf("leer el resultado de sesión: %v", err)
	}
	if len(res.Cortes) != 1 || res.Cortes[0].Tipo != "limite_pantallas" ||
		len(res.Diagnosticos) != 1 || res.Diagnosticos[0].Metodo != s.m.metodoActual ||
		len(res.IntentosNativos) != 1 || res.IntentosNativos[0].Biblioteca != "libmotor.so" {
		t.Errorf("la sesión perdió los metadatos estructurados: cortes=%+v diagnósticos=%+v intentos=%+v",
			res.Cortes, res.Diagnosticos, res.IntentosNativos)
	}
}

func TestLaSesionConservaIntentosNativosDeActividadCerrada(t *testing.T) {
	s := sesionDelContador(t)
	cubierta := nuevaMaquina(s.m.prog, s.m.tabla)
	cubierta.actividad = objDe("Lcom/hola/contador/SegundaActivity;")
	cubierta.metodoActual = "com.hola.contador.SegundaActivity.onCreate()V"
	cubierta.registraIntentoCargaNativa("loadLibrary", "motor")
	s.pila = append(s.pila, cubierta)
	s.actualizaRes()
	if len(s.res.IntentosNativos) != 1 ||
		s.res.IntentosNativos[0].Actividad != "com.hola.contador.SegundaActivity" {
		t.Fatalf("la sesión no publicó el intento de la actividad cubierta: %+v", s.res.IntentosNativos)
	}
	// La actividad termina y sale de la pila. El registro de la sesión debe conservar la llamada.
	s.pila = nil
	s.actualizaRes()
	if len(s.res.IntentosNativos) != 1 || s.res.IntentosNativos[0].Biblioteca != "libmotor.so" {
		t.Errorf("cerrar la actividad borró el intento JNI: %+v", s.res.IntentosNativos)
	}
}

func TestLaSesionRegistraCorteAlLlegarAlTopeDePantallas(t *testing.T) {
	m := nuevaMaquina(&programaDalvik{clases: map[string]*claseDalvik{}}, nil)
	m.actividad = objDe("Lcom/hola/contador/MainActivity;")
	m.pendiente = "Lcom/hola/contador/MainActivity;"
	s := &sesionPreview{m: m, pantallas: make([]string, pantallasMaximas)}
	s.estabilizaSesion()
	if len(m.cortes) != 1 {
		t.Fatalf("el tope de la sesión no publicó un corte: %+v", m.cortes)
	}
	corte := m.cortes[0]
	if corte.Tipo != "limite_pantallas" || corte.Actividad != "com.hola.contador.MainActivity" ||
		corte.Destino != corte.Actividad || corte.Ejecutados != pantallasMaximas || corte.Limite != pantallasMaximas {
		t.Errorf("el corte de sesión quedó incompleto: %+v", corte)
	}
}

func TestLaSesionAplicaDeltaEnElCaminoReal(t *testing.T) {
	s := sesionDelContador(t)
	onCreate := s.m.buscaMetodo("Lcom/hola/contador/MainActivity;", "onCreate", "(Landroid/os/Bundle;)V")
	viejo := s.m.buscaMetodo(claseListenerContador, "onClick", "(Landroid/view/View;)V")
	if onCreate == nil || viejo == nil {
		t.Fatal("la sesión no trae onCreate ni el onClick del listener")
	}
	base := s.base
	entrega(t, s, "swap", ordenSwap(t, dexDelContadorCon(t, "5")))
	nuevo := s.m.buscaMetodo(claseListenerContador, "onClick", "(Landroid/view/View;)V")
	if nuevo == nil || nuevo == viejo {
		t.Fatal("el swap no enganchó el cuerpo nuevo del listener")
	}
	if s.m.buscaMetodo("Lcom/hola/contador/MainActivity;", "onCreate", "(Landroid/os/Bundle;)V") != onCreate {
		t.Fatal("el delta tocó onCreate, que no cambió")
	}
	if s.base == base {
		t.Fatal("la base del siguiente delta sigue siendo el dex viejo")
	}
	if len(s.res.Intercambios) != 1 || s.res.Intercambios[0].Metodo != "onClick" {
		t.Fatalf("el modelo publicó %+v y se esperaba un solo cambio de onClick", s.res.Intercambios)
	}
}

func TestLaSesionNoLlamaExitPorOrden(t *testing.T) {
	s := sesionDelContador(t)
	salidas := 0
	publicadas := 0
	s.salir = func(int) { salidas++ }
	s.publica = func(id any, codigo int) { publicadas++ }
	for n, argv := range [][]string{
		{"--pulsar", "id/pulsar"}, {"--pulsar", "id/pulsar"},
		{"--pulsar", "id/pulsar"}, {"--pulsar", "id/pulsar"},
	} {
		if codigo := s.ejecutaOrden(string(rune('1'+n)), argv, func(string) {}); codigo != 0 {
			t.Fatalf("la orden %d devolvió %d", n+1, codigo)
		}
	}
	if salidas != 0 {
		t.Fatalf("se llamó a salir %d veces desde una orden", salidas)
	}
	if publicadas != 4 {
		t.Fatalf("Publica se llamó %d veces y se esperaban 4", publicadas)
	}
	// y un posicional en la orden falla cerrado sin salir
	if codigo := s.ejecutaOrden("apk", []string{"--pulsar", "id/pulsar", "otro.apk"}, func(string) {}); codigo != 2 {
		t.Fatalf("una orden con apk devolvió %d y se esperaba 2", codigo)
	}
	if salidas != 0 || publicadas != 5 {
		t.Fatalf("tras la orden mala: salir=%d Publica=%d", salidas, publicadas)
	}
}

func TestElSegundoDeltaUsaLaBaseActualizada(t *testing.T) {
	// Un swap repetido contra la base ya actualizada no produce cambios: si la base se hubiera
	// quedado en el dex +1, el mismo dex +5 se volvería a instalar y habría dos intercambios.
	repetida := sesionDelContador(t)
	cinco := dexDelContadorCon(t, "5")
	entrega(t, repetida, "s5", ordenSwap(t, cinco))
	entrega(t, repetida, "s5-otra-vez", ordenSwap(t, cinco))
	if got := len(repetida.res.Intercambios); got != 1 {
		t.Fatalf("el swap repetido publicó %d intercambios y se esperaba 1", got)
	}

	s := sesionDelContador(t)
	base := s.base
	for n := 0; n < 4; n++ {
		entrega(t, s, "c", []string{"--pulsar", "id/pulsar"})
	}
	entrega(t, s, "s5", ordenSwap(t, cinco))
	if total := totalDe(t, mustLinea(t, s, "c5", []string{"--pulsar", "id/pulsar"})); total != "Pulsos: 9" {
		t.Fatalf("tras +5 el clic dio %q y se esperaba Pulsos: 9", total)
	}
	if s.base == base {
		t.Fatal("el primer delta no actualizó la base")
	}
	entrega(t, s, "s2", ordenSwap(t, dexDelContadorCon(t, "2")))
	linea := mustLinea(t, s, "c11", []string{"--pulsar", "id/pulsar"})
	if total := totalDe(t, linea); total != "Pulsos: 11" {
		t.Fatalf("el contador llegó a %q y se esperaba Pulsos: 11", total)
	}
	if len(s.res.Intercambios) != 2 {
		t.Fatalf("Intercambios = %d y se esperaban 2", len(s.res.Intercambios))
	}
	if met := s.m.buscaMetodo(claseListenerContador, "onClick", "(Landroid/view/View;)V"); met == nil || met.dex != s.base {
		t.Fatal("el método instalado en el segundo delta no viene del dex base actual")
	}
}

func mustLinea(t *testing.T, s *sesionPreview, id string, argv []string) string {
	t.Helper()
	linea, codigo := entrega(t, s, id, argv)
	if codigo != 0 {
		t.Fatalf("la orden %s falló con %d", id, codigo)
	}
	return linea
}

// Helpers del hot swap de recursos --------------------------------------------------------------

// apkDelContadorConLayout arma el apk del contador con el main.xml que se le dé, sin cambiar el
// manifiesto ni la tabla: es el segundo build que el usuario obtiene al editar solo el layout.
func apkDelContadorConLayout(t *testing.T, layout documentoAXML, fuentes ...fuenteJava) []byte {
	t.Helper()
	manifiesto, err := escribeAXML(manifiestoConActividad(".Casos"))
	if err != nil {
		t.Fatalf("el manifiesto: %v", err)
	}
	layoutBytes, err := escribeAXML(layout)
	if err != nil {
		t.Fatalf("el layout: %v", err)
	}
	arsc, err := escribeTablaRecursos(tablaDelContador())
	if err != nil {
		t.Fatalf("la tabla: %v", err)
	}
	return zipDeEntradas(t, map[string][]byte{
		"AndroidManifest.xml": manifiesto,
		"resources.arsc":      arsc,
		"res/layout/main.xml": layoutBytes,
		"classes.dex":         dexDeFuentes(t, fuentes...),
	})
}

// ordenSwapRecursos escribe el dex y el apk nuevos donde el parser puede leerlos y devuelve una
// SOLA orden con las dos banderas: el código y la interfaz viajan juntos, como en la pestaña.
func ordenSwapRecursos(t *testing.T, dex, apk []byte) []string {
	t.Helper()
	dir := t.TempDir()
	rutaDex := filepath.Join(dir, "nuevo.dex")
	if err := os.WriteFile(rutaDex, dex, 0o644); err != nil {
		t.Fatalf("el dex nuevo no se escribió: %v", err)
	}
	rutaApk := filepath.Join(dir, "nuevo.apk")
	if err := os.WriteFile(rutaApk, apk, 0o644); err != nil {
		t.Fatalf("el apk nuevo no se escribió: %v", err)
	}
	return []string{
		"--intercambiar", claseListenerContador + "/onClick(Landroid/view/View;)V=" + rutaDex,
		"--intercambiar-recursos", rutaApk,
	}
}

// nodoPublicado es el trozo del JSON que el test lee del layout publicado.
type nodoPublicado struct {
	ID    string          `json:"id"`
	IDRef string          `json:"idRef"`
	Texto string          `json:"texto"`
	Hijos []nodoPublicado `json:"hijos"`
}

func raizPublicada(t *testing.T, linea string) nodoPublicado {
	t.Helper()
	var modelo struct {
		Raiz nodoPublicado `json:"raiz"`
	}
	if err := json.Unmarshal([]byte(linea), &modelo); err != nil {
		t.Fatalf("el modelo no se lee: %v", err)
	}
	return modelo.Raiz
}

func nodoPorIDRef(raiz nodoPublicado, idRef string) *nodoPublicado {
	if raiz.IDRef == idRef {
		return &raiz
	}
	for i := range raiz.Hijos {
		if n := nodoPorIDRef(raiz.Hijos[i], idRef); n != nil {
			return n
		}
	}
	return nil
}

// TestElHotSwapDeRecursosRepintaElLayoutSinReiniciar es la falsación del defecto reportado: sin
// entregar el apk nuevo a la sesión viva, `modeloConResultado` re-parseaba SIEMPRE el main.xml de
// arranque. Aquí el segundo build cambia el id y el texto del TextView; el modelo tiene que publicar
// el nuevo y conservar el contador de los dos clics previos y el id de la orden.
func TestElHotSwapDeRecursosRepintaElLayoutSinReiniciar(t *testing.T) {
	s := sesionDelContador(t)

	// estado vivo antes del swap: dos clics con el sumador +1 del arranque
	for n := 0; n < 2; n++ {
		entrega(t, s, fmt.Sprintf("clic-%d", n+1), []string{"--pulsar", "id/pulsar"})
	}
	if got := len(s.res.Pulsaciones); got != 2 {
		t.Fatalf("Pulsaciones = %v y se esperaban 2 antes del swap", s.res.Pulsaciones)
	}
	antes := raizPublicada(t, mustLinea(t, s, "antes", []string{}))
	if n := nodoPorIDRef(antes, "0x7f010001"); n == nil || n.Texto != "Pulsos: 0" {
		t.Fatalf("la pantalla de arranque no trae el TextView original: %+v", antes.Hijos)
	}

	// segundo build: el dex pasa a sumar +5 y el main.xml trae otro id y otro texto literal
	dexNuevo := dexDelContadorCon(t, "5")
	layout := layoutDelContador()
	layout.raiz.hijos[0].attrs[0].datos = 0x7f010010 // era id/total (0x7f010001)
	layout.raiz.hijos[0].attrs[4].texto = "Interfaz cambiada"
	apkNuevo := apkDelContadorConLayout(t, layout, fuentesDelContador(t)...)

	base := s.base
	ids := []string{}
	s.publica = func(id any, codigo int) {
		if codigo != 0 {
			t.Errorf("la orden swap devolvió código %d", codigo)
		}
		ids = append(ids, fmt.Sprint(id))
	}
	linea := mustLinea(t, s, "swap", ordenSwapRecursos(t, dexNuevo, apkNuevo))

	// la pantalla sale del apk NUEVO: el TextView viejo desaparece y aparece el id y el texto nuevos
	raiz := raizPublicada(t, linea)
	if viejo := nodoPorIDRef(raiz, "0x7f010001"); viejo != nil {
		t.Fatalf("el modelo sigue trayendo el TextView del apk viejo: %+v", viejo)
	}
	nuevo := nodoPorIDRef(raiz, "0x7f010010")
	if nuevo == nil || nuevo.Texto != "Interfaz cambiada" {
		t.Fatalf("el modelo no publica el main.xml nuevo: %+v", raiz.Hijos)
	}

	// el estado de la máquina, el dex y el id de la orden sobreviven al cambio de interfaz
	if got := len(s.res.Pulsaciones); got != 2 {
		t.Fatalf("el swap repitió o perdió clics: Pulsaciones = %v", s.res.Pulsaciones)
	}
	if s.base == base {
		t.Fatal("el dex no se intercambió en la misma orden")
	}
	if s.m.apk == nil || s.m.prog.apkRecursosVivos != s.m.apk || s.m.tablaInflado == nil {
		t.Fatal("los futuros inflados deben usar el APK nuevo, sin reiniciar la máquina")
	}
	if !bytes.Equal(s.datos, apkNuevo) {
		t.Fatal("la sesión no guardó el apk nuevo como fuente del layout")
	}
	if total := totalDe(t, linea); total != "Pulsos: 2" {
		t.Fatalf("el contador acumulado se perdió: %q", total)
	}
	if got := strings.Join(ids, ","); got != "swap" {
		t.Fatalf("el id de la sesión cambió: publicó %q", got)
	}
	// y sigue viva: un clic con el dex nuevo suma +5 sobre los dos clics anteriores
	if total := totalDe(t, mustLinea(t, s, "clic-final", []string{"--pulsar", "id/pulsar"})); total != "Pulsos: 7" {
		t.Fatalf("tras el swap el clic dio %q y se esperaba Pulsos: 7", total)
	}
}

// Fixture first-party reproducible para el rebind XML: conserva el mismo DEX y cambia solo
// android:onClick. Es un equivalente nuevo, separado del APK histórico cuyo hash no está disponible.
const fuenteRebindOnClick = `package com.hola.contador;
import android.app.*;
import android.os.*;
import android.view.*;
import android.widget.*;
public class MainActivity extends Activity {
    int pulsos = 0;
    TextView total;
    public void onCreate(Bundle state) {
        super.onCreate(state);
        setContentView(R.layout.main);
        total = (TextView) findViewById(R.id.total);
    }
    public void sumar(View v) { pulsos = pulsos + 1; total.setText("Pulsos: " + pulsos); }
    public void sumarDiez(View v) { pulsos = pulsos + 10; total.setText("Pulsos: " + pulsos); }
}
`

func apkDeRebindOnClick(t *testing.T, metodo string, fuente string, dex []byte) []byte {
	t.Helper()
	manifiesto, err := escribeAXML(manifiestoConActividad(".MainActivity"))
	if err != nil {
		t.Fatal(err)
	}
	layout := layoutDelContador()
	if metodo != "" {
		layout.raiz.hijos[1].attrs = append(layout.raiz.hijos[1].attrs, atributoEscribir{
			ns: "android", nombre: "onClick", id: 0x0101026f, tipo: tipoCadena, texto: metodo,
		})
	}
	layoutBytes, err := escribeAXML(layout)
	if err != nil {
		t.Fatal(err)
	}
	arsc, err := escribeTablaRecursos(tablaDelContador())
	if err != nil {
		t.Fatal(err)
	}
	return zipDeEntradas(t, map[string][]byte{
		"AndroidManifest.xml": manifiesto,
		"resources.arsc":      arsc,
		"res/layout/main.xml": layoutBytes,
		"classes.dex":         dex,
	})
}

func ordenSwapSoloRecursos(t *testing.T, apk []byte) []string {
	t.Helper()
	ruta := filepath.Join(t.TempDir(), "recursos.apk")
	if err := os.WriteFile(ruta, apk, 0o644); err != nil {
		t.Fatal(err)
	}
	return []string{"--intercambiar-recursos", ruta}
}

func TestHotSwapRecursosReenlazaOnClickXMLEnSesionViva(t *testing.T) {
	dex := dexDeFuentes(t,
		fuenteJava{nombre: "R.java", contenido: rContador(t)},
		fuenteJava{nombre: "MainActivity.java", contenido: fuenteRebindOnClick},
	)
	inicial := apkDeRebindOnClick(t, "sumar", fuenteRebindOnClick, dex)
	s, err := nuevaSesionPreview(inicial, "", "")
	if err != nil {
		t.Fatal(err)
	}
	if got := totalDe(t, mustLinea(t, s, "before", []string{"--pulsar", "id/pulsar"})); got != "Pulsos: 1" {
		t.Fatalf("callback XML inicial: %q", got)
	}

	actualizado := apkDeRebindOnClick(t, "sumarDiez", fuenteRebindOnClick, dex)
	if _, code := entrega(t, s, "rebind", ordenSwapSoloRecursos(t, actualizado)); code != 0 {
		t.Fatalf("el rebind válido devolvió %d", code)
	}
	if got := totalDe(t, mustLinea(t, s, "after-rebind", []string{"--pulsar", "id/pulsar"})); got != "Pulsos: 11" {
		t.Fatalf("el callback XML no cambió en la sesión viva: %q, se esperaba Pulsos: 11", got)
	}
	if len(s.res.OyentesEvento) != 1 || s.res.OyentesEvento[0].Origen != "android:onClick" ||
		s.res.OyentesEvento[0].Metodo != "sumarDiez" {
		t.Fatalf("el inspector no refleja el callback XML efectivo: %+v", s.res.OyentesEvento)
	}

	quitado := apkDeRebindOnClick(t, "", fuenteRebindOnClick, dex)
	if _, code := entrega(t, s, "remove-xml", ordenSwapSoloRecursos(t, quitado)); code != 0 {
		t.Fatalf("quitar android:onClick devolvió %d", code)
	}
	if len(s.res.OyentesEvento) != 0 || len(s.res.Oyentes) != 0 {
		t.Fatalf("el callback XML retirado aún se anuncia: %+v / %+v", s.res.OyentesEvento, s.res.Oyentes)
	}
	linea, code := entrega(t, s, "click-without-listener", []string{"--pulsar", "id/pulsar"})
	if code == 0 || strings.Contains(linea, "Pulsos: 12") || totalDe(t, linea) != "Pulsos: 11" {
		t.Fatalf("el clic posterior a quitar XML no debe invocar el callback anterior: code=%d %s", code, linea)
	}
}

func TestHotSwapRecursosPreservaOverrideProgramaticoYNulidadExplicita(t *testing.T) {
	for _, tc := range []struct{ nombre, setter string }{
		{"programatico", `findViewById(R.id.pulsar).setOnClickListener(new View.OnClickListener() {
            public void onClick(View v) { total.setText("Programatico"); }
        });`},
		{"null", `findViewById(R.id.pulsar).setOnClickListener(null);`},
	} {
		t.Run(tc.nombre, func(t *testing.T) {
			fuente := strings.Replace(fuenteRebindOnClick, "        total = (TextView) findViewById(R.id.total);",
				"        total = (TextView) findViewById(R.id.total);\n        "+tc.setter, 1)
			dex := dexDeFuentes(t, fuenteJava{nombre: "R.java", contenido: rContador(t)},
				fuenteJava{nombre: "MainActivity.java", contenido: fuente})
			s, err := nuevaSesionPreview(apkDeRebindOnClick(t, "sumar", fuente, dex), "", "")
			if err != nil {
				t.Fatal(err)
			}
			nuevo := apkDeRebindOnClick(t, "sumarDiez", fuente, dex)
			if _, code := entrega(t, s, "rebind", ordenSwapSoloRecursos(t, nuevo)); code != 0 {
				t.Fatalf("el swap válido devolvió %d", code)
			}
			linea, code := entrega(t, s, "click", []string{"--pulsar", "id/pulsar"})
			if tc.nombre == "programatico" {
				if code != 0 || !strings.Contains(linea, "Programatico") || strings.Contains(linea, "Pulsos: 10") {
					t.Fatalf("el swap reemplazó el override programático: code=%d %s", code, linea)
				}
			} else if code != 2 || len(s.res.OyentesEvento) != 0 || strings.Contains(linea, "Pulsos: 10") {
				t.Fatalf("setOnClickListener(null) no mantuvo el callback vacío: code=%d %s", code, linea)
			}
		})
	}
}

func TestHotSwapRecursosInvalidoConservaCallbackYEstado(t *testing.T) {
	dex := dexDeFuentes(t,
		fuenteJava{nombre: "R.java", contenido: rContador(t)},
		fuenteJava{nombre: "MainActivity.java", contenido: fuenteRebindOnClick},
	)
	s, err := nuevaSesionPreview(apkDeRebindOnClick(t, "sumar", fuenteRebindOnClick, dex), "", "")
	if err != nil {
		t.Fatal(err)
	}
	if got := totalDe(t, mustLinea(t, s, "before", []string{"--pulsar", "id/pulsar"})); got != "Pulsos: 1" {
		t.Fatal(got)
	}
	antes := append([]byte(nil), s.datos...)
	antesOyentes := append([]listenerEventoVista(nil), s.res.OyentesEvento...)
	if _, code := entrega(t, s, "invalid", ordenSwapSoloRecursos(t, apkDeRebindOnClick(t, "noExiste", fuenteRebindOnClick, dex))); code != 2 {
		t.Fatal("el callback XML inválido debe rechazar el swap")
	}
	if !bytes.Equal(s.datos, antes) || len(s.res.OyentesEvento) != len(antesOyentes) ||
		s.res.OyentesEvento[0].Metodo != antesOyentes[0].Metodo {
		t.Fatalf("el swap inválido cambió el estado/listener anterior: %+v", s.res.OyentesEvento)
	}
	if got := totalDe(t, mustLinea(t, s, "after-reject", []string{"--pulsar", "id/pulsar"})); got != "Pulsos: 2" {
		t.Fatalf("se perdió la sesión tras rechazar el swap: %q", got)
	}
}

// TestElHotSwapRechazaUnApkSinLayoutSinTocarLaInterfazViva es la falsación del defecto confirmado:
// un zip válido sin `res/layout/main.xml` pasaba la comprobación de zip, se asignaba a `s.datos` y
// la sesión quedaba apuntando a un apk que modeloConResultado no puede pintar. La orden tiene que
// fallar cerrada con código 2 y conservar el layout anterior.
func TestElHotSwapRechazaUnApkSinLayoutSinTocarLaInterfazViva(t *testing.T) {
	s := sesionDelContador(t)
	datosViejos := append([]byte(nil), s.datos...)
	entrega(t, s, "clic", []string{"--pulsar", "id/pulsar"})

	// zip válido: el manifiesto y la tabla siguen apuntando a main.xml, pero la entrada del
	// layout no está. Es el build que el crítico encontró irrepresentable.
	manifiesto, err := escribeAXML(manifiestoConActividad(".Casos"))
	if err != nil {
		t.Fatalf("el manifiesto: %v", err)
	}
	arsc, err := escribeTablaRecursos(tablaDelContador())
	if err != nil {
		t.Fatalf("la tabla: %v", err)
	}
	sinLayout := zipDeEntradas(t, map[string][]byte{
		"AndroidManifest.xml": manifiesto,
		"resources.arsc":      arsc,
		"classes.dex":         dexDeFuentes(t, fuentesDelContador(t)...),
	})
	if _, err := zip.NewReader(bytes.NewReader(sinLayout), int64(len(sinLayout))); err != nil {
		t.Fatalf("el apk de la prueba no es un zip: %v", err)
	}
	ruta := filepath.Join(t.TempDir(), "sin-layout.apk")
	if err := os.WriteFile(ruta, sinLayout, 0o644); err != nil {
		t.Fatalf("el apk sin layout no se escribió: %v", err)
	}

	linea, codigo := entrega(t, s, "sin-layout", []string{"--intercambiar-recursos", ruta})
	if codigo != 2 {
		t.Fatalf("un apk sin layout devolvió %d y se esperaba 2", codigo)
	}
	if !bytes.Equal(s.datos, datosViejos) {
		t.Fatal("la sesión sustituyó el apk por uno sin layout")
	}
	if !strings.Contains(linea, banderaIntercambiarRecursos) ||
		!strings.Contains(linea, "res/layout/main.xml") {
		t.Fatalf("el error no dice qué falló: %s", linea)
	}

	// el modelo posterior sigue leyendo el layout viejo, y la orden siguiente sigue viva
	modelo, err := s.modeloConResultado()
	if err != nil {
		t.Fatalf("el modelo posterior al rechazo falló: %v", err)
	}
	if modelo.Layout != "res/layout/main.xml" {
		t.Fatalf("el layout posterior es %q y se esperaba el viejo", modelo.Layout)
	}
	lineaDespues := mustLinea(t, s, "despues", []string{})
	if total := totalDe(t, lineaDespues); total != "Pulsos: 1" {
		t.Fatalf("el estado posterior al rechazo dio %q y se esperaba Pulsos: 1", total)
	}
	raiz := raizPublicada(t, lineaDespues)
	if n := nodoPorIDRef(raiz, "0x7f010001"); n == nil || n.ID != "id/total" {
		t.Fatalf("la pantalla posterior al rechazo no trae el layout viejo: %+v", raiz.Hijos)
	}
}

func TestLaSionFallaCerrada(t *testing.T) {
	s := sesionDelContador(t)
	base := s.base
	entrega(t, s, "c1", []string{"--pulsar", "id/pulsar"})
	cambios := len(s.res.Intercambios)
	roto := []byte("esto no es un dex") // el dex nuevo no se lee
	_, codigo := entrega(t, s, "roto", ordenSwap(t, roto))
	if codigo != 2 {
		t.Fatalf("un dex roto devolvió %d y se esperaba 2", codigo)
	}
	if s.base != base {
		t.Fatal("un swap fallido cambió la base del siguiente delta")
	}
	if len(s.res.Intercambios) != cambios {
		t.Fatalf("un swap fallido publicó %d intercambios", len(s.res.Intercambios))
	}
	linea := mustLinea(t, s, "c2", []string{"--pulsar", "id/pulsar"})
	if total := totalDe(t, linea); total != "Pulsos: 2" {
		t.Fatalf("la sesión después del fallo contestó %q", total)
	}
}

// TestLaSesionNoPegaElErrorDeUnaOrdenMala encadena una orden rechazada con otra buena. El error
// pertenece a la orden que lo produjo: la línea buena no debe llevar `error` aunque el resultado
// acumulado (capturas, consola, intercambios) siga vivo. Cubre también un fallo de aplicaDelta.
func TestLaSesionNoPegaElErrorDeUnaOrdenMala(t *testing.T) {
	s := sesionDelContador(t)
	mala, codigo := entrega(t, s, "mala", []string{"--pulsar", "id/pulsar", "otro.apk"})
	if codigo != 2 || !strings.Contains(mala, "\"error\"") {
		t.Fatalf("la orden mala dio código %d y línea %q", codigo, mala)
	}
	buena, codigo := entrega(t, s, "buena", []string{"--pulsar", "id/pulsar"})
	if codigo != 0 {
		t.Fatalf("la orden buena dio código %d", codigo)
	}
	if strings.Contains(buena, "\"error\"") {
		t.Fatalf("la orden buena publicó el error pegajoso: %s", buena)
	}
	t.Logf("segunda línea JSON (orden buena, sin error): %s", buena)
	if total := totalDe(t, buena); total != "Pulsos: 1" {
		t.Fatalf("la orden buena contestó %q", total)
	}

	base := s.base
	rota, codigo := entrega(t, s, "delta-roto", ordenSwap(t, []byte("esto no es un dex")))
	if codigo != 2 || !strings.Contains(rota, "\"error\"") {
		t.Fatalf("el delta roto dio código %d y línea %q", codigo, rota)
	}
	if s.base != base {
		t.Fatal("el delta roto cambió la base")
	}
	buena2, codigo := entrega(t, s, "buena-2", []string{"--pulsar", "id/pulsar"})
	if codigo != 0 {
		t.Fatalf("la orden posterior al delta roto dio código %d", codigo)
	}
	if strings.Contains(buena2, "\"error\"") {
		t.Fatalf("la orden posterior al delta roto publicó el error pegajoso: %s", buena2)
	}
	if total := totalDe(t, buena2); total != "Pulsos: 2" {
		t.Fatalf("la orden posterior al delta roto contestó %q", total)
	}
}

// modeloNavegaSesion es el recorte del JSON que la navegación por sesión tiene que publicar: la
// actividad y el layout delante, el recorrido y los clics acumulados, y el rectángulo pulsable.
type modeloNavegaSesion struct {
	Actividad string `json:"actividad"`
	Layout    string `json:"layout"`
	Ejecucion struct {
		Actividad   string   `json:"actividad"`
		Pantallas   []string `json:"pantallas"`
		Pulsaciones []string `json:"pulsaciones"`
		Error       string   `json:"error"`
	} `json:"ejecucion"`
	Raiz *struct {
		Hijos []nodoNavegaSesion `json:"hijos"`
	} `json:"raiz"`
}

// nodoNavegaSesion es un view del modelo de navegación: basta con su id, su texto escrito, si
// registró oyente y su rectángulo para comprobar que un botón es pulsable.
type nodoNavegaSesion struct {
	ID            string `json:"id"`
	TextoDinamico string `json:"textoDinamico"`
	Oyente        bool   `json:"oyente"`
	Rect          struct {
		Ancho int `json:"ancho"`
		Alto  int `json:"alto"`
	} `json:"rect"`
}

func modeloNavegaDe(t *testing.T, linea string) modeloNavegaSesion {
	t.Helper()
	var m modeloNavegaSesion
	if err := json.Unmarshal([]byte(linea), &m); err != nil {
		t.Fatalf("el modelo de navegación no se lee: %v", err)
	}
	if m.Ejecucion.Error != "" {
		t.Fatalf("la ejecución de navegación falló: %s", m.Ejecucion.Error)
	}
	return m
}

// TestLaSesionNavegaEntreActividades es la regresión de D7: el bucle de sesión entregaba el clic y
// drenaba las tareas vencidas, pero no estabilizaba la navegación, así que un `startActivity` dejaba
// la máquina vieja delante aunque el `onClick` hubiera corrido. Con la corrección, un clic en
// id/abrir abre la segunda actividad con su rect pulsable, y id/volver vuelve a la primera
// conservando lo que el primer onCreate escribió.
func TestLaSesionNavegaEntreActividades(t *testing.T) {
	s, err := nuevaSesionPreview(apkDelNavega(t), "", "")
	if err != nil {
		t.Fatalf("la sesión de dos pantallas no arrancó: %v", err)
	}

	abrir := modeloNavegaDe(t, mustLinea(t, s, "abrir", []string{"--pulsar", "id/abrir"}))
	if abrir.Actividad != "com.hola.navega.SegundaActivity" {
		t.Errorf("tras el clic la actividad es %q y se esperaba la segunda", abrir.Actividad)
	}
	if abrir.Ejecucion.Actividad != "com.hola.navega.SegundaActivity" {
		t.Errorf("la ejecución dice %q y se esperaba la segunda", abrir.Ejecucion.Actividad)
	}
	if abrir.Layout != "res/layout/segunda.xml" {
		t.Errorf("el layout es %q y se esperaba el de la segunda pantalla", abrir.Layout)
	}
	quiero := []string{"com.hola.navega.MainActivity", "com.hola.navega.SegundaActivity"}
	if strings.Join(abrir.Ejecucion.Pantallas, "|") != strings.Join(quiero, "|") {
		t.Errorf("el recorrido tras abrir es %v y se esperaba %v", abrir.Ejecucion.Pantallas, quiero)
	}
	if abrir.Raiz == nil {
		t.Fatal("la segunda pantalla no trae raíz")
	}
	var volver *nodoNavegaSesion
	for i := range abrir.Raiz.Hijos {
		if abrir.Raiz.Hijos[i].ID == "id/volver" {
			volver = &abrir.Raiz.Hijos[i]
		}
	}
	if volver == nil {
		t.Fatalf("la segunda pantalla no tiene el botón id/volver: %+v", abrir.Raiz.Hijos)
	}
	if !volver.Oyente || volver.Rect.Ancho <= 0 || volver.Rect.Alto <= 0 {
		t.Errorf("id/volver no es pulsable: oyente=%t rect=%+v", volver.Oyente, volver.Rect)
	}

	vuelta := modeloNavegaDe(t, mustLinea(t, s, "volver", []string{"--pulsar", "id/volver"}))
	if vuelta.Actividad != "com.hola.navega.MainActivity" {
		t.Errorf("tras volver la actividad es %q y se esperaba la primera", vuelta.Actividad)
	}
	if vuelta.Layout != "res/layout/main.xml" {
		t.Errorf("tras volver el layout es %q y se esperaba el principal", vuelta.Layout)
	}
	quiero = append(quiero, "com.hola.navega.MainActivity")
	if strings.Join(vuelta.Ejecucion.Pantallas, "|") != strings.Join(quiero, "|") {
		t.Errorf("el recorrido tras volver es %v y se esperaba %v", vuelta.Ejecucion.Pantallas, quiero)
	}
	if got := strings.Join(vuelta.Ejecucion.Pulsaciones, ","); got != "id/abrir,id/volver" {
		t.Errorf("los clics acumulados son %q y se esperaban dos", got)
	}
	if vuelta.Raiz == nil || len(vuelta.Raiz.Hijos) != 2 ||
		vuelta.Raiz.Hijos[0].TextoDinamico != "Pulsos: 1" {
		t.Errorf("al volver no se conservó el estado de la primera pantalla: %+v", vuelta.Raiz)
	}
}

// Helpers del cronómetro por sesión ------------------------------------------------------------

// tablaDelCronometroSesion es la tabla de una apk mínima con tres ids ordenados por nombre: el
// botón que inicia, el TextView del pulso y el TextView de la hora; el cuarto recurso es el layout.
func tablaDelCronometroSesion() tablaEscribir {
	return tablaEscribir{
		idPaquete: 0x7f, nombrePaquete: "com.hola.reloj",
		global: []string{"res/layout/main.xml"}, globalUTF8: true,
		nombresTipo: []string{"id", "layout"}, nombresUTF8: false,
		claves: []string{"iniciar", "main", "pulso", "tiempo"}, clavesUTF8: true,
		tipos: []tipoEscribir{
			{
				id: 1, specFlags: []uint32{0, 0, 0},
				bloques: []bloqueEscribir{{entradas: []entradaEscribir{
					{clave: 0, flags: 0x0004, valor: valorEscribir{tipo: 0x12, datos: 0}}, // iniciar
					{clave: 2, flags: 0x0004, valor: valorEscribir{tipo: 0x12, datos: 0}}, // pulso
					{clave: 3, flags: 0x0004, valor: valorEscribir{tipo: 0x12, datos: 0}}, // tiempo
				}}},
			},
			{
				id: 2, specFlags: []uint32{0},
				bloques: []bloqueEscribir{{entradas: []entradaEscribir{
					{clave: 1, valor: valorEscribir{tipo: 0x03, datos: 0}}, // main
				}}},
			},
		},
	}
}

// layoutDelCronometroSesion pone los dos TextView y el botón con los ids de la tabla anterior:
// iniciar=0x7f010000, pulso=0x7f010001 y tiempo=0x7f010002 (el orden es el de las claves del tipo).
func layoutDelCronometroSesion() documentoAXML {
	texto := func(id uint32) *elementoEscribir {
		return &elementoEscribir{
			nombre: "TextView", linea: 3,
			attrs: []atributoEscribir{
				{ns: "android", nombre: "id", id: 0x010100d0, tipo: tipoReferencia, datos: id},
				{ns: "android", nombre: "layout_width", id: 0x010100f4, tipo: tipoEnteroDec, datos: 0xfffffffe},
				{ns: "android", nombre: "layout_height", id: 0x010100f5, tipo: tipoEnteroDec, datos: 0xfffffffe},
			},
		}
	}
	return documentoAXML{
		ns:   []declaracionNS{{prefijo: "android", uri: uriAndroid, linea: 2}},
		utf8: true,
		raiz: &elementoEscribir{
			nombre: "LinearLayout", linea: 2,
			attrs: []atributoEscribir{
				{ns: "android", nombre: "orientation", id: 0x010100c4, tipo: tipoEnteroDec, datos: 1},
				{ns: "android", nombre: "layout_width", id: 0x010100f4, tipo: tipoEnteroDec, datos: 0xffffffff},
				{ns: "android", nombre: "layout_height", id: 0x010100f5, tipo: tipoEnteroDec, datos: 0xffffffff},
			},
			hijos: []*elementoEscribir{
				texto(0x7f010002), // tiempo
				texto(0x7f010001), // pulso
				{
					nombre: "Button", linea: 20,
					attrs: []atributoEscribir{
						{ns: "android", nombre: "id", id: 0x010100d0, tipo: tipoReferencia, datos: 0x7f010000},
						{ns: "android", nombre: "layout_width", id: 0x010100f4, tipo: tipoEnteroDec, datos: 0xfffffffe},
						{ns: "android", nombre: "layout_height", id: 0x010100f5, tipo: tipoEnteroDec, datos: 0xfffffffe},
						{ns: "android", nombre: "text", id: 0x0101014f, tipo: tipoCadena, texto: "Iniciar"},
					},
				},
			},
		},
	}
}

func apkDelCronometroSesion(t *testing.T) []byte {
	t.Helper()
	manifiesto, err := escribeAXML(manifiestoConActividad(".Casos"))
	if err != nil {
		t.Fatalf("el manifiesto: %v", err)
	}
	layout, err := escribeAXML(layoutDelCronometroSesion())
	if err != nil {
		t.Fatalf("el layout: %v", err)
	}
	arsc, err := escribeTablaRecursos(tablaDelCronometroSesion())
	if err != nil {
		t.Fatalf("la tabla: %v", err)
	}
	r, err := rDeTabla(tablaDelCronometroSesion())
	if err != nil {
		t.Fatalf("el R.java no sale de la tabla: %v", err)
	}
	return zipDeEntradas(t, map[string][]byte{
		"AndroidManifest.xml": manifiesto,
		"resources.arsc":      arsc,
		"res/layout/main.xml": layout,
		"classes.dex": dexDeFuentes(t,
			fuenteJava{nombre: "R.java", contenido: r},
			fuenteJava{nombre: "Casos.java", contenido: fuenteCronometroSesion}),
	})
}

// fuenteCronometroSesion arranca un tic a los 1000 ms cuando se pulsa id/iniciar. El modelo arranca
// sin hora escrita y solo la publica cuando vence la tarea: sin la orden --avanzar no hay tic.
const fuenteCronometroSesion = `package com.hola.reloj;

import android.app.*;
import android.os.*;
import android.view.*;
import android.widget.*;

public class Casos extends Activity implements Runnable {
    TextView tiempo;
    TextView pulso;
    Handler reloj;
    int pulsos = 0;

    public void onCreate(Bundle savedInstanceState) {
        super.onCreate(savedInstanceState);
        setContentView(R.layout.main);
        tiempo = (TextView) findViewById(R.id.tiempo);
        pulso = (TextView) findViewById(R.id.pulso);
        reloj = new Handler();
        findViewById(R.id.iniciar).setOnClickListener(new View.OnClickListener() {
            public void onClick(View v) {
                iniciar();
            }
        });
    }

    private void iniciar() {
        reloj.postDelayed(this, 1000L);
    }

    public void run() {
        pulsos = pulsos + 1;
        tiempo.setText("tiempo 00:01.00");
        pulso.setText("pulso " + pulsos);
    }
}
`

// capturaSesionDe lee el texto dinámico de un id del modelo que publicó la sesión.
func capturaSesionDe(t *testing.T, linea, id string) string {
	t.Helper()
	var modelo struct {
		Ejecucion struct {
			Capturas []struct {
				ID    string `json:"id"`
				Texto string `json:"texto"`
			} `json:"capturas"`
		} `json:"ejecucion"`
	}
	if err := json.Unmarshal([]byte(linea), &modelo); err != nil {
		t.Fatalf("el modelo no se lee: %v", err)
	}
	for i := len(modelo.Ejecucion.Capturas) - 1; i >= 0; i-- {
		if modelo.Ejecucion.Capturas[i].ID == id {
			return modelo.Ejecucion.Capturas[i].Texto
		}
	}
	return ""
}

// TestLaSesionAvanzaElRelojConLaOrden es la falsación del defecto reportado: en modo sesión el
// `--avanzar` caía en `entregaEvento`, que no tiene caso para esa orden, y el fin-orden salía con
// código 0 mientras el reloj seguía en 0. Aquí se pulsa id/iniciar, se entrega --avanzar 1000 y el
// modelo tiene que publicar reloj=1000, la hora 00:01.00 y el pulso de la tarea vencida.
func TestLaSesionAvanzaElRelojConLaOrden(t *testing.T) {
	s, err := nuevaSesionPreview(apkDelCronometroSesion(t), "", "")
	if err != nil {
		t.Fatalf("la sesión del cronómetro no arrancó: %v", err)
	}
	if s.res.RelojPendiente {
		t.Fatal("reloj activo sin tareas")
	}
	inicio := mustLinea(t, s, "iniciar", []string{"--pulsar", "id/iniciar"})
	var reloj struct {
		Ejecucion struct {
			Pendiente bool `json:"relojPendiente"`
		} `json:"ejecucion"`
	}
	if err := json.Unmarshal([]byte(inicio), &reloj); err != nil || !reloj.Ejecucion.Pendiente {
		t.Fatalf("no publicó tarea pendiente: %v", err)
	}
	linea := mustLinea(t, s, "avance", []string{"--avanzar", "1000"})
	if s.res.RelojPendiente {
		t.Fatal("reloj sigue activo tras vaciar la cola")
	}

	var modelo struct {
		Ejecucion struct {
			Reloj int64 `json:"reloj"`
		} `json:"ejecucion"`
	}
	if err := json.Unmarshal([]byte(linea), &modelo); err != nil {
		t.Fatalf("el modelo no se lee: %v", err)
	}
	if modelo.Ejecucion.Reloj != 1000 {
		t.Fatalf("reloj = %d y se esperaba 1000: el --avanzar se descartó en la sesión", modelo.Ejecucion.Reloj)
	}
	if got := capturaSesionDe(t, linea, "id/tiempo"); got != "tiempo 00:01.00" {
		t.Errorf("tiempo = %q y se esperaba «tiempo 00:01.00»", got)
	}
	if got := capturaSesionDe(t, linea, "id/pulso"); got != "pulso 1" {
		t.Errorf("pulso = %q y se esperaba «pulso 1»", got)
	}
}

// La denegación al arrancar la sesión se mide sobre la primitiva compartida: el wrapper wasm
// (previewsesion_js.go) y la orden viva (previewsesion.go) llaman a aplicaPermisos con la lista
// completa. Aquí se falsifica el defecto que rechazó el crítico: escribir sobre el mapa sin
// reemplazarlo hacía que un permiso concedido antes sobreviviera a un arranque sin --permiso.

// TestArranqueSinPermisosDeniegaLoConcedidoAntes cubre las tres decisiones del arranque: conceder A,
// arrancar sin permisos (A queda denegado) y arrancar con A (A queda concedido).
func TestArranqueSinPermisosDeniegaLoConcedidoAntes(t *testing.T) {
	rom, err := cargaRom("", nil, "")
	if err != nil {
		t.Fatalf("cargaRom: %v", err)
	}
	const a = "android.permission.BLUETOOTH_CONNECT"

	aplicaPermisos(rom, []string{a})
	if !rom.concedido(a) {
		t.Fatal("A no quedó concedido al aplicar la lista que lo contiene")
	}

	aplicaPermisos(rom, nil)
	if rom.concedido(a) {
		t.Fatalf("A sigue concedido tras arrancar sin permisos: mapa=%v", rom.concedidos)
	}
	if _, sigue := rom.concedidos[a]; sigue {
		t.Fatalf("la clave de A sigue en el mapa tras el arranque sin permisos: %v", rom.concedidos)
	}

	aplicaPermisos(rom, []string{a})
	if !rom.concedido(a) {
		t.Fatal("A no quedó concedido al arrancar con A en la lista")
	}
}

// TestArranqueCreaElMapaSiEsNil exige que la escritura no panic cuando la ROM aún no trae mapa.
func TestArranqueCreaElMapaSiEsNil(t *testing.T) {
	rom, err := cargaRom("", nil, "")
	if err != nil {
		t.Fatalf("cargaRom: %v", err)
	}
	rom.concedidos = nil
	const a = "android.permission.BLUETOOTH_CONNECT"
	aplicaPermisos(rom, []string{a})
	if !rom.concedido(a) {
		t.Fatalf("con el mapa nil, A no quedó concedido: %v", rom.concedidos)
	}
}

// modeloPublicadoDePrueba lee la línea que publica una orden viva sin inventar campos: solo toca
// el contrato JSON que ya existe (`ejecucion` y `raiz` con sus hijos).
type modeloPublicadoDePrueba struct {
	Ejecucion struct {
		Error       string   `json:"error"`
		Pulsaciones []string `json:"pulsaciones"`
	} `json:"ejecucion"`
	Raiz *nodoVista `json:"raiz"`
}

func leeModeloPublicado(t *testing.T, linea string) *modeloPublicadoDePrueba {
	t.Helper()
	var doc modeloPublicadoDePrueba
	if err := json.Unmarshal([]byte(linea), &doc); err != nil {
		t.Fatalf("el modelo publicado no se lee como JSON: %v", err)
	}
	return &doc
}

// filasVisiblesDe devuelve el texto de los hijos visibles que el modelo pinta bajo ese id. Es el
// mismo aserto para la sesión viva y para la pasada única, leído del JSON en los dos casos.
func filasVisiblesDe(t *testing.T, raiz *nodoVista, id string) []string {
	t.Helper()
	filas := []string{}
	var recorre func(*nodoVista)
	recorre = func(n *nodoVista) {
		if n == nil {
			return
		}
		if n.ID == id {
			for _, hijo := range n.Hijos {
				if hijo.Visible && hijo.Oyente {
					filas = append(filas, hijo.Texto)
				}
			}
		}
		for _, hijo := range n.Hijos {
			recorre(hijo)
		}
	}
	recorre(raiz)
	return filas
}

// TestLaSesionEntregaClicDeFilaEnOrdenesVivas falsifica el defecto del clic: entregado como orden
// viva, `id/list:5` tiene que abrir `test_files` igual que en la pasada única.
func TestLaSesionEntregaClicDeFilaEnOrdenesVivas(t *testing.T) {
	apk := apkRealDeFidelidad(t, "com.martinmimigames.simplefileexplorer_20.apk")
	s, err := nuevaSesionPreviewDelEntornoConOpciones(apk, opcionesPreview{
		rom:      rutaDelFicheroRom(),
		permisos: []string{"android.permission.READ_EXTERNAL_STORAGE", "android.permission.WRITE_EXTERNAL_STORAGE"},
	})
	if err != nil {
		t.Fatalf("la sesión del gestor no arrancó: %v", err)
	}
	pedidos := []struct {
		id   string
		argv []string
	}{
		{"1", []string{"--pulsar", "id/menu_quick_switch"}},
		{"2", []string{"--pulsar", "id/drive_list:0"}},
		{"3", []string{"--pulsar", "id/list:5"}},
	}
	var linea string
	var cod int
	for _, pedido := range pedidos {
		linea, cod = entrega(t, s, pedido.id, pedido.argv)
		if cod != 0 {
			t.Fatalf("la orden %s devolvió código %d", pedido.id, cod)
		}
		doc := leeModeloPublicado(t, linea)
		if doc.Ejecucion.Error != "" {
			t.Fatalf("la orden %s publicó error %q", pedido.id, doc.Ejecucion.Error)
		}
	}
	doc := leeModeloPublicado(t, linea)
	if pulsaciones := doc.Ejecucion.Pulsaciones; len(pulsaciones) == 0 ||
		pulsaciones[len(pulsaciones)-1] != "id/list:5" {
		t.Fatalf("Pulsaciones = %v y la última tiene que ser id/list:5", pulsaciones)
	}
	if got, want := strings.Join(filasVisiblesDe(t, doc.Raiz, "id/list"), "|"),
		"test_file1.txt|test_file2.txt|test_file3.txt"; got != want {
		t.Fatalf("filas visibles de id/list = %q y se esperaba %q", got, want)
	}
}

// TestLaSesionArrancaConLaRomDelPanel falsifica el defecto de la bandera: `--rom` y `--permiso`
// del arranque tienen que llegar a cargaRom, no solo al parser de la orden de una pasada.
func TestLaSesionArrancaConLaRomDelPanel(t *testing.T) {
	apk := apkRealDeFidelidad(t, "com.martinmimigames.simplefileexplorer_20.apk")
	s, err := nuevaSesionPreviewDelEntornoConOpciones(apk, opcionesPreview{
		rom:      rutaDelFicheroRom(),
		permisos: []string{"android.permission.READ_EXTERNAL_STORAGE", "android.permission.WRITE_EXTERNAL_STORAGE"},
	})
	if err != nil {
		t.Fatalf("el arranque con la ROM del panel falló: %v", err)
	}
	rom := s.m.romActiva()
	if rom.arbol["/storage/emulated/0/test_files"] == nil {
		t.Fatal("la sesión no arrancó con la ROM del panel: falta /storage/emulated/0/test_files")
	}
	if !rom.concedido("android.permission.READ_EXTERNAL_STORAGE") {
		t.Fatal("READ_EXTERNAL_STORAGE no quedó concedido en el arranque")
	}
	var linea string
	var cod int
	for _, pedido := range []string{"id/menu_quick_switch", "id/drive_list:0"} {
		linea, cod = entrega(t, s, pedido, []string{"--pulsar", pedido})
		if cod != 0 {
			t.Fatalf("la orden %s devolvió código %d", pedido, cod)
		}
		doc := leeModeloPublicado(t, linea)
		if doc.Ejecucion.Error != "" {
			t.Fatalf("la orden %s publicó error %q", pedido, doc.Ejecucion.Error)
		}
	}
	doc := leeModeloPublicado(t, linea)
	if got, want := strings.Join(filasVisiblesDe(t, doc.Raiz, "id/list"), "|"),
		"Android|Documents|Download|Music|test_files"; got != want {
		t.Fatalf("filas visibles de id/list = %q y se esperaba %q", got, want)
	}
}

// TestElCaminoDeUnaPasadaSigueAbriendoLaFila es el control: compartir el despacho con la sesión
// viva no puede quitarle el clic en una fila al comando de una sola pasada.
func TestElCaminoDeUnaPasadaSigueAbriendoLaFila(t *testing.T) {
	apk := apkRealDeFidelidad(t, "com.martinmimigames.simplefileexplorer_20.apk")
	m, err := modeloVistaDeAPKConOpciones(apk, opcionesPreview{
		rom:      rutaDelFicheroRom(),
		permisos: []string{"android.permission.READ_EXTERNAL_STORAGE", "android.permission.WRITE_EXTERNAL_STORAGE"},
		guion: []eventoUsuario{
			{Tipo: ordenPulsarTipo, Dato: "id/menu_quick_switch"},
			{Tipo: ordenPulsarTipo, Dato: "id/drive_list:0"},
			{Tipo: ordenPulsarTipo, Dato: "id/list:5"},
		},
	})
	if err != nil {
		t.Fatalf("el preview del gestor en una pasada falló: %v", err)
	}
	if m.Ejecucion.Error != "" {
		t.Fatalf("el preview de una pasada publicó error %q", m.Ejecucion.Error)
	}
	if pulsaciones := m.Ejecucion.Pulsaciones; len(pulsaciones) == 0 ||
		pulsaciones[len(pulsaciones)-1] != "id/list:5" {
		t.Fatalf("Pulsaciones = %v y la última tiene que ser id/list:5", pulsaciones)
	}
	if got, want := strings.Join(filasVisiblesDe(t, m.Raiz, "id/list"), "|"),
		"test_file1.txt|test_file2.txt|test_file3.txt"; got != want {
		t.Fatalf("filas visibles de id/list = %q y se esperaba %q", got, want)
	}
}

// portadaPublicada es el contrato que la sesión viva tiene que conservar del arranque: la pantalla
// de Compose, su número de nodos y el icono del manifiesto.
type portadaPublicada struct {
	Layout string              `json:"layout"`
	Nodos  int                 `json:"nodos"`
	Icono  *recursoImagenVista `json:"icono"`
	Raiz   *nodoVista          `json:"raiz"`
}

// TestLaPrimeraOrdenConservaLaPortadaDeCompose falsifica el defecto confirmado: con la APK medida,
// el arranque publica Compose con 22 nodos e icono, pero la reconstrucción de la sesión viva no
// consultaba la composición y volvía al marco sin layout. Las dos lecturas tienen que coincidir.
func TestLaPrimeraOrdenConservaLaPortadaDeCompose(t *testing.T) {
	aíslaLosServiciosDelPreview(t)
	ruta := os.Getenv("APK_FDROID")
	if ruta == "" {
		t.Skip("falta APK_FDROID: la paridad de Compose exige la APK medida")
	}
	datos, err := os.ReadFile(ruta)
	if err != nil {
		t.Fatalf("no se pudo leer la APK %s: %v", ruta, err)
	}
	comprueba := func(quien string, p portadaPublicada) {
		t.Helper()
		if got, want := p.Layout, "compose:org.fdroid.MainActivity"; got != want {
			t.Errorf("%s: layout=%q y se esperaba %q", quien, got, want)
		}
		if got, want := p.Nodos, 22; got != want {
			t.Errorf("%s: nodos=%d y se esperaban %d", quien, got, want)
		}
		if p.Icono == nil {
			t.Errorf("%s: sin icono: la portada del manifiesto se perdió", quien)
		}
		if p.Raiz == nil || p.Raiz.Tipo != "Column" {
			t.Errorf("%s: la raíz no es la Column de Compose: %+v", quien, p.Raiz)
		}
	}

	arranque, err := modeloVistaDeAPKCon(datos, "", true)
	if err != nil {
		t.Fatalf("el arranque de la APK de Compose falló: %v", err)
	}
	comprueba("arranque", portadaPublicada{Layout: arranque.Layout, Nodos: arranque.Nodos,
		Icono: arranque.Icono, Raiz: arranque.Raiz})

	s, err := nuevaSesionPreview(datos, "", "")
	if err != nil {
		t.Fatalf("la sesión no arrancó: %v", err)
	}
	linea, codigo := entrega(t, s, "primera-orden", []string{})
	if codigo != 0 {
		t.Fatalf("la primera orden devolvió %d: %s", codigo, linea)
	}
	var vivo portadaPublicada
	if err := json.Unmarshal([]byte(linea), &vivo); err != nil {
		t.Fatalf("la primera orden no publicó JSON: %v", err)
	}
	comprueba("primera orden", vivo)
	t.Logf("arranque: layout=%q nodos=%d icono=%v", arranque.Layout, arranque.Nodos, arranque.Icono != nil)
	t.Logf("primera orden: layout=%q nodos=%d icono=%v", vivo.Layout, vivo.Nodos, vivo.Icono != nil)
}

// TestLaOrdenFallidaNoDejaLosPermisosQuePedia falsifica la duda baja: --permiso se aplicaba antes
// del guion y, si una orden del guion fallaba, la concesión seguía en la ROM viva aunque la orden
// devolviera código 2. La reversión no puede tocar los permisos de una orden que sí termina bien.
func TestLaOrdenFallidaNoDejaLosPermisosQuePedia(t *testing.T) {
	s := sesionDelContador(t)
	rom := s.m.romActiva()
	const viejo = "android.permission.VIEJO"
	const nuevo = "android.permission.NUEVO"
	rom.concedidos[viejo] = true

	// Un fichero que se lee al extraer la bandera pero no es un zip: el error no aparece hasta que
	// el guion intenta aplicar el intercambio, es decir, DESPUÉS de aplicar --permiso.
	rutaMala := filepath.Join(t.TempDir(), "roto.apk")
	if err := os.WriteFile(rutaMala, []byte("no es un zip"), 0o600); err != nil {
		t.Fatalf("el apk roto no se escribió: %v", err)
	}
	linea, codigo := entrega(t, s, "mala",
		[]string{"--permiso=" + nuevo, "--intercambiar-recursos", rutaMala})
	if codigo != 2 {
		t.Fatalf("la orden con el apk roto devolvió %d y se esperaba 2: %s", codigo, linea)
	}
	if rom.concedidos[nuevo] {
		t.Fatal("la orden fallida concedió el permiso que pedía")
	}
	if _, hay := rom.concedidos[nuevo]; hay {
		t.Fatalf("la clave del permiso fallido sigue en el mapa: %v", rom.concedidos)
	}
	if !rom.concedidos[viejo] {
		t.Fatalf("la reversión borró el permiso que ya estaba concedido: %v", rom.concedidos)
	}

	// control: la misma bandera en una orden buena sí fija la lista completa de la sesión
	linea, codigo = entrega(t, s, "buena", []string{"--permiso=" + nuevo})
	if codigo != 0 {
		t.Fatalf("la orden buena devolvió %d: %s", codigo, linea)
	}
	if !rom.concedidos[nuevo] {
		t.Fatalf("la orden buena no concedió el permiso: %v", rom.concedidos)
	}
	if rom.concedidos[viejo] {
		t.Fatalf("la orden buena no sustituyó la lista completa: %v", rom.concedidos)
	}
}

// nodoPublicadoVivo es la forma JSON del nodo que la orden viva publica; solo recoge los campos
// que fija la franja medida de §458.
type nodoPublicadoVivo struct {
	Tipo  string `json:"tipo"`
	Texto string `json:"texto"`
	Fondo string `json:"fondo"`
	Color string `json:"color"`
	Rect  struct {
		Alto int `json:"alto"`
	} `json:"rect"`
	Hijos []nodoPublicadoVivo `json:"hijos"`
}

// buscaBarraViva recorre el árbol publicado buscando la franja medida por fondo, tinta y altura.
func buscaBarraViva(n nodoPublicadoVivo, fondo string, alto int) *nodoPublicadoVivo {
	if n.Fondo == fondo && n.Color == "#e1e1e2" && n.Rect.Alto == alto {
		return &n
	}
	for _, h := range n.Hijos {
		if hallada := buscaBarraViva(h, fondo, alto); hallada != nil {
			return hallada
		}
	}
	return nil
}

// TestLaSesionVivaPublicaLaBarraMedida falsifica la ruta viva de §458: antes de llamar a
// `barraCelEjemplo` en las tres salidas de `modeloConResultado`, la orden de la sesión publicaba el
// marco o el layout SIN la franja, aunque el arranque de una sola pasada sí la tenía. El JSON de la
// orden (aquí la orden 2) debe llevar el nodo medido: fondo `#1a1b20` a 78 dp en cuatro apps y
// `#0a0b0d` a 55 dp en chatbt, con tinta `#e1e1e2`.
func TestLaSesionVivaPublicaLaBarraMedida(t *testing.T) {
	aíslaLosServiciosDelPreview(t)
	home, err := os.UserHomeDir()
	if err != nil {
		t.Skipf("sin directorio de usuario: %v", err)
	}
	casos := []struct {
		nombre string
		fondo  string
		alto   int
	}{
		{"lienzo", "#1a1b20", 78}, // sin-layout: raíz FrameLayout con la etiqueta
		{"notas", "#1a1b20", 78},  // layout XML normal
		{"tareas", "#1a1b20", 78},
		{"cronometro", "#1a1b20", 78},
		{"chatbt", "#0a0b0d", 55}, // la única con fondo distinto
	}
	for _, caso := range casos {
		t.Run(caso.nombre, func(t *testing.T) {
			ruta := filepath.Join(home, ".cache", "apkc-web", "apps-ejemplo", caso.nombre+".apk")
			datos, err := os.ReadFile(ruta)
			if err != nil {
				t.Skipf("sin la APK de ejemplo %s: %v", ruta, err)
			}
			s, err := nuevaSesionPreview(datos, "", "")
			if err != nil {
				t.Fatalf("la sesión de %s no arrancó: %v", caso.nombre, err)
			}
			// Orden 2: sin guion, la cola de modeloConResultado repinta y publica el JSON vivo.
			linea, codigo := entrega(t, s, "orden-2", []string{})
			if codigo != 0 {
				t.Fatalf("la orden 2 de %s devolvió %d: %s", caso.nombre, codigo, linea)
			}
			var modelo struct {
				Raiz  nodoPublicadoVivo `json:"raiz"`
				Nodos int               `json:"nodos"`
			}
			if err := json.Unmarshal([]byte(linea), &modelo); err != nil {
				t.Fatalf("la orden 2 de %s no publicó JSON: %v", caso.nombre, err)
			}
			barra := buscaBarraViva(modelo.Raiz, caso.fondo, caso.alto)
			if barra == nil {
				t.Fatalf("la orden 2 de %s no publica la franja medida: fondo=%s alto=%d, raiz=%+v",
					caso.nombre, caso.fondo, caso.alto, modelo.Raiz)
			}
			if barra.Texto == "" {
				t.Errorf("la franja de %s no lleva el android:label del manifiesto", caso.nombre)
			}
		})
	}
}

// La sesión incremental debe compartir el despacho de diálogos del preview de pasada única.
func TestLaSesionEntregaBotonesDeDialogo(t *testing.T) {
	apk := apkDelContador(t,
		fuenteJava{nombre: "R.java", contenido: rContador(t)},
		fuenteJava{nombre: "MainActivity.java", contenido: fuenteDialogo})
	s, err := nuevaSesionPreview(apk, "", "")
	if err != nil {
		t.Fatal(err)
	}
	modelo := func(id, pedido string) *modeloVista {
		t.Helper()
		var m modeloVista
		if err := json.Unmarshal([]byte(mustLinea(t, s, id, []string{"--pulsar", pedido})), &m); err != nil {
			t.Fatal(err)
		}
		return &m
	}
	if _, codigo := entrega(t, s, "sin-dialogo", []string{"--pulsar", "dialogo/positivo"}); codigo != 2 {
		t.Fatal("aceptó botón sin diálogo")
	}
	for i, prueba := range []struct{ pedido, texto string }{{"dialogo/positivo", "Aceptado"}, {"dialogo/negativo", "Cancelado"}} {
		if m := modelo(fmt.Sprint(i, "abrir"), "id/pulsar"); m.Dialogo == nil {
			t.Fatal("no abrió diálogo")
		}
		m := modelo(fmt.Sprint(i, "responder"), prueba.pedido)
		if m.Dialogo != nil || len(m.Ejecucion.Dialogos) != 0 || textoDelModelo(t, m) != prueba.texto {
			t.Fatalf("diálogo: %+v", m)
		}
		if m.Ejecucion.Pulsaciones[len(m.Ejecucion.Pulsaciones)-1] != prueba.pedido {
			t.Fatal("falta historial de botón")
		}
	}
}

// Original APK: permission gate, actual programmatic dialog callbacks and guest ROM mutations.
func TestD5ExploradorRealCarpetasYRecreacion(t *testing.T) {
	apk := apkRealDeFidelidad(t, "com.martinmimigames.simplefileexplorer_20.apk")
	s, err := nuevaSesionPreviewConOpciones(apk, opcionesPreview{permisos: []string{"android.permission.READ_EXTERNAL_STORAGE", "android.permission.WRITE_EXTERNAL_STORAGE"}})
	if err != nil {
		t.Fatal(err)
	}
	orden := func(args ...string) {
		t.Helper()
		line, cod := entrega(t, s, "D5", args)
		if cod != 0 || leeModeloPublicado(t, line).Ejecucion.Error != "" {
			t.Fatalf("orden %v: %d", args, cod)
		}
	}
	pulsa := func(id string) { t.Helper(); orden("--pulsar", id) }
	pulsa("id/list:3")
	abre := func() { pulsa("id/menu_button"); pulsa("id/menu_create_new_directory") }
	abre()
	orden("--escribir", "dialogo-campo-vista-7f03000f/Prueba_D5")
	pulsa("dialogo/vista-7f03000e")
	rom := s.m.romActiva()
	base := "/storage/emulated/0/Download/"
	if n := rom.arbol[base+"Prueba_D5"]; n == nil || !n.directorio {
		t.Fatal("Create no creó directorio en ROM")
	}
	abre()
	orden("--escribir", "dialogo-campo-vista-7f03000f/No_crear")
	pulsa("dialogo/vista-7f03000d")
	if rom.arbol[base+"No_crear"] != nil {
		t.Fatal("Cancel creó directorio")
	}
	abre()
	orden("--escribir", "dialogo-campo-vista-7f03000f/.oculto_D5")
	pulsa("dialogo/vista-7f03000e")
	if rom.arbol[base+".oculto_D5"] == nil {
		t.Fatal("falta carpeta oculta")
	}
	modelo, err := s.modeloConResultado()
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(strings.Join(filasVisiblesDe(t, modelo.Raiz, "id/list"), "|"), ".oculto_D5") {
		t.Fatal("oculto visible antes del toggle")
	}
	pulsa("id/menu_button")
	pulsa("id/menu_toggle_hidden")
	modelo, err = s.modeloConResultado()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(strings.Join(filasVisiblesDe(t, modelo.Raiz, "id/list"), "|"), ".oculto_D5") {
		t.Fatal("toggle no mostró oculto")
	}
	m := s.m
	pulsa("id/menu_button")
	pulsa("id/menu_toggle_theme")
	if s.m == m || s.m.romActiva() != rom || rom.arbol[base+"Prueba_D5"] == nil {
		t.Fatal("recreate no conservó ROM o no recreó actividad")
	}
}

// D6: la orden viva exporta la ROM real; una nueva sesión reabre ese árbol.
func TestD6PersistenciaRomSesion(t *testing.T) {
	apk := apkRealDeFidelidad(t, "com.martinmimigames.simplefileexplorer_20.apk")
	perms := []string{"android.permission.READ_EXTERNAL_STORAGE", "android.permission.WRITE_EXTERNAL_STORAGE"}
	s, e := nuevaSesionPreviewConOpciones(apk, opcionesPreview{permisos: perms})
	if e != nil {
		t.Fatal(e)
	}
	fichero := filepath.Join(t.TempDir(), "rom.json")
	paso := func(args ...string) {
		t.Helper()
		l, c := entrega(t, s, "D6", append(args, "--guardar-rom", fichero))
		if c != 0 || leeModeloPublicado(t, l).Ejecucion.Error != "" {
			t.Fatalf("orden %v: %d %s", args, c, l)
		}
	}
	paso("--pulsar", "id/list:3")
	paso("--pulsar", "id/menu_button")
	paso("--pulsar", "id/menu_create_new_directory")
	paso("--escribir", "dialogo-campo-vista-7f03000f/Persistente_D6")
	paso("--pulsar", "dialogo/vista-7f03000e")
	nueva, e := nuevaSesionPreviewConOpciones(apk, opcionesPreview{rom: fichero, permisos: perms})
	if e != nil {
		t.Fatal(e)
	}
	if n := nueva.m.romActiva().arbol["/storage/emulated/0/Download/Persistente_D6"]; n == nil || !n.directorio {
		t.Fatal("no reabrió la carpeta")
	}
}
