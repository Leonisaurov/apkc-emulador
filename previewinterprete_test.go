package main

// Las pruebas de la Fase 2 de la vista previa: el intérprete Dalvik.
//
// El dex de las pruebas no se versiona (regla 2): se genera en caliente con el emisor del fork
// (`compilarProyectoJava` + `dexDeClases`), que es el mismo camino que usa `apkc build --compiler go`.
// El R.java también se genera con `rDeTabla` desde la tabla que escribe `arscwriter.go`, para que los
// ids del fuente no discrepen de los del apk.
//
// La prueba que cierra el criterio de aceptación de la fase es
// TestElInterpreteEjecutaOnCreateYCapturaElSetText: la plantilla Contador del studio corre y su
// `total.setText("Pulsos: " + pulsos)` sale capturado.

import (
	"archive/zip"
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"reflect"
	"strings"
	"testing"
)

// dexDeFuentes compila un proyecto Java con el emisor del fork y devuelve su classes.dex.
func dexDeFuentes(t *testing.T, fuentes ...fuenteJava) []byte {
	t.Helper()
	emitidas, err := compilarProyectoJava(fuentes, jarDelSDK(t))
	if err != nil {
		t.Fatalf("las fuentes no compilan: %v", err)
	}
	completas := make([]classFull, 0, len(emitidas))
	for _, c := range emitidas {
		cf, err := readClassFull(c.datos)
		if err != nil {
			t.Fatalf("%s no se lee: %v", c.interno, err)
		}
		completas = append(completas, cf)
	}
	datos, err := dexDeClases(completas)
	if err != nil {
		t.Fatalf("el dex no sale: %v", err)
	}
	return datos
}

func TestInvokeVirtualRespetaClaseRealTrasCheckCast(t *testing.T) {
	dex := dexDeFuentes(t, fuenteJava{nombre: "Prueba.java", contenido: `package com.hola.despacho;
class Base { int valor() { return 1; } }
class Hija extends Base { @Override int valor() { return 2; } }
public class Prueba {
    public static int run() {
        Object referencia = new Hija();
        Base visible = (Base) referencia;
        return visible.valor();
    }
}`})
	d, err := readDex(dex)
	if err != nil {
		t.Fatal(err)
	}
	programa, err := cargaPrograma(d)
	if err != nil {
		t.Fatal(err)
	}
	clase := "Lcom/hola/despacho/Prueba;"
	metodo := programa.clases[clase].metodos["run()I"]
	if metodo == nil {
		t.Fatal("Prueba.run()I no se encontró en el dex")
	}
	m := nuevaMaquina(programa, nil)
	got, err := m.ejecutaCuerpo(clase, metodo, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got != int32(2) {
		t.Fatalf("virtual dispatch after check-cast = %v; want override result 2", got)
	}
}

// TestConexionRedRealDEX recorre el compilador Java, el dex y el despacho de una
// HttpURLConnection desde código de invitado. Las respuestas son entradas del
// anfitrión; la prueba no usa red ni afirma que exista conectividad continua.
func TestConexionRedRealDEX(t *testing.T) {
	const direccion = "https://ejemplo.invalid/datos"
	dex := dexDeFuentes(t, fuenteJava{nombre: "Red.java", contenido: `package demostracion;
public class Red {
    public static int run() throws java.io.IOException {
        java.net.URL target = new java.net.URL("https://ejemplo.invalid/datos");
        java.net.HttpURLConnection connection = (java.net.HttpURLConnection) target.openConnection();
        return connection.getResponseCode();
    }
}`})
	d, err := readDex(dex)
	if err != nil {
		t.Fatal(err)
	}
	programa, err := cargaPrograma(d)
	if err != nil {
		t.Fatal(err)
	}
	clase := "Ldemostracion/Red;"
	metodo := programa.clases[clase].metodos["run()I"]
	if metodo == nil {
		t.Fatal("run()I no está en el DEX")
	}
	for _, caso := range []struct {
		nombre, entrada string
		presente        bool
		esperado        int32
	}{
		{"sin_conexion", "", false, 0},
		{"respuesta_ajena", `[{"url":"https://otra.invalid/","codigo":200}]`, true, 0},
		{"respuesta_entregada", `[{"url":"https://ejemplo.invalid/datos","codigo":201,"cuerpo":"OK"}]`, true, 201},
	} {
		t.Run(caso.nombre, func(t *testing.T) {
			m := nuevaMaquina(programa, nil)
			m.leeRed = func(string) (string, bool, error) { return caso.entrada, caso.presente, nil }
			v, err := m.ejecutaCuerpo(clase, metodo, nil, nil)
			if err != nil || v != caso.esperado {
				t.Fatalf("DEX devuelve %v; err=%v; esperado=%d", v, err, caso.esperado)
			}
			if len(m.peticionesRed) != 1 || m.peticionesRed[0].URL != direccion || m.peticionesRed[0].Metodo != "getResponseCode" {
				t.Fatalf("intenciones: %v", m.peticionesRed)
			}
			t.Logf("DEX HttpURLConnection: estado=%v, intención=%s", v, direccion)
		})
	}
}

// tablaDelContador es la tabla de recursos de la plantilla Contador: los dos ids del layout y el
// layout, con la ruta en el pool global, que es lo que resuelve un id de `R.layout`.
func tablaDelContador() tablaEscribir {
	return tablaEscribir{
		idPaquete:     0x7f,
		nombrePaquete: "com.hola.contador",
		global:        []string{"res/layout/main.xml", "Hola desde un recurso"},
		globalUTF8:    true,
		nombresTipo:   []string{"id", "layout", "string"},
		nombresUTF8:   false,
		claves:        []string{"pulsar", "total", "main", "saludo"},
		clavesUTF8:    true,
		tipos: []tipoEscribir{
			{
				id:        1,
				specFlags: []uint32{0, 0},
				bloques: []bloqueEscribir{{entradas: []entradaEscribir{
					{clave: 0, flags: 0x0004, valor: valorEscribir{tipo: 0x12, datos: 0}},
					{clave: 1, flags: 0x0004, valor: valorEscribir{tipo: 0x12, datos: 0}},
				}}},
			},
			{
				id:        2,
				specFlags: []uint32{0},
				bloques: []bloqueEscribir{{entradas: []entradaEscribir{
					{clave: 2, valor: valorEscribir{tipo: 0x03, datos: 0}},
				}}},
			},
			{
				id:        3,
				specFlags: []uint32{0},
				bloques: []bloqueEscribir{{entradas: []entradaEscribir{
					{clave: 3, valor: valorEscribir{tipo: 0x03, datos: 1}},
				}}},
			},
		},
	}
}

// layoutDelContador es el layout de la plantilla, con los dos ids que usa su actividad.
func layoutDelContador() documentoAXML {
	return documentoAXML{
		ns:   []declaracionNS{{prefijo: "android", uri: uriAndroid, linea: 2}},
		utf8: true,
		raiz: &elementoEscribir{
			nombre: "LinearLayout",
			linea:  2,
			attrs: []atributoEscribir{
				{ns: "android", nombre: "orientation", id: 0x010100c4, tipo: tipoEnteroDec, datos: 1},
				{ns: "android", nombre: "layout_width", id: 0x010100f4, tipo: tipoEnteroDec, datos: 0xffffffff},
				{ns: "android", nombre: "layout_height", id: 0x010100f5, tipo: tipoEnteroDec, datos: 0xffffffff},
			},
			hijos: []*elementoEscribir{
				{
					nombre: "TextView",
					linea:  8,
					attrs: []atributoEscribir{
						{ns: "android", nombre: "id", id: 0x010100d0, tipo: tipoReferencia, datos: 0x7f010001},
						{nombre: "style", tipo: tipoReferencia, datos: 0x01030042},
						{ns: "android", nombre: "layout_width", id: 0x010100f4, tipo: tipoEnteroDec, datos: 0xfffffffe},
						{ns: "android", nombre: "layout_height", id: 0x010100f5, tipo: tipoEnteroDec, datos: 0xfffffffe},
						{ns: "android", nombre: "text", id: 0x0101014f, tipo: tipoCadena, texto: "Pulsos: 0"},
					},
				},
				{
					nombre: "Button",
					linea:  14,
					attrs: []atributoEscribir{
						{ns: "android", nombre: "id", id: 0x010100d0, tipo: tipoReferencia, datos: 0x7f010000},
						{ns: "android", nombre: "layout_width", id: 0x010100f4, tipo: tipoEnteroDec, datos: 0xfffffffe},
						{ns: "android", nombre: "layout_height", id: 0x010100f5, tipo: tipoEnteroDec, datos: 0xfffffffe},
						{ns: "android", nombre: "text", id: 0x0101014f, tipo: tipoCadena, texto: "Pulsar"},
					},
				},
			},
		},
	}
}

// manifiestoDelContador: la actividad lanzadora es `.MainActivity`.
func manifiestoDelContador() documentoAXML { return manifiestoConActividad(".MainActivity") }

// manifiestoConActividad arma el mismo manifiesto con otra actividad lanzadora.
func manifiestoConActividad(actividad string) documentoAXML {
	return documentoAXML{
		ns:   []declaracionNS{{prefijo: "android", uri: uriAndroid, linea: 1}},
		utf8: false,
		raiz: &elementoEscribir{
			nombre: "manifest",
			linea:  1,
			attrs: []atributoEscribir{
				{nombre: "package", tipo: tipoCadena, texto: "com.hola.contador"},
				{ns: "android", nombre: "versionName", id: 0x0101021c, tipo: tipoCadena, texto: "0.1"},
			},
			hijos: []*elementoEscribir{
				{
					nombre: "application",
					linea:  9,
					attrs: []atributoEscribir{
						{ns: "android", nombre: "label", id: 0x01010001, tipo: tipoCadena, texto: "Contador"},
					},
					hijos: []*elementoEscribir{
						{
							nombre: "activity",
							linea:  11,
							attrs: []atributoEscribir{
								{ns: "android", nombre: "name", id: 0x01010003, tipo: tipoCadena, texto: actividad},
							},
							hijos: []*elementoEscribir{
								{
									nombre: "intent-filter",
									linea:  1,
									hijos: []*elementoEscribir{
										{
											nombre: "action",
											linea:  2,
											attrs: []atributoEscribir{
												{ns: "android", nombre: "name", id: 0x01010003, tipo: tipoCadena,
													texto: "android.intent.action.MAIN"},
											},
										},
										{
											nombre: "category",
											linea:  3,
											attrs: []atributoEscribir{
												{ns: "android", nombre: "name", id: 0x01010003, tipo: tipoCadena,
													texto: "android.intent.category.LAUNCHER"},
											},
										},
									},
								},
							},
						},
					},
				},
			},
		},
	}
}

// fuenteContadorStudio es la actividad de la plantilla Contador del studio, copiada de su texto
// generado: campo, listener anónimo y concatenación con un entero.
const fuenteContadorStudio = `package com.hola.contador;

import android.app.*;
import android.os.*;
import android.view.*;
import android.widget.*;

public class MainActivity extends Activity {
    int pulsos = 0;
    TextView total;

    @Override
    public void onCreate(Bundle savedInstanceState) {
        super.onCreate(savedInstanceState);
        setContentView(R.layout.main);
        total = (TextView) findViewById(R.id.total);
        findViewById(R.id.pulsar).setOnClickListener(new View.OnClickListener() {
            public void onClick(View v) {
                pulsos = pulsos + 1;
                total.setText("Pulsos: " + pulsos);
            }
        });
    }
}
`

// fuentesDelContador arma el proyecto: el R.java sale de la tabla, para que los ids no discrepen.
func fuentesDelContador(t *testing.T) []fuenteJava {
	t.Helper()
	return []fuenteJava{
		{nombre: "R.java", contenido: rContador(t)},
		{nombre: "MainActivity.java", contenido: fuenteContadorStudio},
	}
}

// rContador es el R.java de la plantilla Contador, generado desde la tabla del propio fork.
func rContador(t *testing.T) string {
	t.Helper()
	r, err := rDeTabla(tablaDelContador())
	if err != nil {
		t.Fatalf("el R.java no sale de la tabla: %v", err)
	}
	return r
}

// TestElInterpreteEjecutaOnCreateYCapturaElSetText es el criterio de aceptación de la Fase 2 sobre el
// dex, sin apk: el onCreate del Contador corre, el layout sale de su setContentView y NO se pulsa
// nada, así que no hay `setText` que capturar y la pantalla se queda en «Pulsos: 0». El listener
// queda registrado y publicado en `oyentes`, que es a quien se le puede pedir un clic.
func TestElInterpreteEjecutaOnCreateYCapturaElSetText(t *testing.T) {
	d, err := readDex(dexDeFuentes(t, fuentesDelContador(t)...))
	if err != nil {
		t.Fatalf("el dex del Contador no se relee: %v", err)
	}
	// la primera ejecución va sin tabla (el id se queda en su número) y la segunda con la del propio
	// fork, que sí lo nombra
	res, layoutID := ejecutaOnCreate(d, nil, "Lcom/hola/contador/MainActivity;")
	if res.Error != "" {
		t.Fatalf("el onCreate falló: %s", res.Error)
	}
	if res.Actividad != "com.hola.contador.MainActivity" {
		t.Errorf("se ejecutó %q y la lanzadora es com.hola.contador.MainActivity", res.Actividad)
	}
	if res.Metodo != "onCreate" {
		t.Errorf("se ejecutó %q y se esperaba onCreate", res.Metodo)
	}
	if layoutID != 0x7f020000 {
		t.Errorf("el setContentView dio el layout %#08x y R.layout.main es 0x7f020000", layoutID)
	}
	if res.Pasos == 0 {
		t.Error("el intérprete no contó ni un paso")
	}
	if res.Interacciones != 0 {
		t.Errorf("el emulador pulsó %d veces sin que nadie tocara la pantalla", res.Interacciones)
	}
	if len(res.Capturas) != 0 {
		t.Fatalf("sin clic no hay escrituras que capturar: %+v", res.Capturas)
	}
	if len(res.Oyentes) != 1 || res.Oyentes[0].IDRef != "0x7f010000" {
		t.Fatalf("los oyentes son %+v y el Contador registra uno sobre id/pulsar (0x7f010000)", res.Oyentes)
	}
	if len(res.Avisos) != 0 {
		t.Errorf("la ejecución dejó avisos que no debería: %v", res.Avisos)
	}
	// y con la tabla del propio fork el id se nombra
	arsc, err := escribeTablaRecursos(tablaDelContador())
	if err != nil {
		t.Fatalf("la tabla del Contador no se escribe: %v", err)
	}
	tablaFork, err := leeTabla(arsc)
	if err != nil {
		t.Fatalf("la tabla del Contador no se relee: %v", err)
	}
	res, _ = ejecutaOnCreate(d, tablaFork, "Lcom/hola/contador/MainActivity;")
	if len(res.Oyentes) != 1 || res.Oyentes[0].ID != "id/pulsar" {
		t.Fatalf("con la tabla del fork el oyente es %+v y se esperaba id/pulsar", res.Oyentes)
	}
}

func TestElInterpretePublicaIntentoLoadLibraryConCaller(t *testing.T) {
	fuente := fuenteJava{nombre: "Carga.java", contenido: `package com.ejemplo;
public class Carga {
  public static void main(String[] args) { System.loadLibrary("motor"); }
}`}
	d, err := readDex(dexDeFuentes(t, fuente))
	if err != nil {
		t.Fatalf("leer el dex de prueba: %v", err)
	}
	res, _ := ejecutaOnCreate(d, nil, "Lcom/ejemplo/Carga;")
	if res.Error != "" {
		t.Fatalf("la carga inerte detuvo el programa: %s", res.Error)
	}
	if len(res.IntentosNativos) != 1 {
		t.Fatalf("el resultado perdió el intento JNI: %+v", res.IntentosNativos)
	}
	intento := res.IntentosNativos[0]
	if intento.Funcion != "loadLibrary" || intento.Biblioteca != "libmotor.so" ||
		intento.Metodo != "com.ejemplo.Carga.main([Ljava/lang/String;)V" ||
		intento.Estado != "no_cargada" {
		t.Errorf("el resultado no conserva la llamada ni su caller: %+v", intento)
	}
}

// TestElPreviewLlevaElTextoDinamicoAlModelo cierra la fase de punta a punta sin sdk de por medio: un
// apk armado en memoria con los escritores del fork y el classes.dex del Contador. Sin clic, el nodo
// conserva el texto declarado y el botón queda marcado como oyente: es el emulador en reposo.
func TestElPreviewLlevaElTextoDinamicoAlModelo(t *testing.T) {
	// la lanzadora es Casos: es donde vive el switch, y así lo recorre también el comando entero
	manifiesto, err := escribeAXML(manifiestoConActividad(".Casos"))
	if err != nil {
		t.Fatalf("el manifiesto: %v", err)
	}
	layout, err := escribeAXML(layoutDelContador())
	if err != nil {
		t.Fatalf("el layout: %v", err)
	}
	arsc, err := escribeTablaRecursos(tablaDelContador())
	if err != nil {
		t.Fatalf("la tabla: %v", err)
	}
	apk := zipDeEntradas(t, map[string][]byte{
		"AndroidManifest.xml": manifiesto,
		"resources.arsc":      arsc,
		"res/layout/main.xml": layout,
		"classes.dex":         dexDeFuentes(t, fuentesDelContador(t)...),
	})
	m, err := modeloVistaDeAPK(apk, "")
	if err != nil {
		t.Fatalf("el apk del Contador no se deja leer: %v", err)
	}
	if m.Ejecucion == nil {
		t.Fatal("el modelo no trae la ejecución")
	}
	if m.Ejecucion.Error != "" {
		t.Fatalf("la ejecución falló: %s", m.Ejecucion.Error)
	}
	if m.Layout != "res/layout/main.xml" {
		t.Errorf("el layout se resolvió como %q", m.Layout)
	}
	if m.Raiz == nil || len(m.Raiz.Hijos) != 2 {
		t.Fatalf("el modelo no tiene los dos hijos del layout: %+v", m.Raiz)
	}
	texto, boton := m.Raiz.Hijos[0], m.Raiz.Hijos[1]
	if texto.Texto != "Pulsos: 0" {
		t.Errorf("el texto declarado del TextView es %q", texto.Texto)
	}
	if texto.TextoDinamico != "" {
		t.Errorf("sin clic el TextView no puede tener texto dinámico: %q", texto.TextoDinamico)
	}
	if texto.Oyente {
		t.Error("el TextView declara un oyente que solo tiene el botón")
	}
	if boton.Texto != "Pulsar" || boton.TextoDinamico != "" {
		t.Errorf("el Button se lee como %q / %q y nadie le escribió texto", boton.Texto, boton.TextoDinamico)
	}
	if !boton.Oyente {
		t.Error("el Button registra el OnClickListener y el modelo no lo marca como oyente")
	}
	// el ancho estimado usa el texto que se ve: «Pulsos: 0» mide lo mismo que «Pulsos: 1»
	if texto.Rect.Ancho != len([]rune("Pulsos: 0"))*dpPorCaracter+dpRellenoTexto {
		t.Errorf("el ancho del TextView es %d", texto.Rect.Ancho)
	}
}

// apkDelContador arma en memoria el apk de la plantilla Contador con las fuentes que se le den: el
// manifiesto, la tabla y el layout son los del studio, y el dex sale del emisor del fork.
func apkDelContador(t *testing.T, fuentes ...fuenteJava) []byte {
	t.Helper()
	manifiesto, err := escribeAXML(manifiestoConActividad(".Casos"))
	if err != nil {
		t.Fatalf("el manifiesto: %v", err)
	}
	layout, err := escribeAXML(layoutDelContador())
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
		"res/layout/main.xml": layout,
		"classes.dex":         dexDeFuentes(t, fuentes...),
	})
}

// TestElPreviewPulsaElListenerQueSeLePide es el criterio del emulador con clics: sin `--pulsar` la
// pantalla queda en «Pulsos: 0»; con un clic en id/pulsar, en «Pulsos: 1»; y con el mismo clic dos
// veces, en «Pulsos: 2», porque los dos se entregan dentro de la misma ejecución. El id se puede
// pedir por nombre o por su `idRef`, y las dos formas dan el mismo JSON.
func TestElPreviewPulsaElListenerQueSeLePide(t *testing.T) {
	apk := apkDelContador(t, fuentesDelContador(t)...)
	textoDinamico := func(m *modeloVista) string {
		if m.Ejecucion == nil || m.Raiz == nil || len(m.Raiz.Hijos) == 0 {
			t.Fatalf("el modelo no trae ejecución o hijos: %+v", m)
		}
		return m.Raiz.Hijos[0].TextoDinamico
	}

	reposo, err := modeloVistaDeAPKConPulsos(apk, "", true, nil)
	if err != nil {
		t.Fatalf("el apk en reposo no se lee: %v", err)
	}
	if got := textoDinamico(reposo); got != "" {
		t.Errorf("sin clic el texto dinámico es %q", got)
	}
	if reposo.Ejecucion.Interacciones != 0 || len(reposo.Ejecucion.Capturas) != 0 {
		t.Errorf("sin clic no hay interacciones ni capturas: %+v", reposo.Ejecucion)
	}

	uno, err := modeloVistaDeAPKConPulsos(apk, "", true, []string{"id/pulsar"})
	if err != nil {
		t.Fatalf("el clic en id/pulsar falló: %v", err)
	}
	if got := textoDinamico(uno); got != "Pulsos: 1" {
		t.Errorf("tras un clic el texto dinámico es %q y se esperaba «Pulsos: 1»", got)
	}
	if uno.Ejecucion.Interacciones != 1 {
		t.Errorf("interacciones = %d tras un clic", uno.Ejecucion.Interacciones)
	}
	if len(uno.Ejecucion.Capturas) != 1 || uno.Ejecucion.Capturas[0].ID != "id/total" ||
		uno.Ejecucion.Capturas[0].Texto != "Pulsos: 1" {
		t.Errorf("la captura del clic es %+v y se esperaba «Pulsos: 1» sobre id/total", uno.Ejecucion.Capturas)
	}
	if len(uno.Ejecucion.Pulsaciones) != 1 || uno.Ejecucion.Pulsaciones[0] != "id/pulsar" {
		t.Errorf("las pulsaciones entregadas son %v", uno.Ejecucion.Pulsaciones)
	}

	// el mismo clic dos veces: el estado que ve el segundo onClick incluye el primero
	dos, err := modeloVistaDeAPKConPulsos(apk, "", true, []string{"id/pulsar", "id/pulsar"})
	if err != nil {
		t.Fatalf("los dos clics fallaron: %v", err)
	}
	if got := textoDinamico(dos); got != "Pulsos: 2" {
		t.Errorf("tras dos clics el texto dinámico es %q y se esperaba «Pulsos: 2»", got)
	}
	if dos.Ejecucion.Interacciones != 2 {
		t.Errorf("interacciones = %d tras dos clics", dos.Ejecucion.Interacciones)
	}
	if len(dos.Ejecucion.Capturas) != 2 || dos.Ejecucion.Capturas[1].Texto != "Pulsos: 2" {
		t.Errorf("las capturas de dos clics son %+v", dos.Ejecucion.Capturas)
	}

	// por su idRef: el mismo resultado, que es lo que publica cada nodo del modelo
	porRef, err := modeloVistaDeAPKConPulsos(apk, "", true, []string{"0x7f010000"})
	if err != nil {
		t.Fatalf("el clic por idRef falló: %v", err)
	}
	if got := textoDinamico(porRef); got != "Pulsos: 1" {
		t.Errorf("el clic por idRef dejó %q", got)
	}
	// y por el decimal del mismo id (0x7f010000 = 2130771968)
	porDecimal, err := modeloVistaDeAPKConPulsos(apk, "", true, []string{"2130771968"})
	if err != nil {
		t.Fatalf("el clic por el decimal del id falló: %v", err)
	}
	if got := textoDinamico(porDecimal); got != "Pulsos: 1" {
		t.Fatalf("el clic por el decimal del id dejó %q", got)
	}
}

// TestElPreviewRechazaUnClicQueNoExiste: pedir un clic que no se puede entregar no devuelve un modelo
// a medias. El error dice qué listeners sí están registrados, que es lo que hace falta para arreglar
// la llamada.
func TestElPreviewRechazaUnClicQueNoExiste(t *testing.T) {
	apk := apkDelContador(t, fuentesDelContador(t)...)
	if _, err := modeloVistaDeAPKConPulsos(apk, "", true, []string{"id/no-existe"}); err == nil {
		t.Fatal("se aceptó un clic sobre una vista que no existe")
	} else if !strings.Contains(err.Error(), "la tabla no tiene") {
		t.Errorf("el error de un id que no está en la tabla es %q", err)
	}
	// una vista con id pero sin listener tampoco responde: el TextView no tiene onClick, y el error
	// dice qué sí se puede pulsar
	if _, err := modeloVistaDeAPKConPulsos(apk, "", true, []string{"id/total"}); err == nil {
		t.Fatal("se aceptó un clic sobre una vista sin OnClickListener")
	} else if !strings.Contains(err.Error(), "ninguna vista con ese id") ||
		!strings.Contains(err.Error(), "id/pulsar") {
		t.Errorf("el error es %q y tenía que nombrar los listeners registrados", err)
	}
	// y una forma que no es un id se dice, en vez de pulsar cualquier cosa
	if _, err := modeloVistaDeAPKConPulsos(apk, "", true, []string{"pulsar"}); err == nil {
		t.Fatal("se aceptó «pulsar» como id")
	}
}

// TestLaConsolaSeparaLaSalidaDeLaApp: `Log.d` y `System.out.println` son la salida de la app y van a
// `consola`, numeradas en el orden de emisión; el registro del emulador (`capturas`) las conserva
// junto a la escritura de la view, que es lo que el panel de registro sigue leyendo.
func TestLaConsolaSeparaLaSalidaDeLaApp(t *testing.T) {
	const conConsola = `package com.hola.contador;

import android.app.*;
import android.os.*;
import android.util.Log;
import android.view.*;
import android.widget.*;

public class MainActivity extends Activity {
    int pulsos = 0;
    TextView total;

    @Override
    public void onCreate(Bundle savedInstanceState) {
        super.onCreate(savedInstanceState);
        setContentView(R.layout.main);
        total = (TextView) findViewById(R.id.total);
        findViewById(R.id.pulsar).setOnClickListener(new View.OnClickListener() {
            public void onClick(View v) {
                pulsos = pulsos + 1;
                total.setText("Pulsos: " + pulsos);
                Log.d("Contador", "pulso " + pulsos);
                System.out.println("consola " + pulsos);
            }
        });
    }
}
`
	apk := apkDelContador(t, fuenteJava{nombre: "R.java", contenido: rContador(t)},
		fuenteJava{nombre: "MainActivity.java", contenido: conConsola})
	modelo, err := modeloVistaDeAPKConPulsos(apk, "", true, []string{"id/pulsar"})
	if err != nil {
		t.Fatalf("el apk con consola no se ejecuta: %v", err)
	}
	e := modelo.Ejecucion
	if e == nil || e.Error != "" {
		t.Fatalf("la ejecución falló: %+v", e)
	}
	if len(e.Consola) != 2 {
		t.Fatalf("la consola trae %d líneas y la app imprime dos: %+v", len(e.Consola), e.Consola)
	}
	if e.Consola[0].Origen != "Log.d" || e.Consola[0].Texto != "pulso 1" || e.Consola[0].Secuencia != 1 {
		t.Errorf("la primera línea de consola es %+v", e.Consola[0])
	}
	if e.Consola[1].Origen != "println" || e.Consola[1].Texto != "consola 1" || e.Consola[1].Secuencia != 2 {
		t.Errorf("la segunda línea de consola es %+v", e.Consola[1])
	}
	// el registro del emulador no pierde nada: setText, el Log y el println, en ese orden
	origenes := []string{}
	for _, c := range e.Capturas {
		origenes = append(origenes, c.Origen)
	}
	if strings.Join(origenes, ",") != "TextView.setText,Log.d,println" {
		t.Errorf("las capturas del registro son %v", origenes)
	}
	if modelo.Raiz.Hijos[0].TextoDinamico != "Pulsos: 1" {
		t.Errorf("el clic no llegó al modelo: %q", modelo.Raiz.Hijos[0].TextoDinamico)
	}
}

// TestElPreviewSinEjecutarNoInterpreta: la bandera de escape deja el modelo de la Fase 1, aunque el
// apk traiga un dex que sí se ejecuta.
func TestElPreviewSinEjecutarNoInterpreta(t *testing.T) {
	manifiesto, _ := escribeAXML(manifiestoDelContador())
	layout, _ := escribeAXML(layoutDelContador())
	arsc, _ := escribeTablaRecursos(tablaDelContador())
	apk := zipDeEntradas(t, map[string][]byte{
		"AndroidManifest.xml": manifiesto,
		"resources.arsc":      arsc,
		"res/layout/main.xml": layout,
		"classes.dex":         dexDeFuentes(t, fuentesDelContador(t)...),
	})
	m, err := modeloVistaDeAPKCon(apk, "", false)
	if err != nil {
		t.Fatalf("el apk no se lee: %v", err)
	}
	if m.Ejecucion != nil {
		t.Errorf("se ejecutó el dex con --sin-ejecutar: %+v", m.Ejecucion)
	}
	if m.Raiz.Hijos[0].TextoDinamico != "" {
		t.Errorf("sin ejecutar no puede haber texto dinámico: %q", m.Raiz.Hijos[0].TextoDinamico)
	}
}

// TestElInterpreteDecodificaCuentasRamasArreglosYAnchos cubre el decodificador con una sonda: bucles,
// `if`, `switch`, arreglos, `long`, cadenas y las dos salidas (`println` y `Log.d`).
func TestElInterpreteDecodificaCuentasRamasArreglosYAnchos(t *testing.T) {
	const sonda = `package com.myapp;

import android.util.Log;

public class Sonda {
    static int suma(int n) { int t = 0; for (int i = 0; i < n; i++) { t += i; } return t; }
    static long producto(long a, long b) { return a * b + 1; }
    static int arreglo() { int[] v = new int[3]; v[0] = 1; v[1] = 2; v[2] = 3; return v[0] + v[1] + v[2]; }
    static int ramas(int x) { if (x > 10) { return 1; } else if (x == 10) { return 2; } return 3; }
    static int casos(int x) { switch (x) { case 1: return 10; case 2: return 20; default: return 0; } }
    static int cuenta(int x) { int i = 0; while (i < x) { i = i + 1; } return i; }

    public static void main(String[] args) {
        System.out.println("suma " + suma(5));
        System.out.println(producto(3, 4));
        System.out.println("arreglo " + arreglo());
        System.out.println("ramas " + ramas(10));
        System.out.println("casos " + casos(2));
        System.out.println("cuenta " + cuenta(4));
        Log.d("Sonda", "listo");
    }
}
`
	d, err := readDex(dexDeFuentes(t, fuenteJava{nombre: "Sonda.java", contenido: sonda}))
	if err != nil {
		t.Fatalf("la sonda no se relee: %v", err)
	}
	res, _ := ejecutaOnCreate(d, nil, "Lcom/myapp/Sonda;")
	if res.Error != "" {
		t.Fatalf("la sonda falló: %s", res.Error)
	}
	if res.Metodo != "main" || res.Actividad != "com.myapp.Sonda" {
		t.Errorf("se ejecutó %s.%s", res.Actividad, res.Metodo)
	}
	quieren := []string{"suma 10", "13", "arreglo 6", "ramas 2", "casos 20", "cuenta 4", "listo"}
	obtenidos := make([]string, 0, len(res.Capturas))
	for _, c := range res.Capturas {
		obtenidos = append(obtenidos, c.Texto)
	}
	if strings.Join(obtenidos, " | ") != strings.Join(quieren, " | ") {
		t.Errorf("las capturas son\n  %v\ny se esperaban\n  %v", obtenidos, quieren)
	}
	if res.Capturas[len(res.Capturas)-1].Origen != "Log.d" {
		t.Errorf("la última captura viene de %q y es un Log.d", res.Capturas[len(res.Capturas)-1].Origen)
	}
}

// TestElInterpreteEligeLaActividadYNoLaAnonima: el fallo medido con NekoDroid sobre un apk real era
// coger la clase anónima. Aunque se proponga `MainActivity$1`, la elegida tiene que ser la actividad.
func TestElInterpreteEligeLaActividadYNoLaAnonima(t *testing.T) {
	d, err := readDex(dexDeFuentes(t, fuentesDelContador(t)...))
	if err != nil {
		t.Fatal(err)
	}
	prog, err := cargaPrograma(d)
	if err != nil {
		t.Fatalf("el programa no carga: %v", err)
	}
	if _, ok := prog.clases["Lcom/hola/contador/MainActivity$1;"]; !ok {
		t.Fatal("la anónima no está en el dex: la prueba no estaría midiendo nada")
	}
	for _, preferida := range []string{"", "Lcom/hola/contador/MainActivity$1;",
		"Lcom/hola/contador/NoExiste;"} {
		clase, conMain := eligeClaseLanzadora(prog, preferida)
		if clase != "Lcom/hola/contador/MainActivity;" || conMain {
			t.Errorf("con preferida %q se eligió %q (main=%v)", preferida, clase, conMain)
		}
	}
	// y una clase con main gana a una con solo onCreate
	if clase, conMain := eligeClaseLanzadora(prog, ""); conMain {
		t.Errorf("%q se tomó por una clase con main", clase)
	}
}

// TestElDescriptorDeLaActividadCubreLasTresFormas: `.MainActivity`, `MainActivity` y el nombre
// completo son el mismo type_id.
func TestElDescriptorDeLaActividadCubreLasTresFormas(t *testing.T) {
	for _, nombre := range []string{".MainActivity", "MainActivity", "com.hola.contador.MainActivity"} {
		if got := descriptorDeActividad("com.hola.contador", nombre); got != "Lcom/hola/contador/MainActivity;" {
			t.Errorf("%q dio %q", nombre, got)
		}
	}
	if got := descriptorDeActividad("com.hola.contador", ""); got != "" {
		t.Errorf("sin nombre salió %q", got)
	}
}

// TestElConstructorDeStringBuilderLlevaSuPrimerTrozo: javac compila `"Pulsos: " + pulsos` como
// `new StringBuilder("Pulsos: ")` + `append(int)` + `toString`. Si el `<init>` se limita a no hacer
// nada, el texto sale sin su parte literal (medido sobre el apk del Contador: «1» y no «Pulsos: 1»).
// La forma con un entero es la CAPACIDAD, no contenido: no puede acabar dentro del texto.
func TestElConstructorDeStringBuilderLlevaSuPrimerTrozo(t *testing.T) {
	m := nuevaMaquina(&programaDalvik{dex: &dexFile{}, clases: map[string]*claseDalvik{}}, nil)
	for _, caso := range []struct {
		proto string
		args  []any
		quien string
	}{
		{"(Ljava/lang/String;)V", []any{"Pulsos: "}, "Pulsos: 1"},
		{"()V", nil, "1"},
		{"(I)V", []any{int32(16)}, "1"},
	} {
		sb := &objetoDalvik{clase: "Ljava/lang/StringBuilder;", campos: map[string]any{}}
		candidatos := []string{"Ljava/lang/StringBuilder;"}
		if _, ok, err := m.intentaStub(candidatos, "<init>", caso.proto, caso.args, sb); !ok || err != nil {
			t.Fatalf("el constructor %s no se atendió: ok=%v err=%v", caso.proto, ok, err)
		}
		if _, _, err := m.intentaStub(candidatos, "append", "(I)Ljava/lang/StringBuilder;",
			[]any{int32(1)}, sb); err != nil {
			t.Fatalf("append: %v", err)
		}
		v, ok, err := m.intentaStub(candidatos, "toString", "()Ljava/lang/String;", nil, sb)
		if !ok || err != nil {
			t.Fatalf("toString: ok=%v err=%v", ok, err)
		}
		if v != caso.quien {
			t.Errorf("con %s el texto es %q y se esperaba %q", caso.proto, v, caso.quien)
		}
	}
}

// TestElStubSinCuerpoCapturaPrintInt: `printInt` es la salida de las apps que no usan TextView; sin
// cuerpo en el dex, el intérprete captura su argumento en vez de avisar.
func TestElStubSinCuerpoCapturaPrintInt(t *testing.T) {
	prog := &programaDalvik{dex: &dexFile{}, clases: map[string]*claseDalvik{}}
	m := nuevaMaquina(prog, nil)
	met := &metodoDalvik{nombre: "printInt", proto: "(I)V", retorno: "V"}
	if _, err := m.stubSinCuerpo("Lcom/myapp/Salida;", met, []any{int32(42)}); err != nil {
		t.Fatalf("printInt falló: %v", err)
	}
	if len(m.capturas) != 1 || m.capturas[0].Origen != "printInt" || m.capturas[0].Texto != "42" {
		t.Fatalf("printInt capturó %+v", m.capturas)
	}
	// y lo que no es un stub se avisa, no se finge ejecutado
	otro := &metodoDalvik{nombre: "dibuja", proto: "(I)V", retorno: "V"}
	if _, err := m.stubSinCuerpo("Lcom/myapp/Salida;", otro, []any{int32(1)}); err != nil {
		t.Fatalf("dibuja falló: %v", err)
	}
	if len(m.avisos) != 1 {
		t.Errorf("el método desconocido dejó %d avisos", len(m.avisos))
	}
}

// TestElInterpreteEjecutaElTryYAtrapaLaDivisionPorCero mide el try/catch sin vistas: la primera
// llamada no lanza nada y devuelve su valor; la segunda divide por cero, que en Dalvik es una
// ArithmeticException, y el catch del mismo método la recoge y devuelve -1. Antes esta prueba medía
// la frontera —el intérprete rechazaba la tabla por su nombre—, y esa frontera ya no existe.
func TestElInterpreteEjecutaElTryYAtrapaLaDivisionPorCero(t *testing.T) {
	const conTry = `package com.myapp;
public class Riesgo {
    static int divide(int a, int b) {
        try { return a / b; } catch (ArithmeticException e) { return -1; }
    }
    public static void main(String[] args) {
        System.out.println("resultado " + divide(4, 2));
        System.out.println("fallo " + divide(4, 0));
    }
}
`
	d, err := readDex(dexDeFuentes(t, fuenteJava{nombre: "Riesgo.java", contenido: conTry}))
	if err != nil {
		t.Fatalf("el fuente no se dexea: %v", err)
	}
	res, _ := ejecutaOnCreate(d, nil, "Lcom/myapp/Riesgo;")
	if res.Error != "" {
		t.Fatalf("el try/catch no se ejecutó: %s", res.Error)
	}
	if len(res.Consola) != 2 {
		t.Fatalf("se esperaban dos líneas de consola y hay %+v", res.Consola)
	}
	if res.Consola[0].Texto != "resultado 2" {
		t.Errorf("la primera llamada imprimió %q y 4/2 es 2", res.Consola[0].Texto)
	}
	if res.Consola[1].Texto != "fallo -1" {
		t.Errorf("la división por cero imprimió %q y el catch devuelve -1", res.Consola[1].Texto)
	}
}

// TestElInterpreteResuelveSetTextConUnRecurso: `setText(R.string.saludo)` llega al stub como su id;
// la tabla del apk es la que lo convierte en el texto, igual que el layout resuelve `@string/x`.
func TestElInterpreteResuelveSetTextConUnRecurso(t *testing.T) {
	const conRecurso = `package com.hola.contador;

import android.app.*;
import android.os.*;
import android.widget.*;

public class Recurso extends Activity {
    @Override
    public void onCreate(Bundle savedInstanceState) {
        super.onCreate(savedInstanceState);
        setContentView(R.layout.main);
        TextView total = (TextView) findViewById(R.id.total);
        total.setText(R.string.saludo);
    }
}
`
	r, err := rDeTabla(tablaDelContador())
	if err != nil {
		t.Fatalf("el R.java: %v", err)
	}
	d, err := readDex(dexDeFuentes(t,
		fuenteJava{nombre: "R.java", contenido: r},
		fuenteJava{nombre: "Recurso.java", contenido: conRecurso}))
	if err != nil {
		t.Fatalf("el dex: %v", err)
	}
	arsc, err := escribeTablaRecursos(tablaDelContador())
	if err != nil {
		t.Fatalf("la tabla: %v", err)
	}
	tabla, err := leeTabla(arsc)
	if err != nil {
		t.Fatalf("la tabla no se relee: %v", err)
	}
	res, layoutID := ejecutaOnCreate(d, tabla, "Lcom/hola/contador/Recurso;")
	if res.Error != "" {
		t.Fatalf("la ejecución falló: %s", res.Error)
	}
	if layoutID != 0x7f020000 {
		t.Errorf("el layout es %#08x", layoutID)
	}
	if len(res.Capturas) != 1 || res.Capturas[0].Texto != "Hola desde un recurso" ||
		res.Capturas[0].ID != "id/total" {
		t.Fatalf("la captura es %+v y se esperaba el texto del recurso sobre id/total", res.Capturas)
	}
}

// TestElSwitchRechazaUnPayloadTruncado: la cabecera del intérprete promete rechazar por nombre, no
// paniquear. Un payload que declara más brazos de los que caben se dice con su error, y los dos
// payloads bien formados siguen saltando a donde toca.
func TestElSwitchRechazaUnPayloadTruncado(t *testing.T) {
	m := nuevaMaquina(&programaDalvik{dex: &dexFile{}, clases: map[string]*claseDalvik{}}, nil)

	// pc 0, desplazamiento 4: ident en 4, tamaño en 5, primera clave en 6-7 y un destino por brazo
	packed := []uint16{
		0x2b00, 4,
		0, 0,
		0x0100, 2, // ident en 4 y dos brazos
		1, 0, // primera clave = 1
		5, 0, // destino del brazo 0
		7, 0, // destino del brazo 1
	}
	if salto, err := m.saltoDeSwitch(packed, 0, true, int32(2)); err != nil || salto != 7 {
		t.Errorf("packed-switch con la clave 2: salto %d, err %v", salto, err)
	}
	if salto, err := m.saltoDeSwitch(packed, 0, true, int32(9)); err != nil || salto != 3 {
		t.Errorf("packed-switch con una clave que no está: salto %d, err %v", salto, err)
	}

	// sparse: ident en 2, tamaño en 3, dos claves en 4-7 y dos destinos en 8-11
	sparse := []uint16{
		0x2c00, 2,
		0x0200, 2,
		1, 0, 9, 0,
		5, 0, 7, 0,
	}
	if salto, err := m.saltoDeSwitch(sparse, 0, false, int32(9)); err != nil || salto != 7 {
		t.Errorf("sparse-switch con la clave 9: salto %d, err %v", salto, err)
	}

	// el mismo packed sin el último par de destinos: declara 2 brazos y solo caben uno
	packedCortado := packed[:len(packed)-2]
	if _, err := m.saltoDeSwitch(packedCortado, 0, true, int32(2)); err == nil {
		t.Error("se aceptó un payload de packed-switch truncado")
	} else if !strings.Contains(err.Error(), "payload de packed-switch truncado") {
		t.Errorf("el error del packed-switch truncado es %q", err)
	}
	var malo *errorDexMalformado
	if !errors.As(func() error { _, e := m.saltoDeSwitch(packedCortado, 0, true, int32(2)); return e }(), &malo) {
		t.Error("el payload truncado no se marcó como dex malformado")
	}

	sparseCortado := sparse[:len(sparse)-2]
	if _, err := m.saltoDeSwitch(sparseCortado, 0, false, int32(9)); err == nil {
		t.Error("se aceptó un payload de sparse-switch truncado")
	} else if !strings.Contains(err.Error(), "payload de sparse-switch truncado") {
		t.Errorf("el error del sparse-switch truncado es %q", err)
	}

	// un ident equivocado tampoco se ejecuta
	if _, err := m.saltoDeSwitch(packed, 0, false, int32(1)); err == nil ||
		!strings.Contains(err.Error(), "apunta al payload") {
		t.Errorf("un sparse-switch sobre un payload packed dio %v", err)
	}
	// y un desplazamiento al final del cuerpo
	if _, err := m.saltoDeSwitch(packed, 0, true, int32(1)); err != nil {
		t.Errorf("el packed-switch válido falló: %v", err)
	}
	if _, err := m.saltoDeSwitch(packed[:2], 0, true, int32(1)); err == nil {
		t.Error("se aceptó un switch cuyo payload cae fuera del cuerpo")
	}
}

// fuenteCasosSwitch es una actividad con un switch en un método propio: su dex lleva un
// packed-switch real, que es lo que se corrompe para la prueba de punta a punta.
const fuenteCasosSwitch = `package com.hola.contador;

import android.app.*;
import android.os.*;
import android.widget.*;

public class Casos extends Activity {
    int valor(int x) {
        switch (x) { case 1: return 10; case 2: return 20; case 3: return 30; default: return 0; }
    }

    @Override
    public void onCreate(Bundle savedInstanceState) {
        super.onCreate(savedInstanceState);
        setContentView(R.layout.main);
        TextView total = (TextView) findViewById(R.id.total);
        total.setText("valor " + valor(2));
    }
}
`

// rompePayloadDeSwitch devuelve una copia del dex con el tamaño del payload del packed-switch del
// método dado puesto a 100: los bytes siguen leyéndose como dex, pero el payload ya no cabe.
func rompePayloadDeSwitch(t *testing.T, dex []byte, metodo string) []byte {
	t.Helper()
	d, err := readDex(dex)
	if err != nil {
		t.Fatalf("el dex no se relee: %v", err)
	}
	datos, err := d.methodsDeCadaClase()
	if err != nil {
		t.Fatalf("el class_data: %v", err)
	}
	for _, c := range d.classes {
		cd := datos[c.name]
		for _, m := range append(append([]encodedMethod{}, cd.directs...), cd.virtuals...) {
			if m.codeOff == 0 || int(m.methodIdx) >= len(d.methods) {
				continue
			}
			if d.methods[m.methodIdx].name != metodo {
				continue
			}
			item, err := d.readCodeItem(m.codeOff)
			if err != nil {
				t.Fatalf("%s.%s: %v", c.name, metodo, err)
			}
			for pc := 0; pc+1 < len(item.insns); pc++ {
				if byte(item.insns[pc]) != 0x2b {
					continue
				}
				base := pc + int(int16(item.insns[pc+1]))
				if base < 0 || base+3 >= len(item.insns) {
					t.Fatalf("el payload del switch cae fuera del cuerpo")
				}
				pos := int(m.codeOff) + 16 + 2*(base+1)
				salida := append([]byte(nil), dex...)
				if pos+2 > len(salida) {
					t.Fatalf("el tamaño del payload queda fuera del fichero")
				}
				salida[pos] = 100
				salida[pos+1] = 0
				return salida
			}
			t.Fatalf("%s no tiene packed-switch (0x2b) en el método %s", c.name, metodo)
		}
	}
	t.Fatalf("no se encontró el método %s con cuerpo", metodo)
	return nil
}

// TestElPreviewRechazaUnSwitchDePayloadRoto es la prueba de punta a punta: el opcode real 0x2b con
// el payload mal alineado hace que `preview` devuelva error controlado, con el mensaje del payload y
// sin panic. El mismo apk sin corromper captura su texto, para que se vea que lo que rompe es el
// payload y no otra cosa.
func TestElPreviewRechazaUnSwitchDePayloadRoto(t *testing.T) {
	fuentes := append(fuentesDelContador(t), fuenteJava{nombre: "Casos.java", contenido: fuenteCasosSwitch})
	dex := dexDeFuentes(t, fuentes...)
	// la lanzadora es Casos: es donde vive el switch, y así lo recorre también el comando entero
	manifiesto, err := escribeAXML(manifiestoConActividad(".Casos"))
	if err != nil {
		t.Fatalf("el manifiesto: %v", err)
	}
	layout, err := escribeAXML(layoutDelContador())
	if err != nil {
		t.Fatalf("el layout: %v", err)
	}
	arsc, err := escribeTablaRecursos(tablaDelContador())
	if err != nil {
		t.Fatalf("la tabla: %v", err)
	}
	apkCon := func(clases []byte) []byte {
		return zipDeEntradas(t, map[string][]byte{
			"AndroidManifest.xml": manifiesto,
			"resources.arsc":      arsc,
			"res/layout/main.xml": layout,
			"classes.dex":         clases,
		})
	}

	d, err := readDex(rompePayloadDeSwitch(t, dex, "valor"))
	if err != nil {
		t.Fatalf("el dex parcheado no se relee: %v", err)
	}
	tabla, err := leeTabla(arsc)
	if err != nil {
		t.Fatalf("la tabla no se relee: %v", err)
	}
	// primero el bueno: Casos escribe «valor 20»
	dbuena, err := readDex(dex)
	if err != nil {
		t.Fatal(err)
	}
	res, _ := ejecutaOnCreate(dbuena, tabla, "Lcom/hola/contador/Casos;")
	if res.Error != "" || len(res.Capturas) != 1 || res.Capturas[0].Texto != "valor 20" {
		t.Fatalf("el dex sin corromper no capturó «valor 20»: %+v (%s)", res.Capturas, res.Error)
	}
	// y ahora el roto: error controlado, del payload y marcado como malformado
	res, _ = ejecutaOnCreate(d, tabla, "Lcom/hola/contador/Casos;")
	if res.Error == "" {
		t.Fatal("el payload truncado se ejecutó sin error")
	}
	if !strings.Contains(res.Error, "payload de packed-switch truncado") {
		t.Errorf("el error es %q y se esperaba el del payload", res.Error)
	}
	if !res.malformado {
		t.Error("el fallo del payload no se marcó como dex malformado")
	}
	if len(res.Capturas) != 0 {
		t.Errorf("se capturó texto de una ejecución que se detuvo: %+v", res.Capturas)
	}

	// el mismo apk sin corromper: el comando captura «valor 20» en el TextView
	bueno, err := modeloVistaDeAPK(apkCon(dex), "")
	if err != nil {
		t.Fatalf("el apk sin corromper se rechazó: %v", err)
	}
	if bueno.Ejecucion == nil || bueno.Ejecucion.Error != "" || len(bueno.Ejecucion.Capturas) != 1 {
		t.Fatalf("el apk sin corromper no capturó nada: %+v", bueno.Ejecucion)
	}
	if got := bueno.Raiz.Hijos[0].TextoDinamico; got != "valor 20" {
		t.Errorf("el texto dinámico del apk bueno es %q", got)
	}

	// el comando entero, con el dex roto metido en un apk, tiene que rechazarlo
	apk := apkCon(rompePayloadDeSwitch(t, dex, "valor"))
	if destino := os.Getenv("APKC_FIXTURE_MALO"); destino != "" {
		// la prueba del código de salida se hace desde la shell; sin la variable no se escribe nada
		if err := os.WriteFile(destino, apk, 0644); err != nil {
			t.Fatalf("no se pudo escribir el apk de la sonda: %v", err)
		}
	}
	if _, err := modeloVistaDeAPK(apk, ""); err == nil {
		t.Fatal("modeloVistaDeAPK aceptó un dex con el payload del switch truncado")
	} else if !strings.Contains(err.Error(), "el classes.dex no es ejecutable") ||
		!strings.Contains(err.Error(), "payload de packed-switch truncado") {
		t.Errorf("el rechazo del comando dice %q", err)
	}
	// y sin ejecutar, el layout del mismo apk sigue leyéndose: la bandera de escape no interpreta
	if _, err := modeloVistaDeAPKCon(apk, "", false); err != nil {
		t.Errorf("con --sin-ejecutar el apk se rechazó: %v", err)
	}
}

// fuenteClickDeclarativo es el patrón de los contadores de tutorial: el clic se declara en el XML
// (`android:onClick="sumar"`) y la actividad solo tiene el método. Es el caso que el emulador no
// enlazaba: `onCreate` no llama a `setOnClickListener`, así que `oyentes` salía vacío y la pestaña
// decía «Esta ejecución no registró ningún OnClickListener sobre una vista con id».
const fuenteClickDeclarativo = `package com.hola.contador;

import android.app.*;
import android.os.*;
import android.view.*;
import android.widget.*;

public class MainActivity extends Activity {
    int pulsos = 0;
    TextView total;

    @Override
    public void onCreate(Bundle savedInstanceState) {
        super.onCreate(savedInstanceState);
        setContentView(R.layout.main);
        total = (TextView) findViewById(R.id.total);
    }

    public void sumar(View v) {
        pulsos = pulsos + 1;
        total.setText("Pulsos: " + pulsos);
    }
}
`

// layoutConOnClickDeclarativo es el layout del Contador con el clic en el botón, como lo escribe
// alguien que sigue un tutorial: sin `setOnClickListener` en el fuente.
func layoutConOnClickDeclarativo() documentoAXML {
	layout := layoutDelContador()
	layout.raiz.hijos[1].attrs = append(layout.raiz.hijos[1].attrs, atributoEscribir{
		ns: "android", nombre: "onClick", id: 0x0101026f, tipo: tipoCadena, texto: "sumar",
	})
	return layout
}

// TestElPreviewEnlazaElOnClickDeclarativoDelLayout mide el caso del usuario: un apk cuyo botón
// declara `android:onClick` publica el oyente real con su id, marca el nodo y el clic ejecuta el
// método de la actividad, sin que el fuente llame a `setOnClickListener`.
func TestElPreviewEnlazaElOnClickDeclarativoDelLayout(t *testing.T) {
	manifiesto, err := escribeAXML(manifiestoConActividad(".Casos"))
	if err != nil {
		t.Fatalf("el manifiesto: %v", err)
	}
	layout, err := escribeAXML(layoutConOnClickDeclarativo())
	if err != nil {
		t.Fatalf("el layout: %v", err)
	}
	arsc, err := escribeTablaRecursos(tablaDelContador())
	if err != nil {
		t.Fatalf("la tabla: %v", err)
	}
	apk := zipDeEntradas(t, map[string][]byte{
		"AndroidManifest.xml": manifiesto,
		"resources.arsc":      arsc,
		"res/layout/main.xml": layout,
		"classes.dex": dexDeFuentes(t,
			fuenteJava{nombre: "R.java", contenido: rContador(t)},
			fuenteJava{nombre: "MainActivity.java", contenido: fuenteClickDeclarativo}),
	})
	if destino := os.Getenv("APKC_FIXTURE_DECL"); destino != "" {
		// la sonda del §203: deja el apk en disco para medirlo con el comando de verdad
		if err := os.WriteFile(destino, apk, 0644); err != nil {
			t.Fatalf("no se pudo escribir el apk de la sonda: %v", err)
		}
	}

	reposo, err := modeloVistaDeAPKConPulsos(apk, "", true, nil)
	if err != nil {
		t.Fatalf("el apk con android:onClick no se lee: %v", err)
	}
	if reposo.Ejecucion == nil || len(reposo.Ejecucion.Oyentes) != 1 ||
		reposo.Ejecucion.Oyentes[0].ID != "id/pulsar" ||
		reposo.Ejecucion.Oyentes[0].IDRef != "0x7f010000" {
		t.Fatalf("los oyentes declarativos son %+v y se esperaba id/pulsar", reposo.Ejecucion.Oyentes)
	}
	if len(reposo.Ejecucion.OyentesEvento) != 1 {
		t.Fatalf("la inspección de evento no publica el callback XML efectivo: %+v", reposo.Ejecucion.OyentesEvento)
	}
	callback := reposo.Ejecucion.OyentesEvento[0]
	if callback.ID != "id/pulsar" || callback.Evento != "click" || callback.Origen != "android:onClick" ||
		callback.Metodo != "sumar" || callback.Proto != "(Landroid/view/View;)V" ||
		callback.Clase != "Lcom/hola/contador/MainActivity;" || callback.ClaseOyente != callback.Clase ||
		callback.Archivo != "MainActivity.java" || callback.Linea < 1 {
		t.Errorf("la inspección perdió identidad DEX o ubicación XML: %+v", callback)
	}
	if len(reposo.Ejecucion.Avisos) != 0 {
		t.Errorf("el enlace dejó avisos: %v", reposo.Ejecucion.Avisos)
	}
	var boton *nodoVista
	for _, h := range reposo.Raiz.Hijos {
		if h.ID == "id/pulsar" {
			boton = h
		}
	}
	if boton == nil || !boton.Oyente {
		t.Fatalf("el botón con android:onClick no quedó marcado como oyente: %+v", boton)
	}
	if got := reposo.Raiz.Hijos[0].TextoDinamico; got != "" {
		t.Errorf("en reposo el texto dinámico es %q", got)
	}

	uno, err := modeloVistaDeAPKConPulsos(apk, "", true, []string{"id/pulsar"})
	if err != nil {
		t.Fatalf("el clic en el oyente declarativo falló: %v", err)
	}
	if got := uno.Raiz.Hijos[0].TextoDinamico; got != "Pulsos: 1" {
		t.Errorf("tras el clic el texto es %q y se esperaba «Pulsos: 1»", got)
	}
	if uno.Ejecucion.Interacciones != 1 {
		t.Errorf("las interacciones son %d", uno.Ejecucion.Interacciones)
	}

	// y por el idRef del nodo, que es lo que manda la pestaña al pulsar en el canvas
	dos, err := modeloVistaDeAPKConPulsos(apk, "", true, []string{"0x7f010000", "0x7f010000"})
	if err != nil {
		t.Fatalf("los clics por idRef fallaron: %v", err)
	}
	if got := dos.Raiz.Hijos[0].TextoDinamico; got != "Pulsos: 2" {
		t.Errorf("tras dos clics el texto es %q y se esperaba «Pulsos: 2»", got)
	}

	// un método que no existe no inventa un oyente: queda el aviso y el clic no se puede entregar
	roto := layoutDelContador()
	roto.raiz.hijos[1].attrs = append(roto.raiz.hijos[1].attrs, atributoEscribir{
		ns: "android", nombre: "onClick", id: 0x0101026f, tipo: tipoCadena, texto: "noExiste",
	})
	layoutRoto, err := escribeAXML(roto)
	if err != nil {
		t.Fatalf("el layout roto: %v", err)
	}
	apkRoto := zipDeEntradas(t, map[string][]byte{
		"AndroidManifest.xml": manifiesto,
		"resources.arsc":      arsc,
		"res/layout/main.xml": layoutRoto,
		"classes.dex": dexDeFuentes(t,
			fuenteJava{nombre: "R.java", contenido: rContador(t)},
			fuenteJava{nombre: "MainActivity.java", contenido: fuenteClickDeclarativo}),
	})
	sinOyente, err := modeloVistaDeAPKConPulsos(apkRoto, "", true, nil)
	if err != nil {
		t.Fatalf("el apk con el método que no existe no se lee: %v", err)
	}
	if len(sinOyente.Ejecucion.Oyentes) != 0 {
		t.Errorf("se publicó un oyente para un método que no existe: %+v", sinOyente.Ejecucion.Oyentes)
	}
	if !strings.Contains(strings.Join(sinOyente.Ejecucion.Avisos, "\n"), "noExiste") {
		t.Errorf("el aviso no nombra el método que falta: %v", sinOyente.Ejecucion.Avisos)
	}
}

// fuenteGetTextDelUsuario es el onClick que falló en el aparato del usuario, con el paquete del
// fixture: la cadena que la vista ya tenía («Pulsos: 0») se concatena con el contador, y el texto se
// lee con `getText().toString()`, no con un campo. Antes de este arreglo, `getText` no era stub y el
// onClick se paraba en «se llamó a java.lang.CharSequence.toString sobre un objeto nulo».
const fuenteGetTextDelUsuario = `package com.hola.contador;

import android.app.*;
import android.os.*;
import android.view.*;
import android.widget.*;

public class MainActivity extends Activity {
    int pulsos = 0;
    TextView total;

    @Override
    public void onCreate(Bundle savedInstanceState) {
        super.onCreate(savedInstanceState);
        setContentView(R.layout.main);
        total = (TextView) findViewById(R.id.total);
        findViewById(R.id.pulsar).setOnClickListener(new View.OnClickListener() {
            public void onClick(View v) {
                pulsos = pulsos + 1;
                total.setText(total.getText().toString() + ", " + pulsos);
                System.out.println("Hice click");
            }
        });
    }
}
`

// textosDeLasCapturas devuelve solo lo que escribió la app sobre una vista, en orden.
func textosDeLasCapturas(ejecucion *resultadoEjecucion) []string {
	if ejecucion == nil {
		return nil
	}
	textos := []string{}
	for _, c := range ejecucion.Capturas {
		if c.Origen == "TextView.setText" || c.Origen == "TextView.append" {
			textos = append(textos, c.Texto)
		}
	}
	return textos
}

// TestElInterpreteGetTextDevuelveElTextoActual es el fallo medido sobre el fuente del usuario:
// `total.getText().toString()` tiene que devolver el texto que la vista ya trae del layout
// («Pulsos: 0») y no "", y la segunda pulsación tiene que acumular sobre lo que dejó la primera. El
// clic no deja avisos y su `System.out.println` sigue llegando a la consola.
func TestElInterpreteGetTextDevuelveElTextoActual(t *testing.T) {
	apk := apkDelContador(t,
		fuenteJava{nombre: "R.java", contenido: rContador(t)},
		fuenteJava{nombre: "MainActivity.java", contenido: fuenteGetTextDelUsuario})

	uno, err := modeloVistaDeAPKConPulsos(apk, "", true, []string{"id/pulsar"})
	if err != nil {
		t.Fatalf("el clic en id/pulsar falló: %v", err)
	}
	if avisos := uno.Ejecucion.Avisos; len(avisos) != 0 {
		t.Fatalf("un clic con el fuente del usuario deja avisos: %v", avisos)
	}
	if got := textosDeLasCapturas(uno.Ejecucion); len(got) != 1 || got[0] != "Pulsos: 0, 1" {
		t.Fatalf("las escrituras del primer clic son %v y se esperaba «Pulsos: 0, 1»", got)
	}
	if len(uno.Ejecucion.Capturas) == 0 || uno.Ejecucion.Capturas[0].ID != "id/total" {
		t.Errorf("la captura no es de id/total: %+v", uno.Ejecucion.Capturas)
	}
	if len(uno.Ejecucion.Consola) != 1 || uno.Ejecucion.Consola[0].Texto != "Hice click" {
		t.Errorf("la consola del clic es %+v y se esperaba «Hice click»", uno.Ejecucion.Consola)
	}
	if uno.Raiz == nil || len(uno.Raiz.Hijos) == 0 || uno.Raiz.Hijos[0].TextoDinamico != "Pulsos: 0, 1" {
		t.Errorf("el nodo de id/total no enseña el texto nuevo: %+v", uno.Raiz)
	}

	// el segundo clic parte de lo que dejó el primero: el estado de la vista es el real, no el del
	// layout
	dos, err := modeloVistaDeAPKConPulsos(apk, "", true, []string{"id/pulsar", "id/pulsar"})
	if err != nil {
		t.Fatalf("los dos clics fallaron: %v", err)
	}
	if got := textosDeLasCapturas(dos.Ejecucion); len(got) != 2 || got[1] != "Pulsos: 0, 1, 2" {
		t.Fatalf("las escrituras de dos clics son %v y se esperaba la segunda «Pulsos: 0, 1, 2»", got)
	}
	if len(dos.Ejecucion.Consola) != 2 || dos.Ejecucion.Consola[1].Texto != "Hice click" {
		t.Errorf("la consola de dos clics es %+v", dos.Ejecucion.Consola)
	}
}

// maquinaDelContador arma una máquina con la tabla del Contador y una actividad, que es lo que
// necesitan los stubs que resuelven ids o se reconocen por el receptor. No hace falta dex: los
// stubs no lo miran.
func maquinaDelContador(t *testing.T) *maquinaDalvik {
	t.Helper()
	arsc, err := escribeTablaRecursos(tablaDelContador())
	if err != nil {
		t.Fatalf("la tabla: %v", err)
	}
	tabla, err := leeTabla(arsc)
	if err != nil {
		t.Fatalf("la tabla no se relee: %v", err)
	}
	m := nuevaMaquina(&programaDalvik{dex: &dexFile{}, clases: map[string]*claseDalvik{}}, tabla)
	m.actividad = &objetoDalvik{clase: "Lcom/hola/contador/MainActivity;", campos: map[string]any{}}
	return m
}

// TestLosStubsDelInventarioDevuelvenElEstadoDeLaVista es la tabla de lo que el inventario del
// intérprete dice que una app de contador usa: cada entrada es la llamada que emite el dex y lo que
// tiene que devolver. Ninguna deja aviso: o se atiende con el estado real (el texto de la vista, su
// id, su etiqueta), o está mal y el test lo dice.
func TestLosStubsDelInventarioDevuelvenElEstadoDeLaVista(t *testing.T) {
	m := maquinaDelContador(t)
	vista := m.vista(0x7f010001)
	vista.clase = "Landroid/widget/TextView;"
	vista.texto = "Pulsos: 3"

	vistaCandidatos := []string{"Landroid/widget/TextView;", "Landroid/view/View;"}
	cadenaCandidatos := []string{"Ljava/lang/String;", "Ljava/lang/CharSequence;"}
	llama := func(candidatos []string, nombre, proto string, vals []any, receptor any) any {
		t.Helper()
		v, ok, err := m.intentaStub(candidatos, nombre, proto, vals, receptor)
		if err != nil {
			t.Fatalf("%s: %v", nombre, err)
		}
		if !ok {
			t.Fatalf("%s no lo atiende ningún stub", nombre)
		}
		return v
	}

	texto := llama(vistaCandidatos, "getText", "()Ljava/lang/CharSequence;", nil, vista)
	devuelto, ok := texto.(*objetoDalvik)
	if !ok || devuelto == vista {
		t.Fatalf("getText devolvió %#v y tenía que ser un objeto aparte de la vista", texto)
	}
	if devuelto.clase != "Ljava/lang/String;" || devuelto.texto != "Pulsos: 3" {
		t.Errorf("getText devolvió %q de clase %q", devuelto.texto, devuelto.clase)
	}

	if got := llama(cadenaCandidatos, "toString", "()Ljava/lang/String;", nil, devuelto); got != "Pulsos: 3" {
		t.Errorf("toString del getText es %v", got)
	}
	// una cadena vacía se lee como "", no como el nombre de su clase
	vacia := &objetoDalvik{clase: "Ljava/lang/String;", campos: map[string]any{}}
	if got := llama(cadenaCandidatos, "toString", "()Ljava/lang/String;", nil, vacia); got != "" {
		t.Errorf("toString de una cadena vacía es %q", got)
	}
	if got := llama(cadenaCandidatos, "length", "()I", nil, devuelto); got != int32(9) {
		t.Errorf("length de «Pulsos: 3» es %v", got)
	}
	// length cuenta unidades de 16 bits: «á» es una, no dos bytes
	acentuada := &objetoDalvik{clase: "Ljava/lang/String;", campos: map[string]any{}, texto: "á"}
	if got := llama(cadenaCandidatos, "length", "()I", nil, acentuada); got != int32(1) {
		t.Errorf("length de «á» es %v y tiene que ser 1", got)
	}
	if got := llama(cadenaCandidatos, "charAt", "(I)C", []any{int32(0)}, devuelto); got != int32('P') {
		t.Errorf("charAt(0) es %v", got)
	}
	if _, ok, err := m.intentaStub(cadenaCandidatos, "charAt", "(I)C", []any{int32(99)}, devuelto); err == nil || !ok {
		t.Errorf("charAt fuera de la cadena no dio error: ok=%v err=%v", ok, err)
	}
	if got := llama(cadenaCandidatos, "isEmpty", "()Z", nil, vacia); got != boolAInt(true) {
		t.Errorf("isEmpty de \"\" es %v", got)
	}
	if got := llama(cadenaCandidatos, "isEmpty", "()Z", nil, devuelto); got != boolAInt(false) {
		t.Errorf("isEmpty de «Pulsos: 3» es %v", got)
	}
	if got := llama(cadenaCandidatos, "equals", "(Ljava/lang/Object;)Z", []any{"Pulsos: 3"}, devuelto); got != boolAInt(true) {
		t.Errorf("equals con el mismo texto es %v", got)
	}
	if got := llama(cadenaCandidatos, "equals", "(Ljava/lang/Object;)Z", []any{"otra"}, devuelto); got != boolAInt(false) {
		t.Errorf("equals con otro texto es %v", got)
	}
	if got := llama(cadenaCandidatos, "equals", "(Ljava/lang/Object;)Z", []any{nil}, devuelto); got != boolAInt(false) {
		t.Errorf("equals con null es %v", got)
	}

	// getString resuelve el id del recurso contra la tabla, como setText
	idSaludo, ok := m.tabla.idDeNombre("string", "saludo")
	if !ok {
		t.Fatal("la tabla del Contador no tiene string/saludo")
	}
	saludo := llama([]string{"Lcom/hola/contador/MainActivity;"}, "getString", "(I)Ljava/lang/String;",
		[]any{int32(idSaludo)}, m.actividad)
	if obj, ok := saludo.(*objetoDalvik); !ok || obj.texto != "Hola desde un recurso" {
		t.Errorf("getString devolvió %#v", saludo)
	}

	if got := llama(vistaCandidatos, "getId", "()I", nil, vista); got != int32(0x7f010001) {
		t.Errorf("getId es %v y la vista se creó con 0x7f010001", got)
	}
	if got := llama(vistaCandidatos, "getTag", "()Ljava/lang/Object;", nil, vista); got != nil {
		t.Errorf("getTag sin etiqueta es %v y el framework devuelve null", got)
	}
	llama(vistaCandidatos, "setTag", "(Ljava/lang/Object;)V", []any{"marca"}, vista)
	if got := llama(vistaCandidatos, "getTag", "()Ljava/lang/Object;", nil, vista); got != "marca" {
		t.Errorf("getTag después de setTag es %v", got)
	}

	// TextView.append suma al texto de la vista y se captura como una escritura más
	llama(vistaCandidatos, "append", "(Ljava/lang/CharSequence;)V", []any{"!"}, vista)
	if vista.texto != "Pulsos: 3!" {
		t.Errorf("después de append el texto de la vista es %q", vista.texto)
	}
	if n := len(m.capturas); n == 0 || m.capturas[n-1].Origen != "TextView.append" ||
		m.capturas[n-1].Texto != "Pulsos: 3!" {
		t.Errorf("append no dejó su captura: %+v", m.capturas)
	}

	// el StringBuilder sigue siendo el de javac: append devuelve el mismo objeto para encadenar
	sb := &objetoDalvik{clase: "Ljava/lang/StringBuilder;", campos: map[string]any{}}
	if got := llama([]string{"Ljava/lang/StringBuilder;"}, "append", "(Ljava/lang/String;)Ljava/lang/StringBuilder;",
		[]any{"a"}, sb); got != sb {
		t.Errorf("append de StringBuilder no devuelve el mismo objeto: %#v", got)
	}
	llama([]string{"Ljava/lang/StringBuilder;"}, "append", "(I)Ljava/lang/StringBuilder;",
		[]any{int32(2)}, sb)
	if got := llama([]string{"Ljava/lang/StringBuilder;"}, "toString", "()Ljava/lang/String;", nil, sb); got != "a2" {
		t.Errorf("toString del StringBuilder es %v", got)
	}

	if len(m.avisos) != 0 {
		t.Errorf("la tabla de stubs deja avisos: %v", m.avisos)
	}

	// una cadena vacía se imprime vacía también al concatenar: el nombre de la clase no es su texto
	if got := textoDe(&objetoDalvik{clase: "Ljava/lang/String;", campos: map[string]any{}}); got != "" {
		t.Errorf("textoDe de una cadena vacía es %q", got)
	}
}

// TestLaSiembraDelLayoutNoPisaLoQueLaAppEscribio: el `android:text` del layout se copia a las vistas
// que ya existían, pero no a la que la app ya escribió, aunque lo escrito sea vacío.
func TestLaSiembraDelLayoutNoPisaLoQueLaAppEscribio(t *testing.T) {
	m := maquinaDelContador(t)
	escrita := m.vista(0x7f010001)
	m.captura("TextView.setText", escrita, "")
	m.siembraTextosDelLayout(map[uint32]string{0x7f010001: "Pulsos: 0", 0x7f010002: "Del layout"})
	if escrita.texto != "" {
		t.Errorf("la siembra pisó un setText(\"\") de la app: queda %q", escrita.texto)
	}
	if otra := m.vista(0x7f010002); otra.texto != "Del layout" {
		t.Errorf("la vista creada después de la siembra arranca en %q", otra.texto)
	}
}

// TestElInterpreteRechazaPorNombreLoQueNoEmula fija la otra mitad: lo que no tiene una aproximación
// honesta (formato de cadenas, Html, el resto de la reflexión) no se stubbea a medias. El aviso lo
// nombra y el test comprueba que el nombre y el motivo están. `getEditableText` ya no está aquí: se
// emula como texto plano desde E5, porque es lo único que una app lee de un Editable. `forName`
// tampoco: ahora se resuelve contra la tabla de tipos del dex o lanza ClassNotFoundException, y
// tiene sus propias pruebas en previewstubsframework_test.go.
func TestElInterpreteRechazaPorNombreLoQueNoEmula(t *testing.T) {
	m := maquinaDelContador(t)
	casos := []struct {
		nombre     string
		proto      string
		vals       []any
		candidatos []string
		receptor   any
		espera     string
	}{
		{"getString", "(I[Ljava/lang/Object;)Ljava/lang/String;", []any{int32(0x7f030000), nil},
			[]string{"Lcom/hola/contador/MainActivity;"}, m.actividad, "formato de cadenas"},
		{"fromHtml", "(Ljava/lang/String;)Landroid/text/Spanned;", []any{"<b>x</b>"},
			[]string{"Landroid/text/Html;"}, nil, "Html"},
	}
	for _, c := range casos {
		t.Run(c.nombre, func(t *testing.T) {
			m.avisos = nil
			m.vistos = map[string]bool{}
			m.diagnosticos = nil
			m.diagnosticosClave = map[claveDiagnosticoEjecucion]bool{}
			m.metodoActual = "com.hola.contador.MainActivity.onCreate()V"
			_, ok, err := m.intentaStub(c.candidatos, c.nombre, c.proto, c.vals, c.receptor)
			if err != nil || !ok {
				t.Fatalf("%s se rechaza con aviso, no con error: ok=%v err=%v", c.nombre, ok, err)
			}
			if len(m.avisos) != 1 || !strings.Contains(m.avisos[0], c.nombre) ||
				!strings.Contains(m.avisos[0], c.espera) {
				t.Errorf("el aviso de %s es %v y tenía que nombrarlo con %q", c.nombre, m.avisos, c.espera)
			}
			if len(m.diagnosticos) != 1 || m.diagnosticos[0].Categoria != "api-rechazada" ||
				m.diagnosticos[0].Codigo != "fuera-del-subconjunto" ||
				m.diagnosticos[0].Metodo != m.metodoActual ||
				!strings.Contains(m.diagnosticos[0].Origen, c.nombre+c.proto) ||
				m.diagnosticos[0].Mensaje != m.avisos[0] {
				t.Errorf("el rechazo perdió categoría, API o caller: aviso=%v diagnósticos=%+v",
					m.avisos, m.diagnosticos)
			}
		})
	}
}

// fuenteClickDeLosDos declara el clic en los dos sitios que admite Android: el `android:onClick`
// del layout y un `setOnClickListener` en `onCreate`. En el aparato gana el programático, porque el
// inflado enlaza el del XML antes y el de `onCreate` lo sustituye; el preview hacía lo contrario y
// ejecutaba el método del XML.
const fuenteClickDeLosDos = `package com.hola.contador;

import android.app.*;
import android.os.*;
import android.view.*;
import android.widget.*;

public class MainActivity extends Activity {
    TextView total;

    public void onCreate(Bundle savedInstanceState) {
        super.onCreate(savedInstanceState);
        setContentView(R.layout.main);
        total = (TextView) findViewById(R.id.total);
        findViewById(R.id.pulsar).setOnClickListener(new View.OnClickListener() {
            public void onClick(View v) {
                total.setText("Primero");
            }
        });
        findViewById(R.id.pulsar).setOnClickListener(new View.OnClickListener() {
            public void onClick(View v) {
                total.setText("Programatico");
            }
        });
    }

    public void sumar(View v) {
        total.setText("Declarativo");
    }
}
`

// TestElPreviewOnClickProgramaticoGanaAlDelLayout fija la precedencia de Android: con el mismo
// botón declarado en el XML (`android:onClick="sumar"`, método que existe) y un
// `setOnClickListener` en `onCreate`, el clic corre el programático y el oyente publicado es uno
// solo. Antes, el oyente declarativo se enlazaba después y ganaba por ser el último.
func TestElPreviewOnClickProgramaticoGanaAlDelLayout(t *testing.T) {
	manifiesto, err := escribeAXML(manifiestoConActividad(".Casos"))
	if err != nil {
		t.Fatalf("el manifiesto: %v", err)
	}
	layout, err := escribeAXML(layoutConOnClickDeclarativo())
	if err != nil {
		t.Fatalf("el layout: %v", err)
	}
	arsc, err := escribeTablaRecursos(tablaDelContador())
	if err != nil {
		t.Fatalf("la tabla: %v", err)
	}
	apk := zipDeEntradas(t, map[string][]byte{
		"AndroidManifest.xml": manifiesto,
		"resources.arsc":      arsc,
		"res/layout/main.xml": layout,
		"classes.dex": dexDeFuentes(t,
			fuenteJava{nombre: "R.java", contenido: rContador(t)},
			fuenteJava{nombre: "MainActivity.java", contenido: fuenteClickDeLosDos}),
	})

	reposo, err := modeloVistaDeAPKConPulsos(apk, "", true, nil)
	if err != nil {
		t.Fatalf("el apk con los dos oyentes no se lee: %v", err)
	}
	if len(reposo.Ejecucion.Oyentes) != 1 || reposo.Ejecucion.Oyentes[0].ID != "id/pulsar" {
		t.Fatalf("los oyentes publicados son %+v y se esperaba solo id/pulsar", reposo.Ejecucion.Oyentes)
	}
	if len(reposo.Ejecucion.OyentesEvento) != 1 {
		t.Fatalf("la inspección no dejó solo el callback programático: %+v", reposo.Ejecucion.OyentesEvento)
	}
	callback := reposo.Ejecucion.OyentesEvento[0]
	if callback.Origen != "setOnClickListener" || callback.Metodo != "onClick" ||
		callback.Proto != "(Landroid/view/View;)V" || !strings.Contains(callback.Clase, "MainActivity$") ||
		callback.ClaseOyente != callback.Clase ||
		callback.Archivo != "MainActivity.java" || callback.Linea < 1 {
		t.Errorf("la inspección del callback programático es incompleta: %+v", callback)
	}
	if avisos := reposo.Ejecucion.Avisos; len(avisos) != 0 {
		t.Errorf("la precedencia dejó avisos: %v", avisos)
	}

	uno, err := modeloVistaDeAPKConPulsos(apk, "", true, []string{"id/pulsar"})
	if err != nil {
		t.Fatalf("el clic falló: %v", err)
	}
	if got := uno.Raiz.Hijos[0].TextoDinamico; got != "Programatico" {
		t.Errorf("el clic corrió %q y tenía que correr el setOnClickListener del onCreate", got)
	}
	if uno.Ejecucion.Interacciones != 1 {
		t.Errorf("las interacciones son %d y se entregó un solo clic", uno.Ejecucion.Interacciones)
	}
}

func TestSetOnClickListenerNullQuitaElDeclarativoYNoSeInvoca(t *testing.T) {
	const fuente = `package com.hola.contador;
import android.app.*;
import android.os.*;
import android.view.*;
import android.widget.*;
public class MainActivity extends Activity {
    TextView total;
    public void onCreate(Bundle state) {
        super.onCreate(state);
        setContentView(R.layout.main);
        total = (TextView) findViewById(R.id.total);
        findViewById(R.id.pulsar).setOnClickListener(null);
    }
    public void sumar(View view) { total.setText("NO DEBE CORRER"); }
}
`
	manifiesto, err := escribeAXML(manifiestoConActividad(".MainActivity"))
	if err != nil {
		t.Fatal(err)
	}
	layout, err := escribeAXML(layoutConOnClickDeclarativo())
	if err != nil {
		t.Fatal(err)
	}
	arsc, err := escribeTablaRecursos(tablaDelContador())
	if err != nil {
		t.Fatal(err)
	}
	apk := zipDeEntradas(t, map[string][]byte{
		"AndroidManifest.xml": manifiesto,
		"resources.arsc":      arsc,
		"res/layout/main.xml": layout,
		"classes.dex": dexDeFuentes(t,
			fuenteJava{nombre: "R.java", contenido: rContador(t)},
			fuenteJava{nombre: "MainActivity.java", contenido: fuente}),
	})
	modelo, err := modeloVistaDeAPKConPulsos(apk, "", true, nil)
	if err != nil {
		t.Fatalf("el APK con listener null no se ejecuta: %v", err)
	}
	if modelo.Ejecucion == nil || len(modelo.Ejecucion.Oyentes) != 0 || len(modelo.Ejecucion.OyentesEvento) != 0 ||
		modelo.Ejecucion.GeneracionOyentes == 0 {
		t.Fatalf("el listener null dejó un callback efectivo: %+v", modelo.Ejecucion)
	}
	if got := modelo.Raiz.Hijos[0].TextoDinamico; got != "" {
		t.Errorf("la declaración XML resurgió después de setOnClickListener(null): %q", got)
	}
	if strings.Contains(strings.Join(modelo.Ejecucion.Avisos, "\n"), "no es un objeto del dex") {
		t.Errorf("se intentó invocar un listener null: %v", modelo.Ejecucion.Avisos)
	}
}

// TestElPreviewNoTieneTopeDeClics fija que el emulador se porte como un dispositivo: no hay un
// número máximo de pulsaciones. Con 100 clics se entregan los 100, el texto llega a «Pulsos: 100»
// y no se avisa de ningún recorte.
func TestElPreviewNoTieneTopeDeClics(t *testing.T) {
	apk := apkDelContador(t, fuentesDelContador(t)...)
	pedidos := make([]string, 100)
	for i := range pedidos {
		pedidos[i] = "id/pulsar"
	}
	m, err := modeloVistaDeAPKConPulsos(apk, "", true, pedidos)
	if err != nil {
		t.Fatalf("los %d clics devolvieron error: %v", len(pedidos), err)
	}
	if len(m.Ejecucion.Pulsaciones) != len(pedidos) {
		t.Errorf("se entregaron %d clics de %d", len(m.Ejecucion.Pulsaciones), len(pedidos))
	}
	if m.Ejecucion.Interacciones != len(pedidos) {
		t.Errorf("las interacciones son %d y debían ser %d", m.Ejecucion.Interacciones, len(pedidos))
	}
	if avisos := strings.Join(m.Ejecucion.Avisos, "\n"); strings.Contains(avisos, "tope") {
		t.Errorf("no debería haber aviso de tope: %v", m.Ejecucion.Avisos)
	}
	if got := m.Raiz.Hijos[0].TextoDinamico; got != "Pulsos: 100" {
		t.Errorf("tras 100 clics el texto es %q", got)
	}
}

// moniValorB64 es el fixture del §358: el `.class` de `MoniValor` que sale de javac, medido en
// `$HOME/.cache/apkc-web/moni-valor-fixture/moni.b64` (sha256 del class
// 2d2b95da8d59944bdd635af4231f017dfbbb06097561661f5e8756ad68c269c5). Viaja como texto, no como
// binario (regla 2). Los tres métodos son `synchronized`, así que el dex trae `monitor-enter` y
// `monitor-exit`; el oráculo ART (`app_process64` sobre Android 14) da los mismos tres resultados.
const moniValorB64 = "yv66vgAAADQAHgoAAgADBwAEDAAFAAYBABBqYXZhL2xhbmcvT2JqZWN0AQAGPGluaXQ+AQADKClWCAAIAQABeAoACgALBwAMDAANAA4BABFqYXZhL2xhbmcvSW50ZWdlcgEACHBhcnNlSW50AQAVKExqYXZhL2xhbmcvU3RyaW5nOylJBwAQAQAfamF2YS9sYW5nL051bWJlckZvcm1hdEV4Y2VwdGlvbgcAEgEACU1vbmlWYWxvcgEABENvZGUBAA9MaW5lTnVtYmVyVGFibGUBAAxzaW5jRGV2dWVsdmUBABUoTGphdmEvbGFuZy9PYmplY3Q7KUkBAA1TdGFja01hcFRhYmxlBwAZAQATamF2YS9sYW5nL1Rocm93YWJsZQEACXNpbmNMYW56YQEADnNpbmNSZWVudnVlbHZlAQAKU291cmNlRmlsZQEADk1vbmlWYWxvci5qYXZhACEAEQACAAAAAAAEAAEABQAGAAEAEwAAAB0AAQABAAAABSq3AAGxAAAAAQAUAAAABgABAAAAAQAIABUAFgABABMAAABOAAIAAwAAAA4qWUzCECorw6xNK8MsvwACAAQACAAJAAAACQAMAAkAAAACABQAAAAGAAEAAAACABcAAAASAAH/AAkAAgcAAgcAAgABBwAYAAgAGgAWAAEAEwAAAFQAAgADAAAAFCpZTMISB7gACVcQKivDrE0rwyy/AAIABAAOAA8AAAAPABIADwAAAAIAFAAAAAYAAQAAAAMAFwAAABIAAf8ADwACBwACBwACAAEHABgACAAbABYAAQATAAAAjAACAAMAAAAjKllMwhIHuAAJVyvDpwAITSvDLL+nAAZMK7+nAAdMECqsAqwABAAEAAwADwAAAA8AEgAPAAAAAAAUABcADwAAABoAHQAPAAIAFAAAABIABAAAAAYAFAAHABoACAAhAAkAFwAAAB8ABv8ADwACBwACBwACAAEHABj6AARCBwAPAkIHAA8DAAEAHAAAAAIAHQ=="

// TestElInterpreteDecodificaLosMonitoresDeSynchronized cierra el §358: los opcodes 0x1d y 0x1e
// dejan de caer en el `default` del opcode no decodificado y se consumen como instrucciones 11x de
// una palabra, sin estado, sin avisos y sin tocar el despacho de excepciones. La guardia sobre
// `ci.insns` es imprescindible: sin los monitores en el dex, un test en verde no probaría nada.
func TestElInterpreteDecodificaLosMonitoresDeSynchronized(t *testing.T) {
	datos, err := base64.StdEncoding.DecodeString(moniValorB64)
	if err != nil {
		t.Fatalf("el fixture no es base64: %v", err)
	}
	cf, err := readClassFull(datos)
	if err != nil {
		t.Fatalf("el fixture no se lee: %v", err)
	}
	dexBytes, err := dexDeClases([]classFull{cf})
	if err != nil {
		t.Fatalf("el dex del fixture no sale: %v", err)
	}
	d, err := readDex(dexBytes)
	if err != nil {
		t.Fatalf("el dex del fixture no se relee: %v", err)
	}

	ci, err := codeItemDeMetodo(d, "sincDevuelve")
	if err != nil {
		t.Fatalf("sincDevuelve no tiene code_item: %v", err)
	}
	entra, sale := 0, 0
	for _, w := range ci.insns {
		switch int(w & 0xff) {
		case 0x1d:
			entra++
		case 0x1e:
			sale++
		}
	}
	if entra == 0 || sale == 0 {
		t.Fatalf("el dex no trae monitores: 0x1d=%d 0x1e=%d; el test no probaría nada", entra, sale)
	}
	t.Logf("guardia: sincDevuelve trae %d monitor-enter y %d monitor-exit", entra, sale)

	prog, err := cargaPrograma(d)
	if err != nil {
		t.Fatalf("cargaPrograma del fixture: %v", err)
	}
	clase := ""
	for c := range prog.clases {
		if strings.HasSuffix(c, "/MoniValor;") || c == "LMoniValor;" {
			clase = c
		}
	}
	if clase == "" {
		for c := range prog.clases {
			t.Logf("clase disponible: %q", c)
		}
		t.Fatal("no aparece MoniValor en el dex")
	}
	m := nuevaMaquina(prog, nil)
	candado := &objetoDalvik{clase: "Ljava/lang/Object;", campos: map[string]any{}}
	llama := func(nombre string) (any, error) {
		t.Helper()
		met := m.buscaMetodo(clase, nombre, "(Ljava/lang/Object;)I")
		if met == nil {
			t.Fatalf("%s.%s no está en el programa", clase, nombre)
		}
		return m.ejecutaCuerpo(clase, met, []any{candado}, []string{"Ljava/lang/Object;"})
	}

	antes := len(m.avisos)
	v, err := llama("sincDevuelve")
	if err != nil {
		t.Fatalf("sincDevuelve falló: %v", err)
	}
	if v != int32(42) {
		t.Errorf("sincDevuelve=%v (%T), esperaba int32(42)", v, v)
	}
	if got := m.avisos[antes:]; len(got) != 0 {
		t.Errorf("sincDevuelve dejó avisos: %v", got)
	}
	t.Logf("sincDevuelve=%v", v)

	v, err = llama("sincLanza")
	if err == nil {
		t.Fatalf("sincLanza devolvió %v y debería lanzar NumberFormatException", v)
	}
	ex := excepcionDe(err)
	if ex == nil {
		t.Fatalf("sincLanza: %q no es una excepción de la app", err)
	}
	if ex.tipo != "Ljava/lang/NumberFormatException;" {
		t.Errorf("sincLanza lanzó %s, esperaba Ljava/lang/NumberFormatException;", ex.tipo)
	}
	if ex.objeto == nil || ex.objeto.mensajeExcepcion != `For input string: "x"` {
		t.Errorf("sincLanza: el mensaje es %v y debía ser For input string: \"x\"", ex.objeto)
	}
	if strings.Contains(err.Error(), "balance") {
		t.Errorf("sincLanza: %q menciona balance", err)
	}
	t.Logf("sincLanza=%q", err)

	antes = len(m.avisos)
	v, err = llama("sincReenvuelve")
	if err != nil {
		t.Fatalf("sincReenvuelve falló: %v", err)
	}
	if v != int32(42) {
		t.Errorf("sincReenvuelve=%v (%T), esperaba int32(42)", v, v)
	}
	if got := m.avisos[antes:]; len(got) != 0 {
		t.Errorf("sincReenvuelve dejó avisos: %v", got)
	}
	t.Logf("sincReenvuelve=%v", v)

	if len(m.avisos) != 0 {
		t.Errorf("los monitores dejaron %d avisos: %v", len(m.avisos), m.avisos)
	}
	t.Logf("avisos=%d", len(m.avisos))
}

// --- multidex (Fase B, §360) -----------------------------------------------------------------

// lectorDeZipAux envuelve un zip en memoria con el lector que espera dexDelApk.
func lectorDeZipAux(t *testing.T, datos []byte) *zip.Reader {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(datos), int64(len(datos)))
	if err != nil {
		t.Fatalf("el apk sintético no es un zip: %v", err)
	}
	return zr
}

// dexesDelProyecto compila las fuentes una sola vez y reparte las clases entre dos dex: el primero
// lleva las que están en `enPrimero` y el segundo el resto. Así comparten javac y la división es solo
// de empaquetado, como en un apk multidex de verdad.
func dexesDelProyecto(t *testing.T, enPrimero map[string]bool, fuentes ...fuenteJava) ([]byte, []byte) {
	t.Helper()
	emitidas, err := compilarProyectoJava(fuentes, jarDelSDK(t))
	if err != nil {
		t.Fatalf("las fuentes no compilan: %v", err)
	}
	primero := []classFull{}
	segundo := []classFull{}
	for _, c := range emitidas {
		cf, err := readClassFull(c.datos)
		if err != nil {
			t.Fatalf("%s no se lee: %v", c.interno, err)
		}
		if enPrimero[cf.Name] {
			primero = append(primero, cf)
		} else {
			segundo = append(segundo, cf)
		}
	}
	un, err := dexDeClases(primero)
	if err != nil {
		t.Fatalf("el primer dex no sale: %v", err)
	}
	dos, err := dexDeClases(segundo)
	if err != nil {
		t.Fatalf("el segundo dex no sale: %v", err)
	}
	return un, dos
}

// TestMultidexDescubreTodosLosDexEnOrdenNumerico falsa el descubrimiento: las entradas se escriben
// en un mapa, así que el directorio del zip no garantiza el orden, y `classes10.dex` va delante de
// `classes2.dex` en orden alfabético. El orden tiene que ser el numérico de ART.
func TestMultidexDescubreTodosLosDexEnOrdenNumerico(t *testing.T) {
	fuente := func(nombre string) fuenteJava {
		return fuenteJava{nombre: nombre + ".java", contenido: "package com.multidex;\npublic class " +
			nombre + " { public static int valor() { return 1; } }\n"}
	}
	un := dexDeFuentes(t, fuente("ClaseUn"))
	dos := dexDeFuentes(t, fuente("ClaseDos"))
	diez := dexDeFuentes(t, fuente("ClaseDiez"))
	apk := zipDeEntradas(t, map[string][]byte{
		"classes.dex":   un,
		"classes2.dex":  dos,
		"classes10.dex": diez,
	})
	dxs, tabla, nombres, err := dexDelApkConNombres(lectorDeZipAux(t, apk))
	if err != nil {
		t.Fatalf("dexDelApkConNombres rechazó el apk multidex: %v", err)
	}
	if len(dxs) != 3 {
		t.Fatalf("se descubrieron %d dex y se esperaban 3", len(dxs))
	}
	if esperado := []string{"classes.dex", "classes2.dex", "classes10.dex"}; !reflect.DeepEqual(nombres, esperado) {
		t.Fatalf("DEX cargados fuera del orden numérico: got %v, want %v", nombres, esperado)
	}
	descriptorDe := func(b []byte) string {
		d, err := readDex(b)
		if err != nil {
			t.Fatalf("el dex sintético no se lee: %v", err)
		}
		return d.classes[0].name
	}
	esperado := []string{descriptorDe(un), descriptorDe(dos), descriptorDe(diez)}
	for i, d := range dxs {
		if tabla[esperado[i]] != d {
			t.Errorf("el dex %d no es el que contiene %s: tabla=%p, esperado=%p", i, esperado[i], tabla[esperado[i]], d)
		}
	}
}

// fuenteAuxMultidex y fuenteActividadMultidex son las dos piezas del apk sintético: el auxiliar
// vive en classes.dex, la actividad en classes2.dex y el onCreate cruza de un dex al otro.
const fuenteAuxMultidex = `package com.hola.contador;
public class Aux {
    public static int diez() { return 10; }
}
`

const fuenteActividadMultidex = `package com.hola.contador;
import android.app.*;
import android.os.*;
import android.view.*;
import android.widget.*;
public class MainActivity extends Activity {
    TextView total;
    public void onCreate(Bundle savedInstanceState) {
        super.onCreate(savedInstanceState);
        setContentView(R.layout.main);
        total = (TextView) findViewById(R.id.total);
        total.setText("Hola " + Aux.diez());
    }
}
`

// apkConActividadEnElSegundoDex arma el apk con la actividad fuera del primer dex.
func apkConActividadEnElSegundoDex(t *testing.T) []byte {
	t.Helper()
	un, dos := dexesDelProyecto(t, map[string]bool{"Lcom/hola/contador/Aux;": true},
		fuenteJava{nombre: "R.java", contenido: rContador(t)},
		fuenteJava{nombre: "Aux.java", contenido: fuenteAuxMultidex},
		fuenteJava{nombre: "MainActivity.java", contenido: fuenteActividadMultidex})
	manifiesto, err := escribeAXML(manifiestoConActividad(".MainActivity"))
	if err != nil {
		t.Fatalf("el manifiesto: %v", err)
	}
	layout, err := escribeAXML(layoutDelContador())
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
		"res/layout/main.xml": layout,
		"classes.dex":         un,
		"classes2.dex":        dos,
	})
}

// descriptorLanzadorDelApk deriva el descriptor de la actividad del manifiesto usando la MISMA
// función que produce el modelo (`actividadLanzadora`), sin escribir el nombre a mano. Así el test
// sigue la resolución de Fase C cuando cambie, en vez de quedar atado al nombre del fixture.
func descriptorLanzadorDelApk(t *testing.T, apk []byte) string {
	t.Helper()
	zr := lectorDeZipAux(t, apk)
	manifiesto, err := entradaDeZip(zr, "AndroidManifest.xml")
	if err != nil {
		t.Fatalf("el manifiesto del fixture: %v", err)
	}
	axml, err := leeAXML(manifiesto)
	if err != nil {
		t.Fatalf("el AXML del manifiesto: %v", err)
	}
	ctx := &contextoVista{axml: axml}
	arbol, err := ctx.arbol()
	if err != nil {
		t.Fatalf("el árbol del manifiesto: %v", err)
	}
	actividad, ok := actividadLanzadora(arbol, ctx)
	if !ok {
		t.Fatal("el manifiesto del fixture no tiene lanzadora")
	}
	paquete := ctx.textoDeAtributo(arbol, "", "package")
	nombre := ctx.textoDeAtributo(actividad, uriDeRecursos, "name")
	return descriptorDeActividad(paquete, nombre)
}

// TestMultidexElMetodoEjecutadoEsDelSegundoDex falsa que el método que se ejecuta pertenece al dex
// donde está su clase, no al primero de la lista.
func TestMultidexElMetodoEjecutadoEsDelSegundoDex(t *testing.T) {
	apk := apkConActividadEnElSegundoDex(t)
	descriptor := descriptorLanzadorDelApk(t, apk)
	dxs, tabla, err := dexDelApk(lectorDeZipAux(t, apk))
	if err != nil {
		t.Fatalf("dexDelApk rechazó el apk: %v", err)
	}
	if len(dxs) != 2 || tabla[descriptor] != dxs[1] {
		t.Fatalf("la actividad no está en el segundo dex: %d dex, tabla=%p", len(dxs), tabla[descriptor])
	}
	res, _, err := ejecutaOnCreateConEventos(dxs, nil, descriptor, nil, nil, nil)
	if err != nil {
		t.Fatalf("la ejecución multidex devolvió error: %v", err)
	}
	if res.Error != "" || res.maquina == nil {
		t.Fatalf("la ejecución no dejó máquina: %+v", res)
	}
	met := res.maquina.buscaMetodo(descriptor, "onCreate", "(Landroid/os/Bundle;)V")
	if met == nil {
		t.Fatal("no se encontró el onCreate de la actividad")
	}
	if met.dex != dxs[1] {
		t.Fatalf("el onCreate está en el dex %p y se esperaba el segundo %p", met.dex, dxs[1])
	}
}

// TestMultidexElModeloNoRegresaDelSegundoDex falsa el criterio observable sin campo nuevo: la
// actividad del JSON es la lanzadora calculada desde el manifiesto, el ciclo pasa por onCreate y las
// capturas traen el texto real que el onCreate escribió llamando al otro dex.
func TestMultidexElModeloNoRegresaDelSegundoDex(t *testing.T) {
	apk := apkConActividadEnElSegundoDex(t)
	descriptor := descriptorLanzadorDelApk(t, apk)
	m, err := modeloVistaDeAPK(apk, "")
	if err != nil {
		t.Fatalf("el apk multidex no se deja leer: %v", err)
	}
	if m.Ejecucion == nil {
		t.Fatal("el modelo no trae ejecución")
	}
	if m.Ejecucion.Error != "" {
		t.Fatalf("la ejecución multidex falló: %s", m.Ejecucion.Error)
	}
	quiero := claseCorta(descriptor)
	if m.Ejecucion.Actividad != quiero {
		t.Errorf("la actividad es %q y se esperaba la lanzadora %q", m.Ejecucion.Actividad, quiero)
	}
	if !tienePaso(m.Ejecucion.Ciclo, quiero+".onCreate") {
		t.Errorf("el ciclo no pasó por onCreate: %v", m.Ejecucion.Ciclo)
	}
	if len(m.Ejecucion.Capturas) == 0 {
		t.Fatal("el onCreate no capturó ninguna escritura")
	}
	if m.Ejecucion.Capturas[0].Texto != "Hola 10" {
		t.Errorf("la captura es %q y se esperaba «Hola 10» del otro dex", m.Ejecucion.Capturas[0].Texto)
	}
	if m.Raiz == nil || len(m.Raiz.Hijos) == 0 || m.Raiz.Hijos[0].TextoDinamico != "Hola 10" {
		t.Errorf("el layout no recibió el texto dinámico: %+v", m.Raiz)
	}
}

// TestMultidexRechazaDescriptorDuplicado falsa la frontera: el mismo class_def en dos dex se rechaza
// con el descriptor en el mensaje, porque sus índices no se pueden mezclar.
func TestMultidexRechazaDescriptorDuplicado(t *testing.T) {
	d := dexDeFuentes(t, fuenteJava{nombre: "Dup.java", contenido: "package com.multidex;\n" +
		"public class Dup { public static int uno() { return 1; } }\n"})
	apk := zipDeEntradas(t, map[string][]byte{"classes.dex": d, "classes2.dex": d})
	_, _, err := dexDelApk(lectorDeZipAux(t, apk))
	if err == nil {
		t.Fatal("dexDelApk aceptó el mismo descriptor en dos dex")
	}
	if !strings.Contains(err.Error(), "Lcom/multidex/Dup;") || !strings.Contains(err.Error(), "duplicado") {
		t.Errorf("el error no nombra el descriptor duplicado: %q", err)
	}
}

// TestClinitPerezosoLlenaLosEstaticosYLeeElMismoVariasVeces: el `<clinit>` no se ejecuta al cargar
// el dex, sino la primera vez que se toca un estático de la clase. El cuerpo lee `base` de la propia
// clase (`veces = base + 1`): sin el guardián de reentrada esa lectura volvería a entrar en el
// `<clinit>` y no terminaría. La segunda lectura desde fuera no debe repetirlo.
func TestClinitPerezosoLlenaLosEstaticosYLeeElMismoVariasVeces(t *testing.T) {
	d := dexDeFuentes(t, fuenteJava{nombre: "Estaticos.java", contenido: "package com.ejemplo;\n" +
		"public class Estaticos {\n" +
		"  static int base = 1;\n" +
		"  static int[] grupo = new int[3];\n" +
		"  static int veces = base + 1;\n" +
		"}\n"})
	dex, err := readDex(d)
	if err != nil {
		t.Fatal(err)
	}
	prog, err := cargaPrograma(dex)
	if err != nil {
		t.Fatalf("el programa no carga: %v", err)
	}
	cl := prog.clases["Lcom/ejemplo/Estaticos;"]
	if cl == nil {
		t.Fatal("la clase Estaticos no está en el dex")
	}
	if cl.metodos["<clinit>()V"] == nil || cl.metodos["<clinit>()V"].item == nil {
		t.Fatal("el dex generado no trae el <clinit> con cuerpo que la prueba necesita")
	}
	if cl.clinitEstado != 0 {
		t.Fatalf("cargaPrograma ya ejecutó el <clinit> (estado %d)", cl.clinitEstado)
	}
	m := nuevaMaquina(prog, nil)
	grupo := dexField{owner: "Lcom/ejemplo/Estaticos;", name: "grupo", typeOf: "[I"}
	veces := dexField{owner: "Lcom/ejemplo/Estaticos;", name: "veces", typeOf: "I"}

	arr, err := m.leeEstatico(grupo)
	if err != nil {
		t.Fatalf("leer grupo: %v", err)
	}
	a, ok := arr.(*arregloDalvik)
	if !ok || len(a.datos) != 3 {
		t.Fatalf("el <clinit> no dejó el arreglo de tres huecos: %#v", arr)
	}
	if cl.clinitEstado != 2 {
		t.Errorf("tras la primera lectura el estado es %d y debiera ser 2", cl.clinitEstado)
	}
	for i := 0; i < 3; i++ {
		n, err := m.leeEstatico(veces)
		if err != nil {
			t.Fatalf("leer veces: %v", err)
		}
		if n != int32(2) {
			t.Fatalf("la lectura %d de veces dio %v y el <clinit> solo debió correr una vez", i, n)
		}
	}
	if len(m.avisos) != 0 {
		t.Errorf("el <clinit> dejó avisos: %v", m.avisos)
	}
}

// TestClinitPerezosoSinCuerpoNoSeReintenta: una clase sin `<clinit>` ejecutable se marca como
// inicializada en la primera lectura y no deja avisos; no hay cuerpo que pueda cambiar el cero.
func TestClinitPerezosoSinCuerpoNoSeReintenta(t *testing.T) {
	d := dexDeFuentes(t, fuenteJava{nombre: "Plano.java", contenido: "package com.ejemplo;\n" +
		"public class Plano { static int valor = 7; }\n"})
	dex, err := readDex(d)
	if err != nil {
		t.Fatal(err)
	}
	prog, err := cargaPrograma(dex)
	if err != nil {
		t.Fatalf("el programa no carga: %v", err)
	}
	cl := prog.clases["Lcom/ejemplo/Plano;"]
	if cl == nil {
		t.Fatal("la clase Plano no está en el dex")
	}
	m := nuevaMaquina(prog, nil)
	f := dexField{owner: "Lcom/ejemplo/Plano;", name: "valor", typeOf: "I"}
	if v, err := m.leeEstatico(f); err != nil || v != int32(7) {
		t.Fatalf("el valor codificado del estático no se leyó: %v, %v", v, err)
	}
	if cl.clinitEstado != 2 {
		t.Errorf("la clase sin <clinit> quedó en estado %d", cl.clinitEstado)
	}
	if len(m.avisos) != 0 {
		t.Errorf("la clase sin <clinit> dejó avisos: %v", m.avisos)
	}
}

func TestOsConstantsExposeValoresPOSIXAndroid(t *testing.T) {
	m := nuevaMaquina(&programaDalvik{clases: map[string]*claseDalvik{}}, nil)
	casos := []struct {
		campo string
		valor int32
	}{
		{"S_IFMT", 0xf000}, {"S_IFDIR", 0x4000}, {"S_IFREG", 0x8000},
		{"S_IRUSR", 0x100}, {"O_RDONLY", 0}, {"O_CREAT", 0x40},
		{"ENOENT", 2}, {"EACCES", 13}, {"SIGKILL", 9},
	}
	for _, caso := range casos {
		valor, err := m.leeEstatico(dexField{
			owner: "Landroid/system/OsConstants;", name: caso.campo, typeOf: "I",
		})
		if err != nil || valor != caso.valor {
			t.Errorf("OsConstants.%s = %v, %v; se esperaba %d", caso.campo, valor, err, caso.valor)
		}
	}
	if valor, err := m.leeEstatico(dexField{
		owner: "Landroid/system/OsConstants;", name: "NO_SUCH_CONSTANT", typeOf: "I",
	}); err != nil || valor != int32(0) {
		t.Errorf("la constante no modelada debe conservar el cero por defecto: %v, %v", valor, err)
	}
}

func TestPerfilAndroid15InvitadoARM64(t *testing.T) {
	m := nuevaMaquina(&programaDalvik{clases: map[string]*claseDalvik{}}, nil)
	for _, caso := range []struct {
		owner string
		name  string
		want  string
	}{
		{"Landroid/os/Build$VERSION;", "RELEASE", "15"},
		{"Landroid/os/Build$VERSION;", "CODENAME", "REL"},
		{"Landroid/os/Build;", "CPU_ABI", "arm64-v8a"},
		{"Landroid/os/Build;", "HARDWARE", "apkc"},
	} {
		got, err := m.leeEstatico(dexField{owner: caso.owner, name: caso.name, typeOf: "Ljava/lang/String;"})
		if err != nil || textoDe(got) != caso.want {
			t.Errorf("%s.%s = %v, %v; want %q", caso.owner, caso.name, got, err, caso.want)
		}
	}
	sdk, err := m.leeEstatico(dexField{owner: "Landroid/os/Build$VERSION;", name: "SDK_INT", typeOf: "I"})
	if err != nil || sdk != int32(35) {
		t.Errorf("Build.VERSION.SDK_INT = %v, %v; want 35", sdk, err)
	}
	abis, err := m.leeEstatico(dexField{owner: "Landroid/os/Build;", name: "SUPPORTED_ABIS", typeOf: "[Ljava/lang/String;"})
	if err != nil {
		t.Fatalf("Build.SUPPORTED_ABIS: %v", err)
	}
	array, ok := abis.(*arregloDalvik)
	if !ok || array.tipo != "[Ljava/lang/String;" || len(array.datos) != 1 || textoDe(array.datos[0]) != "arm64-v8a" {
		t.Fatalf("Build.SUPPORTED_ABIS = %#v", abis)
	}
}

func TestOsLstatDevuelveNodoPrivadoOErrnoRealDelModelo(t *testing.T) {
	m := nuevaMaquina(&programaDalvik{clases: map[string]*claseDalvik{}}, nil)
	m.apkPackage = "com.termux"
	candidatos := []string{"Landroid/system/Os;"}
	proto := "(Ljava/lang/String;)Landroid/system/StructStat;"

	valor, atendido, err := m.intentaStub(candidatos, "lstat", proto,
		[]any{cadenaObjeto("/data/data/com.termux/files")}, nil)
	if err != nil || !atendido {
		t.Fatalf("Os.lstat de files: valor=%v atendido=%v err=%v", valor, atendido, err)
	}
	stat, ok := valor.(*objetoDalvik)
	if !ok || stat == nil || stat.clase != "Landroid/system/StructStat;" {
		t.Fatalf("Os.lstat de files devolvió %T(%v), se esperaba StructStat", valor, valor)
	}
	if modo := stat.campos["Landroid/system/StructStat;.st_mode"]; modo != int32(0x4000|0755) {
		t.Errorf("modo de /data/data/com.termux/files = %v; se esperaba directorio 0755", modo)
	}
	for _, clave := range []string{
		"Landroid/system/StructStat;.st_atim",
		"Landroid/system/StructStat;.st_mtim",
		"Landroid/system/StructStat;.st_ctim",
	} {
		if stat.campos[clave] == nil {
			t.Errorf("StructStat no contiene %s", clave)
		}
	}

	_, atendido, err = m.intentaStub(candidatos, "lstat", proto,
		[]any{cadenaObjeto("/data/data/com.termux/files/usr")}, nil)
	fallo := excepcionDe(err)
	if !atendido || fallo == nil || fallo.tipo != "Landroid/system/ErrnoException;" ||
		!strings.Contains(fallo.objeto.mensajeExcepcion, "ENOENT") {
		t.Fatalf("Os.lstat de prefix inexistente = atendido:%v error:%v; se esperaba ErrnoException ENOENT", atendido, err)
	}
}

func claseConClinitAritmetico(nombre string, d *dexFile) *claseDalvik {
	return &claseDalvik{nombre: nombre, super: "Ljava/lang/Object;", acceso: 0x0001,
		metodos: map[string]*metodoDalvik{
			"<clinit>()V": {nombre: "<clinit>", proto: "()V", retorno: "V", acceso: 0x0008,
				item: &codeItem{registersSize: 3, insnsSize: 5,
					insns: []uint16{0x1012, 0x0112, 0x0093, 0x0100, 0x000e}}, dex: d},
		}, estaticos: map[string]any{}, estaticosIniciales: map[string]any{}}
}

func TestClinitFallaUnaVezYAccesosPosterioresLanzanNoClassDefFoundError(t *testing.T) {
	const (
		padre = "Ltest/FallaDeInicializacion;"
		hija  = "Ltest/HijaDeFalla;"
	)
	d := &dexFile{fields: []dexField{{owner: hija, name: "value", typeOf: "I"}}}
	base := claseConClinitAritmetico(padre, d)
	claseHija := &claseDalvik{nombre: hija, super: padre, acceso: 0x0001,
		metodos: map[string]*metodoDalvik{}, estaticos: map[string]any{hija + ".value": int32(0)},
		estaticosIniciales: map[string]any{hija + ".value": int32(0)}}
	prog := &programaDalvik{dex: d, clases: map[string]*claseDalvik{padre: base, hija: claseHija}}
	m := nuevaMaquina(prog, nil)
	first := m.InitializeJNIStaticField(hija, "value", "I")
	firstException := excepcionDe(first)
	if firstException == nil || firstException.tipo != "Ljava/lang/ExceptionInInitializerError;" {
		t.Fatalf("primer acceso devolvió %v, se esperaba ExceptionInInitializerError", first)
	}
	if base.clinitEstado != 4 || claseHija.clinitEstado != 4 {
		t.Fatalf("la cadena de clases fallidas no quedó marcada: padre=%d hija=%d",
			base.clinitEstado, claseHija.clinitEstado)
	}
	firstCause, ok := firstException.objeto.campos["Ljava/lang/Throwable;.cause"].(*objetoDalvik)
	if !ok || firstCause.clase != "Ljava/lang/ArithmeticException;" {
		t.Fatalf("ExceptionInInitializerError perdió ArithmeticException: %#v", firstException.objeto.campos)
	}
	if !m.tipoAcepta("Ljava/lang/LinkageError;", firstException.tipo) {
		t.Fatalf("ExceptionInInitializerError no hereda de Error: %s", firstException.tipo)
	}

	for intento := 2; intento <= 3; intento++ {
		err := m.InitializeJNIStaticField(hija, "value", "I")
		actual := excepcionDe(err)
		if actual == nil || actual.tipo != "Ljava/lang/NoClassDefFoundError;" {
			t.Fatalf("acceso JNI %d devolvió %v, se esperaba NoClassDefFoundError", intento, err)
		}
		causa, ok := actual.objeto.campos["Ljava/lang/Throwable;.cause"].(*objetoDalvik)
		if !ok || causa != firstException.objeto {
			t.Fatalf("NoClassDefFoundError %d no conserva como causa el primer error: %#v", intento, actual.objeto.campos)
		}
		if !m.tipoAcepta("Ljava/lang/LinkageError;", actual.tipo) || !m.tipoAcepta("Ljava/lang/Error;", actual.tipo) {
			t.Fatalf("NoClassDefFoundError no hereda de LinkageError/Error: %s", actual.tipo)
		}
	}

	if _, err := m.leeEstatico(d.fields[0]); excepcionDe(err) == nil ||
		excepcionDe(err).tipo != "Ljava/lang/NoClassDefFoundError;" {
		t.Fatalf("sget después del fallo no propagó NoClassDefFoundError: %v", err)
	}
	if err := m.escribeCampo(d, 0, nil, int32(7), true); excepcionDe(err) == nil ||
		excepcionDe(err).tipo != "Ljava/lang/NoClassDefFoundError;" {
		t.Fatalf("sput después del fallo no propagó NoClassDefFoundError: %v", err)
	}

	const directa = "Ltest/FalloDirecto;"
	d.fields = append(d.fields, dexField{owner: directa, name: "value", typeOf: "I"})
	claseDirecta := claseConClinitAritmetico(directa, d)
	claseDirecta.estaticos[directa+".value"] = int32(0)
	claseDirecta.estaticosIniciales[directa+".value"] = int32(0)
	mDirecto := nuevaMaquina(&programaDalvik{dex: d, clases: map[string]*claseDalvik{directa: claseDirecta}}, nil)
	field := d.fields[1]
	_, err := mDirecto.leeEstatico(field)
	primerSGet := excepcionDe(err)
	if primerSGet == nil || primerSGet.tipo != "Ljava/lang/ExceptionInInitializerError;" {
		t.Fatalf("sget inicial devolvió %#v, se esperaba ExceptionInInitializerError", primerSGet)
	}
	_, err = mDirecto.leeEstatico(field)
	segundoSGet := excepcionDe(err)
	if segundoSGet == nil || segundoSGet.tipo != "Ljava/lang/NoClassDefFoundError;" {
		t.Fatalf("sget posterior devolvió %#v, se esperaba NoClassDefFoundError", segundoSGet)
	}
}

// ejecutaFillArrayData arma un método con `new-array` + `fill-array-data` + `return-object` sobre un
// dex sintético (el emisor del fork no genera este opcode: escribe la cadena dup/astore) y devuelve
// el arreglo que dejó el payload. El payload empieza en la unidad 6, tres palabras después del
// opcode, y los literales van en orden little-endian como en un dex de d8.
func ejecutaFillArrayData(t *testing.T, tipo string, cuenta uint16, payload []uint16) *arregloDalvik {
	t.Helper()
	d := &dexFile{types: []string{"", tipo}}
	insns := append([]uint16{
		0x0012 | cuenta<<12, // const/4 v0, cuenta
		0x0023, 1,           // new-array v0, v0, tipo
		0x0026, 3, // fill-array-data v0, +3 (payload en la unidad 6)
		0x0011, // return-object v0
	}, payload...)
	met := &metodoDalvik{nombre: "rellena", retorno: tipo, proto: "()" + tipo, dex: d,
		item: &codeItem{registersSize: 1, insnsSize: uint32(len(insns)), insns: insns}}
	m := nuevaMaquina(&programaDalvik{dex: d, clases: map[string]*claseDalvik{}}, nil)
	v, err := m.ejecutaCuerpo("Lcom/ejemplo/A;", met, nil, nil)
	if err != nil {
		t.Fatalf("el método con fill-array-data falló: %v", err)
	}
	arr, ok := v.(*arregloDalvik)
	if !ok {
		t.Fatalf("el método devolvió %T y se esperaba un arreglo", v)
	}
	return arr
}

// TestFillArrayDataLlenaLosArreglosConLosLiteralesDelPayload mide los cuatro anchos sobre los tipos
// que el intérprete guarda de distinta forma. Los valores son los del payload, sin inventar ninguno.
func TestFillArrayDataLlenaLosArreglosConLosLiteralesDelPayload(t *testing.T) {
	casos := []struct {
		nombre  string
		tipo    string
		cuenta  uint16
		payload []uint16
		quiero  []any
	}{
		{
			nombre:  "long",
			tipo:    "[J",
			cuenta:  2,
			payload: []uint16{0x0300, 8, 2, 0, 0x0708, 0x0506, 0x0304, 0x0102, 0xffff, 0xffff, 0xffff, 0xffff},
			quiero:  []any{int64(0x0102030405060708), int64(-1)},
		},
		{
			nombre:  "byte con signo",
			tipo:    "[B",
			cuenta:  4,
			payload: []uint16{0x0300, 1, 4, 0, 0xfe01, 0x807f},
			quiero:  []any{int32(1), int32(-2), int32(127), int32(-128)},
		},
		{
			nombre:  "int",
			tipo:    "[I",
			cuenta:  2,
			payload: []uint16{0x0300, 4, 2, 0, 0x3344, 0x1122, 0xfff9, 0xffff},
			quiero:  []any{int32(0x11223344), int32(-7)},
		},
		{
			nombre:  "char sin signo",
			tipo:    "[C",
			cuenta:  2,
			payload: []uint16{0x0300, 2, 2, 0, 0x0061, 0x0062},
			quiero:  []any{int32('a'), int32('b')},
		},
		{
			nombre:  "boolean",
			tipo:    "[Z",
			cuenta:  2,
			payload: []uint16{0x0300, 1, 2, 0, 0x0100},
			quiero:  []any{int32(0), int32(1)},
		},
	}
	for _, caso := range casos {
		t.Run(caso.nombre, func(t *testing.T) {
			arr := ejecutaFillArrayData(t, caso.tipo, caso.cuenta, caso.payload)
			if len(arr.datos) != len(caso.quiero) {
				t.Fatalf("el arreglo tiene %d huecos y se esperaban %d", len(arr.datos), len(caso.quiero))
			}
			for i, quiero := range caso.quiero {
				if arr.datos[i] != quiero {
					t.Errorf("el elemento %d es %#v (%T) y se esperaba %#v (%T)",
						i, arr.datos[i], arr.datos[i], quiero, quiero)
				}
			}
		})
	}
}

// TestFillArrayDataRechazaUnPayloadMalformado: un ident ajeno, un ancho que no existe, un payload
// cortado o más elementos que huecos deben fallar sin escribir nada del arreglo.
func TestFillArrayDataRechazaUnPayloadMalformado(t *testing.T) {
	m := nuevaMaquina(&programaDalvik{dex: &dexFile{}, clases: map[string]*claseDalvik{}}, nil)
	casos := []struct {
		nombre  string
		payload []uint16
		quiere  string
	}{
		{"ident de packed-switch", []uint16{0x0100, 8, 2, 0, 0, 0, 0, 0}, "no a 0x0300"},
		{"ancho imposible", []uint16{0x0300, 3, 2, 0, 0, 0, 0}, "ancho de 3 bytes"},
		{"payload cortado", []uint16{0x0300, 8, 2, 0, 0, 0, 0, 0}, "truncado"},
		{"más elementos que huecos", []uint16{0x0300, 1, 3, 0, 0, 0}, "sobre un arreglo de 2"},
	}
	for _, caso := range casos {
		t.Run(caso.nombre, func(t *testing.T) {
			arr := &arregloDalvik{tipo: "[J", datos: make([]any, 2)}
			insns := append([]uint16{0x0026, 3, 0x0011}, caso.payload...)
			err := m.rellenaDesdeArrayData(insns, 0, arr)
			if err == nil || !strings.Contains(err.Error(), caso.quiere) {
				t.Fatalf("el payload malformado dio %v y se esperaba «%s»", err, caso.quiere)
			}
			for i, v := range arr.datos {
				if v != nil {
					t.Errorf("el elemento %d se escribió antes de rechazar el payload: %#v", i, v)
				}
			}
		})
	}
}

// TestStubsDeEnteroYMatematicasCalculanLosLiterales: el `<clinit>` de `ScatterMapKt` construye un
// `MutableScatterMap` vacío y su `loadedCapacity` llama a estas dos funciones puras del JDK. Sus
// resultados son los de la definición, no un cero inventado para acallar el aviso.
func TestStubsDeEnteroYMatematicasCalculanLosLiterales(t *testing.T) {
	m := nuevaMaquina(&programaDalvik{dex: &dexFile{}, clases: map[string]*claseDalvik{}}, nil)
	casos := []struct {
		nombre string
		proto  string
		clase  string
		vals   []any
		quiero int32
	}{
		{"numberOfLeadingZeros", "(I)I", "Ljava/lang/Integer;", []any{int32(1)}, 31},
		{"numberOfLeadingZeros", "(I)I", "Ljava/lang/Integer;", []any{int32(0)}, 32},
		{"numberOfLeadingZeros", "(I)I", "Ljava/lang/Integer;", []any{int32(-1)}, 0},
		{"max", "(II)I", "Ljava/lang/Math;", []any{int32(-3), int32(7)}, 7},
		{"max", "(II)I", "Ljava/lang/Math;", []any{int32(9), int32(2)}, 9},
		{"min", "(II)I", "Ljava/lang/Math;", []any{int32(12), int32(256)}, 12},
		{"min", "(II)I", "Ljava/lang/Math;", []any{int32(-3), int32(7)}, -3},
	}
	for _, caso := range casos {
		v, ok, err := m.intentaStub([]string{caso.clase}, caso.nombre, caso.proto, caso.vals, nil)
		if err != nil || !ok {
			t.Fatalf("%s%v no se resolvió: ok=%v, err=%v", caso.nombre, caso.proto, ok, err)
		}
		if v != caso.quiero {
			t.Errorf("%s%v dio %v y se esperaba %d", caso.nombre, caso.proto, v, caso.quiero)
		}
	}
}

// TestStubArraysFillEscribeSoloElRangoPedido: es el paso que falta para que el `<clinit>` de
// `ScatterMapKt` termine de inicializar los metadatos del mapa vacío.
func TestStubArraysFillEscribeSoloElRangoPedido(t *testing.T) {
	m := nuevaMaquina(&programaDalvik{dex: &dexFile{}, clases: map[string]*claseDalvik{}}, nil)
	arr := &arregloDalvik{tipo: "[J", datos: make([]any, 4)}
	v, ok, err := m.intentaStub([]string{"Ljava/util/Arrays;"}, "fill", "([JIIJ)V",
		[]any{arr, int32(1), int32(3), int64(-7)}, nil)
	if err != nil || !ok || v != nil {
		t.Fatalf("Arrays.fill no se resolvió: ok=%v, err=%v, valor=%v", ok, err, v)
	}
	for i, quiero := range []any{nil, int64(-7), int64(-7), nil} {
		if arr.datos[i] != quiero {
			t.Errorf("el hueco %d es %#v y se esperaba %#v", i, arr.datos[i], quiero)
		}
	}
	if _, _, err := m.intentaStub([]string{"Ljava/util/Arrays;"}, "fill", "([JIIJ)V",
		[]any{arr, int32(2), int32(1), int64(0)}, nil); err == nil {
		t.Error("se aceptó un rango invertido")
	}
}

// TestAndIntLit16LeeLosNibblesDeD8 falsifica el opcode 0xd5 con la codificación real de d8: el
// byte alto de la primera palabra lleva `BB<<4 | AA` y la segunda palabra el literal de 16 bits.
// Es la forma que detenía a `ImageVector$Builder$GroupParams.<init>` con un `index out of range`.
func TestAndIntLit16LeeLosNibblesDeD8(t *testing.T) {
	d := &dexFile{}
	insns := []uint16{
		0x0d13, 0x00de, // const/16 v13, #222
		0xded5, 0x0080, // and-int/lit16 v14, v13, #128  (0xde = 13<<4 | 14)
		0x0e0f, // return v14
	}
	met := &metodoDalvik{nombre: "and16", retorno: "I", proto: "()I", dex: d,
		item: &codeItem{registersSize: 15, insnsSize: uint32(len(insns)), insns: insns}}
	m := nuevaMaquina(&programaDalvik{dex: d, clases: map[string]*claseDalvik{}}, nil)
	v, err := m.ejecutaCuerpo("Lcom/ejemplo/A;", met, nil, nil)
	if err != nil {
		t.Fatalf("el método con and-int/lit16 falló: %v", err)
	}
	if v != int32(222&128) {
		t.Errorf("and-int/lit16 dio %v y se esperaba %d", v, 222&128)
	}
}

// TestAndIntLit16ConByteDentroDelMarcoLeeLosNibbles: que el byte alto quepa en el marco no
// convierte los dos nibbles de un 22s de d8 en un único registro. Con 53 registros, `d51d 0001`
// es `and-int/lit16 v13, v1, #256`; leer el byte completo como v29 daba el cero sembrado ahí y
// devolvía 0 en vez de 256. No nombra la APK donde se midió: falsifica la primitiva del dex.
func TestAndIntLit16ConByteDentroDelMarcoLeeLosNibbles(t *testing.T) {
	d := &dexFile{}
	insns := []uint16{
		0x0113, 0x0100, // const/16 v1, #256
		0x1d13, 0x0000, // const/16 v29, #0 (el byte 0x1d cabe en 53 registros)
		0x1dd5, 0x0100, // and-int/lit16 v13, v1, #256 (0x1d = 1<<4 | 13)
		0x0d0f, // return v13
	}
	met := &metodoDalvik{nombre: "and16Marco", retorno: "I", proto: "()I", dex: d,
		item: &codeItem{registersSize: 53, insnsSize: uint32(len(insns)), insns: insns}}
	m := nuevaMaquina(&programaDalvik{dex: d, clases: map[string]*claseDalvik{}}, nil)
	v, err := m.ejecutaCuerpo("Lcom/ejemplo/A;", met, nil, nil)
	if err != nil {
		t.Fatalf("el método con and-int/lit16 en marco ancho falló: %v", err)
	}
	if v != int32(256) {
		t.Errorf("and-int/lit16 dio %v y se esperaba 256", v)
	}
}

// TestAndIntLit8LeeElRegistroDeUnByte falsifica el opcode 0xdd con un registro fuente mayor que
// 15: el formato 22b guarda ese registro en el byte bajo de la segunda palabra y leer solo un
// nibble daba v1 (vacío) en vez de v33. 222 & -128 = 128.
func TestAndIntLit8LeeElRegistroDeUnByte(t *testing.T) {
	d := &dexFile{}
	insns := []uint16{
		0x2113, 0x00de, // const/16 v33, #222
		0x22dd, 0x8021, // and-int/lit8 v34, v33, #-128  (0x21 = 33; 0x80 = -128)
		0x220f, // return v34
	}
	met := &metodoDalvik{nombre: "and8", retorno: "I", proto: "()I", dex: d,
		item: &codeItem{registersSize: 35, insnsSize: uint32(len(insns)), insns: insns}}
	m := nuevaMaquina(&programaDalvik{dex: d, clases: map[string]*claseDalvik{}}, nil)
	v, err := m.ejecutaCuerpo("Lcom/ejemplo/A;", met, nil, nil)
	if err != nil {
		t.Fatalf("el método con and-int/lit8 falló: %v", err)
	}
	if v != int32(222&128) {
		t.Errorf("and-int/lit8 dio %v y se esperaba %d", v, 222&128)
	}
}

// TestArraycopyCopiaYRango falsifica el stub de System.arraycopy con una copia real y un rango
// negativo: la copia escribe los elementos y el rango fuera de límites devuelve una excepción.
func TestArraycopyCopiaYRango(t *testing.T) {
	m := nuevaMaquina(&programaDalvik{dex: &dexFile{}, clases: map[string]*claseDalvik{}}, nil)
	origen := &arregloDalvik{tipo: "[I", datos: []any{int32(1), int32(2), int32(3), int32(4)}}
	destino := &arregloDalvik{tipo: "[I", datos: make([]any, 4)}
	proto := "(Ljava/lang/Object;ILjava/lang/Object;II)V"
	v, ok, err := m.intentaStub([]string{"Ljava/lang/System;"}, "arraycopy", proto,
		[]any{origen, int32(1), destino, int32(0), int32(2)}, nil)
	if err != nil || !ok || v != nil {
		t.Fatalf("System.arraycopy no se resolvió: ok=%v, err=%v, valor=%v", ok, err, v)
	}
	for i, quiero := range []any{int32(2), int32(3), nil, nil} {
		if destino.datos[i] != quiero {
			t.Errorf("el hueco %d es %#v y se esperaba %#v", i, destino.datos[i], quiero)
		}
	}
	if _, _, err := m.intentaStub([]string{"Ljava/lang/System;"}, "arraycopy", proto,
		[]any{origen, int32(-1), destino, int32(0), int32(2)}, nil); err == nil {
		t.Error("se aceptó un índice de origen negativo")
	}
}

// tablaDeReferenciasDePrueba escribe un resources.arsc con un solo tipo `string` y las entradas
// que se le pasen. El texto «cadena final» vive en el pool global, no en el nombre del recurso.
func tablaDeReferenciasDePrueba(t *testing.T, entradas []entradaEscribir) *tablaRecursos {
	t.Helper()
	return tablaDeReferenciasDePruebaConTipo(t, 1, entradas)
}

// tablaDeReferenciasDePruebaConTipo permite escribir la tabla con un id de tipo distinto: el id
// completo de NewPipe (0x7f1300e9) exige el tipo 0x13 y la entrada 0xe9.
func tablaDeReferenciasDePruebaConTipo(t *testing.T, idTipo byte, entradas []entradaEscribir) *tablaRecursos {
	t.Helper()
	claves := make([]string, len(entradas))
	banderas := make([]uint32, len(entradas))
	for i := range entradas {
		claves[i] = fmt.Sprintf("clave%d", i)
		banderas[i] = 0x0004
	}
	// el escritor exige un nombre de tipo por cada id hasta el que se pide: el tipo 0x13
	// (19) necesita 19 celdas, y el nombre real va en la última.
	nombresTipo := make([]string, idTipo)
	for i := range nombresTipo {
		nombresTipo[i] = fmt.Sprintf("tipo%d", i+1)
	}
	nombresTipo[idTipo-1] = "string"
	tb := tablaEscribir{
		idPaquete:     0x7f,
		nombrePaquete: "com.hola.referencias",
		global:        []string{"cadena final", "intermedia"},
		globalUTF8:    true,
		nombresTipo:   nombresTipo,
		nombresUTF8:   false,
		claves:        claves,
		clavesUTF8:    true,
		tipos: []tipoEscribir{{
			id:        idTipo,
			specFlags: banderas,
			bloques:   []bloqueEscribir{{entradas: entradas}},
		}},
	}
	datos, err := escribeTablaRecursos(tb)
	if err != nil {
		t.Fatalf("la tabla de la sonda: %v", err)
	}
	tr, err := leeTabla(datos)
	if err != nil {
		t.Fatalf("la tabla escrita no se deja leer: %v", err)
	}
	return tr
}

// TestTextoDeIdSigueUnaReferencia: un `default_theme_value` que apunta a otra cadena se resuelve
// leyendo la misma tabla, sin inventar texto ni devolver el nombre del recurso.
func TestTextoDeIdSigueUnaReferencia(t *testing.T) {
	tr := tablaDeReferenciasDePrueba(t, []entradaEscribir{
		{clave: 0, valor: valorEscribir{tipo: tipoReferencia, datos: 0x7f010001}},
		{clave: 1, valor: valorEscribir{tipo: tipoCadena, datos: 0}},
	})
	actividad := &objetoDalvik{clase: "Lcom/hola/referencias/MainActivity;", campos: map[string]any{}}
	m := &maquinaDalvik{tabla: tr, actividad: actividad}
	texto, ok := m.textoDeId(int32(0x7f010000))
	if !ok || texto != "cadena final" {
		t.Errorf("textoDeId dio %q (ok=%v), y la tabla guarda «cadena final» en el destino", texto, ok)
	}
	valor, ok, err := m.intentaStub([]string{"Lcom/hola/referencias/MainActivity;"}, "getString",
		"(I)Ljava/lang/String;", []any{int32(0x7f010000)}, actividad)
	if err != nil || !ok {
		t.Fatalf("getString con un receptor que no es la actividad falló: ok=%v err=%v", ok, err)
	}
	if cadena, esCadena := valor.(*objetoDalvik); !esCadena || cadena.texto != "cadena final" {
		t.Errorf("getString devolvió %#v", valor)
	}
}

// TestReferenciaEnDosNiveles: la desreferencia no se queda en el primer salto; sigue hasta la
// cadena escrita en el pool global.
func TestReferenciaEnDosNiveles(t *testing.T) {
	tr := tablaDeReferenciasDePrueba(t, []entradaEscribir{
		{clave: 0, valor: valorEscribir{tipo: tipoReferencia, datos: 0x7f010001}},
		{clave: 1, valor: valorEscribir{tipo: tipoReferencia, datos: 0x7f010002}},
		{clave: 2, valor: valorEscribir{tipo: tipoCadena, datos: 1}},
	})
	m := &maquinaDalvik{tabla: tr}
	if texto, ok := m.textoDeId(int32(0x7f010000)); !ok || texto != "intermedia" {
		t.Errorf("textoDeId dio %q (ok=%v), y se esperaba «intermedia»", texto, ok)
	}
}

// TestReferenciaCicloNoInventaCadena: un ciclo entre dos ids corta sin texto. La rama de getString
// conserva su error, en vez de devolver una cadena vacía como si la tabla hubiera resuelto el id.
func TestReferenciaCicloNoInventaCadena(t *testing.T) {
	tr := tablaDeReferenciasDePrueba(t, []entradaEscribir{
		{clave: 0, valor: valorEscribir{tipo: tipoReferencia, datos: 0x7f010001}},
		{clave: 1, valor: valorEscribir{tipo: tipoReferencia, datos: 0x7f010000}},
	})
	m := &maquinaDalvik{tabla: tr, actividad: &objetoDalvik{
		clase: "Lcom/hola/referencias/MainActivity;", campos: map[string]any{}}}
	if texto, ok := m.textoDeId(int32(0x7f010000)); ok || texto != "" {
		t.Errorf("un ciclo devolvió %q (ok=%v), y no hay cadena en la tabla", texto, ok)
	}
	_, ok, err := m.intentaStub([]string{"Lcom/hola/referencias/MainActivity;"}, "getString",
		"(I)Ljava/lang/String;", []any{int32(0x7f010000)}, m.actividad)
	if err == nil || !ok || !strings.Contains(err.Error(), "la tabla no resuelve ese id como una cadena") {
		t.Errorf("getString ante un ciclo dio ok=%v err=%v", ok, err)
	}
}

// TestReferenciaIdInexistenteConservaElError: el id que frenó a NewPipe sigue sin resolverse si la
// tabla no lo contiene; el mensaje literal es el que había antes del cambio.
func TestReferenciaIdInexistenteConservaElError(t *testing.T) {
	tr := tablaDeReferenciasDePrueba(t, []entradaEscribir{
		{clave: 0, valor: valorEscribir{tipo: tipoCadena, datos: 0}},
	})
	const idNewPipe int32 = 0x7f1300e9
	m := &maquinaDalvik{tabla: tr, actividad: &objetoDalvik{
		clase: "Lcom/hola/referencias/MainActivity;", campos: map[string]any{}}}
	if texto, ok := m.textoDeId(idNewPipe); ok || texto != "" {
		t.Errorf("un id ausente devolvió %q (ok=%v)", texto, ok)
	}
	_, ok, err := m.intentaStub([]string{"Lcom/hola/referencias/MainActivity;"}, "getString",
		"(I)Ljava/lang/String;", []any{idNewPipe}, m.actividad)
	if err == nil || !ok {
		t.Fatalf("getString con un id ausente no dio el error esperado: ok=%v err=%v", ok, err)
	}
	if quiero := "getString(2131951849): la tabla no resuelve ese id como una cadena"; err.Error() != quiero {
		t.Errorf("error=%q, se esperaba %q", err.Error(), quiero)
	}
}

// TestReferenciaProfundidadMaximaConservaElError falsifica el guardián de previewinterprete.go:1523
// con doce referencias encadenadas, más que los ocho que permite profundidadMaxima. La última entrada
// sí es una cadena: sin el corte se devolvería, así que el test solo pasa si la profundidad para.
func TestReferenciaProfundidadMaximaConservaElError(t *testing.T) {
	const idNewPipe uint32 = 0x7f1300e9
	const indiceInicial = 0xe9
	const saltos = 12

	entradas := make([]entradaEscribir, indiceInicial+1)
	for i := range entradas {
		entradas[i] = entradaEscribir{clave: i, valor: valorEscribir{tipo: tipoCadena, datos: 0}}
	}
	for k := 0; k < saltos; k++ {
		actual := indiceInicial - k
		entradas[actual].valor = valorEscribir{tipo: tipoReferencia, datos: 0x7f130000 | uint32(actual-1)}
	}
	tr := tablaDeReferenciasDePruebaConTipo(t, 0x13, entradas)
	m := &maquinaDalvik{tabla: tr, actividad: &objetoDalvik{
		clase: "Lcom/hola/referencias/MainActivity;", campos: map[string]any{}}}

	if texto, ok := m.textoDeId(int32(idNewPipe)); ok || texto != "" {
		t.Errorf("una cadena de %d referencias devolvió %q (ok=%v), y debe cortar sin texto", saltos, texto, ok)
	}
	_, ok, err := m.intentaStub([]string{"Lcom/hola/referencias/MainActivity;"}, "getString",
		"(I)Ljava/lang/String;", []any{int32(idNewPipe)}, m.actividad)
	quiero := "getString(2131951849): la tabla no resuelve ese id como una cadena"
	if err == nil || !ok || err.Error() != quiero {
		t.Errorf("getString dio ok=%v err=%v; se esperaba %q", ok, err, quiero)
	}
}

// TestGetSelectedServiceEjecutaElPredicadoDelDex reproduce la cadena con la que
// ServiceHelper.getSelectedService pide un servicio en NewPipe:
// `ServiceList.SERVICES.stream().filter(lambda).findFirst().orElseThrow(...)`. El predicado es un
// cuerpo del dex (con el method_id corrupto `>;)I`, como en classes.dex) que compara el id del
// servicio con el objetivo capturado. La prueba captura el objeto que sale de la cadena y cambia
// el objetivo: si el resultado viniera de un nombre fijo o de una lista sin filtrar, el segundo
// caso no podría devolver el tercer servicio. Sin APK, sin ROM y sin pantalla inventada.
func TestGetSelectedServiceEjecutaElPredicadoDelDex(t *testing.T) {
	const claseFiltro = "Lprueba/FiltroServicio;"
	const claseServicio = "Lprueba/Servicio;"
	d := &dexFile{fields: []dexField{
		{owner: claseFiltro, typeOf: "I", name: "objetivo"},
		{owner: claseServicio, typeOf: "I", name: "id"},
	}}
	// v3 es `this` y v4 el elemento (registersSize 5, insSize 2). El cuerpo lee el objetivo del
	// predicado y el id del servicio, y devuelve 1 solo si son iguales.
	cuerpo := []uint16{
		0x3052, 0x0000, // iget v0, v3, Filtro.objetivo:I
		0x4152, 0x0001, // iget v1, v4, Servicio.id:I
		0x1032, 0x0004, // if-eq v0, v1, +4 -> la unidad 8
		0x0212, // const/4 v0, #0
		0x0228, // goto +2 -> la unidad 9
		0x1212, // const/4 v0, #1
		0x020f, // return v0
	}
	met := &metodoDalvik{nombre: "test", proto: "(Ljava/lang/Object;)Z", retorno: "Z", dex: d,
		item: &codeItem{registersSize: 5, insSize: 2,
			insnsSize: uint32(len(cuerpo)), insns: cuerpo}}
	m := nuevaMaquina(&programaDalvik{dex: d, clases: map[string]*claseDalvik{
		claseFiltro: {nombre: claseFiltro, super: "Ljava/lang/Object;",
			metodos: map[string]*metodoDalvik{">;)I(Ljava/lang/Object;)Z": met}},
	}}, nil)

	refStream := dexMethod{owner: "Lj$/util/Collection$-EL;", name: ", radius=",
		proto: dexProto{params: []string{"Ljava/util/Collection;"}, returnType: "Lj$/util/stream/Stream;"}}
	refFiltro := dexMethod{owner: "Lj$/util/stream/Stream;", name: "filter",
		proto: dexProto{params: []string{"Ljava/util/function/Predicate;"}, returnType: "Lj$/util/stream/Stream;"}}
	refPrimero := dexMethod{owner: "Lj$/util/stream/Stream;", name: "findFirst",
		proto: dexProto{returnType: "Lj$/util/Optional;"}}
	refOpcional := dexMethod{owner: "Lj$/util/Optional;", name: "orElseThrow",
		proto: dexProto{params: []string{"Ljava/util/function/Supplier;"}, returnType: "Ljava/lang/Object;"}}

	nuevoServicio := func(id int32) *objetoDalvik {
		return &objetoDalvik{clase: claseServicio, campos: map[string]any{claseServicio + ".id": id}}
	}
	uno, dos, tres := nuevoServicio(1), nuevoServicio(2), nuevoServicio(3)
	servicios := &objetoDalvik{clase: "Ljava/util/ArrayList;", campos: map[string]any{},
		lista: []any{uno, dos, tres}}
	predicado := &objetoDalvik{clase: claseFiltro,
		campos: map[string]any{claseFiltro + ".objetivo": int32(2)}}

	selecciona := func(objetivo int32) (any, error) {
		predicado.campos[claseFiltro+".objetivo"] = objetivo
		flujo, ok, err := m.intentaFlujoDesugado(&refStream, nil, []any{servicios})
		if err != nil || !ok {
			t.Fatalf("stream: ok=%v err=%v", ok, err)
		}
		filtrado, ok, err := m.intentaFlujoDesugado(&refFiltro, flujo, []any{predicado})
		if err != nil || !ok {
			t.Fatalf("filter: ok=%v err=%v", ok, err)
		}
		opcional, ok, err := m.intentaFlujoDesugado(&refPrimero, filtrado, nil)
		if err != nil || !ok {
			t.Fatalf("findFirst: ok=%v err=%v", ok, err)
		}
		valor, ok, err := m.intentaFlujoDesugado(&refOpcional, opcional, []any{nil})
		if !ok {
			t.Fatalf("orElseThrow no fue modelado para el objetivo %d", objetivo)
		}
		return valor, err
	}

	valor, err := selecciona(2)
	if err != nil || valor != dos {
		t.Fatalf("objetivo 2: getSelectedService devolvió %p con err=%v; se esperaba el servicio %p del dex",
			valor, err, dos)
	}
	valor, err = selecciona(3)
	if err != nil || valor != tres {
		t.Fatalf("objetivo 3: getSelectedService devolvió %p con err=%v; se esperaba el servicio %p del dex",
			valor, err, tres)
	}
	valor, err = selecciona(9)
	if err == nil || valor != nil {
		t.Fatalf("objetivo 9: getSelectedService inventó %p con err=%v; no hay servicio con ese id", valor, err)
	}
}

// snackbarFixtureB64 es una APK construida el 2026-11-28 con el AAR de Material 1.12.0 que ya está
// en caché (`~/.cache/apkc-deps/maven/com/google/android/material/material/1.12.0/`): javac 17
// compiló un `MainActivity.onCreate` que llama a `Snackbar.make(null, R.string.aviso, LENGTH_LONG)`
// y a `show()`, d8 dejó el method_id `Lcom/google/android/material/snackbar/Snackbar;.make` en el
// dex, y aapt2 enlazó el `resources.arsc` con `aviso = "Aviso desde recursos"` (0x7f010000). Viaja
// como texto, no como binario (regla 2). La recompilación está en
// `~/.cache/apkc-web/snackbar-cierre/fixture/`; esto solo fija sus bytes para la prueba.
const snackbarFixtureB64 = "UEsDBBQAAAAIAHlgfF1SvR5ymwIAACQHAAATAAAAQW5kcm9pZE1hbmlmZXN0LnhtbJWUzU5TQRiG3+kBWn6KgKD8xRDDwhgpmLAw7pCYaIIsRF1bKD8NFJr2QGDn2ngZXoBL1y69AC/CazDRZ77OodMTGnWa95z53u9n3vlmThOVtFyUnBY1MCCe3fEpmo+DeVABW+AAfACfwXcf4KR74AFYA29ADVyCj+AbGCpIS2AdvAdfwQ/wE/wCawk5YFAnqmpX+7ylAZ1iNbCE1n1dqqkztZQyr8GV8dWJ2cE61jvYltowZ3DSqC56mE2eNauV92xfrzJB7SqeQ6y0T91J7TFroKWOyv0+UXP/EJUp6u6yTJdfYfldbVAhZXYBUl3hTfQY/xqzArN107tj2XvU3jXlS5xPnU6lOsfyNYfMn14rK13b3cpFuFO0tIipW2/nc0zFNKWmNsWKa3rNG3pJHznlv+Tt4ffWoZ3kFcwWuW/J3dQLPddrO58qfWvSt3qI72rP50vTodMVuyFV67nveIU+9/ZGeqgjslMinmqVXxvvEbEN/G3bVa/2TuVV03PM23e0bXZvt8o9u1yxMzgxu2WqG5ZRh/f5qXW8GbRV7bZJs6bb7+7A9tbQM87Q16n1" +
	"uTf/k7MdfUnnsF7HCvC3ku/ZlfTIPmXnEjABxgrOLYBF0AStQefaQHhn7Q5Kvxm3eM94G/5LxPtx185nmt12xox91R1/ievrAjcIRkybkpHAFaO4+4Er2e3oxI0G/6yt0eGmAzeXy/Xz+YgbD3q3gq5M70LQW4j0JlHeTOCGcvWT0JN8Lb/Gkyjej6mwhovW8GMs7GEs0laM8sZv0OZrDIe84ewcutqm/NvXWg69y2rdCbWykekcjmLKN+h09p/TWW8i2nc+L6s3EvG3+9SbDPUmo3r5vIzP7yHj833K+Hzfk9zdze6o63On/wBQSwMEFAAAAAgAeWB8Xf+fzf6mAAAAOAIAAA4AAAByZXNvdXJjZXMuYXJzY92Rqw7CQBBFzy4pQSAQlYiVqAZZCX+AQGBLu4GGR8kuEBw/zQcwWwoFgUNxk8m9uzNmzmj6pBoUoYakPHItCYZWcTw9l74yhfWFNc7mJ+crLw1t1E1mrxJzKnYkWC5kkg5sJSd49vLO2bAUd/yrTANvptq/wHXMG1c+uXaFzlGYlMJo1cyP+H6HKMrCHdB6QFy31WtW6TlrnveEhdTkB3v1Wu8EvwNQSwMEFAAAAAgAdWB8XcArGyHtAgAAAAUAAAsAAABjbGFz" +
	"c2VzLmRleHWUS2/TQBDHZ20nLaG0aUpLDzxSQ8WlqZM0bdOmAkF7oMJVpbaK1OM63iRu/Aixk4ZXgQ8Ap54Q4hMgcUGcOSAkrkjc+AZcOHBAXGDW3jQBwUo/j3dmPPO35R2TdRPZhUX4/Gn5+eTW04WXH/YfvL0duN3i7LuD6td7EANoAkC3XEiBWLcUgEmI/KeR94iMfIP+GkbOEgAJ7R5aGxOO0U6h4yIyg1xFriN7iIU8Q14jH5GfyAV8JodsIDqyjewi+0gFsZAmQkR/lMXlQhwZEhpOIQmhcxQiPTymSNE+IfSOifukxOuR0EcwezysG+0VsY+LPa+TDC2BVNirlxdpIqL2iLDnlMhyfeNCG19nkCLGZkWcCAXfSVSryZugWt6fv+cPEun10gTyMCmTRylIkTvZGORgRHaTccwaHajz66TOUFhnCEkQGF17g688Gn07GXq9+TeKr1muFVwDsgmKrm9uwpROXbPlWaZGm03tRiWwOlZwtwQTJ37P1262XdNmg86OxQ61Ml5KcFmveI7GutRp2kzzXVppGLSlbVHL7Ze79O+knSt+0LLcWgmm/5NQAi2M1DyvhoFef4cGrGVRu5+5K25KMKOb1O5YDUx2vYAGludqW8wxWGvd" +
	"pr7P/BKk9APaoZpN3Zq2bRywSlCC8UHF8zwO8Z3IkjJIZR0UhzYYDHvueothf1D8uncIsQ612wxekKOjjeJ91UAZzDXVVdVkXXVORfFNyw5VZBzPZGHAaNcwVKd+plJnlYbfdnx1tUptn82pjuVmaNNSV/O5OdWv00wOH6EGpUZhacVYZIZZMM28YazkDJpl5lK1sJhfXq5SygoVilU7rOVjM3yoOL80n8+YrKM+BGmYTJwn03iKCJGePFaOZVl5FR4xBXdf5PD/GMOfKavAH2ts4P/p2d6MkP6aE71ZERuYE3HozwqSjnL4vJDFPT8LJBnl8LMrpaP6fJ4oaTjRBekoh581ORn5uda4yOHnDISfz7HfUEsBAhQDFAAAAAgAeWB8XVK9HnKbAgAAJAcAABMAAAAAAAAAAAAAAIABAAAAAEFuZHJvaWRNYW5pZmVzdC54bWxQSwECFAMUAAAACAB5YHxd/5/N/qYAAAA4AgAADgAAAAAAAAAAAAAAgAHMAgAAcmVzb3VyY2VzLmFyc2NQSwECFAMUAAAACAB1YHxdwCsbIe0CAAAABQAACwAAAAAAAAAAAAAApIGeAwAAY2xhc3Nlcy5kZXhQSwUGAAAAAAMAAwC2AAAAtAYAAAAA"

// TestSnackbarMakeDesdeRecursosSePublicaEnLaEjecucion cierra la frontera del Snackbar: el dex de
// la APK real de NewPipe trae siete `invoke-static` a `Snackbar.make`, pero ninguno está en el
// camino que el intérprete ejecuta desde `onCreate` (sonda con `println` en `invoca`, sin una sola
// línea). El AAR de Material en caché permite, en cambio, un fixture alcanzable: `make` guarda el
// texto del `resources.arsc` y `show()` lo publica en `ejecucion.snackbar`, sin dejar vista y sin
// entrar en la instantánea serializada (aviso efímero, no estado de la sesión).
func TestSnackbarMakeDesdeRecursosSePublicaEnLaEjecucion(t *testing.T) {
	apk, err := base64.StdEncoding.DecodeString(snackbarFixtureB64)
	if err != nil {
		t.Fatalf("el fixture no es base64: %v", err)
	}
	m, err := modeloVistaDeAPKConOpciones(apk, opcionesPreview{})
	if err != nil {
		t.Fatalf("el preview del fixture de Snackbar falló: %v", err)
	}
	if m.Ejecucion.Error != "" {
		t.Fatalf("la ejecución terminó con error %q; el Snackbar no se publicó", m.Ejecucion.Error)
	}
	const idAviso int32 = 0x7f010000
	desdeArsc, ok := m.Ejecucion.maquina.textoDeId(idAviso)
	if !ok || desdeArsc != "Aviso desde recursos" {
		t.Fatalf("el resources.arsc no entregó el texto del id %#08x: %q, %v", idAviso, desdeArsc, ok)
	}
	if m.Ejecucion.Snackbar != desdeArsc {
		t.Errorf("ejecucion.snackbar es %q y el resources.arsc dice %q", m.Ejecucion.Snackbar, desdeArsc)
	}
	linea := false
	for _, c := range m.Ejecucion.Consola {
		if c.Origen == "Snackbar" && c.Texto == desdeArsc {
			linea = true
		}
	}
	if !linea {
		t.Errorf("la consola no anotó el Snackbar: %+v", m.Ejecucion.Consola)
	}
	serializado, err := json.Marshal(capturaEstado(m.Ejecucion.maquina))
	if err != nil {
		t.Fatalf("la instantánea no se serializó: %v", err)
	}
	var instantanea map[string]json.RawMessage
	if err := json.Unmarshal(serializado, &instantanea); err != nil {
		t.Fatalf("la instantánea no se relee: %v", err)
	}
	if _, ok := instantanea["snackbar"]; ok {
		t.Error("el Snackbar entró en la instantánea; debe ser efímero, no persistido")
	}
	var conMaquina struct {
		Maquina map[string]json.RawMessage `json:"maquina"`
	}
	if err := json.Unmarshal(serializado, &conMaquina); err != nil {
		t.Fatalf("la máquina de la instantánea no se relee: %v", err)
	}
	if _, ok := conMaquina.Maquina["snackbar"]; ok {
		t.Error("la máquina serializada guarda el Snackbar; debe ser efímero, no persistido")
	}
}

// TestElCorteDeReentranciaDeInvokeConArgumentosNoSePierde falsifica la regresión de la tabla
// `parchesInvocacion`: si la entrada de `ComposableLambdaImpl.invoke` deja `parametros` en cero, el
// guard de aridad descarta el parche y el corte de reentrancia desaparece para `invoke(Object)` —
// algo que el código anterior a la consolidación sí hacía con dueño y nombre, sin mirar la aridad.
// Se siembra la cuenta en el tope (32): con el parche correcto `invoca` corta y devuelve nil,nil
// antes de buscar stubs; sin él sigue el despacho y entrega el cero del tipo de retorno.
func TestElCorteDeReentranciaDeInvokeConArgumentosNoSePierde(t *testing.T) {
	m := maquinaDeStubs()
	m.prog = &programaDalvik{clases: map[string]*claseDalvik{}}
	lambda := objDe("Landroidx/compose/runtime/internal/ComposableLambdaImpl;")
	// Un solo argumento: la aridad que el campo omitido convertía en 0 y hacía descartar el parche.
	proto := dexProto{params: []string{"Ljava/lang/Object;"}, returnType: "I"}
	d := &dexFile{methods: []dexMethod{{
		owner: "Landroidx/compose/runtime/internal/ComposableLambdaImpl;",
		name:  "invoke",
		proto: proto,
	}}}
	comp := m.composicionDe()
	comp.enLambda = map[*objetoDalvik]int{lambda: 32}

	res, err := m.invoca(0x6e, d, 0, []int{0, 1},
		[]any{lambda, cadenaObjeto("argumento")}, "")
	if err != nil {
		t.Fatalf("el corte de reentrancia devolvió error: %v", err)
	}
	if res != nil {
		t.Fatalf("invoke con argumentos no cortó: devolvió %#v en vez de nil", res)
	}
	if comp.enLambda[lambda] != 32 {
		t.Errorf("el corte movió la cuenta de reentrancia: %d (esperada 32)", comp.enLambda[lambda])
	}
}

// BenchmarkAvisa mide el coste de un aviso repetido: la primera llamada lo registra y las
// siguientes solo tienen que reconocerlo. Es el camino caliente de `avisa`, que el intérprete
// llama en cada instrucción aproximada.
func BenchmarkAvisa(b *testing.B) {
	m := nuevaMaquina(nil, nil)
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		m.avisa("benchmark repetido %d y %s", 7, "fijo")
	}
}

// BenchmarkBuscaMetodo mide el despacho de un método heredado a través de una jerarquía larga,
// con la misma firma pedida una y otra vez desde la clase más derivada.
func BenchmarkBuscaMetodo(b *testing.B) {
	const profundidad = 32
	clases := make(map[string]*claseDalvik, profundidad)
	for i := 0; i < profundidad; i++ {
		nombre := fmt.Sprintf("Lcom/bench/C%d;", i)
		cl := &claseDalvik{nombre: nombre, metodos: map[string]*metodoDalvik{}}
		if i < profundidad-1 {
			cl.super = fmt.Sprintf("Lcom/bench/C%d;", i+1)
		}
		if i == profundidad-1 {
			cl.metodos["buscado()I"] = &metodoDalvik{nombre: "buscado", proto: "()I"}
		}
		clases[nombre] = cl
	}
	m := nuevaMaquina(&programaDalvik{clases: clases}, nil)
	inicio := "Lcom/bench/C0;"
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if m.buscaMetodo(inicio, "buscado", "()I") == nil {
			b.Fatal("el método heredado no se encontró")
		}
	}
}

// DEX real: laboratorio/fixtures/semantica/src/com/apkc/semantic/Casos.java, javac17 --release 8 y D8 34.0.0.
// SHA256 8de5cddb0c7c18660e552ca72ccdb3ca205edb568cf3446ccd8f0a0d0d9081a8. Los resultados coinciden con Referencia.java en JVM17.
const dexExcepcionesOpcode = `ZGV4CjAzNQC9LbLK/WpYmAMDdAPaNqtfWQoTForS1hlUCAAAcAAAAHhWNBIAAAAAAAAAALQHAAAeAAAAcAAAAAoAAADoAAAABQAAABABAAABAAAATAEAABAAAABUAQAAAQAAANQBAABgBgAA9AEAAAIFAAAKBQAAFgUAABkFAAAdBQAAIAUAADsFAABnBQAAjgUAALYFAADYBQAA7AUAAAoGAAANBgAAEQYAABgGAAArBgAAPAYAAEsGAABXBgAAZgYAAHMGAACCBgAAlAYAAKIGAACvBgAAtQYAAL0GAADJBgAA0QYAAAIAAAAFAAAABgAAAAcAAAAIAAAACQAAAAoAAAALAAAADAAAAA0AAAACAAAAAAAAAAAAAAADAAAAAAAAAPwEAAAEAAAAAQAAAAAAAAAMAAAACAAAAAAAAAAEAAAACQAAAAAAAAABAAAADgAAAAEAAwAAAAAAAQAAAA8AAAABAAAAEAAAAAEAAAARAAAAAQAAABIAAAABAAAAEwAAAAEAAAAUAAAAAQAAABUAAAABAAAAFgAAAAEAAAAXAAAAAQAAABgAAAABAAQAGQAAAAEAAQAaAAAAAQACABsAAAABAAAAHAAAAAYAAwAAAAAAAQAAAAEAAAAGAAAAAAAAAAEAAAAAAAAAcAcAAAAAAAABAAAAAAAAALwEAAACAAAAEgARAAIAAAAAAAEAwAQAAA0AAABxAA0AAAAMABIRWQEAABLwDwANABMACgAPAAAAAAAAAAcAAQABAQUJBAAAAAEAAQDEBAAAEwAAABIQIwAJABLxcRAMAAEACgISQ0sDAAIPAQ0BEgFEAAAB2AAABQ8AAAAEAAAABwABAAEBAgwDAAAAAAABAMgEAAANAAAAcQALAAAADAASARJCSwIAARLwDwANABIwDwAAAAAAAAAIAAEAAQEFCgIAAAAAAAEAzAQAAAkAAAASAAcBHwEHACcADQATAAgADwAAAAEAAAAEAAEAAQEFBQIAAAABAAEA0AQAAA0AAAASECMBCQBxEAwAAAAKAEQAAQAPAA0AEkAPAAAAAQAAAAgAAQABAQMKAgAAAAAAAQDUBAAACwAAAHEACwAAAAwAEgFEAAABDwANABIgDwAAAAAAAAAHAAEAAQEFCAEAAAAAAAEA2AQAAAsAAABxAA0AAAAMAFIAAAAPAA0AEwAJAA8AAAAAAAAABgABAAEBBQcCAAAAAQABANwEAAALAAAAEvBxEAwAAAAKACMBCQAPAA0AEmAPAAAAAQAAAAYAAQABAQQIAQAAAAAAAQDgBAAACQAAAHEACwAAAAwAIQAPAA0AEhAPAAAAAAAAAAUAAQABAQUGAgAAAAAAAwDkBAAADgAAAHEADQAAAAwAHQAeABLwDwANAR4AJwENABJwDwAAAAAABQABAAUAAAAFAAQACgAAAAEAAQACAQULAAgAAAEAAQAAAAAA6AQAAAEAAAAPAAAABAAAAAAAAQDtBAAAEgAAABIgIwEJABMCCwASE0sCAQMdAUQCAQOwArECHgEPAg0AHgEnAAkAAAAIAAEAAQAPAAEAAAAAAAAA8QQAAAIAAAASABEAAQABAAEAAAD1BAAABAAAAHAQDwAAAA4ABQAOABAADgALAA4ACQAOAA4ADgAKAA4ACAAOAA8ADgAMAA4ABwAOAA0ADgAGAQAOABEADgAEAA4AAgAOAAAAAAEAAAAAAAY8aW5pdD4ACkNhc29zLmphdmEAAUkAAklJAAFMABlMY29tL2Fwa2Mvc2VtYW50aWMvQ2Fzb3M7ACpMamF2YS9sYW5nL0FycmF5SW5kZXhPdXRPZkJvdW5kc0V4Y2VwdGlvbjsAJUxqYXZhL2xhbmcvSW5kZXhPdXRPZkJvdW5kc0V4Y2VwdGlvbjsAJkxqYXZhL2xhbmcvTmVnYXRpdmVBcnJheVNpemVFeGNlcHRpb247ACBMamF2YS9sYW5nL051bGxQb2ludGVyRXhjZXB0aW9uOwASTGphdmEvbGFuZy9PYmplY3Q7ABxMamF2YS9sYW5nL1J1bnRpbWVFeGNlcHRpb247AAFWAAJbSQAFY2FtcG8AEWVzY3JpYmlyQ2FtcG9OdWxvAA9lc2NyaXR1cmFMaW1pdGUADWVzY3JpdHVyYU51bGEACmxhbnphck51bG8ADWxlY3R1cmFMaW1pdGUAC2xlY3R1cmFOdWxhAA1sZWVyQ2FtcG9OdWxvABBsb25naXR1ZE5lZ2F0aXZhAAxsb25naXR1ZE51bGEAC21vbml0b3JOdWxvAARudWxvAAZudW1lcm8ACm9iamV0b051bG8ABnZhbGlkbwCcAX5+RDh7ImJhY2tlbmQiOiJkZXgiLCJjb21waWxhdGlvbi1tb2RlIjoiZGVidWciLCJoYXMtY2hlY2tzdW1zIjpmYWxzZSwibWluLWFwaSI6MjMsInNoYS0xIjoiZmFjZWRmNDFiYmQyOGI1NjNkMWU5ZTA5YzVmNzJkN2M1Y2E1OThkNSIsInZlcnNpb24iOiI4LjIuMi1kZXYifQAAAQ8AAAAAgYAEpAkBCYgEAQnABAEJhAUBCbwFAQnsBQEJpAYBCdgGAQmMBwEJwAcBCfAHAQiQCQEIvAgBCPQDAQnQCA0AAAAAAAAAAQAAAAAAAAABAAAAHgAAAHAAAAACAAAACgAAAOgAAAADAAAABQAAABABAAAEAAAAAQAAAEwBAAAFAAAAEAAAAFQBAAAGAAAAAQAAANQBAAABIAAADwAAAPQBAAADIAAADwAAALwEAAABEAAAAQAAAPwEAAACIAAAHgAAAAIFAAAAIAAAAQAAAHAHAAAAEAAAAQAAALQHAAA=`

func TestExcepcionesOpcodeJava(t *testing.T) {
	datos, err := base64.StdEncoding.DecodeString(dexExcepcionesOpcode)
	if err != nil {
		t.Fatal(err)
	}
	d, err := readDex(datos)
	if err != nil {
		t.Fatal(err)
	}
	p, err := cargaPrograma(d)
	if err != nil {
		t.Fatal(err)
	}
	clase := "Lcom/apkc/semantic/Casos;"
	nombres := []string{"longitudNula", "lecturaNula", "escrituraNula", "lecturaLimite", "escrituraLimite", "longitudNegativa", "monitorNulo", "lanzarNulo", "leerCampoNulo", "escribirCampoNulo", "valido"}
	for i, n := range nombres {
		t.Run(n, func(t *testing.T) {
			m := nuevaMaquina(p, nil)
			met := p.clases[clase].metodos[n+"()I"]
			if met == nil {
				t.Fatal("método ausente")
			}
			got, err := m.ejecutaCuerpo(clase, met, nil, nil)
			if err != nil || got != int32(i+1) {
				t.Fatalf("%s: got %v err=%v; want %d", n, got, err, i+1)
			}
		})
	}
}

func TestD4PrivilegedActionYBits(t *testing.T) {
	fuente := `package p.q;
 import java.security.AccessController;
 import java.security.PrivilegedAction;
 public class Sonda { public static void main(String[] args){
  Object valor=AccessController.doPrivileged(new PrivilegedAction<Object>(){public Object run(){return "callback-real";}});
  System.out.println(valor);
  System.out.println(Long.numberOfTrailingZeros(0L));
  System.out.println(Long.numberOfTrailingZeros(1L << 63));
  System.out.println(Integer.numberOfLeadingZeros(1));
 }}`
	d, err := readDex(dexDeFuentes(t, fuenteJava{nombre: "Sonda.java", contenido: fuente}))
	if err != nil {
		t.Fatal(err)
	}
	res, _ := ejecutaOnCreate(d, nil, "Lp/q/Sonda;")
	if res.Error != "" {
		t.Fatal(res.Error)
	}
	var textos []string
	for _, c := range res.Capturas {
		textos = append(textos, c.Texto)
	}
	if strings.Join(textos, "|") != "callback-real|64|63|31" {
		t.Fatalf("capturas: %v", textos)
	}
}

func TestD4ValorStringDelDexPropietario(t *testing.T) {
	a := &dexFile{strings: []string{"uno", "principal"}}
	b := &dexFile{strings: []string{"otro", "secundario"}}
	if valorCodificadoDeDex(a, valueString, 1, 1) != "principal" || valorCodificadoDeDex(b, valueString, 1, 1) != "secundario" {
		t.Fatal("string_id no resuelto en su DEX")
	}
	if valorCodificadoDeDex(b, valueString, 99, 1) != nil {
		t.Fatal("índice inválido aceptado")
	}
}

func TestStatFsBloquesRomD7(t *testing.T) {
	r := &romDalvik{arbol: map[string]*romNodo{}}
	inicial := r.bloquesLibresStatFs()
	if inicial != bloquesTotalesRom {
		t.Fatal(inicial)
	}
	r.pone("/data", true, "")
	r.pone("/data/texto", false, "á")
	r.poneBinario("/data/bin", make([]byte, 4097))
	if got := r.bloquesLibresStatFs(); got != inicial-4 {
		t.Fatal(got)
	}
	r.poneBinario("/data/bin", make([]byte, 8192))
	if got := r.bloquesLibresStatFs(); got != inicial-4 {
		t.Fatal(got)
	}
	r.poneBinario("/data/bin", make([]byte, 8193))
	if got := r.bloquesLibresStatFs(); got != inicial-5 {
		t.Fatal(got)
	}
	r.borra("/data/bin")
	if got := r.bloquesLibresStatFs(); got != inicial-2 {
		t.Fatal(got)
	}
	r.borra("/data/texto")
	r.borra("/data")
	if got := r.bloquesLibresStatFs(); got != inicial {
		t.Fatal(got)
	}
}

func TestStatFsRestatYCuotaD7(t *testing.T) {
	m := maquinaDelContador(t)
	r, err := cargaRom("", []string{"android.permission.READ_EXTERNAL_STORAGE", "android.permission.WRITE_EXTERNAL_STORAGE"}, "")
	if err != nil {
		t.Fatal(err)
	}
	m.rom = r
	r.bloques = bloquesTotalesRom - r.bloquesLibresStatFs() + 2
	root := "/storage/emulated/0/Download"
	s := &objetoDalvik{clase: "Landroid/os/StatFs;", campos: map[string]any{}}
	call := func(o *objetoDalvik, name, proto string, args ...any) (any, error) {
		t.Helper()
		v, ok, err := m.intentaStub([]string{o.clase}, name, proto, args, o)
		if !ok {
			t.Fatalf("stub %s missing", name)
		}
		return v, err
	}
	must := func(o *objetoDalvik, name, proto string, args ...any) any {
		t.Helper()
		v, err := call(o, name, proto, args...)
		if err != nil {
			t.Fatal(name, err)
		}
		return v
	}
	must(s, "<init>", "(Ljava/lang/String;)V", cadenaObjeto(root))
	if got := must(s, "getAvailableBlocksLong", "()J"); got != int64(2) {
		t.Fatal(got)
	}
	f := &objetoDalvik{clase: "Ljava/io/FileOutputStream;", campos: map[string]any{}}
	must(f, "<init>", "(Ljava/lang/String;)V", cadenaObjeto(root+"/quota.bin"))
	must(f, "write", "([B)V", &arregloDalvik{tipo: "[B", bytes: make([]byte, 8192)})
	if got := r.bloquesLibresStatFs(); got != 0 {
		t.Fatal(got)
	}
	if got := must(s, "getAvailableBlocksLong", "()J"); got != int64(2) {
		t.Fatal("StatFs snapshot", got)
	}
	must(s, "restat", "(Ljava/lang/String;)V", cadenaObjeto("/sdcard/Download"))
	if got := must(s, "getAvailableBytes", "()J"); got != int64(0) {
		t.Fatal(got)
	}
	if _, err := call(f, "write", "(I)V", int32(1)); err == nil {
		t.Fatal("write exceeded quota")
	}
	if got := len(r.arbol[root+"/quota.bin"].bytes); got != 8192 {
		t.Fatal(got)
	}
	must(f, "close", "()V")
	r.borra(root + "/quota.bin")
	must(s, "restat", "(Ljava/lang/String;)V", cadenaObjeto(root))
	if got := must(s, "getFreeBytes", "()J"); got != int64(8192) {
		t.Fatal(got)
	}
}

func TestD9ResolucionDeclaracionCampos(t *testing.T) {
	parent := dexField{owner: "LParent;", name: "x", typeOf: "I"}
	childRef := dexField{owner: "LChild;", name: "x", typeOf: "I"}
	hidden := dexField{owner: "LHidden;", name: "x", typeOf: "I"}
	iface := dexField{owner: "LIface;", name: "s", typeOf: "I"}
	staticRef := dexField{owner: "LChild;", name: "s", typeOf: "I"}
	d := &dexFile{fields: []dexField{parent, childRef, hidden, iface, staticRef}}
	p := &programaDalvik{dex: d, clases: map[string]*claseDalvik{
		parent.owner:   {nombre: parent.owner, camposDeclarados: map[string]dexField{"x": parent}},
		childRef.owner: {nombre: childRef.owner, super: parent.owner, interfaces: []string{iface.owner}},
		hidden.owner:   {nombre: hidden.owner, super: childRef.owner, camposDeclarados: map[string]dexField{"x": hidden}},
		iface.owner:    {nombre: iface.owner, acceso: 0x0200, camposDeclarados: map[string]dexField{"s": iface}, camposEstaticos: map[string]bool{"s": true}, estaticos: map[string]any{claveCampo(iface): int32(17)}},
	}}
	m := nuevaMaquina(p, nil)
	o := &objetoDalvik{clase: hidden.owner, campos: map[string]any{}}
	if err := m.escribeCampo(d, 0, o, int32(42), false); err != nil {
		t.Fatal(err)
	}
	if err := m.escribeCampo(d, 2, o, int32(7), false); err != nil {
		t.Fatal(err)
	}
	if v, err := m.leeCampo(d, 1, o, false); err != nil || v != int32(42) {
		t.Fatalf("inherited = %v %v", v, err)
	}
	if v, err := m.leeCampo(d, 2, o, false); err != nil || v != int32(7) {
		t.Fatalf("hidden = %v %v", v, err)
	}
	if err := m.escribeCampo(d, 1, o, int32(99), false); err != nil {
		t.Fatal(err)
	}
	if v, err := m.leeCampo(d, 0, o, false); err != nil || v != int32(99) {
		t.Fatalf("alias write = %v %v", v, err)
	}
	if v, err := m.leeCampo(d, 4, nil, true); err != nil || v != int32(17) {
		t.Fatalf("interface static = %v %v", v, err)
	}
	if _, err := m.leeCampo(d, 4, o, false); err == nil {
		t.Fatal("instance access to static field accepted")
	}
}

func TestD9JavaSimpleEntriesConservanReferencias(t *testing.T) {
	m := nuevaMaquina(&programaDalvik{clases: map[string]*claseDalvik{}}, nil)
	key := &objetoDalvik{clase: "Ljava/lang/Object;", campos: map[string]any{}}
	val := &objetoDalvik{clase: "Ljava/lang/Object;", campos: map[string]any{}}
	for _, cl := range []string{"Ljava/util/AbstractMap$SimpleEntry;", "Ljava/util/AbstractMap$SimpleImmutableEntry;"} {
		t.Run(cl, func(t *testing.T) {
			entry := &objetoDalvik{clase: cl, campos: map[string]any{}}
			if _, ok, err := m.intentaStub([]string{cl}, "<init>", "(Ljava/lang/Object;Ljava/lang/Object;)V", []any{key, val}, entry); !ok || err != nil {
				t.Fatalf("constructor: %v %v", ok, err)
			}
			for name, want := range map[string]any{"getKey": key, "getValue": val} {
				v, ok, err := m.intentaStub([]string{"Ljava/util/Map$Entry;"}, name, "()Ljava/lang/Object;", nil, entry)
				if !ok || err != nil || v != want {
					t.Fatalf("%s: %v %v %v", name, v, ok, err)
				}
			}
			v, ok, err := m.intentaStub([]string{cl}, "setValue", "(Ljava/lang/Object;)Ljava/lang/Object;", []any{nil}, entry)
			if cl == "Ljava/util/AbstractMap$SimpleImmutableEntry;" {
				if !ok || err == nil {
					t.Fatalf("immutable setValue: %v %v", ok, err)
				}
			} else if !ok || err != nil || v != val || entry.campos["entrada.valor"] != nil {
				t.Fatalf("mutable setValue: %v %v %v", v, ok, err)
			}
		})
	}
}

func TestD9ClassModifiersDEX(t *testing.T) {
	p := &programaDalvik{clases: map[string]*claseDalvik{"LExample;": {acceso: 0x11}, "LPackage;": {acceso: 0x20}}}
	m := nuevaMaquina(p, nil)
	for desc, want := range map[string]int32{"LExample;": 0x11, "LPackage;": 0} {
		c := &objetoDalvik{clase: "Ljava/lang/Class;", campos: map[string]any{"Ljava/lang/Class;.$tipo": desc}}
		v, ok, err := m.intentaStub([]string{"Ljava/lang/Class;"}, "getModifiers", "()I", nil, c)
		if !ok || err != nil || v != want {
			t.Fatalf("%s: %v %v %v", desc, v, ok, err)
		}
	}
}

func TestD10ModifierJavaMasks(t *testing.T) {
	m := nuevaMaquina(&programaDalvik{}, nil)
	for i, name := range strings.Fields("Public Private Protected Static Final Synchronized Volatile Transient Native Interface Abstract Strict") {
		for _, flags := range []int32{0, 1 << i, 0xfff &^ (1 << i), 0xfff, -1} {
			v, ok, err := m.intentaStub([]string{"Ljava/lang/reflect/Modifier;"}, "is"+name, "(I)Z", []any{flags}, nil)
			if !ok || err != nil || v != boolAInt(flags&(1<<i) != 0) {
				t.Fatalf("%s flags=%x: %v %v %v", name, flags, v, ok, err)
			}
		}
	}
	if _, ok, _ := m.intentaStub([]string{"Lother/Modifier;"}, "isPublic", "(I)Z", []any{int32(1)}, nil); ok {
		t.Fatal("matched unrelated class")
	}
}

func TestD10ReflectionMultidex(t *testing.T) {
	const outer = "Lfixture/Outer;"
	const nested = "Lfixture/Outer$Nested;"
	const inner = "Lfixture/Outer$Inner;"
	const dollar = "Lfixture/Top$Dollar;"
	const local = "Lfixture/Outer$1Local;"
	const anon = "Lfixture/Outer$1;"
	a, err := dexDeClases([]classFull{{Name: outer, Super: "Ljava/lang/Object;", Access: 1, Inners: []classInner{{inner: nested, outer: outer, name: "Nested", access: 9}, {inner: inner, outer: outer, name: "Inner", access: 18}}}})
	if err != nil {
		t.Fatal(err)
	}
	b, err := dexDeClases([]classFull{
		{Name: nested, Super: "Ljava/lang/Object;", Access: 1, Inners: []classInner{{inner: nested, outer: outer, name: "Nested", access: 9}}},
		{Name: inner, Super: "Ljava/lang/Object;", Access: 16, Inners: []classInner{{inner: inner, outer: outer, name: "Inner", access: 18}}},
		{Name: dollar, Super: "Ljava/lang/Object;", Access: 1},
		{Name: local, Super: "Ljava/lang/Object;", Inners: []classInner{{inner: local, outer: outer, name: "Local"}}},
		{Name: anon, Super: "Ljava/lang/Object;", Inners: []classInner{{inner: anon}}, Anotaciones: []anotacion{{tipo: anotacionEnclosingClass, visibilidad: visibilidadSistema, elementos: []par{{elementoValue, valorTipo(outer)}}}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	d1, err := readDex(a)
	if err != nil {
		t.Fatal(err)
	}
	d2, err := readDex(b)
	if err != nil {
		t.Fatal(err)
	}
	p, err := cargaPrograma(d1, d2)
	if err != nil {
		t.Fatal(err)
	}
	m := nuevaMaquina(p, nil)
	for _, c := range []struct {
		desc                       string
		flags, member, local, anon int32
		enclosing                  string
	}{{outer, 1, 0, 0, 0, ""}, {nested, 9, 1, 0, 0, outer}, {inner, 18, 1, 0, 0, outer}, {dollar, 1, 0, 0, 0, ""}, {local, 0, 0, 1, 0, outer}, {anon, 0, 0, 0, 1, outer}} {
		obj := &objetoDalvik{clase: "Ljava/lang/Class;", campos: map[string]any{"Ljava/lang/Class;.$tipo": c.desc}}
		for _, probe := range []struct {
			name, proto string
			want        int32
		}{{"getModifiers", "()I", c.flags}, {"isMemberClass", "()Z", c.member}, {"isAnonymousClass", "()Z", c.anon}, {"isLocalClass", "()Z", c.local}} {
			got, ok, e := m.intentaStub([]string{"Ljava/lang/Class;"}, probe.name, probe.proto, nil, obj)
			if !ok || e != nil || got != probe.want {
				t.Fatalf("%s %s: %v %v %v", c.desc, probe.name, got, ok, e)
			}
		}
		for _, name := range []string{"getDeclaringClass", "getEnclosingClass"} {
			got, ok, e := m.intentaStub([]string{"Ljava/lang/Class;"}, name, "()Ljava/lang/Class;", nil, obj)
			want := c.enclosing
			if name == "getDeclaringClass" && c.member == 0 {
				want = ""
			}
			if !ok || e != nil || claseDeLiteral(got) != want {
				t.Fatalf("%s %s: %v %v %v", c.desc, name, got, ok, e)
			}
		}
	}
}

func TestD10ClassReferenceIdentity(t *testing.T) {
	mk := func(desc string) *objetoDalvik {
		return &objetoDalvik{clase: "Ljava/lang/Class;", campos: map[string]any{"Ljava/lang/Class;.$tipo": desc}}
	}
	a, b, c := mk("LA;"), mk("LA;"), mk("LB;")
	if !igualesDalvik(a, b) || igualesDalvik(a, c) || igualesDalvik(mk(""), mk("")) {
		t.Fatal("incorrect Class reference comparison")
	}
	b.clase, b.claseConcreta = "Ljava/lang/Object;", "Ljava/lang/Class;"
	if !igualesDalvik(a, b) {
		t.Fatal("cast lost class identity")
	}
	if igualesDalvik(&objetoDalvik{clase: "LA;"}, &objetoDalvik{clase: "LA;"}) {
		t.Fatal("ordinary object identity changed")
	}
}

// D11: API Android sobre el único volumen de la ROM, sin acceso al anfitrión.
func TestD11EnvironmentStorageVolume(t *testing.T) {
	m := maquinaDeStubs()
	m.prog = &programaDalvik{clases: map[string]*claseDalvik{}}
	r, err := cargaRom("", nil, "")
	if err != nil {
		t.Fatal(err)
	}
	m.rom = r
	// Un perfil distinto demuestra que no se fija el path de una app ni del host.
	r.almacen = "/guest/volume"
	r.alias = append(r.alias, romAlias{alias: "/virtualsd", canonico: r.almacen})
	r.pone(r.almacen, true, "")
	call := func(owner string, obj any, name, proto string, args ...any) any {
		t.Helper()
		v, ok, err := m.intentaStub([]string{owner}, name, proto, args, obj)
		if !ok || err != nil {
			t.Fatalf("%s.%s: %v %v", owner, name, ok, err)
		}
		return v
	}
	const env = "Landroid/os/Environment;"
	const file = "Ljava/io/File;"
	const manager = "Landroid/os/storage/StorageManager;"
	const volume = "Landroid/os/storage/StorageVolume;"
	root := call(env, nil, "getExternalStorageDirectory", "()Ljava/io/File;").(*objetoDalvik)
	if m.rutaDeFichero(root) != r.almacen {
		t.Fatal(root)
	}
	if got := textoDe(call("Ljava/lang/System;", nil, "getenv", "(Ljava/lang/String;)Ljava/lang/String;", cadenaObjeto("EXTERNAL_STORAGE"))); got != r.almacen {
		t.Fatal(got)
	}
	field, err := m.leeEstatico(dexField{owner: env, name: "DIRECTORY_DOWNLOADS", typeOf: "Ljava/lang/String;"})
	if err != nil || textoDe(field) != "Download" {
		t.Fatal(field, err)
	}
	before := len(r.arbol)
	d := call(env, nil, "getExternalStoragePublicDirectory", "(Ljava/lang/String;)Ljava/io/File;", field).(*objetoDalvik)
	if m.rutaDeFichero(d) != r.almacen+"/Download" || len(r.arbol) != before {
		t.Fatal(d, len(r.arbol), before)
	}
	if got := call(file, d, "mkdir", "()Z"); got != int32(0) {
		t.Fatal("getter granted access", got)
	}
	if got := textoDe(call(env, nil, "getExternalStorageState", "(Ljava/io/File;)Ljava/lang/String;", objetoDeRuta("/virtualsd/Download"))); got != "mounted" {
		t.Fatal(got)
	}
	if got := textoDe(call(env, nil, "getExternalStorageState", "(Ljava/io/File;)Ljava/lang/String;", objetoDeRuta("/guest/volume2"))); got != "unknown" {
		t.Fatal(got)
	}
	ctx := objDe("Landroid/content/Context;")
	sm := call(ctx.clase, ctx, "getSystemService", "(Ljava/lang/String;)Ljava/lang/Object;", cadenaObjeto("storage"))
	list := call(manager, sm, "getStorageVolumes", "()Ljava/util/List;").(*objetoDalvik)
	if len(list.lista) != 1 {
		t.Fatal(list.lista)
	}
	vol := list.lista[0]
	if got := m.rutaDeFichero(call(volume, vol, "getDirectory", "()Ljava/io/File;").(*objetoDalvik)); got != r.almacen {
		t.Fatal(got)
	}
	if got := call(volume, vol, "isPrimary", "()Z"); got != int32(1) {
		t.Fatal(got)
	}
	if got := call(volume, vol, "isRemovable", "()Z"); got != int32(0) {
		t.Fatal(got)
	}
	r.borra(r.almacen)
	if got := textoDe(call(env, nil, "getExternalStorageState", "()Ljava/lang/String;")); got != "removed" {
		t.Fatal(got)
	}
	if got := call(volume, vol, "getDirectory", "()Ljava/io/File;"); got != nil {
		t.Fatal(got)
	}
}

func TestD11CanonicalGuestPaths(t *testing.T) {
	m := maquinaDeStubs()
	m.prog = &programaDalvik{clases: map[string]*claseDalvik{}}
	r, err := cargaRom("", []string{"android.permission.READ_EXTERNAL_STORAGE", "android.permission.WRITE_EXTERNAL_STORAGE"}, "")
	if err != nil {
		t.Fatal(err)
	}
	m.rom = r
	m.apkPackage = "com.apkc.d11"
	root := r.almacen
	r.pone(root+"/Download/link", false, "")
	r.arbol[root+"/Download/link"].enlace = "../Documents"
	r.pone(root+"/Download/loop", false, "")
	r.arbol[root+"/Download/loop"].enlace = "loop"
	r.pone("/data/data/other.app/secret", false, "")
	r.arbol["/data/data/other.app/secret"].enlace = "/never/reveal"
	for input, want := range map[string]string{"/sdcard/Download/../Documents/./missing": root + "/Documents/missing", "/sdcard/Download/link/../Music": root + "/Music", "relative/../missing": "/missing", "/data/data/other.app/secret": "/data/data/other.app/secret"} {
		got, err := m.rutaCanonicaFile(input)
		if err != nil || got != want {
			t.Errorf("%q: %q %v; want %q", input, got, err, want)
		}
	}
	for _, input := range []string{"/sdcard/Download/loop", "/sdcard/\x00"} {
		if _, err := m.rutaCanonicaFile(input); err == nil {
			t.Error("accepted invalid path", input)
		}
	}
	const f = "Ljava/io/File;"
	call := func(o *objetoDalvik, name, proto string, args ...any) any {
		t.Helper()
		v, ok, err := m.intentaStub([]string{o.clase}, name, proto, args, o)
		if !ok || err != nil {
			t.Fatalf("%s %v %v", name, ok, err)
		}
		return v
	}
	rel := objetoDeRuta("a/../b")
	if got := textoDe(call(rel, "getAbsolutePath", "()Ljava/lang/String;")); got != "/a/../b" {
		t.Fatal(got)
	}
	if got := m.rutaDeFichero(call(rel, "getAbsoluteFile", "()Ljava/io/File;").(*objetoDalvik)); got != "/a/../b" {
		t.Fatal(got)
	}
	if got := call(rel, "isAbsolute", "()Z"); got != int32(0) {
		t.Fatal(got)
	}
	target := call(objetoDeRuta("/sdcard/Download/./d11.bin"), "getCanonicalFile", "()Ljava/io/File;").(*objetoDalvik)
	before := r.bloquesLibresStatFs()
	out := objDe("Ljava/io/FileOutputStream;")
	call(out, "<init>", "(Ljava/io/File;)V", target)
	call(out, "write", "([B)V", &arregloDalvik{tipo: "[B", bytes: []byte{65, 66, 67}})
	call(out, "close", "()V")
	if r.bloquesLibresStatFs() != before-1 {
		t.Fatal("incorrect allocation")
	}
	in := objDe("Ljava/io/FileInputStream;")
	call(in, "<init>", "(Ljava/io/File;)V", target)
	if got := call(in, "read", "()I"); got != int32(65) {
		t.Fatal(got)
	}
	call(in, "close", "()V")
	if got := call(target, "delete", "()Z"); got != int32(1) || r.bloquesLibresStatFs() != before {
		t.Fatal(got, "allocation not restored")
	}
	forbidden := objetoDeRuta("/etc/passwd")
	if got := call(forbidden, "exists", "()Z"); got != int32(0) {
		t.Fatal("host exposed", got)
	}
	_ = f
}

// D12: inventario virtual real del guion y registros de listeners, aislados por programa.
func TestD12InputManagerInventory(t *testing.T) {
	m := maquinaDeStubs()
	m.prog = &programaDalvik{clases: map[string]*claseDalvik{}}
	call := func(owner string, obj any, name, proto string, args ...any) any {
		t.Helper()
		v, ok, err := m.intentaStub([]string{owner}, name, proto, args, obj)
		if !ok || err != nil {
			t.Fatalf("%s.%s: %v %v", owner, name, ok, err)
		}
		return v
	}
	ctx := objDe("Landroid/content/Context;")
	manager := call(ctx.clase, ctx, "getSystemService", "(Ljava/lang/String;)Ljava/lang/Object;", cadenaObjeto("input"))
	if manager != m.gestorInputDalvik() {
		t.Fatal("identidad")
	}
	ids := func() *arregloDalvik {
		return call(inputManagerDalvik, manager, "getInputDeviceIds", "()[I").(*arregloDalvik)
	}
	if len(ids().datos) != 0 {
		t.Fatal("inventario no anunciado")
	}
	add := func(s string) {
		t.Helper()
		if err := m.cambiaInputDalvik(s); err != nil {
			t.Fatal(err)
		}
	}
	add("set:7:mouse")
	add("set:2:touch")
	if got := ids().datos; len(got) != 2 || got[0] != int32(2) || got[1] != int32(7) {
		t.Fatal(got)
	}
	d := call(inputManagerDalvik, manager, "getInputDevice", "(I)Landroid/view/InputDevice;", int32(7))
	if d != call(inputDeviceDalvik, nil, "getDevice", "(I)Landroid/view/InputDevice;", int32(7)) {
		t.Fatal("static lookup")
	}
	if call(inputDeviceDalvik, d, "supportsSource", "(I)Z", int32(0x2002)) != int32(1) || call(inputDeviceDalvik, d, "supportsSource", "(I)Z", int32(0x401)) != int32(0) {
		t.Fatal("source bits")
	}
	add("set:7:mouse")
	if d != m.prog.inputDevices[7] {
		t.Fatal("duplicated observation")
	}
	add("set:7:keyboard")
	if m.prog.inputDevices[7] == d || m.prog.inputDevices[7].campos["input.generation"] != int32(2) {
		t.Fatal("generation")
	}
	add("remove:7")
	if call(inputManagerDalvik, manager, "getInputDevice", "(I)Landroid/view/InputDevice;", int32(7)) != nil {
		t.Fatal("removed device")
	}
	other := nuevaMaquina(m.prog, nil)
	if other.gestorInputDalvik() != manager || len(other.prog.inputDevices) != 1 {
		t.Fatal("process inventory")
	}
	isolated := nuevaMaquina(&programaDalvik{}, nil)
	if isolated.gestorInputDalvik() == manager || len(isolated.prog.inputDevices) != 0 {
		t.Fatal("isolation")
	}
	for _, s := range []string{"set:0:mouse", "set:1:gamepad", "remove:2:mouse", "set:2147483648:touch", "abc"} {
		if _, _, err := parseInputDalvik(s); err == nil {
			t.Fatal(s)
		}
	}
}
func TestD12InputManagerListenerQueue(t *testing.T) {
	m := maquinaDeStubs()
	m.prog = &programaDalvik{clases: map[string]*claseDalvik{}}
	manager := m.gestorInputDalvik()
	listener := objDe("Ltest/Listener;")
	h := objDe("Landroid/os/Handler;")
	reg := func(l any) error {
		_, ok, err := m.intentaStub([]string{inputManagerDalvik}, "registerInputDeviceListener", "(Landroid/hardware/input/InputManager$InputDeviceListener;Landroid/os/Handler;)V", []any{l, h}, manager)
		if !ok {
			t.Fatal("register")
		}
		return err
	}
	if err := reg(nil); err == nil {
		t.Fatal("null listener")
	}
	if err := reg(listener); err != nil {
		t.Fatal(err)
	}
	if err := reg(listener); err != nil {
		t.Fatal(err)
	}
	if len(m.inputListeners) != 1 || m.inputListeners[0].handler != h {
		t.Fatal("duplicate or handler")
	}
	for _, s := range []string{"set:1:mouse", "set:1:mouse", "set:1:touch", "remove:1", "remove:1"} {
		if err := m.cambiaInputDalvik(s); err != nil {
			t.Fatal(err)
		}
	}
	if len(m.cola) != 3 || m.cola[0].origen != "InputManager.onInputDeviceAdded" || m.cola[1].origen != "InputManager.onInputDeviceChanged" || m.cola[2].origen != "InputManager.onInputDeviceRemoved" {
		t.Fatal("queue order")
	}
	_, ok, err := m.intentaStub([]string{inputManagerDalvik}, "unregisterInputDeviceListener", "(Landroid/hardware/input/InputManager$InputDeviceListener;)V", []any{listener}, manager)
	if !ok || err != nil || len(m.inputListeners) != 0 {
		t.Fatal(ok, err)
	}
	for _, task := range m.cola {
		if err := task.ejecuta(); err != nil {
			t.Fatal("cancelled callback executed", err)
		}
	}
	if err := m.cambiaInputDalvik("set:2:pen"); err != nil || len(m.cola) != 3 {
		t.Fatal("callback after unregister", err)
	}
}

func TestD13DebugInfoPositions(t *testing.T) {
	// line_start=10, no params, position at pc0,line10; advance pc2, advance line3, emit;
	// special opcode 0x1e advances pc1 and line+1; end sequence.
	d := &dexFile{raw: []byte{0, 10, 0, 14, 1, 2, 2, 3, 14, 30, 0}}
	it := &codeItem{debugInfoOff: 1}
	for _, c := range []struct {
		pc   int
		line int32
	}{{0, 10}, {1, 10}, {2, 13}, {3, 14}, {4, 14}} {
		if got := lineaTrazaDalvik(d, it, c.pc); got != c.line {
			t.Fatalf("pc %d: got %d want %d", c.pc, got, c.line)
		}
	}
	for _, off := range []uint32{0, 100, 9} {
		if got := lineaTrazaDalvik(d, &codeItem{debugInfoOff: off}, 0); got != -1 {
			t.Fatalf("invalid %d: %d", off, got)
		}
	}
}

func TestD13ManagedStackAndEmptySet(t *testing.T) {
	m := maquinaDeStubs()
	m.prog = &programaDalvik{clases: map[string]*claseDalvik{}}
	m.marcosTraza = []marcoTrazaDalvik{{clase: "Lfoo/Outer;", metodo: "outer"}, {clase: "Lfoo/Inner;", metodo: "inner"}}
	call := func(owner string, obj any, name, proto string, args ...any) any {
		t.Helper()
		v, ok, err := m.intentaStub([]string{owner}, name, proto, args, obj)
		if !ok || err != nil {
			t.Fatalf("%s %v %v", name, ok, err)
		}
		return v
	}
	const thread = "Ljava/lang/Thread;"
	const throwable = "Ljava/lang/Throwable;"
	const trace = "()[Ljava/lang/StackTraceElement;"
	th := call(thread, nil, "currentThread", "()Ljava/lang/Thread;")
	a := call(thread, th, "getStackTrace", trace).(*arregloDalvik)
	if len(a.datos) != 3 || a.datos[1].(*objetoDalvik).campos["StackTraceElement.metodo"] != "inner" || a.datos[2].(*objetoDalvik).campos["StackTraceElement.clase"] != "foo.Outer" {
		t.Fatal(a.datos)
	}
	if len(call(thread, objDe(thread), "getStackTrace", trace).(*arregloDalvik).datos) != 0 {
		t.Fatal("other thread got current stack")
	}
	ex := objDe("Ljava/lang/IllegalStateException;")
	m.guardaTrazaDalvik(ex)
	m.marcosTraza = nil
	snap := call(throwable, ex, "getStackTrace", trace).(*arregloDalvik)
	if len(snap.datos) != 2 {
		t.Fatal(snap)
	}
	snap.datos[0] = nil
	if call(throwable, ex, "getStackTrace", trace).(*arregloDalvik).datos[0] == nil {
		t.Fatal("mutable stack copy")
	}
	set := call("Ljava/util/Collections;", nil, "emptySet", "()Ljava/util/Set;")
	if set != call("Ljava/util/Collections;", nil, "emptySet", "()Ljava/util/Set;") {
		t.Fatal("identity")
	}
	if call("Ljava/util/Set;", set, "size", "()I") != int32(0) {
		t.Fatal("not empty")
	}
	_, ok, err := m.intentaStub([]string{"Ljava/util/Set;"}, "add", "(Ljava/lang/Object;)Z", []any{cadenaObjeto("x")}, set)
	if !ok || excepcionDe(err) == nil || excepcionDe(err).tipo != "Ljava/lang/UnsupportedOperationException;" {
		t.Fatal(err)
	}
	if call("Ljava/util/Set;", set, "isEmpty", "()Z") != int32(1) {
		t.Fatal("mutated")
	}
	f := dexField{owner: "Ljava/nio/charset/StandardCharsets;", name: "UTF_8", typeOf: "Ljava/nio/charset/Charset;"}
	c, e := m.leeEstatico(f)
	c2, e2 := m.leeEstatico(f)
	if e != nil || e2 != nil || c == nil || c != c2 {
		t.Fatal(c, e, e2)
	}
	if textoDe(call(f.typeOf, c, "name", "()Ljava/lang/String;")) != "UTF-8" {
		t.Fatal("charset")
	}
}

func TestD14FuenteDeTrazaYReplaceChar(t *testing.T) {
	raw := make([]byte, 64)
	// class_def.source_file_idx=1; DBG_SET_FILE overrides it only for positions emitted later.
	dexLittleEndian.PutUint32(raw[16:20], 1)
	copy(raw[32:], []byte{10, 0, 14, 1, 2, 9, 3, 14, 0})
	d := &dexFile{raw: raw, classes: []dexClass{{name: "Lpkg/Clase;"}}, strings: []string{"unrelated", "Original.kt", "Otro.java"}, tableOff: map[string][2]uint32{"class_defs": {1, 0}}}
	file, ok := archivoFuenteDex(d, "Lpkg/Clase;")
	if !ok || file != "Original.kt" {
		t.Fatal(file, ok)
	}
	it := &codeItem{debugInfoOff: 32}
	for _, tc := range []struct {
		pc   int
		file string
	}{{0, "Original.kt"}, {1, "Original.kt"}, {2, "Otro.java"}} {
		line, got, ok := posicionTrazaDalvik(d, it, tc.pc, file, true)
		if line != 10 || !ok || got != tc.file {
			t.Fatal(tc, line, got, ok)
		}
	}
	dexLittleEndian.PutUint32(raw[16:20], 0xffffffff)
	if _, ok := archivoFuenteDex(d, "Lpkg/Clase;"); ok {
		t.Fatal("NO_INDEX returned a file")
	}
	m := maquinaDeStubs()
	original := cadenaObjeto("a.b.ñ😀")
	call := func(a, b int32) any {
		v, ok, err := m.intentaStub([]string{"Ljava/lang/String;"}, "replace", "(CC)Ljava/lang/String;", []any{a, b}, original)
		if !ok || err != nil {
			t.Fatal(ok, err)
		}
		return v
	}
	if v := call('.', '/'); textoDe(v) != "a/b/ñ😀" {
		t.Fatal(v)
	}
	if v := call('ñ', 'é'); textoDe(v) != "a.b.é😀" {
		t.Fatal(v)
	}
	if v := call('x', 'q'); v != original {
		t.Fatal("no match lost identity")
	}
	if v := call('a', 'a'); v != original {
		t.Fatal("same char lost identity")
	}
}

// D15: the wrapper TYPE fields are primitive Class objects, not the wrapper class.
func TestD15PrimitiveClassFields(t *testing.T) {
	m := maquinaDeStubs()
	call := func(obj any, name, proto string) any {
		t.Helper()
		v, ok, err := m.intentaStub([]string{"Ljava/lang/Class;"}, name, proto, nil, obj)
		if !ok || err != nil {
			t.Fatalf("%s: %v %v", name, ok, err)
		}
		return v
	}
	for _, tc := range []struct{ wrapper, desc, name string }{
		{"Boolean", "Z", "boolean"}, {"Byte", "B", "byte"}, {"Character", "C", "char"}, {"Short", "S", "short"}, {"Integer", "I", "int"}, {"Long", "J", "long"}, {"Float", "F", "float"}, {"Double", "D", "double"}, {"Void", "V", "void"},
	} {
		f := dexField{owner: "Ljava/lang/" + tc.wrapper + ";", name: "TYPE", typeOf: "Ljava/lang/Class;"}
		v, err := m.leeEstatico(f)
		again, e := m.leeEstatico(f)
		if err != nil || e != nil || v == nil || v != again || claseDeLiteral(v) != tc.desc {
			t.Fatalf("%s: %v %v %v", tc.wrapper, v, err, e)
		}
		if call(v, "isPrimitive", "()Z") != int32(1) || call(v, "isArray", "()Z") != int32(0) || call(v, "getComponentType", "()Ljava/lang/Class;") != nil {
			t.Fatal(tc)
		}
		for _, name := range []string{"getName", "getCanonicalName", "getSimpleName"} {
			if textoDe(call(v, name, "()Ljava/lang/String;")) != tc.name {
				t.Fatal(tc, name)
			}
		}
	}
	f := dexField{owner: "Ljava/lang/String;", name: "TYPE", typeOf: "Ljava/lang/Class;"}
	m.prog = &programaDalvik{clases: map[string]*claseDalvik{}}
	if v, e := m.leeEstatico(f); e != nil || v != nil {
		t.Fatal("invented String.TYPE", v, e)
	}
	array := &objetoDalvik{clase: "Ljava/lang/Class;", campos: map[string]any{"Ljava/lang/Class;.$tipo": "[[I"}}
	if call(array, "isArray", "()Z") != int32(1) || call(array, "isPrimitive", "()Z") != int32(0) || textoDe(call(array, "getName", "()Ljava/lang/String;")) != "[[I" || textoDe(call(array, "getCanonicalName", "()Ljava/lang/String;")) != "int[][]" {
		t.Fatal("array class")
	}
	comp := call(array, "getComponentType", "()Ljava/lang/Class;")
	if claseDeLiteral(comp) != "[I" || call(comp, "getComponentType", "()Ljava/lang/Class;") != m.clasePrimitiva("I") {
		t.Fatal("component type")
	}
}

func TestD15WindowAttachedInflate(t *testing.T) {
	m := maquinaDeStubs()
	m.prog = &programaDalvik{clases: map[string]*claseDalvik{}}
	call := func(owner string, obj any, name, proto string, args ...any) any {
		t.Helper()
		v, ok, e := m.intentaStub([]string{owner}, name, proto, args, obj)
		if !ok || e != nil {
			t.Fatalf("%s %s: %v %v", owner, name, ok, e)
		}
		return v
	}
	const group = "Landroid/view/ViewGroup;"
	const view = "Landroid/view/View;"
	const window = "Landroid/view/Window;"
	const inflater = "Landroid/view/LayoutInflater;"
	w := &objetoDalvik{clase: window, campos: map[string]any{}}
	root := &objetoDalvik{clase: group, campos: map[string]any{}, id: 0x01020002}
	i := &objetoDalvik{clase: inflater, campos: map[string]any{}}
	call(window, w, "setContentView", "(Landroid/view/View;)V", root)
	if v := call(inflater, i, "inflate", "(ILandroid/view/ViewGroup;)Landroid/view/View;", int32(42), root); v != root || len(root.hijosCodigo) != 1 || m.layoutID != 42 {
		t.Fatal("attach return, tree or layout", v)
	}
	a := root.hijosCodigo[0]
	a.id = 11
	if a.campos[clavePadreVista] != root || call(window, w, "findViewById", "(I)Landroid/view/View;", int32(11)) != a {
		t.Fatal("window lookup did not reach attached child")
	}
	b := call(inflater, i, "inflate", "(ILandroid/view/ViewGroup;Z)Landroid/view/View;", int32(43), root, int32(0)).(*objetoDalvik)
	if b == root || b == a || len(root.hijosCodigo) != 1 || b.campos[clavePadreVista] != nil || m.layoutID != 42 {
		t.Fatal("detached inflation mutated root")
	}
	call(group, root, "removeAllViews", "()V")
	if len(root.hijosCodigo) != 0 || a.campos[clavePadreVista] != nil {
		t.Fatal("old children remain attached")
	}
	if v := call(inflater, i, "inflate", "(ILandroid/view/ViewGroup;Z)Landroid/view/View;", int32(44), root, int32(1)); v != root || len(root.hijosCodigo) != 1 || root.hijosCodigo[0] == a || m.layoutID != 44 {
		t.Fatal("second attach")
	}
	callback := &objetoDalvik{clase: "Landroid/view/Window$Callback;", campos: map[string]any{}}
	call(window, w, "setCallback", "(Landroid/view/Window$Callback;)V", callback)
	if call(window, w, "getCallback", "()Landroid/view/Window$Callback;") != callback {
		t.Fatal("callback not retained")
	}
}

func TestD16ColorStateOrder(t *testing.T) {
	c := colorListD16{{[]int32{-1}, 10}, {[]int32{1, 2}, 20}, {[]int32{1}, 30}, {nil, 40}}
	for _, tc := range []struct {
		states []int32
		want   int32
	}{{nil, 10}, {[]int32{2}, 10}, {[]int32{1, 2}, 20}, {[]int32{1}, 30}} {
		if got := c.colorFor(tc.states, 99); got != tc.want {
			t.Errorf("states %v: got %d want %d", tc.states, got, tc.want)
		}
	}
	if c.defaultColor() != 40 {
		t.Fatal("default wildcard")
	}
	if (colorListD16{{[]int32{1}, 20}}).colorFor(nil, 99) != 99 {
		t.Fatal("fallback")
	}
}

func TestD16HandlerQueueIdentity(t *testing.T) {
	m := maquinaDeStubs()
	loop := m.looperPrincipalSintetico()
	h, ok, e := m.asyncHandlerD16("("+looperD16+")"+handlerD16, []any{loop})
	if e != nil || !ok {
		t.Fatal(h, ok, e)
	}
	async := h.(*objetoDalvik)
	sync := &objetoDalvik{clase: handlerD16}
	if e = m.initHandlerD16(sync, "("+looperD16+")V", []any{loop}, false); e != nil {
		t.Fatal(e)
	}
	a := &objetoDalvik{clase: "Landroid/os/Message;"}
	b := &objetoDalvik{clase: a.clase}
	if _, _, e = m.enqueueMessageD16(async, a, 15); e != nil {
		t.Fatal(e)
	}
	if _, _, e = m.enqueueMessageD16(sync, b, 0); e != nil {
		t.Fatal(e)
	}
	if a.campos["message.async"] != true || b.campos["message.async"] == true || a.campos["message.target"] != async || async.campos["handler.looper"] != loop {
		t.Fatal("message/looper identity")
	}
	if len(m.cola) != 2 || m.cola[0].handler != async || m.cola[1].message != b {
		t.Fatal("queue identity")
	}
	if _, _, e = m.enqueueMessageD16(async, a, 0); e == nil {
		t.Fatal("duplicate message accepted")
	}
	if _, _, e = m.asyncHandlerD16("("+looperD16+")"+handlerD16, []any{nil}); e == nil {
		t.Fatal("null looper accepted")
	}
}

const fuenteListenersDeTexto = `package com.hola.contador;
import android.app.*;
import android.os.*;
import android.text.*;
import android.view.*;
import android.widget.*;
public class MainActivity extends Activity {
    EditText nombre;
    TextWatcher primero;
    TextWatcher segundo;
    public void onCreate(Bundle state) {
        super.onCreate(state);
        setContentView(R.layout.main);
        nombre = (EditText) findViewById(R.id.nombre);
        primero = new TextWatcher() {
            public void beforeTextChanged(CharSequence s, int start, int count, int after) { System.out.println("A-before"); }
            public void onTextChanged(CharSequence s, int start, int before, int count) { System.out.println("A-on"); }
            public void afterTextChanged(Editable s) { System.out.println("A-after"); }
        };
        segundo = new TextWatcher() {
            public void beforeTextChanged(CharSequence s, int start, int count, int after) { System.out.println("B-before"); }
            public void onTextChanged(CharSequence s, int start, int before, int count) { System.out.println("B-on"); }
            public void afterTextChanged(Editable s) { System.out.println("B-after"); }
        };
        nombre.addTextChangedListener(primero);
        nombre.addTextChangedListener(segundo);
        nombre.removeTextChangedListener(primero);
    }
}
`

func TestListenerEventoEsSnapshotReadOnlyYQuitarTextWatcherEsEfectivo(t *testing.T) {
	manifiesto, err := escribeAXML(manifiestoConActividad(".MainActivity"))
	if err != nil {
		t.Fatal(err)
	}
	layout, err := escribeAXML(layoutDeEntrada())
	if err != nil {
		t.Fatal(err)
	}
	tabla := tablaDeEntrada()
	arsc, err := escribeTablaRecursos(tabla)
	if err != nil {
		t.Fatal(err)
	}
	r, err := rDeTabla(tabla)
	if err != nil {
		t.Fatal(err)
	}
	apk := zipDeEntradas(t, map[string][]byte{
		"AndroidManifest.xml": manifiesto,
		"resources.arsc":      arsc,
		"res/layout/main.xml": layout,
		"classes.dex": dexDeFuentes(t,
			fuenteJava{nombre: "R.java", contenido: r},
			fuenteJava{nombre: "MainActivity.java", contenido: fuenteListenersDeTexto}),
	})
	reposo, err := modeloVistaDeAPKConEventos(apk, "", true, nil)
	if err != nil {
		t.Fatalf("el APK fixture no se ejecutó: %v", err)
	}
	if reposo.Ejecucion == nil {
		t.Fatal("no hay resultado de ejecución")
	}
	var textEvents []listenerEventoVista
	for _, row := range reposo.Ejecucion.OyentesEvento {
		if row.ID == "id/nombre" {
			textEvents = append(textEvents, row)
		}
	}
	if len(textEvents) != 3 {
		t.Fatalf("se esperaban solo los 3 métodos del watcher restante, hay %+v", textEvents)
	}
	for _, row := range textEvents {
		if row.Origen != "addTextChangedListener" || !strings.Contains(row.Clase, "MainActivity$") ||
			row.ClaseOyente != row.Clase ||
			row.Archivo != "MainActivity.java" || row.Linea < 1 {
			t.Errorf("fila de watcher sin clase DEX o ubicación exacta: %+v", row)
		}
	}
	for _, want := range []string{"beforeTextChanged", "onTextChanged", "afterTextChanged"} {
		found := false
		for _, row := range textEvents {
			if row.Metodo == want {
				found = true
			}
		}
		if !found {
			t.Errorf("no se publicó el método efectivo %s: %+v", want, textEvents)
		}
	}
	antes := reposo.Ejecucion.GeneracionOyentes
	conTeclado, err := modeloVistaDeAPKConEventos(apk, "", true, []eventoUsuario{{Tipo: "escribir", Dato: "id/nombre/hola"}})
	if err != nil {
		t.Fatal(err)
	}
	if conTeclado.Ejecucion.GeneracionOyentes != antes {
		t.Errorf("leer o entregar texto cambió la generación de registros: %d -> %d", antes, conTeclado.Ejecucion.GeneracionOyentes)
	}
	consola := consolaDeEntrada(conTeclado.Ejecucion)
	if strings.Contains(consola, "A-") || !strings.Contains(consola, "B-before") ||
		!strings.Contains(consola, "B-on") || !strings.Contains(consola, "B-after") {
		t.Errorf("removeTextChangedListener no quitó solo A: %q", consola)
	}
	sesion, err := nuevaSesionPreview(apk, "", "")
	if err != nil {
		t.Fatalf("la sesión viva del APK fixture no inicia: %v", err)
	}
	sesion.actualizaRes()
	primeraGeneracion, primeraCantidad := sesion.res.GeneracionOyentes, len(sesion.res.OyentesEvento)
	sesion.actualizaRes()
	if primeraCantidad != 3 || len(sesion.res.OyentesEvento) != primeraCantidad ||
		sesion.res.GeneracionOyentes != primeraGeneracion {
		t.Errorf("dos lecturas de una sesión cambiaron o duplicaron listeners: primero=%d/%d ahora=%d/%d",
			primeraGeneracion, primeraCantidad, sesion.res.GeneracionOyentes, len(sesion.res.OyentesEvento))
	}
}

func TestListenerEventoNoAnunciaAndroidOnClickSinMetodoResoluble(t *testing.T) {
	const fuente = `package com.hola.contador;
import android.app.*;
import android.os.*;
public class MainActivity extends Activity {
    public void onCreate(Bundle state) { super.onCreate(state); setContentView(R.layout.main); }
}
`
	manifiesto, err := escribeAXML(manifiestoConActividad(".MainActivity"))
	if err != nil {
		t.Fatal(err)
	}
	layout, err := escribeAXML(layoutConOnClickDeclarativo())
	if err != nil {
		t.Fatal(err)
	}
	arsc, err := escribeTablaRecursos(tablaDelContador())
	if err != nil {
		t.Fatal(err)
	}
	apk := zipDeEntradas(t, map[string][]byte{
		"AndroidManifest.xml": manifiesto,
		"resources.arsc":      arsc,
		"res/layout/main.xml": layout,
		"classes.dex": dexDeFuentes(t,
			fuenteJava{nombre: "R.java", contenido: rContador(t)},
			fuenteJava{nombre: "MainActivity.java", contenido: fuente}),
	})
	modelo, err := modeloVistaDeAPKConPulsos(apk, "", true, nil)
	if err != nil {
		t.Fatalf("el APK con callback XML inválido no se inspecciona: %v", err)
	}
	if modelo.Ejecucion == nil || len(modelo.Ejecucion.OyentesEvento) != 0 || len(modelo.Ejecucion.Oyentes) != 0 {
		t.Fatalf("se anunció un callback XML que no se resolvió: %+v", modelo.Ejecucion)
	}
	if len(modelo.Ejecucion.Avisos) == 0 || !strings.Contains(strings.Join(modelo.Ejecucion.Avisos, "\n"), "android:onClick") {
		t.Errorf("faltó diagnóstico del método XML inválido: %+v", modelo.Ejecucion.Avisos)
	}
}

const fuenteDosVistasMismoID = `package com.hola.contador;
import android.app.*;
import android.os.*;
import android.view.*;
import android.widget.*;
public class MainActivity extends Activity {
    LinearLayout root;
    public void onCreate(Bundle state) {
        super.onCreate(state);
        root = new LinearLayout(this);
        root.setId(R.id.grupo);
        Button primero = new Button(this);
        primero.setId(R.id.enviar);
        root.addView(primero);
        Button segundo = new Button(this);
        segundo.setId(R.id.enviar);
        root.addView(segundo);
        Button sinId = new Button(this);
        root.addView(sinId);
        setContentView(root);
        primero.setOnClickListener(new View.OnClickListener() {
            public void onClick(View v) { System.out.println("A"); }
        });
        segundo.setOnClickListener(new View.OnClickListener() {
            public void onClick(View v) { System.out.println("B"); }
        });
        sinId.setOnClickListener(new View.OnClickListener() {
            public void onClick(View v) { System.out.println("C"); }
        });
    }
}
`

func apkDeVistasMismoID(t *testing.T, fuente string) []byte {
	t.Helper()
	manifiesto, err := escribeAXML(manifiestoConActividad(".MainActivity"))
	if err != nil {
		t.Fatal(err)
	}
	tabla := tablaDeEntrada()
	arsc, err := escribeTablaRecursos(tabla)
	if err != nil {
		t.Fatal(err)
	}
	r, err := rDeTabla(tabla)
	if err != nil {
		t.Fatal(err)
	}
	return zipDeEntradas(t, map[string][]byte{
		"AndroidManifest.xml": manifiesto,
		"resources.arsc":      arsc,
		"classes.dex": dexDeFuentes(t,
			fuenteJava{nombre: "R.java", contenido: r},
			fuenteJava{nombre: "MainActivity.java", contenido: fuente}),
	})
}

func TestListenersDistintasInstanciasNoSePisanPorResourceID(t *testing.T) {
	apk := apkDeVistasMismoID(t, fuenteDosVistasMismoID)
	eventos := []eventoUsuario{
		{Tipo: "pulsar", Dato: "id/grupo:0"},
		{Tipo: "pulsar", Dato: "id/grupo:1"},
		{Tipo: "pulsar", Dato: "id/grupo:2"},
	}
	modelo, err := modeloVistaDeAPKConEventos(apk, "", true, eventos)
	if err != nil {
		t.Fatalf("no se entregaron los clics a sus vistas originales: %v", err)
	}
	consola := consolaDeEntrada(modelo.Ejecucion)
	if !strings.Contains(consola, "A") || !strings.Contains(consola, "B") || !strings.Contains(consola, "C") {
		t.Fatalf("los callbacks de vistas con id repetido o sin id se perdieron: %q", consola)
	}
	selecciones := map[string]bool{}
	for _, row := range modelo.Ejecucion.OyentesEvento {
		if row.Evento != "click" {
			continue
		}
		if !row.Seleccionable || !strings.HasPrefix(row.DestinoSeleccion, "vista-codigo-0.") || row.InstanciaVista == 0 {
			t.Errorf("la vista programática no tiene selección por identidad exacta: %+v", row)
		}
		selecciones[row.DestinoSeleccion] = true
	}
	if len(selecciones) != 3 {
		t.Errorf("los tres objetos View no tienen tres destinos únicos: %v", selecciones)
	}
}

func TestListenerDeVistaDesconectadaNoQuedaSeleccionable(t *testing.T) {
	fuente := strings.Replace(fuenteDosVistasMismoID,
		"        sinId.setOnClickListener(new View.OnClickListener() {",
		"        root.removeView(primero);\n        sinId.setOnClickListener(new View.OnClickListener() {", 1)
	modelo, err := modeloVistaDeAPKConEventos(apkDeVistasMismoID(t, fuente), "", true, nil)
	if err != nil {
		t.Fatalf("el APK con vista retirada no se ejecuta: %v", err)
	}
	retirada := 0
	for _, row := range modelo.Ejecucion.OyentesEvento {
		if row.Metodo == "onClick" && row.ClaseOyente != "" && !row.Seleccionable {
			retirada++
			if row.MotivoNoSeleccion != "vista-sin-ruta-activa" &&
				row.MotivoNoSeleccion != "id-de-vista-duplicado-sin-ruta-de-instancia" {
				t.Errorf("la vista retirada no explica la falta de destino: %+v", row)
			}
		}
	}
	if retirada != 1 {
		t.Errorf("se esperó una fila informativa no seleccionable para la instancia retirada, hay %d: %+v",
			retirada, modelo.Ejecucion.OyentesEvento)
	}
}
