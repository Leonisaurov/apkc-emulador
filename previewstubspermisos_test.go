package main

// Los dos avisos que destaparon las APK de `chatbt` y `lienzo`, medidos sobre el binario 46a9a792:
// `checkSelfPermission` devolvía el cero de I sin que nadie lo dijera, e `invalidate` el cero de V.
// Ahora la ROM tiene un solo usuario y deniega por defecto: `checkSelfPermission` devuelve
// PERMISSION_DENIED (-1) salvo que la sesión conceda el permiso con `--permiso`. `requestPermissions`
// publica la petición en los avisos y entrega el resultado al `onRequestPermissionsResult` de la
// actividad con ese mismo estado, sin abrir diálogo ni conceder nada por su cuenta. La radio
// Bluetooth también lee la ROM: sin permiso no se anuncia como encendida. `invalidate` no deja
// huella: el modelo dibuja el `onDraw` una sola vez al construir la pantalla, con una instancia
// nueva, así que programar un redibujado sería inventar un efecto que no se puede medir. La
// falsificación apaga los stubs y exige que el aviso aparezca por la vía real de `invoca`.

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

// maquinaDePermisos monta la jerarquía mínima del dex para que `invoca` llegue a los stubs: la
// actividad de `chatbt` cuelga de Activity y la vista de `lienzo` cuelga de View.
func maquinaDePermisos() (*maquinaDalvik, *objetoDalvik, *objetoDalvik) {
	m := maquinaDeStubs()
	m.prog = &programaDalvik{clases: map[string]*claseDalvik{
		"Lcom/hola/chatbt/MainActivity;": {
			nombre: "Lcom/hola/chatbt/MainActivity;", super: "Landroid/app/Activity;",
		},
		"Lcom/hola/lienzo/Lienzo;": {
			nombre: "Lcom/hola/lienzo/Lienzo;", super: "Landroid/view/View;",
		},
	}}
	actividad := objDe("Lcom/hola/chatbt/MainActivity;")
	vista := objDe("Lcom/hola/lienzo/Lienzo;")
	m.actividad = actividad
	return m, actividad, vista
}

// TestPermisosCheckSelfPermissionDeniegaPorDefecto comprueba que la llamada sobre la actividad y la
// estática de ContextCompat devuelven PERMISSION_DENIED cuando la sesión no concedió nada, y que
// ninguna de las dos cae en el aviso de stub ausente.
func TestPermisosCheckSelfPermissionDeniegaPorDefecto(t *testing.T) {
	m, actividad, _ := maquinaDePermisos()
	permiso := cadenaObjeto("android.permission.BLUETOOTH_CONNECT")
	v, ok, err := m.intentaStub([]string{"Lcom/hola/chatbt/MainActivity;"},
		"checkSelfPermission", "(Ljava/lang/String;)I", []any{permiso}, actividad)
	if err != nil || !ok {
		t.Fatalf("checkSelfPermission sobre la actividad: v=%v ok=%v err=%v", v, ok, err)
	}
	if v != int32(-1) {
		t.Errorf("checkSelfPermission devolvió %v y se esperaba PERMISSION_DENIED (-1)", v)
	}
	// ContextCompat se llama en estático: no hay receptor, pero la clase declarante casa.
	v, ok, err = m.intentaStub([]string{"Landroidx/core/content/ContextCompat;"},
		"checkSelfPermission", "(Ljava/lang/String;)I", []any{permiso}, nil)
	if err != nil || !ok {
		t.Fatalf("checkSelfPermission de ContextCompat: v=%v ok=%v err=%v", v, ok, err)
	}
	if v != int32(-1) {
		t.Errorf("ContextCompat.checkSelfPermission devolvió %v y se esperaba PERMISSION_DENIED (-1)", v)
	}
	if avisos := strings.Join(m.avisos, "\n"); strings.Contains(avisos, "no está en el dex ni en los stubs") {
		t.Errorf("checkSelfPermission cayó en el aviso de stub ausente: %s", avisos)
	}
}

// TestPermisosCheckSelfPermissionConBandera comprueba el otro lado del modelo: `--permiso` concede
// el permiso a la sesión, el stub devuelve PERMISSION_GRANTED, y la regla de prefijo más larga sigue
// mandando en el límite de las operaciones de java.io.File.
func TestPermisosCheckSelfPermissionConBandera(t *testing.T) {
	m, actividad, _ := maquinaDePermisos()
	const escribir = "android.permission.WRITE_EXTERNAL_STORAGE"
	rom, err := cargaRom("", []string{escribir}, "")
	if err != nil {
		t.Fatalf("cargar la ROM con WRITE concedido: %v", err)
	}
	rom.targetSdk = 29
	m.rom = rom
	v, ok, err := m.intentaStub([]string{"Lcom/hola/chatbt/MainActivity;"},
		"checkSelfPermission", "(Ljava/lang/String;)I", []any{cadenaObjeto(escribir)}, actividad)
	if err != nil || !ok {
		t.Fatalf("checkSelfPermission con bandera: v=%v ok=%v err=%v", v, ok, err)
	}
	if v != int32(0) {
		t.Errorf("checkSelfPermission con bandera devolvió %v y se esperaba PERMISSION_GRANTED (0)", v)
	}
	// Con targetSdk 29, WRITE implica READ; sin la bandera, READ está denegado.
	v, _, _ = m.intentaStub([]string{"Lcom/hola/chatbt/MainActivity;"}, "checkSelfPermission",
		"(Ljava/lang/String;)I", []any{cadenaObjeto("android.permission.READ_EXTERNAL_STORAGE")}, actividad)
	if v != int32(0) {
		t.Errorf("READimplícito devolvió %v y se esperaba 0 con targetSdk 29", v)
	}
	if !rom.accesoPermitido("/sdcard/Download/leeme.txt", escribir) {
		t.Error("WRITE concedido no da acceso a /sdcard/Download por la regla más larga")
	}
	if rom.accesoPermitido("/sdcard/Documents/notas.txt", escribir) {
		t.Error("WRITE concedió acceso a Documents, donde la regla más larga deniega")
	}
	// MANAGE_EXTERNAL_STORAGE no tiene ninguna regla que conceda, ni siquiera con la bandera.
	const gestionar = "android.permission.MANAGE_EXTERNAL_STORAGE"
	rom.concedidos[gestionar] = true
	if rom.accesoPermitido("/sdcard/Download", gestionar) {
		t.Error("MANAGE_EXTERNAL_STORAGE concedió acceso sin regla de prefijo que lo permita")
	}
}

const (
	permisoConectar = "android.permission.BLUETOOTH_CONNECT"
	permisoEscanear = "android.permission.BLUETOOTH_SCAN"
)

// pidePermisos arm a la llamada tal como llega al stub: el arreglo de nombres, el código de petición
// y la actividad que la hizo.
func pidePermisos(t *testing.T, m *maquinaDalvik, actividad *objetoDalvik, permisos ...string) {
	t.Helper()
	pedidos := &arregloDalvik{tipo: "[Ljava/lang/String;", datos: make([]any, 0, len(permisos))}
	for _, p := range permisos {
		pedidos.datos = append(pedidos.datos, cadenaObjeto(p))
	}
	codigo := &arregloDalvik{tipo: "[I", datos: []any{int32(7)}}
	v, ok, err := m.intentaStub([]string{actividad.clase}, "requestPermissions",
		"([Ljava/lang/String;[I)V", []any{pedidos, codigo}, actividad)
	if err != nil || !ok {
		t.Fatalf("requestPermissions: v=%v ok=%v err=%v", v, ok, err)
	}
	if v != nil {
		t.Errorf("requestPermissions devolvió %v y se esperaba el cero de V", v)
	}
}

// compruebaResultados exige los códigos de concesión que Android entrega al callback: cero para
// concedido y -1 para denegado.
func compruebaResultados(t *testing.T, p peticionPermisosGuardada, esperados ...int32) {
	t.Helper()
	if p.codigo != 7 {
		t.Errorf("el código de petición es %d y se esperaba 7", p.codigo)
	}
	if len(p.resultados) != len(esperados) {
		t.Fatalf("la petición trae %d resultados y se esperaban %d: %v", len(p.resultados),
			len(esperados), p.resultados)
	}
	for i, esperado := range esperados {
		if p.resultados[i] != esperado {
			t.Errorf("resultado %d es %d y se esperaba %d", i, p.resultados[i], esperado)
		}
	}
}

// fuentePermisosBluetooth pide los dos permisos al arrancar y pinta el estado que le entrega el
// callback. Sin permiso la respuesta es la denegación; con los dos concedidos el adaptador se
// enciende, no tiene vínculos y el descubrimiento se acepta.
const fuentePermisosBluetooth = `package com.hola.reloj;

import android.app.*;
import android.bluetooth.BluetoothAdapter;
import android.os.*;
import android.widget.*;
import java.util.*;

public class Casos extends Activity {
    TextView total;

    public void onCreate(Bundle savedInstanceState) {
        super.onCreate(savedInstanceState);
        setContentView(R.layout.main);
        total = (TextView) findViewById(R.id.total);
        pintar("sin respuesta");
        String[] cuales = new String[] { "android.permission.BLUETOOTH_CONNECT", "android.permission.BLUETOOTH_SCAN" };
        requestPermissions(cuales, 7);
    }

    public void onRequestPermissionsResult(int codigo, String[] permisos, int[] resultados) {
        super.onRequestPermissionsResult(codigo, permisos, resultados);
        if (resultados.length > 0) {
            if (resultados[0] == 0) {
                preparar();
                return;
            }
        }
        pintar("denegado");
    }

    private void preparar() {
        BluetoothAdapter adaptador = BluetoothAdapter.getDefaultAdapter();
        if (adaptador == null) {
            pintar("sin adaptador");
            return;
        }
        if (adaptador.isEnabled() == false) {
            pintar("apagado");
            return;
        }
        Set enlazados = adaptador.getBondedDevices();
        int cuantos = 0;
        if (enlazados != null) {
            cuantos = enlazados.size();
        }
        String texto = "listo · " + cuantos + " vínculos";
        if (adaptador.startDiscovery() == true) {
            texto = texto + " · buscando";
        }
        pintar(texto);
    }

    private void pintar(String texto) {
        total.setText(texto);
    }
}
`

// TestPermisosYBluetooth cierra F1: la petición se publica y queda pendiente con los resultados de
// la ROM, el callback de la actividad recibe la concesión o denegación de `--permiso`, y la radio no
// se dice lista sin permiso. La última parte corre una APK con el recorrido completo, sin inventar
// consentimiento ni abrir diálogo.
func TestPermisosYBluetooth(t *testing.T) {
	// Sin bandera, la petición se anota y sus resultados son PERMISSION_DENIDOS; la ROM sigue igual.
	m, actividad, _ := maquinaDePermisos()
	pidePermisos(t, m, actividad, permisoConectar, permisoEscanear)
	if len(m.peticionesPermisos) != 1 {
		t.Fatalf("quedaron %d peticiones y se esperaba 1", len(m.peticionesPermisos))
	}
	pendiente := m.peticionesPermisos[0]
	compruebaResultados(t, pendiente, -1, -1)
	if pendiente.entregada {
		t.Error("la actividad no declara el callback, pero la petición se marcó como entregada")
	}
	if len(pendiente.permisos) != 2 || pendiente.permisos[1] != permisoEscanear {
		t.Errorf("el rastro no nombra los permisos pedidos: %+v", pendiente.permisos)
	}
	avisos := strings.Join(m.avisos, "\n")
	for _, esperado := range []string{"permisos-peticion", permisoConectar, permisoEscanear,
		"sin diálogo del sistema"} {
		if !strings.Contains(avisos, esperado) {
			t.Errorf("el aviso no contiene %q: %s", esperado, avisos)
		}
	}
	if m.romActiva().concedido(permisoConectar) {
		t.Error("requestPermissions concedió el permiso sin bandera")
	}

	// Con `--permiso` los resultados son PERMISSION_GRANTED, pero la concesión ya estaba en la ROM:
	// la llamada no la inventa ni la amplía a otros permisos.
	concedida, actividadCon, _ := maquinaDePermisos()
	rom, err := cargaRom("", []string{permisoConectar, permisoEscanear}, "")
	if err != nil {
		t.Fatalf("cargar la ROM con Bluetooth concedido: %v", err)
	}
	concedida.rom = rom
	pidePermisos(t, concedida, actividadCon, permisoConectar, permisoEscanear)
	compruebaResultados(t, concedida.peticionesPermisos[0], 0, 0)
	if rom.concedido("android.permission.READ_EXTERNAL_STORAGE") {
		t.Error("requestPermissions concedió un permiso que nadie pidió")
	}

	// El adaptador nace apagado sin permiso; con CONNECT se enciende y sus vínculos son cero. El
	// descubrimiento exige además SCAN.
	radio, _, _ := maquinaDePermisos()
	v, ok, err := radio.intentaStub([]string{"Landroid/bluetooth/BluetoothAdapter;"},
		"getDefaultAdapter", "()Landroid/bluetooth/BluetoothAdapter;", nil, nil)
	if err != nil || !ok {
		t.Fatalf("getDefaultAdapter sin permiso: v=%v ok=%v err=%v", v, ok, err)
	}
	adaptador, esObjeto := v.(*objetoDalvik)
	if !esObjeto || adaptador.bluetoothActivo {
		t.Errorf("el adaptador sin permiso no es un objeto apagado: %v", v)
	}
	radio.rom = rom
	v, _, _ = radio.intentaStub([]string{"Landroid/bluetooth/BluetoothAdapter;"},
		"getDefaultAdapter", "()Landroid/bluetooth/BluetoothAdapter;", nil, nil)
	adaptador, esObjeto = v.(*objetoDalvik)
	if !esObjeto || !adaptador.bluetoothActivo {
		t.Errorf("el adaptador con permiso no está encendido: %v", v)
	}
	v, _, _ = radio.intentaStub([]string{"Landroid/bluetooth/BluetoothAdapter;"},
		"getBondedDevices", "()Ljava/util/Set;", nil, adaptador)
	vinculos, esConjunto := v.(*objetoDalvik)
	if !esConjunto || len(vinculos.conjunto) != 0 {
		t.Errorf("los vínculos no son un conjunto vacío: %v", v)
	}
	v, _, _ = radio.intentaStub([]string{"Landroid/bluetooth/BluetoothAdapter;"},
		"startDiscovery", "()Z", nil, adaptador)
	if v != int32(1) {
		t.Errorf("startDiscovery con SCAN devolvió %v y se esperaba verdadero", v)
	}
	soloConnect, err := cargaRom("", []string{permisoConectar}, "")
	if err != nil {
		t.Fatalf("cargar la ROM sin SCAN: %v", err)
	}
	radio.rom = soloConnect
	v, _, _ = radio.intentaStub([]string{"Landroid/bluetooth/BluetoothAdapter;"},
		"startDiscovery", "()Z", nil, adaptador)
	if v != int32(0) {
		t.Errorf("startDiscovery sin SCAN devolvió %v y se esperaba falso", v)
	}

	// La APK entera comprueba que el texto final solo puede venir del callback: sin bandera queda
	// la denegación; con las dos banderas, «listo · 0 vínculos · buscando».
	apk := apkConFuentes(t, fuenteJava{nombre: "Casos.java", contenido: fuentePermisosBluetooth})
	denegada, err := modeloVistaDeAPKConOpciones(apk, opcionesPreview{})
	if err != nil {
		t.Fatalf("la APK sin permiso no se ejecuta: %v", err)
	}
	if got := textoDeNodo(t, denegada, idTotal); got != "denegado" {
		t.Errorf("sin permiso se pintó %q y se esperaba «denegado»; avisos %v", got,
			denegada.Ejecucion.Avisos)
	}
	if avisos := strings.Join(denegada.Ejecucion.Avisos, "\n"); !strings.Contains(avisos,
		"permisos-peticion") || !strings.Contains(avisos, permisoEscanear) {
		t.Errorf("la ejecución sin permiso no publicó la petición: %v", denegada.Ejecucion.Avisos)
	}
	sinAvisoDeStub(t, denegada)
	concedidaVista, err := modeloVistaDeAPKConOpciones(apk, opcionesPreview{permisos: []string{
		permisoConectar, permisoEscanear}})
	if err != nil {
		t.Fatalf("la APK con permiso no se ejecuta: %v", err)
	}
	if got := textoDeNodo(t, concedidaVista, idTotal); got != "listo · 0 vínculos · buscando" {
		t.Errorf("con permiso se pintó %q y se esperaba «listo · 0 vínculos · buscando»; avisos %v",
			got, concedidaVista.Ejecucion.Avisos)
	}
	sinAvisoDeStub(t, concedidaVista)
}

// TestSolicitudesPermisos comprueba el disparador estructurado de `ejecucion`: la petición se publica
// con el paquete, los permisos y los resultados ya entregados, sin leer el texto del aviso. El paquete
// es el del manifiesto (`com.hola.contador`), no el de las clases del dex (`com.hola.reloj`): son dos
// responsabilidades distintas y el diálogo debe nombrar a la app.
// El oráculo es el contenido del JSON, no una transición de estado: la entrega del callback es
// síncrona, así que el registro nace con `entregada` en verdadero. El aviso sigue saliendo.
func TestSolicitudesPermisos(t *testing.T) {
	apk := apkConFuentes(t, fuenteJava{nombre: "Casos.java", contenido: fuentePermisosBluetooth})
	casos := []struct {
		nombre     string
		permisos   []string
		resultados []int32
	}{
		{"denegada", nil, []int32{-1, -1}},
		{"concedida", []string{permisoConectar, permisoEscanear}, []int32{0, 0}},
	}
	for _, caso := range casos {
		t.Run(caso.nombre, func(t *testing.T) {
			modelo, err := modeloVistaDeAPKConOpciones(apk, opcionesPreview{permisos: caso.permisos})
			if err != nil {
				t.Fatalf("la APK no se ejecuta: %v", err)
			}
			if modelo.Ejecucion == nil {
				t.Fatal("el modelo no trae ejecución")
			}
			quiere := solicitudPermisoVista{
				Paquete:    "com.hola.contador",
				Permisos:   []string{permisoConectar, permisoEscanear},
				Resultados: caso.resultados,
				Entregada:  true,
			}
			if len(modelo.Ejecucion.SolicitudesPermisos) != 1 {
				t.Fatalf("el campo trae %d peticiones y se esperaba 1: %+v",
					len(modelo.Ejecucion.SolicitudesPermisos), modelo.Ejecucion.SolicitudesPermisos)
			}
			if got := modelo.Ejecucion.SolicitudesPermisos[0]; !reflect.DeepEqual(got, quiere) {
				t.Errorf("el campo estructurado es %+v y se esperaba %+v", got, quiere)
			}

			// El JSON publicado trae el mismo contenido bajo `ejecucion.solicitudesPermisos`.
			bytes, err := json.Marshal(modelo)
			if err != nil {
				t.Fatalf("serializar el modelo: %v", err)
			}
			var documento struct {
				Ejecucion struct {
					SolicitudesPermisos []solicitudPermisoVista `json:"solicitudesPermisos"`
					Avisos              []string                `json:"avisos"`
				} `json:"ejecucion"`
			}
			if err := json.Unmarshal(bytes, &documento); err != nil {
				t.Fatalf("leer el JSON publicado: %v", err)
			}
			if len(documento.Ejecucion.SolicitudesPermisos) != 1 ||
				!reflect.DeepEqual(documento.Ejecucion.SolicitudesPermisos[0], quiere) {
				t.Errorf("el JSON publicó %+v y se esperaba [%+v]",
					documento.Ejecucion.SolicitudesPermisos, quiere)
			}
			if avisos := strings.Join(documento.Ejecucion.Avisos, "\n"); !strings.Contains(avisos,
				"permisos-peticion") {
				t.Errorf("el aviso de compatibilidad desapareció: %s", avisos)
			}
		})
	}
}

// fuentePermisosConGuard replica el guard de `chatbt`: comprueba `checkSelfPermission` y solo pide
// los permisos si están denegados. Sin la simulación del diálogo, la rama concedida del callback es
// inalcanzable cuando la sesión trae `--permiso`.
const fuentePermisosConGuard = `package com.hola.reloj;

import android.app.*;
import android.bluetooth.BluetoothAdapter;
import android.os.*;
import android.widget.*;
import java.util.*;

public class Casos extends Activity {
    TextView total;

    public void onCreate(Bundle savedInstanceState) {
        super.onCreate(savedInstanceState);
        setContentView(R.layout.main);
        total = (TextView) findViewById(R.id.total);
        pintar("sin respuesta");
        String[] cuales = new String[] { "android.permission.BLUETOOTH_CONNECT", "android.permission.BLUETOOTH_SCAN" };
        if (checkSelfPermission("android.permission.BLUETOOTH_CONNECT") == 0) {
            preparar();
        } else {
            requestPermissions(cuales, 7);
        }
    }

    public void onRequestPermissionsResult(int codigo, String[] permisos, int[] resultados) {
        super.onRequestPermissionsResult(codigo, permisos, resultados);
        if (resultados.length > 0) {
            if (resultados[0] == 0) {
                preparar();
                return;
            }
        }
        pintar("denegado");
    }

    private void preparar() {
        BluetoothAdapter adaptador = BluetoothAdapter.getDefaultAdapter();
        if (adaptador == null) {
            pintar("sin bluetooth");
            return;
        }
        if (adaptador.isEnabled() == false) {
            pintar("sin bluetooth");
            return;
        }
        Set enlazados = adaptador.getBondedDevices();
        int cuantos = 0;
        if (enlazados != null) {
            cuantos = enlazados.size();
        }
        String texto = "listo · " + cuantos + " vínculos";
        if (adaptador.startDiscovery() == true) {
            texto = texto + " · buscando";
        }
        pintar(texto);
    }

    private void pintar(String texto) {
        total.setText(texto);
    }
}
`

// TestConcesionTrasPeticionConGuard falsa el guard real: con `--permiso` y sin la orden, la app va
// directa a `preparar()` y no publica petición; con la orden, `checkSelfPermission` ve la denegación
// previa al diálogo, la petición se publica y el callback recibe `resultados[0] = 0` de la ROM. Sin
// `--permiso`, la orden no concede nada y la respuesta sigue siendo la denegación.
func TestConcesionTrasPeticionConGuard(t *testing.T) {
	apk := apkConFuentes(t, fuenteJava{nombre: "Casos.java", contenido: fuentePermisosConGuard})
	conPermiso := opcionesPreview{permisos: []string{permisoConectar, permisoEscanear}}
	sinOrden, err := modeloVistaDeAPKConOpciones(apk, conPermiso)
	if err != nil {
		t.Fatalf("la APK con permiso sin orden no se ejecuta: %v", err)
	}
	if avisos := strings.Join(sinOrden.Ejecucion.Avisos, "\n"); strings.Contains(avisos, "permisos-peticion") {
		t.Errorf("sin la orden no debía publicarse la petición: %s", avisos)
	}

	conOrden, err := modeloVistaDeAPKConOpciones(apk, opcionesPreview{
		permisos: []string{permisoConectar, permisoEscanear},
		guion:    []eventoUsuario{{Tipo: ordenConcederTrasPeticionTipo}},
	})
	if err != nil {
		t.Fatalf("la APK con permiso y orden no se ejecuta: %v", err)
	}
	avisos := strings.Join(conOrden.Ejecucion.Avisos, "\n")
	for _, esperado := range []string{"permisos-peticion", permisoConectar, permisoEscanear,
		"permisos-consentimiento"} {
		if !strings.Contains(avisos, esperado) {
			t.Errorf("la ejecución con orden no publicó %q: %s", esperado, avisos)
		}
	}
	if got := textoDeNodo(t, conOrden, idTotal); got != "listo · 0 vínculos · buscando" {
		t.Errorf("con orden se pintó %q y se esperaba el texto del callback; avisos %s", got, avisos)
	}
	sinAvisoDeStub(t, conOrden)

	denegada, err := modeloVistaDeAPKConOpciones(apk, opcionesPreview{
		guion: []eventoUsuario{{Tipo: ordenConcederTrasPeticionTipo}},
	})
	if err != nil {
		t.Fatalf("la APK sin permiso con orden no se ejecuta: %v", err)
	}
	if got := textoDeNodo(t, denegada, idTotal); got != "denegado" {
		t.Errorf("la orden sin --permiso pintó %q y se esperaba «denegado»", got)
	}

	// La vía directa comprueba el estado a cada lado de la petición y el resultado entregado.
	m, actividad, _ := maquinaDePermisos()
	rom, err := cargaRom("", []string{permisoConectar, permisoEscanear}, "")
	if err != nil {
		t.Fatalf("cargar la ROM que concede: %v", err)
	}
	m.rom = rom
	m.concederTrasPeticion = true
	permiso := cadenaObjeto(permisoConectar)
	antes, ok, err := m.intentaStub([]string{actividad.clase}, "checkSelfPermission",
		"(Ljava/lang/String;)I", []any{permiso}, actividad)
	if err != nil || !ok || antes != int32(-1) {
		t.Errorf("checkSelfPermission antes de la petición: v=%v ok=%v err=%v", antes, ok, err)
	}
	pidePermisos(t, m, actividad, permisoConectar, permisoEscanear)
	compruebaResultados(t, m.peticionesPermisos[0], 0, 0)
	despues, _, _ := m.intentaStub([]string{actividad.clase}, "checkSelfPermission",
		"(Ljava/lang/String;)I", []any{permiso}, actividad)
	if despues != int32(0) {
		t.Errorf("checkSelfPermission tras la petición devolvió %v y se esperaba 0", despues)
	}
}

// TestShouldShowRationale exige el stub sobre Activity y sobre las dos formas estáticas de AndroidX,
// con verdadero para el permiso denegado y falso para el concedido, sin aviso de stub ausente ni
// siquiera por la vía real de `invoca`.
func TestShouldShowRationale(t *testing.T) {
	m, actividad, vista := maquinaDePermisos()
	permiso := cadenaObjeto(permisoConectar)
	racional, ok, err := m.intentaStub([]string{actividad.clase}, "shouldShowRequestPermissionRationale",
		"(Ljava/lang/String;)Z", []any{permiso}, actividad)
	if err != nil || !ok || racional != int32(1) {
		t.Fatalf("rationale sobre la actividad: v=%v ok=%v err=%v", racional, ok, err)
	}
	racional, ok, err = m.intentaStub([]string{"Landroidx/core/app/ActivityCompat;"},
		"shouldShowRequestPermissionRationale", "(Landroid/app/Activity;Ljava/lang/String;)Z",
		[]any{actividad, permiso}, nil)
	if err != nil || !ok || racional != int32(1) {
		t.Fatalf("rationale de ActivityCompat: v=%v ok=%v err=%v", racional, ok, err)
	}
	racional, ok, err = m.intentaStub([]string{"Landroidx/core/content/ContextCompat;"},
		"shouldShowRequestPermissionRationale", "(Landroid/content/Context;Ljava/lang/String;)Z",
		[]any{actividad, permiso}, nil)
	if err != nil || !ok || racional != int32(1) {
		t.Fatalf("rationale de ContextCompat: v=%v ok=%v err=%v", racional, ok, err)
	}

	caso := casoPermiso{nombre: "shouldShowRequestPermissionRationale", proto: "(Ljava/lang/String;)Z",
		retorno: "Z", owner: actividad.clase, params: []string{"Ljava/lang/String;"},
		palabras: []int{0, 1}, esperadoConStub: int32(1),
		regs: func(actividad, _ *objetoDalvik) []any {
			return []any{actividad, cadenaObjeto(permisoConectar)}
		}}
	porInvoca, err := invocaCasoDePermiso(m, actividad, vista, caso)
	if err != nil || porInvoca != int32(1) {
		t.Fatalf("rationale por invoca: v=%v err=%v", porInvoca, err)
	}
	if avisos := strings.Join(m.avisos, "\n"); strings.Contains(avisos, "no está en el dex ni en los stubs") {
		t.Errorf("rationale cayó en el aviso de stub ausente: %s", avisos)
	}

	rom, err := cargaRom("", []string{permisoConectar}, "")
	if err != nil {
		t.Fatalf("cargar la ROM con el permiso concedido: %v", err)
	}
	m.rom = rom
	racional, ok, err = m.intentaStub([]string{actividad.clase}, "shouldShowRequestPermissionRationale",
		"(Ljava/lang/String;)Z", []any{permiso}, actividad)
	if err != nil || !ok || racional != int32(0) {
		t.Fatalf("rationale concedido: v=%v ok=%v err=%v", racional, ok, err)
	}
}

// TestStubInvalidateSinHuella exige que `invalidate` se acepte sin captura, sin contador y sin
// aviso: el intérprete no tiene ciclo de dibujo y no debe fingir uno.
func TestStubInvalidateSinHuella(t *testing.T) {
	m, _, vista := maquinaDePermisos()
	candidatos := append(m.jerarquiaDelDex(vista.clase), "Lcom/hola/lienzo/Lienzo;")
	v, ok, err := m.intentaStub(candidatos, "invalidate", "()V", nil, vista)
	if err != nil || !ok {
		t.Fatalf("invalidate sobre la vista propia: v=%v ok=%v err=%v", v, ok, err)
	}
	if v != nil {
		t.Errorf("invalidate devolvió %v y se esperaba el cero de V", v)
	}
	if len(m.capturas) != 0 {
		t.Errorf("invalidate dejó %d capturas y no debe dejar ninguna: %+v", len(m.capturas), m.capturas)
	}
	if len(m.avisos) != 0 {
		t.Errorf("invalidate dejó avisos: %v", m.avisos)
	}
}

// casoPermiso es una llamada tal como llega al intérprete desde las APK reales: el descriptor del
// method_id, los registros, la clase declarante y el valor que debe dar el stub encendido. Sin stub
// el intérprete entrega siempre el cero del tipo; con stub, `checkSelfPermission` entrega la
// denegación (-1) porque la ROM no concede nada por defecto.
type casoPermiso struct {
	nombre, proto, retorno, owner string
	params                        []string
	palabras                      []int
	esperadoConStub               any
	regs                          func(actividad, vista *objetoDalvik) []any
}

// casosPermisos reúne `checkSelfPermission` sobre la actividad e `invalidate` sobre la vista propia.
func casosPermisos() []casoPermiso {
	return []casoPermiso{
		{
			nombre: "checkSelfPermission", proto: "(Ljava/lang/String;)I", retorno: "I",
			owner: "Lcom/hola/chatbt/MainActivity;", params: []string{"Ljava/lang/String;"},
			palabras: []int{0, 1}, esperadoConStub: int32(-1),
			regs: func(actividad, _ *objetoDalvik) []any {
				return []any{actividad, cadenaObjeto("android.permission.BLUETOOTH_CONNECT")}
			},
		},
		{
			nombre: "invalidate", proto: "()V", retorno: "V",
			owner: "Lcom/hola/lienzo/Lienzo;", palabras: []int{0}, esperadoConStub: nil,
			regs: func(_, vista *objetoDalvik) []any {
				return []any{vista}
			},
		},
	}
}

// invocaCasoDePermiso mete un method_id mínimo en el dex y recorre la vía real de `invoca`.
func invocaCasoDePermiso(m *maquinaDalvik, actividad, vista *objetoDalvik, c casoPermiso) (any, error) {
	d := &dexFile{methods: []dexMethod{{
		owner: c.owner, name: c.nombre,
		proto: dexProto{params: c.params, returnType: c.retorno},
	}}}
	return m.invoca(0x6e, d, 0, c.palabras, c.regs(actividad, vista), "")
}

// TestFalsificacionAvisoDeLosDosStubs apaga los stubs y comprueba que `invoca` sí avisa y entrega
// el cero; después los enciende y exige el valor de cada caso sin el aviso de stub ausente.
func TestFalsificacionAvisoDeLosDosStubs(t *testing.T) {
	stubsFrameworkActivos = false
	defer func() { stubsFrameworkActivos = true }()
	for _, c := range casosPermisos() {
		m, actividad, vista := maquinaDePermisos()
		v, err := invocaCasoDePermiso(m, actividad, vista, c)
		if err != nil {
			t.Fatalf("%s sin stub devolvió error: %v", c.nombre, err)
		}
		if esperado := valorCero(c.retorno); v != esperado {
			t.Errorf("%s sin stub devolvió %v y se esperaba el cero %v", c.nombre, v, esperado)
		}
		avisos := strings.Join(m.avisos, "\n")
		if !strings.Contains(avisos, "no está en el dex ni en los stubs") {
			t.Errorf("%s sin stub no avisó: %v", c.nombre, m.avisos)
		}
		if !strings.Contains(avisos, c.nombre+c.proto) {
			t.Errorf("%s sin stub no nombra la firma en el aviso: %v", c.nombre, m.avisos)
		}
	}

	stubsFrameworkActivos = true
	for _, c := range casosPermisos() {
		m, actividad, vista := maquinaDePermisos()
		v, err := invocaCasoDePermiso(m, actividad, vista, c)
		if err != nil {
			t.Fatalf("%s con stub devolvió error: %v", c.nombre, err)
		}
		if v != c.esperadoConStub {
			t.Errorf("%s con stub devolvió %v y se esperaba %v", c.nombre, v, c.esperadoConStub)
		}
		if avisos := strings.Join(m.avisos, "\n"); strings.Contains(avisos, "no está en el dex ni en los stubs") {
			t.Errorf("%s con stub cayó en el aviso de stub ausente: %s", c.nombre, avisos)
		}
	}
}
