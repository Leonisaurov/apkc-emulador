package main

import (
	"encoding/base64"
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
