package main

// La sesión viva de `apkc preview --sesion <apk>`. El hospedador mantiene UNA instancia wasm y
// manda solo la orden nueva; aquí la máquina y su resultado siguen en memoria entre órdenes, así
// que un clic anterior no se repite cuando llega el hot swap. Nada de esta lógica llama a os.Exit:
// el wrapper del comando es el único que sale, como en wisp_get.go:66-68,93-98.

import (
	"archive/zip"
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/ajinasokan/apkc/nativearm64"
)

// sesionPreview es el estado que sobrevive a todas las órdenes de una instancia.
type sesionPreview struct {
	publicadaInicial bool
	radioCooperativa bool
	radioCerrada     bool
	datos            []byte
	layout           string
	locale           string
	paquete          string
	res              *resultadoEjecucion
	m                *maquinaDalvik
	// pila guarda las actividades cubiertas por un `startActivity`, en orden, para que un
	// `finish()` pueda volver a la que quedó detrás conservando su máquina y su estado.
	pila []*maquinaDalvik
	// pantallas es el recorrido acumulado de actividades, con la actual al final. actualizaRes lo
	// publica en res.Pantallas; se guarda aparte para no perderlo cuando cambia la máquina delantera.
	pantallas []string
	// intentosNativos acumula las llamadas JNI de todas las actividades visitadas, incluso si una
	// actividad se cierra dentro del mismo clic que hizo la llamada.
	intentosNativos       []intentoCargaNativa
	intentosNativosVistos map[intentoCargaNativa]bool
	terminalOutput        map[ptySessionKey][]byte
	terminalSnapshots     map[ptySessionKey]terminalVista
	// base es el dex contra el que se calcula el SIGUIENTE delta. Solo se cambia cuando aplicaDelta
	// terminó bien; en un fallo la sesión sigue interpretando el dex anterior.
	base               *dexFile
	ultimoMetodoExacto *revisionMetodoExacto
	// salir y publica se inyectan: el wrapper pone os.Exit y el publicador del wasm; las pruebas
	// ponen contadores y comprueban que salir nunca se llama por una orden.
	salir   func(int)
	publica func(id any, codigo int)
}

// Contrato del hot swap de recursos, paralelo al del dex:
//
//   - `--intercambiar firma=ruta.dex` sustituye el código vivo (deltaDeDexes + aplicaDelta);
//   - `--intercambiar-recursos ruta.apk` sustituye la fuente de la interfaz. El apk nuevo viaja
//     como ruta porque en la pestaña el hospedador lo escribe en el fs de OPFS antes de la orden,
//     igual que hace con el dex; en nativo es un fichero cualquiera.
//
// Los dos flags pueden ir en la MISMA orden y conservan el id de sesión y el estado de la máquina:
// ninguno reinicia onCreate ni recoloca los objetos vivos. El evento de recursos se encola al final
// del guion para que, si el dex o cualquier otra orden falla, la sesión siga leyendo el apk viejo.
// Los bytes del apk viajan en `eventoUsuario.Dex` (el campo ya existe para el dex y aquí se reusa;
// no se añade un campo nuevo al tipo compartido con el comando de una pasada).
const (
	banderaIntercambiarRecursos   = "intercambiar-recursos"
	ordenIntercambiarRecursosTipo = "intercambiar-recursos"
	banderaEscribirPTY            = "pty-escribir"
	ordenEscribirPTYTipo          = "pty-escribir"
	banderaRedimensionarPTY       = "pty-redimensionar"
	ordenRedimensionarPTYTipo     = "pty-redimensionar"
	maxTerminalesPublicadas       = 16
)

type ptySessionKey struct {
	fd  int
	pid int
}

func textoTerminal(output []byte) (string, string) {
	if utf8.Valid(output) {
		return string(output), ""
	}
	return "", base64.StdEncoding.EncodeToString(output)
}

// extraeOrdenesPTY separa escritura y redimensionamiento del parser de banderas de preview. Ambas
// operaciones llevan FD y PID para rechazar órdenes en una PTY cerrada o ya reutilizada.
func extraeOrdenesPTY(argv []string) ([]string, []eventoUsuario, error) {
	limpio := make([]string, 0, len(argv))
	var eventos []eventoUsuario
	for index := 0; index < len(argv); index++ {
		argumento := argv[index]
		bandera, tipo, valor := "", "", ""
		for _, candidata := range []struct{ nombre, tipo string }{
			{banderaEscribirPTY, ordenEscribirPTYTipo},
			{banderaRedimensionarPTY, ordenRedimensionarPTYTipo},
		} {
			prefijo := "--" + candidata.nombre + "="
			if contenido, conIgual := strings.CutPrefix(argumento, prefijo); conIgual {
				bandera, tipo, valor = candidata.nombre, candidata.tipo, contenido
				break
			}
			if argumento == "--"+candidata.nombre {
				bandera, tipo = candidata.nombre, candidata.tipo
				if index+1 >= len(argv) {
					return nil, nil, fmt.Errorf("--%s necesita un payload", bandera)
				}
				index++
				valor = argv[index]
				break
			}
		}
		if bandera == "" {
			limpio = append(limpio, argumento)
			continue
		}
		campos := strings.Split(valor, ":")
		cantidad := 3
		if tipo == ordenRedimensionarPTYTipo {
			cantidad = 6
		}
		if len(campos) != cantidad || campos[0] == "" || campos[1] == "" {
			if tipo == ordenEscribirPTYTipo {
				return nil, nil, fmt.Errorf("--%s necesita FD:PID:base64", bandera)
			}
			return nil, nil, fmt.Errorf("--%s necesita FD:PID:FILAS:COLUMNAS:PIXEL_X:PIXEL_Y", bandera)
		}
		fdTexto, pidTexto := campos[0], campos[1]
		fd, err := strconv.Atoi(fdTexto)
		if err != nil || fd < 0 {
			return nil, nil, fmt.Errorf("--%s tiene un descriptor inválido %q", bandera, fdTexto)
		}
		pid, err := strconv.Atoi(pidTexto)
		if err != nil || pid <= 0 {
			return nil, nil, fmt.Errorf("--%s tiene un PID inválido %q", bandera, pidTexto)
		}
		if tipo == ordenRedimensionarPTYTipo {
			valores := [4]uint16{}
			for i, texto := range campos[2:] {
				valor, parseErr := strconv.ParseUint(texto, 10, 16)
				if parseErr != nil {
					return nil, nil, fmt.Errorf("--%s tiene una dimensión inválida %q", bandera, texto)
				}
				valores[i] = uint16(valor)
			}
			if valores[0] == 0 || valores[1] == 0 {
				return nil, nil, fmt.Errorf("--%s requiere filas y columnas mayores que cero", bandera)
			}
			eventos = append(eventos, eventoUsuario{Tipo: tipo, PTYFD: fd, PTYPID: pid,
				PTYRows: valores[0], PTYCols: valores[1], PTYXPx: valores[2], PTYYPx: valores[3]})
			continue
		}
		expected := base64.StdEncoding.EncodedLen(nativearm64.VirtualPTYBufferLimit)
		if len(campos[2]) > expected {
			return nil, nil, fmt.Errorf("--%s supera el límite de %d bytes", bandera, nativearm64.VirtualPTYBufferLimit)
		}
		input, err := base64.StdEncoding.DecodeString(campos[2])
		if err != nil {
			return nil, nil, fmt.Errorf("--%s contiene base64 inválido: %w", bandera, err)
		}
		if len(input) > nativearm64.VirtualPTYBufferLimit {
			return nil, nil, fmt.Errorf("--%s supera el límite de %d bytes", bandera, nativearm64.VirtualPTYBufferLimit)
		}
		eventos = append(eventos, eventoUsuario{Tipo: tipo, PTYFD: fd, PTYPID: pid, PTYBytes: input})
	}
	return limpio, eventos, nil
}

// extraeIntercambiarRecursos saca del argv de la orden `--intercambiar-recursos <ruta.apk>` (o su
// forma `--intercambiar-recursos=<ruta.apk>`), lee el apk y devuelve el argv sin esa bandera. Se hace
// ANTES de parsePreview: la bandera es de la sesión viva, no del comando de una pasada, así que no se
// registra en registrarBanderasPreview (preview.go) y el parser de flag común nunca la ve.
func extraeIntercambiarRecursos(argv []string) ([]string, []byte, error) {
	limpio := make([]string, 0, len(argv))
	var datos []byte
	for i := 0; i < len(argv); i++ {
		arg := argv[i]
		valor, conIgual := strings.CutPrefix(arg, "--"+banderaIntercambiarRecursos+"=")
		if !conIgual && arg == "--"+banderaIntercambiarRecursos {
			if i+1 >= len(argv) {
				return nil, nil, fmt.Errorf("--%s necesita la ruta del apk nuevo", banderaIntercambiarRecursos)
			}
			i++
			valor = argv[i]
		} else if !conIgual {
			limpio = append(limpio, arg)
			continue
		}
		if strings.TrimSpace(valor) == "" {
			return nil, nil, fmt.Errorf("--%s necesita la ruta del apk nuevo", banderaIntercambiarRecursos)
		}
		if datos != nil {
			return nil, nil, fmt.Errorf("--%s no se puede repetir en una misma orden", banderaIntercambiarRecursos)
		}
		leidos, err := leeIntercambioAutorizado(valor, ".apk")
		if err != nil {
			return nil, nil, fmt.Errorf("--%s: %w", banderaIntercambiarRecursos, err)
		}
		datos = leidos
	}
	return limpio, datos, nil
}

// modeloDeBytes es el arranque de la sesión: el mismo modelo que el comando normal, sin leer un
// fichero porque la apk ya está en memoria.
func modeloDeBytes(datos []byte, layout, locale string, guion []eventoUsuario) (*modeloVista, error) {
	return modeloDeBytesConOpciones(datos, opcionesPreview{layout: layout, locale: locale, guion: guion})
}

func modeloDeBytesConOpciones(datos []byte, o opcionesPreview) (*modeloVista, error) {
	// El envoltorio con eventos descarta rom y permisos; aquí tienen que llegar a cargaRom.
	return modeloVistaDeAPKConOpciones(datos, o)
}

// nuevaSesionPreviewDelEntorno abre la sesión con el idioma que el hospedador fijó al crear la
// instancia. La página manda el locale en el arranque clásico y el worker lo transporta en
// APKC_SESION_LOCALE: las órdenes vivas no llevan `--locale`, así que el valor se lee una sola vez
// aquí y queda en s.locale para todos los repintados. Es el camino que falsifica el test nativo.
func nuevaSesionPreviewDelEntorno(datos []byte, layout string) (*sesionPreview, error) {
	return nuevaSesionPreviewDelEntornoConOpciones(datos, opcionesPreview{layout: layout})
}

// nuevaSesionPreviewDelEntornoConOpciones añade al arranque la ROM y los permisos del panel. Las
// órdenes vivas no repiten la bandera: el modelo que abre la apk aquí es el único que siembra la
// ROM y aplica la denegación por omisión sobre la lista completa del arranque.
func nuevaSesionPreviewDelEntornoConOpciones(datos []byte, o opcionesPreview) (*sesionPreview, error) {
	if o.locale == "" {
		o.locale = os.Getenv("APKC_SESION_LOCALE")
	}
	return nuevaSesionPreviewConOpciones(datos, o)
}

// nuevaSesionPreview abre la apk una vez y deja la máquina viva en `onCreate`, sin órdenes.
func nuevaSesionPreview(datos []byte, layout, locale string) (*sesionPreview, error) {
	return nuevaSesionPreviewConOpciones(datos, opcionesPreview{layout: layout, locale: locale})
}

// nuevaSesionPreviewConOpciones es el cuerpo del arranque. Llama a modeloDeBytesConOpciones y no
// a modeloDeBytes: este último construiría opcionesPreview sin rom y descartaría la bandera.
func nuevaSesionPreviewConOpciones(datos []byte, o opcionesPreview) (*sesionPreview, error) {
	modelo, err := modeloDeBytesConOpciones(datos, o)
	if err != nil {
		return nil, err
	}
	if modelo.Ejecucion == nil || modelo.Ejecucion.maquina == nil {
		return nil, fmt.Errorf("la sesión necesita un classes.dex ejecutable")
	}
	m := modelo.Ejecucion.maquina
	s := &sesionPreview{
		datos: datos, layout: o.layout, locale: o.locale, paquete: modelo.Paquete,
		res: modelo.Ejecucion, m: m, base: m.prog.dex,
		pantallas: append([]string(nil), modelo.Ejecucion.Pantallas...),
	}
	for _, intento := range modelo.Ejecucion.IntentosNativos {
		s.acumulaIntentoNativo(intento)
	}
	return s, nil
}

// Explicit experimental profile. It is enabled after the initial activity
// has booted; Thread.start during onCreate retains the legacy scheduler.
func (s *sesionPreview) habilitaRadioCooperativa() {
	s.radioCooperativa = true
	s.m.habilitaTurnosRadioPrueba()
}
func (s *sesionPreview) radioConPendientes() bool {
	for _, m := range append(append([]*maquinaDalvik(nil), s.pila...), s.m) {
		if m != nil && m.turnosRadio != nil && m.turnosRadio.Pendientes() > 0 {
			return true
		}
	}
	return false
}
func (s *sesionPreview) cerrarRadioCooperativa() {
	for _, m := range append(append([]*maquinaDalvik(nil), s.pila...), s.m) {
		if m != nil {
			m.retiraTurnosRadio()
		}
	}
	s.radioCerrada = true
}
func (s *sesionPreview) pasoRadioCooperativa() error {
	if !s.radioCooperativa || s.radioCerrada {
		return fmt.Errorf("perfil RFCOMM cooperativo no activo")
	}
	if err := s.m.pasoTurnosRadio(); err != nil {
		return err
	}
	s.estabilizaSesion()
	for s.m.vence(s.m.ahora()) {
		s.estabilizaSesion()
	}
	return nil
}

func (s *sesionPreview) acumulaIntentoNativo(intento intentoCargaNativa) {
	if s.intentosNativosVistos == nil {
		s.intentosNativosVistos = map[intentoCargaNativa]bool{}
	}
	if s.intentosNativosVistos[intento] || len(s.intentosNativos) >= avisosMaximos {
		return
	}
	s.intentosNativosVistos[intento] = true
	s.intentosNativos = append(s.intentosNativos, intento)
}

func (s *sesionPreview) acumulaIntentosNativos(m *maquinaDalvik) {
	if s == nil || m == nil {
		return
	}
	for _, intento := range m.intentosNativos {
		s.acumulaIntentoNativo(intento)
	}
}

// preparadorSesion enlaza los `android:onClick` del layout de una actividad recién abierta, igual
// que el comando de una sola pasada hace en preview.go:751. La sesión no guarda el zip ni la tabla
// del arranque, así que los reconstruye de los bytes de la apk que ya tiene en memoria.
func (s *sesionPreview) preparadorSesion() func(*maquinaDalvik) {
	return func(m *maquinaDalvik) {
		zr, err := zip.NewReader(bytes.NewReader(s.datos), int64(len(s.datos)))
		if err != nil {
			return
		}
		var tabla *tablaRecursos
		if arsc, err := entradaDeZip(zr, "resources.arsc"); err == nil {
			tabla, err = leeTabla(arsc)
			if err == nil && s.locale != "" {
				tabla.locale = s.locale
			}
		}
		actividad := ""
		if s.res != nil {
			actividad = s.res.Actividad
		}
		preparaVistasDelLayout(m, zr, tabla, s.layout, actividad)
	}
}

// etiquetaDeLaApkEnZip lee el manifiesto del apk vivo para el marco que se publica cuando la
// actividad no tiene layout XML. La sesión no guarda el árbol del arranque, así que lo reconstruye.
func etiquetaDeLaApkEnZip(zr *zip.Reader, tabla *tablaRecursos) string {
	datos, err := entradaDeZip(zr, "AndroidManifest.xml")
	if err != nil {
		return ""
	}
	axml, err := leeAXML(datos)
	if err != nil {
		return ""
	}
	ctx := &contextoVista{axml: axml, tabla: tabla}
	arbol, err := ctx.arbol()
	if err != nil {
		return ""
	}
	return etiquetaDeLaApp(arbol, ctx)
}

// estabilizaSesion hace por la sesión viva lo que el cierre `estabiliza` de previewinterprete.go:1453
// hace en una pasada: abre la actividad que dejó pendiente un `startActivity` y vuelve a la anterior
// si alguien llamó a `finish()`. La máquina que queda delante y su pila se guardan en la sesión para
// que la siguiente orden llegue a la pantalla correcta, sin releer el dex ni reenviar el guion.
func (s *sesionPreview) estabilizaSesion() {
	for {
		m := s.m
		s.acumulaIntentosNativos(m)
		if m.pendiente != "" {
			destino := m.pendiente
			m.pendiente = ""
			if len(s.pantallas) >= pantallasMaximas {
				// el tope simétrico de los clics: corta una navegación circular antes de encadenar
				// pantallas sin fin, como en el comando de una pasada.
				actividad := ""
				if m.actividad != nil {
					actividad = claseCorta(m.claseActividad())
				}
				detalle := fmt.Sprintf("startActivity a %s no se abrió: el tope de %d pantallas",
					claseCorta(destino), pantallasMaximas)
				m.agregaCorte(corteEjecucion{
					Tipo: "limite_pantallas", Actividad: actividad, Destino: claseCorta(destino),
					Ejecutados: len(s.pantallas), Limite: pantallasMaximas, Detalle: detalle,
				})
				m.avisa("startActivity a %s no se abrió: el tope de %d pantallas", claseCorta(destino),
					pantallasMaximas)
				continue
			}
			if _, ok := m.prog.clases[destino]; !ok {
				m.avisa("startActivity a %s: la clase no está en el dex", claseCorta(destino))
				continue
			}
			if m.declaradas != nil && !m.declaradas[destino] {
				m.avisa("startActivity a %s: no está declarada en el manifiesto", claseCorta(destino))
				continue
			}
			m.retiraTurnosRadio()
			m.pausa()
			nueva := nuevaMaquina(m.prog, m.tabla)
			nueva.declaradas = m.declaradas
			nueva.apkPackage = m.apkPackage
			nueva.registro = m.registro
			nueva.almacen = m.almacen
			nueva.reloj = m.reloj
			nueva.rom = m.rom
			nueva.intent = m.intentoSaliente
			nueva.requestEntradaD20 = m.requestSalienteD20
			m.requestSalienteD20 = nil
			if err := nueva.abreActividad(destino, s.preparadorSesion(), true); err != nil {
				m.avisa("la actividad %s no arrancó: %v", claseCorta(destino), err)
				m.reanuda()
				if s.radioCooperativa && !s.radioCerrada {
					m.habilitaTurnosRadioPrueba()
				}
				continue
			}
			s.pila = append(s.pila, m)
			s.m = nueva
			if s.radioCooperativa && !s.radioCerrada {
				nueva.habilitaTurnosRadioPrueba()
			}
			s.pantallas = append(s.pantallas, claseCorta(destino))
			continue
		}
		if m.terminada {
			m.terminada = false
			m.retiraTurnosRadio()
			m.cierra()
			if len(s.pila) > 0 {
				anterior := s.pila[len(s.pila)-1]
				s.pila = s.pila[:len(s.pila)-1]
				s.m = anterior
				anterior.resultadoActividadD20(m)
				anterior.reanuda()
				if s.radioCooperativa && !s.radioCerrada {
					anterior.habilitaTurnosRadioPrueba()
				}
				s.pantallas = append(s.pantallas, claseCorta(anterior.actividad.clase))
				continue
			}
			m.avisa("finish() en la única actividad: la app se queda sin pantalla")
		}
		return
	}
}

// aplicaEvento entrega UNA orden a la máquina viva. El intercambio pasa siempre por deltaDeDexes
// y aplicaDelta; el dex base solo se sustituye después de un éxito.
func (s *sesionPreview) aplicaEvento(ev eventoUsuario) error {
	if s.radioCerrada {
		return fmt.Errorf("sesión RFCOMM cerrada")
	}
	if (ev.Tipo == ordenIntercambiarTipo || ev.Tipo == ordenIntercambiarRecursosTipo) && s.radioConPendientes() {
		return fmt.Errorf("HotSwap rechazado: existen pilas RFCOMM suspendidas")
	}

	if ev.Tipo == ordenEscribirPTYTipo || ev.Tipo == ordenRedimensionarPTYTipo {
		if s.m == nil || s.m.prog == nil || s.m.prog.nativeGuest == nil {
			return fmt.Errorf("la sesión no tiene un guest nativo activo")
		}
		guest := s.m.prog.nativeGuest
		pertenece := false
		for _, terminal := range guest.VirtualPTYSessions() {
			if terminal.FD == ev.PTYFD && terminal.PID == ev.PTYPID {
				pertenece = true
				break
			}
		}
		if !pertenece {
			return fmt.Errorf("la PTY %d ya no pertenece al proceso %d", ev.PTYFD, ev.PTYPID)
		}
		if ev.Tipo == ordenRedimensionarPTYTipo {
			return guest.SetVirtualPTYWindowSize(ev.PTYFD, ev.PTYRows, ev.PTYCols, ev.PTYXPx, ev.PTYYPx)
		}
		accepted, err := guest.WriteVirtualPTYInput(ev.PTYFD, ev.PTYBytes)
		if err != nil {
			return err
		}
		if accepted != len(ev.PTYBytes) {
			return fmt.Errorf("la PTY aceptó %d de %d bytes", accepted, len(ev.PTYBytes))
		}
		return nil
	}
	if ev.Tipo == ordenIntercambiarRecursosTipo {
		// Validar antes de mutar: un zip válido sin el layout de esta actividad también es un apk
		// irrepresentable, y basta con mirar el zip para no verlo. Se construye el modelo contra
		// una copia de la sesión con los bytes candidatos; solo si se resuelve y lee el AXML se
		// sustituye `s.datos`. No hay caché que invalidar: modeloConResultado abre `s.datos` y
		// re-parsea resources.arsc y el layout en CADA orden. La máquina (y su contador) no se toca.
		candidata := *s
		candidata.datos = ev.Dex
		if _, err := candidata.modeloConResultado(); err != nil {
			return fmt.Errorf("--%s: el apk nuevo no sirve para esta sesión: %w",
				banderaIntercambiarRecursos, err)
		}
		zr, err := zip.NewReader(bytes.NewReader(ev.Dex), int64(len(ev.Dex)))
		if err != nil {
			return err
		}
		var tabla *tablaRecursos
		if arsc, err := entradaDeZip(zr, "resources.arsc"); err == nil {
			tabla, err = leeTabla(arsc)
			if err != nil {
				return err
			}
			tabla.locale = s.locale
		}
		// Las vistas existentes conservan sus referencias. Los inflados posteriores
		// leen el APK nuevo, sin cambiar las tablas usadas por el bytecode vivo.
		for _, m := range append(append([]*maquinaDalvik(nil), s.pila...), s.m) {
			m.apk = zr
			m.tablaInflado = tabla
		}
		s.m.prog.apkRecursosVivos = zr
		s.m.prog.tablaRecursosViva = tabla
		s.datos = ev.Dex
		return nil
	}
	if ev.Tipo == ordenIntercambiarTipo {
		nuevo, err := readDex(ev.Dex)
		if err != nil {
			return fmt.Errorf("--intercambiar %s: %w", ev.Dato, err)
		}
		cambios, err := deltaDeDexes(s.base, nuevo)
		if err != nil {
			return fmt.Errorf("--intercambiar %s: %w", ev.Dato, err)
		}
		hechos, err := s.m.aplicaDelta(cambios, nuevo)
		if err != nil {
			return fmt.Errorf("--intercambiar %s: %w", ev.Dato, err)
		}
		s.base = nuevo
		s.res.Intercambios = append(s.res.Intercambios, hechos...)
		return nil
	}
	if ev.Tipo == ordenAvanzarTipo {
		// La sesión viva tiene que mover el reloj igual que la pasada única (previewinterprete.go:
		// 1593-1605): `entregaEvento` no tiene caso para esta orden y antes se descartaba sin tocar
		// el reloj, así que el cronómetro nunca avanzaba aunque el fin-orden saliera con código 0.
		ms, err := strconv.ParseInt(ev.Dato, 10, 64)
		if err != nil || ms < 0 {
			return fmt.Errorf("--avanzar %q no son milisegundos enteros no negativos", ev.Dato)
		}
		if err := s.m.avanza(ms); err != nil {
			return err
		}
		// El mismo drenaje de `drena` en la pasada única (previewinterprete.go:1556-1562): correr
		// las tareas que vencen hasta el instante pedido, estabilizando la navegación entre ellas,
		// y dejar el reloj en el límite aunque una tarea lo haya movido a su propio instante.
		limite := s.m.ahora()
		for {
			m := s.m
			if !m.vence(limite) {
				break
			}
			s.acumulaIntentosNativos(m)
			s.estabilizaSesion()
		}
		if !s.m.cortada && s.m.ahora() < limite && s.m.reloj != nil {
			*s.m.reloj = limite
		}
		return nil
	}
	// `id/lista:N` es un clic en una fila y no un id literal: comparte el despacho con la pasada
	// única. Si el pedido no es una fila, se entrega abajo como un evento normal.
	atendida := false
	if ev.Tipo == ordenPulsarTipo && esOrdenDeDialogo(ev.Dato) {
		if err := s.m.pulsaBotonDeDialogo(ev.Dato); err != nil {
			return err
		}
		s.res.Pulsaciones = append(s.res.Pulsaciones, ev.Dato)
		atendida = true
	} else if ev.Tipo == ordenPulsarTipo {
		var err error
		atendida, err = s.m.pulsaFilaPedida(s.m.tabla, s.res, ev.Dato)
		if err != nil {
			return err
		}
	}
	if !atendida {
		if err := s.m.entregaEvento(s.m.tabla, ev, s.res); err != nil {
			return err
		}
	}
	if s.m.recrearPendiente || ev.Tipo == ordenRecrearTipo {
		m := s.m
		m.recrearPendiente = false
		if m.actividad == nil {
			return fmt.Errorf("recrear sin actividad")
		}
		s.acumulaIntentosNativos(m)
		m.retiraTurnosRadio()
		bundle := m.despideParaRecrear()
		nueva := nuevaMaquina(m.prog, m.tabla)
		nueva.declaradas = m.declaradas
		nueva.apkPackage = m.apkPackage
		nueva.apk = m.apk
		nueva.tablaInflado = m.tablaInflado
		nueva.manifest = m.manifest
		nueva.apkTargetSDK = m.apkTargetSDK
		nueva.apkVersion = m.apkVersion
		nueva.apkVersionCode = m.apkVersionCode
		nueva.apkApplicationFlags = m.apkApplicationFlags
		nueva.apkCertificate = m.apkCertificate
		nueva.registro = m.registro
		nueva.almacen = m.almacen
		nueva.reloj = m.reloj
		nueva.rom = m.rom
		nueva.intent = m.intent
		nueva.bundleInicial = bundle
		nueva.estadoGuardado = m.estadoGuardado
		nueva.concederTrasPeticion = m.concederTrasPeticion
		nueva.permisosResueltos = m.permisosResueltos
		if err := nueva.abreActividad(m.claseActividad(), s.preparadorSesion(), true); err != nil {
			return err
		}
		nueva.enArranque = false
		s.m = nueva
		if s.radioCooperativa && !s.radioCerrada {
			nueva.habilitaTurnosRadioPrueba()
		}
		s.pantallas = append(s.pantallas, claseCorta(nueva.claseActividad()))
	}
	s.acumulaIntentosNativos(s.m)
	// un clic puede llamar a `startActivity` o a `finish()`: estabilizar aquí abre la actividad
	// siguiente (o vuelve a la anterior) antes de publicar, igual que hace el bucle de una pasada
	// entre orden y orden en previewinterprete.go:1648. Sin esto la máquina viva seguía delante de
	// la pantalla vieja aunque el `onClick` hubiera corrido.
	s.estabilizaSesion()
	// las tareas vencidas pueden navegar a otra pantalla: estabiliza también tras cada una, como
	// hace `drena` en el comando de una sola pasada (previewinterprete.go:1555-1558).
	for {
		m := s.m
		if !m.vence(m.ahora()) {
			break
		}
		s.acumulaIntentosNativos(m)
		s.estabilizaSesion()
	}
	return nil
}

// actualizaRes vuelca la máquina viva sobre el resultado SIN sumar dos veces: los contadores se
// asignan, no se incrementan, porque la misma pantalla se publica tras cada orden.
func (s *sesionPreview) actualizaRes() {
	m, res := s.m, s.res
	s.acumulaIntentosNativos(m)
	for _, cubierta := range s.pila {
		s.acumulaIntentosNativos(cubierta)
	}
	// un error es de LA orden que lo produjo, no del modelo acumulado: si una orden mala no lo
	// limpiara, la siguiente buena seguiría publicando `error` con codigo 0 (json:"error,omitempty")
	res.Error = ""
	res.Actividad = claseCorta(m.claseActividad())
	// el recorrido se publica desde la sesión, no desde la máquina delantera: `startActivity` y
	// `finish()` cambian la máquina, y el historial de pantallas tiene que seguir acumulado para
	// que el panel y la vista Pantalla vean la actividad que quedó delante.
	res.Pantallas = append([]string(nil), s.pantallas...)
	res.Capturas = append([]capturaTexto(nil), m.capturas...)
	res.Oyentes = m.oyentesDeVista()
	res.Marcas = m.marcasDeVista()
	res.Pistas = m.pistasDeVista()
	res.Recursos = m.recursosDeVista()
	res.Pasos = m.pasos + m.pasosRadio
	res.RadioTurnosPendientes = nil
	if s.radioCooperativa {
		n := 0
		if m.turnosRadio != nil {
			n = m.turnosRadio.Pendientes()
		}
		res.RadioTurnosPendientes = &n
	}
	res.Interacciones = m.interaccion
	res.Tareas = m.tareas
	res.Consola = append([]lineaConsola(nil), m.consola...)
	for i := range res.Consola {
		res.Consola[i].Secuencia = i + 1
	}
	res.Avisos = nil
	for _, a := range m.avisos {
		if !contieneTexto(res.Avisos, a) {
			res.Avisos = append(res.Avisos, a)
		}
	}
	res.Cortes = append(res.Cortes[:0], m.cortes...)
	res.Diagnosticos = append(res.Diagnosticos[:0], m.diagnosticos...)
	res.IntentosNativos = append(res.IntentosNativos[:0], s.intentosNativos...)
	res.ExportacionPreparada = m.reciboExportacion
	res.ArchivoCompartido = nil
	if m.archivoCompartido != nil {
		vista := m.archivoCompartido.vista
		res.ArchivoCompartido = &vista
	}
	s.actualizaTerminales()
	res.Reloj = m.ahora()
	res.RelojPendiente = len(m.cola) > 0 && !m.cortada
	if m.registro != nil {
		res.Ciclo = append([]string(nil), *m.registro...)
	}
	// Live sessions must publish the same request contract as one-shot preview.
	// A request triggered by a click or Activity transition is otherwise lost.
	res.SolicitudesPermisos = nil
	for _, covered := range s.pila {
		res.SolicitudesPermisos = append(res.SolicitudesPermisos, solicitudesPermisosPublicadasConPaquete(covered, s.paquete)...)
	}
	res.SolicitudesPermisos = append(res.SolicitudesPermisos, solicitudesPermisosPublicadasConPaquete(m, s.paquete)...)
	res.Dialogos = m.dialogosDeVista()
	res.Menu = m.menuVista()
	res.Toast = m.toast
	res.Preferencias = m.almacen.volcado()
	if m.estadoGuardado != nil {
		res.Bundle = m.estadoGuardado
	}
	res.maquina = m
}

func (s *sesionPreview) actualizaTerminales() {
	if s == nil || s.res == nil || s.m == nil || s.m.prog == nil || s.m.prog.nativeGuest == nil {
		return
	}
	guest := s.m.prog.nativeGuest
	if s.terminalOutput == nil {
		s.terminalOutput = make(map[ptySessionKey][]byte)
	}
	if s.terminalSnapshots == nil {
		s.terminalSnapshots = make(map[ptySessionKey]terminalVista)
	}
	terminales := guest.VirtualPTYSessions()
	conectadas := make(map[ptySessionKey]bool, len(terminales))
	for _, terminal := range terminales {
		key := ptySessionKey{fd: terminal.FD, pid: terminal.PID}
		conectadas[key] = true
		chunk, err := guest.ReadVirtualPTYOutput(terminal.FD, nativearm64.VirtualPTYBufferLimit)
		if err == nil && len(chunk) != 0 {
			output := append(s.terminalOutput[key], chunk...)
			if len(output) > nativearm64.VirtualPTYBufferLimit {
				output = append([]byte(nil), output[len(output)-nativearm64.VirtualPTYBufferLimit:]...)
			}
			s.terminalOutput[key] = output
		}
		texto, salidaBase64 := textoTerminal(s.terminalOutput[key])
		s.terminalSnapshots[key] = terminalVista{
			FD: terminal.FD, PID: terminal.PID, Rows: terminal.Rows, Columns: terminal.Columns,
			XPixels: terminal.XPixels, YPixels: terminal.YPixels, Running: terminal.Running,
			Connected: true, Output: texto, OutputBase64: salidaBase64,
		}
	}
	for key, snapshot := range s.terminalSnapshots {
		if conectadas[key] {
			continue
		}
		snapshot.Connected = false
		snapshot.Running = guest.VirtualChildRunning(key.pid)
		s.terminalSnapshots[key] = snapshot
	}
	// Keep terminal output bounded across repeated subprocess creation. Active PTYs take priority;
	// among the rest retain the newest process IDs so an old fd cannot grow a permanent history.
	if len(s.terminalSnapshots) > maxTerminalesPublicadas {
		keys := make([]ptySessionKey, 0, len(s.terminalSnapshots))
		for key := range s.terminalSnapshots {
			keys = append(keys, key)
		}
		sort.Slice(keys, func(i, j int) bool {
			iActive, jActive := conectadas[keys[i]], conectadas[keys[j]]
			if iActive != jActive {
				return iActive
			}
			if keys[i].pid != keys[j].pid {
				return keys[i].pid > keys[j].pid
			}
			return keys[i].fd > keys[j].fd
		})
		for _, key := range keys[maxTerminalesPublicadas:] {
			delete(s.terminalSnapshots, key)
			delete(s.terminalOutput, key)
		}
	}
	keys := make([]ptySessionKey, 0, len(s.terminalSnapshots))
	for key := range s.terminalSnapshots {
		keys = append(keys, key)
	}
	sort.Slice(keys, func(i, j int) bool {
		if keys[i].pid != keys[j].pid {
			return keys[i].pid < keys[j].pid
		}
		return keys[i].fd < keys[j].fd
	})
	s.res.Terminales = make([]terminalVista, 0, len(keys))
	for _, key := range keys {
		s.res.Terminales = append(s.res.Terminales, s.terminalSnapshots[key])
	}
}

// modeloConResultado vuelve a pintar el layout con el resultado acumulado; es la cola de
// modeloVistaDeAPKConEventos (preview.go:715-754) con la apk ya abierta. No guarda ni el zip, ni la
// tabla, ni el AXML: los abre desde `s.datos` en CADA orden. Por eso el hot swap de recursos solo
// tiene que sustituir `s.datos` para que el siguiente modelo traiga el main.xml nuevo, sin tocar la
// máquina ni su estado.
func (s *sesionPreview) modeloConResultado() (*modeloVista, error) { return s.modeloConLayoutD20(true) }
func (s *sesionPreview) modeloConLayoutD20(dispatch bool) (*modeloVista, error) {
	zr, err := zip.NewReader(bytes.NewReader(s.datos), int64(len(s.datos)))
	if err != nil {
		return nil, fmt.Errorf("el apk no es un zip: %w", err)
	}
	nativos := inventarioNativoDeLaAPK(zr)
	var tabla *tablaRecursos
	if arsc, err := entradaDeZip(zr, "resources.arsc"); err == nil {
		if tabla, err = leeTabla(arsc); err != nil {
			return nil, err
		}
		if s.locale != "" {
			tabla.locale = s.locale
		}
	}
	actividad := ""
	res := s.res
	if res != nil {
		actividad = res.Actividad
	}
	// La portada se decide con la misma función que el arranque: el icono del manifiesto y la
	// composición que el dex publicó. Sin esto, la primera orden de la sesión volvía al layout XML
	// y perdía la pantalla de Compose que el arranque sí había publicado.
	var arbolManifiesto *elementoLeido
	var ctxManifiesto *contextoVista
	nombreActividad := actividad
	if manifiesto, errM := entradaDeZip(zr, "AndroidManifest.xml"); errM == nil {
		if axmlManifiesto, errM := leeAXML(manifiesto); errM == nil {
			ctxManifiesto = &contextoVista{axml: axmlManifiesto, tabla: tabla}
			if arbol, errM := ctxManifiesto.arbol(); errM == nil {
				arbolManifiesto = arbol
				if lanzadora, ok := actividadLanzadora(arbolManifiesto, ctxManifiesto); ok {
					nombreActividad = ctxManifiesto.textoDeAtributo(lanzadora, uriDeRecursos, "name")
				}
			}
		}
	}
	// La actividad de la franja medida (§458) sale del manifiesto, no de `res.Actividad`: la
	// ejecución puede dejar el nombre relativo o el de otra actividad. `barraCelEjemplo` compara
	// por actividad exacta y es fail-closed, así que sobre una portada Compose (raíz Column) no
	// añade nada: ahí la fidelidad del cell ya la aplica `portadaDelApk` → `publicaCompose`.
	actividadCel := s.paquete + "." + strings.TrimPrefix(nombreActividad, ".")
	// Recompute the real activity theme for each publication, including a resource hot swap.
	coloresTema := coloresTema{}
	if arbolManifiesto != nil {
		idTema := temaDelManifiesto(arbolManifiesto, actividad, s.paquete, ctxManifiesto)
		if s.m.actividad != nil {
			if id, err := aInt32(s.m.actividad.campos["tema.id"]); err == nil && id != 0 {
				idTema = uint32(id)
			}
		}
		coloresTema = ctxManifiesto.coloresDelTema(idTema)
	}
	modeloPortada := &modeloVista{Aproximado: true, Paquete: s.paquete,
		Pantalla:      rectVista{Ancho: dpPantallaAncho, Alto: dpPantallaAlto},
		Configuracion: configuracionPreviewDeMaquina(rectVista{Ancho: dpPantallaAncho, Alto: dpPantallaAlto}, s.locale, s.m),
		Actividad:     actividad, Ejecucion: res, Nativos: nativos, BarraEstado: coloresTema.BarraEstado}
	if portadaDelApk(modeloPortada, arbolManifiesto, ctxManifiesto, zr, nombreActividad, res) {
		barraCelEjemplo(modeloPortada.Raiz, actividadCel, etiquetaDeLaApkEnZip(zr, tabla))
		publicaAvisoNativos(modeloPortada)
		return modeloPortada, nil
	}
	icono := modeloPortada.Icono
	ruta, err := rutaDelLayoutDeLaActividad(tabla, zr, s.layout, s.m.layoutID, actividad)
	if err != nil {
		return nil, err
	}
	if ruta == "" {
		// Igual que en la pasada única: aviso por familia y marco con la etiqueta, sin inventar XML.
		if res == nil {
			res = &resultadoEjecucion{}
		}
		copia := *res
		copia.Avisos = avisoSinLayoutDevuelve(res.Avisos, actividad)
		etiqueta := etiquetaDeLaApkEnZip(zr, tabla)
		raiz := raizSinLayout(etiqueta)
		barraCelEjemplo(raiz, actividadCel, etiqueta)
		coloca(raiz, 0, 0, dpPantallaAncho, dpPantallaAlto)
		modelo := &modeloVista{Aproximado: true, Paquete: s.paquete,
			Pantalla:      rectVista{Ancho: dpPantallaAncho, Alto: dpPantallaAlto},
			Configuracion: configuracionPreviewDeMaquina(rectVista{Ancho: dpPantallaAncho, Alto: dpPantallaAlto}, s.locale, s.m),
			Actividad:     actividad, Layout: "", Raiz: raiz, Icono: icono, Ejecucion: &copia,
			Nodos: contarNodos(raiz), Nativos: nativos, BarraEstado: coloresTema.BarraEstado}
		publicaAvisoNativos(modelo)
		return modelo, nil
	}
	layoutBytes, err := entradaDeZip(zr, ruta)
	if err != nil {
		return nil, err
	}
	axml, err := leeAXML(layoutBytes)
	if err != nil {
		return nil, err
	}
	ctx := &contextoVista{axml: axml, tabla: tabla}
	arbol, err := ctx.arbol()
	if err != nil {
		return nil, err
	}
	raiz := ctx.nodoDe(arbol)
	if raiz == nil {
		return nil, fmt.Errorf("el layout %s no tiene raíz", ruta)
	}
	// La reconstrucción de la sesión tiene que aplicar las mismas transformaciones que el camino
	// de una sola pasada: sin ellas el modelo vivo pierde los `<include>`, los drawables puestos
	// por código, la visibilidad escrita por la app y los colores del tema del manifiesto.
	raiz = expandeIncludes(raiz, zr, tabla, map[uint32]bool{})
	anotaRecursos(raiz, s.res)
	cargaImagenes(raiz, zr, tabla)
	anotaImagenes(raiz, s.res)
	coloca(raiz, 0, 0, dpPantallaAncho, dpPantallaAlto)
	anotaTextoDinamico(raiz, s.res)
	anotaVisibilidad(raiz, s.res)
	anotaOyentes(raiz, s.res)
	anotaEstados(raiz, s.res)
	pintaVistasPropias(raiz, s.res, s.paquete)
	expandeListas(raiz, s.res, tabla, zr)
	// El tema se aplica después de expandir las listas para que sus filas hereden el color del
	// texto. El manifiesto ya se leyó arriba para la portada, así que se reutiliza el mismo árbol
	// de la APK que la sesión tiene en este momento (el hot swap de recursos puede haberla
	// sustituido), igual que en el camino de una sola pasada.
	aplicaColoresDelTema(raiz, coloresTema, true)
	// Igual que en la pasada única: la franja se inserta tras el tema y antes de medir y contar,
	// para que su rect tenga la altura medida y el contador vea el nodo nuevo (§458).
	barraCelEjemplo(raiz, actividadCel, etiquetaDeLaApkEnZip(zr, tabla))
	coloca(raiz, 0, 0, dpPantallaAncho, dpPantallaAlto)
	medidasTablaD20(raiz, s.m)
	if dispatch {
		changed, err := observaLayoutD20(raiz, s.m)
		if changed {
			s.actualizaRes()
			if err != nil {
				s.res.Error = err.Error()
				s.m.avisa("%v", err)
			}
			return s.modeloConLayoutD20(false)
		}
	}

	modelo := &modeloVista{Aproximado: true, Paquete: s.paquete,
		Pantalla:      rectVista{Ancho: dpPantallaAncho, Alto: dpPantallaAlto},
		Configuracion: configuracionPreviewDeMaquina(rectVista{Ancho: dpPantallaAncho, Alto: dpPantallaAlto}, s.locale, s.m),
		Actividad:     s.res.Actividad, Layout: ruta, Raiz: raiz, Icono: icono, Ejecucion: s.res,
		Nodos: contarNodos(raiz), Nativos: nativos, BarraEstado: coloresTema.BarraEstado}
	publicaAvisoNativos(modelo)
	if len(s.res.Dialogos) > 0 {
		capa := s.res.Dialogos[len(s.res.Dialogos)-1]
		modelo.Dialogo = &capa
	}
	return modelo, nil
}

// aplicaPermisos fija la lista COMPLETA de permisos concedidos en la ROM viva: sustituye el mapa,
// de modo que lo que no aparece en la lista queda denegado, y lo crea si aún es nil. La orden viva
// y el arranque de la sesión comparten esta primitiva; la diferencia está solo en cuándo se llama.
func aplicaPermisos(rom *romDalvik, permisos []string) {
	if rom == nil {
		return
	}
	rom.concedidos = map[string]bool{}
	for _, permiso := range permisos {
		rom.concedidos[permiso] = true
	}
}

// clonaConcedidos copia el mapa de permisos concedidos de la ROM para poder devolverlo si la orden
// que los cambió termina en error. Un mapa nil se conserva como nil: significa «sin concesiones».
func clonaConcedidos(m map[string]bool) map[string]bool {
	if m == nil {
		return nil
	}
	c := make(map[string]bool, len(m))
	for permiso, concedido := range m {
		c[permiso] = concedido
	}
	return c
}

// ejecutaOrden es puro: parsea SOLO el argv de la orden, la aplica, escribe UNA línea JSON y
// publica el fin de orden una sola vez, después de la línea para que consola.volcar() la vea.
// Nunca llama a salir: el wrapper es el único que puede hacerlo.
func (s *sesionPreview) ejecutaOrden(id any, argv []string, escribir func(string)) int {
	// The first empty order publishes the result of onCreate/onResume; do
	// not erase an initial guest error while constructing its visual model.
	errorArranque := ""
	if !s.publicadaInicial && len(argv) == 0 && s.res != nil {
		errorArranque = s.res.Error
	}
	publica := func(codigo int) {
		if s.publica != nil {
			s.publica(id, codigo)
		}
	}
	// `--permiso` se aplica antes del guion para que los eventos vean la ROM concedida, pero una
	// orden que falla no puede dejar el cambio: se guarda el mapa anterior y se devuelve en cada
	// salida con código 2. Sin bandera no hay snapshot y no se toca nada al fallar.
	var permisosPrevios map[string]bool
	var romConPermisos *romDalvik
	reviertePermisos := func() {
		if romConPermisos != nil {
			romConPermisos.concedidos = permisosPrevios
		}
	}
	falla := func(motivo string) int {
		reviertePermisos()
		datos, _ := json.Marshal(map[string]any{
			"contractVersion": versionContratoPreview,
			"error":           motivo,
		})
		escribir(string(datos))
		publica(2)
		return 2
	}
	if len(argv) == 1 && (argv[0] == "--radio-cooperativo-paso" || argv[0] == "--radio-cooperativo-cerrar") {
		if !s.radioCooperativa || s.radioCerrada {
			return falla("perfil RFCOMM cooperativo no activo")
		}
		if argv[0] == "--radio-cooperativo-paso" {
			if err := s.pasoRadioCooperativa(); err != nil {
				return falla(err.Error())
			}
		} else {
			s.cerrarRadioCooperativa()
		}
		s.actualizaRes()
		modelo, err := s.modeloConResultado()
		if err != nil {
			return falla(err.Error())
		}
		datos, err := json.Marshal(modelo)
		if err != nil {
			return falla(err.Error())
		}
		escribir(string(datos))
		publica(0)
		return 0
	}
	if s.radioCerrada {
		return falla("sesión RFCOMM cerrada")
	}
	if len(argv) > 0 && (argv[0] == leerArchivoCompartido || argv[0] == retirarArchivoCompartido) {
		resultado, err := s.m.ordenArchivoCompartido(argv)
		if err != nil {
			return falla(err.Error())
		}
		datos, err := json.Marshal(resultado)
		if err != nil {
			return falla(err.Error())
		}
		if argv[0] == retirarArchivoCompartido && s.res != nil {
			s.res.ArchivoCompartido, s.res.ExportacionPreparada = nil, nil
		}
		escribir(string(datos))
		publica(0)
		return 0
	}
	if len(argv) > 0 && argv[0] == banderaListarMetodosExactos {
		if len(argv) != 3 || argv[1] != s.paquete || s.paquete == "" {
			return falla("inventario DEX fuera de la aplicación viva")
		}
		raw, err := decodificaDexExactoNativo(argv[2])
		if err != nil {
			return falla(err.Error())
		}
		firmas, err := listaMetodosExactosDeDex(raw, s.paquete)
		if err != nil {
			return falla(err.Error())
		}
		datos, err := json.Marshal(map[string]any{"paquete": s.paquete, "metodos": firmas})
		if err != nil {
			return falla(err.Error())
		}
		escribir(string(datos))
		publica(0)
		return 0
	}
	if esOrdenMetodoExacto(argv) {
		if s.radioConPendientes() {
			return falla("HotSwap rechazado: existen pilas RFCOMM suspendidas")
		}
		return s.ejecutaMetodoExacto(argv, escribir, publica, falla)
	}
	argvSinPTY, eventosPTY, errPTY := extraeOrdenesPTY(argv)
	argvLimpio, recursos, errRecursos := extraeIntercambiarRecursos(argvSinPTY)
	o, posicionales, err := parsePreview(argvLimpio)
	if err == nil && errPTY != nil {
		err = errPTY
	}
	if err == nil && errRecursos != nil {
		err = errRecursos
	}
	if err == nil && len(posicionales) > 0 {
		// el apk va en el argv de ARRANQUE; una orden no puede traer otro
		err = fmt.Errorf("la orden no acepta un apk: %s", posicionales[0])
	}
	if err == nil && recursos != nil {
		// al final del guion: si el dex o cualquier orden anterior falla, no se sustituye el apk
		o.guion = append(o.guion, eventoUsuario{Tipo: ordenIntercambiarRecursosTipo, Dex: recursos})
	}
	if err == nil && len(eventosPTY) != 0 {
		if len(o.guion) != 0 || recursos != nil {
			err = fmt.Errorf("las órdenes PTY deben enviarse en una orden separada")
		} else {
			o.guion = append(o.guion, eventosPTY...)
		}
	}
	// Una orden viva también puede fijar los permisos de la sesión. La lista que entrega la
	// interfaz es la completa, así que sustituye a la anterior: conceder y denegar son la misma
	// decisión, no dos listas que se acumulan. Sin `--permiso` se conserva lo ya concedido.
	if err == nil && len(o.permisos) > 0 {
		if rom := s.m.romActiva(); rom != nil {
			permisosPrevios = clonaConcedidos(rom.concedidos)
			romConPermisos = rom
			aplicaPermisos(rom, o.permisos)
		}
	}
	if err != nil {
		s.actualizaRes()
		s.res.Error = err.Error()
		modelo, merr := s.modeloConResultado()
		if merr != nil {
			return falla(err.Error())
		}
		datos, merr := json.Marshal(modelo)
		if merr != nil {
			return falla(err.Error())
		}
		escribir(string(datos))
		publica(2)
		return 2
	}
	var fallo error
	for _, ev := range o.guion {
		if err := s.aplicaEvento(ev); err != nil {
			fallo = err
			break
		}
	}
	s.actualizaRes()
	if fallo != nil {
		reviertePermisos()
		s.res.Error = fallo.Error()
	}
	modelo, err := s.modeloConResultado()
	if err != nil {
		return falla(err.Error())
	}
	if fallo == nil && o.guardarRom != "" {
		if rom := s.m.romActiva(); rom != nil {
			volcado := rom.volcado()
			if len(volcado) == 0 {
				return falla("no se pudo serializar la ROM")
			}
			// Temporal antes del reemplazo; el FS virtual del hospedador implementa Rename.
			// No se concede ningún permiso al guest por esta operación del host.
			tmp := o.guardarRom + ".tmp"
			if err := os.WriteFile(tmp, volcado, 0600); err != nil {
				return falla(err.Error())
			}
			if err := os.Rename(tmp, o.guardarRom); err != nil {
				_ = os.Remove(tmp)
				return falla(err.Error())
			}
		}
	}
	if errorArranque != "" && modelo.Ejecucion != nil && modelo.Ejecucion.Error == "" {
		modelo.Ejecucion.Error = errorArranque
	}
	datos, err := json.Marshal(modelo)
	if err != nil {
		return falla(err.Error())
	}
	s.publicadaInicial = true
	escribir(string(datos))
	if fallo != nil {
		publica(2)
		return 2
	}
	publica(0)
	return 0
}

// Lista cerrada de eventos que no leen ni escriben rutas host. La ejecución,
// validación de identificadores y semántica viven en la sesión compartida.
// El inventario del selector nativo entrega bytes locales acotados, nunca rutas
// ni eventos del guest. Se reutiliza el lector DEX del núcleo.
const banderaListarMetodosExactos = "--listar-metodos-exactos-v1"

func decodificaDexExactoNativo(b64 string) ([]byte, error) {
	if len(b64) == 0 || len(b64) > base64.StdEncoding.EncodedLen(maxDexMetodoExacto) || strings.ContainsAny(b64, "\r\n") {
		return nil, fmt.Errorf("DEX demasiado grande o codificación inválida")
	}
	raw, err := base64.StdEncoding.Strict().DecodeString(b64)
	if err != nil || len(raw) < 112 || len(raw) > maxDexMetodoExacto || !bytes.HasPrefix(raw, []byte("dex\n")) {
		return nil, fmt.Errorf("DEX demasiado grande o cabecera/codificación inválida")
	}
	return raw, nil
}

func selectorExactoNativoValido(v string) bool {
	if len(v) > 2048 || strings.ContainsAny(v, "\x00\r\n") {
		return false
	}
	pkg, firma, ok := strings.Cut(v, ":")
	clase, metodo, proto, err := parteFirmaDeIntercambio(firma)
	return ok && pkg != "" && err == nil && proto != "" && !strings.HasPrefix(metodo, "<") &&
		strings.HasPrefix(clase, "L"+strings.ReplaceAll(pkg, ".", "/")+"/")
}

func listaMetodosExactosDeDex(raw []byte, pkg string) ([]string, error) {
	d, err := readDex(raw)
	if err != nil {
		return nil, err
	}
	porClase, err := d.methodsDeCadaClase()
	if err != nil {
		return nil, err
	}
	prefijo := "L" + strings.ReplaceAll(pkg, ".", "/") + "/"
	seen := map[string]bool{}
	lista := []string{}
	total := 0
	for _, c := range d.classes {
		if !strings.HasPrefix(c.name, prefijo) || !strings.HasSuffix(c.name, ";") {
			continue
		}
		cd := porClase[c.name]
		for _, grupo := range [][]encodedMethod{cd.directs, cd.virtuals} {
			for _, m := range grupo {
				if uint64(m.methodIdx) >= uint64(len(d.methods)) || d.methods[m.methodIdx].owner != c.name {
					return nil, fmt.Errorf("declaración DEX fuera de su clase")
				}
				if m.codeOff == 0 || m.accessFlags&(0x100|0x400|0x10000) != 0 {
					continue
				}
				ref := d.methods[m.methodIdx]
				if strings.HasPrefix(ref.name, "<") {
					continue
				}
				if m.codeOff%4 != 0 || rangoDex(raw, m.codeOff, 16, "cuerpo DEX") != nil {
					return nil, fmt.Errorf("cuerpo DEX inválido")
				}
				firma := c.name + "/" + ref.name + descDeProto(ref.proto)
				if len(firma) > 1600 || !selectorExactoNativoValido(pkg+":"+firma) {
					continue
				}
				if seen[firma] {
					return nil, fmt.Errorf("declaración DEX duplicada")
				}
				seen[firma] = true
				lista = append(lista, firma)
				total += len(firma)
				if len(lista) > 20000 || total > 8<<20 {
					return nil, fmt.Errorf("inventario DEX demasiado grande")
				}
			}
		}
	}
	sort.Strings(lista)
	return lista, nil
}

func ordenNativaValida(argv []string) bool {
	if len(argv) == 0 {
		return true
	}
	switch argv[0] {
	case banderaListarMetodosExactos:
		if len(argv) != 3 || len(argv[1]) == 0 || len(argv[1]) > 240 || strings.ContainsAny(argv[1], "\x00\r\n:/") {
			return false
		}
		_, err := decodificaDexExactoNativo(argv[2])
		return err == nil
	case banderaMetodoExacto:
		if len(argv) != 3 || !selectorExactoNativoValido(argv[1]) {
			return false
		}
		_, err := decodificaDexExactoNativo(argv[2])
		return err == nil
	case banderaDeshacerMetodoExacto:
		return len(argv) == 2 && selectorExactoNativoValido(argv[1])
	case "--pulsar", "--escribir", "--avanzar", "--marcar", "--desmarcar", "--menu-item", "--arrastrar", "--pty-escribir", "--pty-redimensionar":
		return len(argv) == 2
	case "--menu", "--recrear":
		return len(argv) == 1
	case leerArchivoCompartido:
		return len(argv) == 3
	case retirarArchivoCompartido:
		return len(argv) == 2
	case "--intercambiar":
		if len(argv) != 2 && len(argv) != 4 {
			return false
		}
		_, name, ok := strings.Cut(argv[1], "=")
		if !ok || !nombreIntercambioSeguro(name, ".dex") {
			return false
		}
		return len(argv) == 2 || argv[2] == "--intercambiar-recursos" && nombreIntercambioSeguro(argv[3], ".apk")
	case "--intercambiar-recursos":
		return len(argv) == 2 && nombreIntercambioSeguro(argv[1], ".apk")
	default:
		return false
	}
}

// El escritorio sólo pasa identificadores de ficheros bajo un directorio
// privado de la sesión. La CLI/Wasm conserva su ruta histórica cuando no hay
// directorio de intercambio explícito.
func nombreIntercambioSeguro(nombre, extension string) bool {
	if len(nombre) != 32+len(extension) || !strings.HasSuffix(nombre, extension) {
		return false
	}
	for _, c := range nombre[:32] {
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
			return false
		}
	}
	return true
}
func leeIntercambioAutorizado(nombre, extension string) ([]byte, error) {
	raiz := os.Getenv("APKC_INTERCAMBIOS_ROOT")
	if raiz == "" {
		return os.ReadFile(nombre)
	}
	if !nombreIntercambioSeguro(nombre, extension) {
		return nil, fmt.Errorf("intercambio fuera de staging privado")
	}
	root, err := os.OpenRoot(raiz)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	// El host sólo crea archivos regulares; no se siguen enlaces que salgan de root.
	st, err := root.Stat(nombre)
	if err != nil {
		return nil, err
	}
	limite := int64(128 << 20)
	if extension == ".dex" {
		limite = 32 << 20
	}
	if !st.Mode().IsRegular() || st.Size() <= 0 || st.Size() > limite {
		return nil, fmt.Errorf("intercambio inválido")
	}
	f, err := root.Open(nombre)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	datos, err := io.ReadAll(io.LimitReader(f, limite+1))
	if err != nil {
		return nil, err
	}
	if int64(len(datos)) != st.Size() || int64(len(datos)) > limite {
		return nil, fmt.Errorf("intercambio alterado")
	}
	return datos, nil
}
