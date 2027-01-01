package main

import (
	"encoding/base64"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSesionIntercambiaSoloMetodoExacto(t *testing.T) {
	s := sesionDelContador(t)
	base, activity, machine := s.base, s.m.actividad, s.m
	listener := s.m.prog.clases[claseListenerContador]
	const click = "onClick(Landroid/view/View;)V"
	const claseActividad = "Lcom/hola/contador/MainActivity;"
	const paquete = "com.hola.contador:"
	onCreate := s.m.prog.clases[claseActividad].metodos["onCreate(Landroid/os/Bundle;)V"]
	old := listener.metodos[click]
	raw := dexDelContadorCon(t, "5")
	data := base64.StdEncoding.EncodeToString(raw)
	argumentos := func(sel, b64 string) []string { return []string{banderaMetodoExacto, sel, b64} }
	sel := paquete + claseListenerContador + "/" + click
	clickButton := []string{"--pulsar", "id/pulsar"}
	result, rc := entrega(t, s, "antes", clickButton)
	if rc != 0 || totalDe(t, result) != "Pulsos: 1" {
		t.Fatal("no se pudo preparar el estado vivo")
	}

	dexVariacion := func(codigo string) string {
		t.Helper()
		data := dexDeFuentes(t, fuenteJava{nombre: "R.java", contenido: rContador(t)},
			fuenteJava{nombre: "MainActivity.java", contenido: codigo})
		return base64.StdEncoding.EncodeToString(data)
	}
	otroCuerpo := strings.Replace(fuenteContadorStudio, "pulsos + 1", "pulsos + 5", 1)
	otroCuerpo = strings.Replace(otroCuerpo, "total = (TextView)", "pulsos = 99; total = (TextView)", 1)
	otroCampo := strings.Replace(fuenteContadorStudio, "int pulsos = 0;", "int pulsos = 0; int campoNuevo;", 1)
	otroAcceso := strings.Replace(fuenteContadorStudio, "public void onClick", "public final void onClick", 1)
	for _, tc := range []struct {
		nombre, motivo string
		argv           []string
	}{
		{"paquete distinto", "no pertenece", argumentos("otro:"+claseListenerContador+"/"+click, data)},
		{"foráneo", "método concreto", argumentos(paquete+"Landroid/app/Activity;/onBackPressed()V", data)},
		{"heredado", "no está declarado", argumentos(paquete+claseActividad+"/onBackPressed()V", data)},
		{"inexistente", "no está declarado", argumentos(paquete+claseListenerContador+"/ausente()V", data)},
		{"sobrecarga inexistente", "no está declarado", argumentos(paquete+claseListenerContador+"/onClick()V", data)},
		{"sin prototipo", "descriptor completo", argumentos(paquete+claseListenerContador+"/onClick", data)},
		{"constructor", "método concreto", argumentos(paquete+claseActividad+"/<init>()V", data)},
		{"varios cuerpos", "otro cambio de código", argumentos(sel, dexVariacion(otroCuerpo))},
		{"forma de campos", "cambia declaraciones", argumentos(sel, dexVariacion(otroCampo))},
		{"acceso", "cuerpo compatible", argumentos(sel, dexVariacion(otroAcceso))},
		{"corrupto", "codificación inválida", argumentos(sel, "!")},
		{"grande", "DEX demasiado grande", argumentos(sel, strings.Repeat("A", base64.StdEncoding.EncodedLen(maxDexMetodoExacto)+4))},
		{"orden mixta", "orden separada", append(argumentos(sel, data), clickButton...)},
	} {
		t.Run(tc.nombre, func(t *testing.T) {
			_, rc := entrega(t, s, tc.nombre, tc.argv)
			if rc != 2 || !strings.Contains(s.res.Error, tc.motivo) || s.base != base ||
				listener.metodos[click] != old || s.m.actividad != activity || s.m != machine ||
				len(s.res.Pulsaciones) != 1 || len(s.res.Intercambios) != 0 {
				t.Fatalf("rechazo no atómico: rc=%d motivo=%q", rc, s.res.Error)
			}
		})
	}
	result, rc = entrega(t, s, "metodo exacto", argumentos(sel, data))
	if rc != 0 || totalDe(t, result) != "Pulsos: 1" || s.base != base || s.m.actividad != activity || s.m != machine ||
		listener.metodos[click] == old || listener.metodos[click].declarante != claseListenerContador ||
		s.m.prog.clases[claseActividad].metodos["onCreate(Landroid/os/Bundle;)V"] != onCreate ||
		len(s.res.Intercambios) != 1 || !s.res.Intercambios[0].Existia || len(s.res.Pulsaciones) != 1 {
		t.Fatalf("el cambio no fue exacto o reconstruyó estado: rc=%d motivo=%q", rc, s.res.Error)
	}
	result, rc = entrega(t, s, "despues", clickButton)
	if rc != 0 || totalDe(t, result) != "Pulsos: 6" {
		t.Fatalf("el clic no ejecutó el cuerpo nuevo: rc=%d motivo=%q total=%q json=%s", rc, s.res.Error, totalDe(t, result), result)
	}
	// Reversión seleccionada mediante el DEX original, sin recrear los objetos.
	result, rc = entrega(t, s, "restaura", argumentos(sel, base64.StdEncoding.EncodeToString(base.raw)))
	if rc != 0 || totalDe(t, result) != "Pulsos: 6" {
		t.Fatalf("no se pudo restaurar únicamente el cuerpo seleccionado: rc=%d motivo=%q", rc, s.res.Error)
	}
	result, rc = entrega(t, s, "despues de restaurar", clickButton)
	if rc != 0 || totalDe(t, result) != "Pulsos: 7" {
		t.Fatalf("el clic no ejecutó la reversión: rc=%d motivo=%q", rc, s.res.Error)
	}
	t.Log("LIVE_EXACT_METHOD_EXISTING_APP_STATE_1_6_7_OTHER_EDITS_REFUSED")
}

func TestSesionIntercambiaMetodoExactoEnSegundoDex(t *testing.T) {
	const claseAux = "Lcom/hola/contador/Aux;"
	const sel = "com.hola.contador:" + claseAux + "/diez()I"
	fuenteContador := strings.Replace(fuenteContadorStudio, "pulsos + 1", "pulsos + Aux.diez()", 1)
	fuenteAux := strings.Replace(fuenteAuxMultidex, "return 10;", "return 1;", 1)
	fuenteAux = strings.Replace(fuenteAux, "public static int diez()", "public static int otro() { return 2; } public static int diez()", 1)
	apkBase := apkDelContador(t, fuentesDelContador(t)...)
	z := lectorDeZipAux(t, apkBase)
	partes := map[string][]byte{}
	for _, nombre := range []string{"AndroidManifest.xml", "resources.arsc", "res/layout/main.xml"} {
		p, err := entradaDeZip(z, nombre)
		if err != nil {
			t.Fatal(err)
		}
		partes[nombre] = p
	}
	compilar := func(aux string) ([]byte, []byte) {
		t.Helper()
		return dexesDelProyecto(t, map[string]bool{
			"Lcom/hola/contador/MainActivity;": true, claseListenerContador: true,
			"Lcom/hola/contador/R;": true, "Lcom/hola/contador/R$id;": true, "Lcom/hola/contador/R$layout;": true,
		}, fuenteJava{nombre: "R.java", contenido: rContador(t)},
			fuenteJava{nombre: "MainActivity.java", contenido: fuenteContador},
			fuenteJava{nombre: "Aux.java", contenido: aux})
	}
	partes["classes.dex"], partes["classes2.dex"] = compilar(fuenteAux)
	_, nuevo := compilar(strings.Replace(fuenteAux, "return 1;", "return 5;", 1))
	_, vecino := compilar(strings.Replace(fuenteAux, "return 2;", "return 9;", 1))
	apk := zipDeEntradas(t, partes)
	if directorio := os.Getenv("APKC_EXACT_MULTIDEX_FIXTURES"); directorio != "" {
		for nombre, datos := range map[string][]byte{
			"main.dex": partes["classes.dex"], "original.dex": partes["classes2.dex"],
			"modified.dex": nuevo, "adjacent.dex": vecino, "start.apk": apk,
		} {
			if err := os.WriteFile(filepath.Join(directorio, nombre), datos, 0o600); err != nil {
				t.Fatal(err)
			}
		}
	}
	s, err := nuevaSesionPreview(apk, "", "")
	if err != nil {
		t.Fatal(err)
	}
	base, maquina, actividad := s.base, s.m, s.m.actividad
	aux := s.m.prog.clases[claseAux]
	antes, otro := aux.metodos["diez()I"], aux.metodos["otro()I"]
	if len(s.m.prog.dexes) != 2 || antes.dex != s.m.prog.dexes[1] || antes.dex == base {
		t.Fatal("el método experimental debe proceder de classes2.dex")
	}
	pulsa := []string{"--pulsar", "id/pulsar"}
	ordena := func(id string, argv []string, want int, contador string) {
		t.Helper()
		linea, rc := entrega(t, s, id, argv)
		if rc != want || totalDe(t, linea) != "Pulsos: "+contador ||
			s.base != base || s.m != maquina || s.m.actividad != actividad || aux.metodos["otro()I"] != otro {
			t.Fatalf("%s: código %d (esperado %d), respuesta %s", id, rc, want, linea)
		}
	}
	swap := func(datos []byte) []string {
		return []string{banderaMetodoExacto, sel, base64.StdEncoding.EncodeToString(datos)}
	}
	ordena("antes", pulsa, 0, "1")
	ordena("primer DEX incorrecto", swap(partes["classes.dex"]), 2, "1")
	ordena("otro método cambiado", swap(vecino), 2, "1")
	if aux.metodos["diez()I"] != antes || len(s.res.Intercambios) != 0 {
		t.Fatal("un rechazo cambió la sesión")
	}
	ordena("cambia segundo DEX", swap(nuevo), 0, "1")
	ordena("clic tras cambio", pulsa, 0, "6")
	ordena("deshacer con firma ajena", []string{banderaDeshacerMetodoExacto, sel + "x"}, 2, "6")
	ordena("deshacer mixto", []string{banderaDeshacerMetodoExacto, sel, "--pulsar", "id/pulsar"}, 2, "6")
	ordena("deshacer último método sin archivo", []string{banderaDeshacerMetodoExacto, sel}, 0, "6")
	if aux.metodos["diez()I"] != antes {
		t.Fatal("no volvió la implementación exacta original")
	}
	ordena("deshacer repetido", []string{banderaDeshacerMetodoExacto, sel}, 2, "6")
	ordena("clic tras restauración", pulsa, 0, "7")
	ordena("cambia de nuevo", swap(nuevo), 0, "7")
	aux.metodos["diez()I"] = antes // simula sustitución externa de la tabla de despacho
	ordena("deshacer revisión obsoleta", []string{banderaDeshacerMetodoExacto, sel}, 2, "7")
	if aux.metodos["diez()I"] != antes {
		t.Fatal("revisión obsoleta alteró el método")
	}
	t.Log("LIVE_EXACT_METHOD_UNDO_NO_FILE_REJECTS_WRONG_MIXED_REPEATED_STALE")
	t.Log("LIVE_EXACT_METHOD_SECONDARY_DEX_STATE_1_6_7_WRONG_SHARD_AND_ADJACENT_EDITS_REFUSED")
}
