package main

// La ROM que escribe studio/instaladas.js en /sdk/instaladas/compartido/rom.json trae solo el
// campo `apps`: las apps instaladas reales que la página registró. Con `--rom` ese JSON se fusiona
// SOBRE la ROM sembrada, de modo que almacenamiento, reglas, árbol y usuario canónicos sobreviven.
// Este test falsa el fallo reportado al abrir ApkShare y el Gestor: sin la fusión, la ROM parcial
// se rechazaba con «no declara almacenamiento».

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// romParcialDeManifiesto es la forma exacta del fichero que genera la página: un único campo
// `apps`, sin versión, usuario, almacenamiento, reglas ni árbol.
const romParcialDeManifiesto = `{"apps":[{"paquete":"org.ejemplo.notas","etiqueta":"Notas reales","actividad":".Main"}]}`

// ficheroRomParcial escribe un JSON en disco, nunca en /tmp: el escritorio tiene una tmpfs con
// cuota y un cat de un kilobyte puede fallar con `disk quota exceeded`.
func ficheroRomParcial(t *testing.T, contenido string) string {
	t.Helper()
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatalf("localizar el directorio de casa: %v", err)
	}
	base := filepath.Join(home, ".cache", "apkc-web", "rom-incompleta", "romtests")
	if err := os.MkdirAll(base, 0o755); err != nil {
		t.Fatalf("crear el directorio de ROMs parciales: %v", err)
	}
	f, err := os.CreateTemp(base, "rom-parcial-*.json")
	if err != nil {
		t.Fatalf("crear el fichero de ROM: %v", err)
	}
	if _, err := f.WriteString(contenido); err != nil {
		f.Close()
		t.Fatalf("escribir la ROM: %v", err)
	}
	if err := f.Close(); err != nil {
		t.Fatalf("cerrar la ROM: %v", err)
	}
	t.Cleanup(func() { os.Remove(f.Name()) })
	return f.Name()
}

func TestRomParcialConservaAlmacenamiento(t *testing.T) {
	ruta := ficheroRomParcial(t, romParcialDeManifiesto)
	rom, err := cargaRom(ruta, nil, "")
	if err != nil {
		t.Fatalf("cargaRom con la ROM parcial de la página: %v", err)
	}

	// Los valores esperados se leen de la ROM sembrada, no se copian a mano: el test debe fallar
	// si alguien cambia la sembrada y la fusión deja de conservarla.
	var canonica romJSON
	if err := json.Unmarshal([]byte(romPorDefectoJSON), &canonica); err != nil {
		t.Fatalf("leer la ROM sembrada: %v", err)
	}
	if rom.almacen != canonica.Almacenamiento.Ruta {
		t.Errorf("el almacenamiento es %q y se esperaba el canónico %q",
			rom.almacen, canonica.Almacenamiento.Ruta)
	}
	if rom.usuario != canonica.Usuario {
		t.Errorf("el usuario es %q y se esperaba el canónico %q", rom.usuario, canonica.Usuario)
	}
	if len(rom.reglasOrden) != len(canonica.Reglas) {
		t.Errorf("la ROM trae %d reglas y se esperaban las %d canónicas",
			len(rom.reglasOrden), len(canonica.Reglas))
	}
	if len(rom.alias) != len(canonica.Almacenamiento.Alias) {
		t.Errorf("la ROM trae %d alias y se esperaban los %d canónicos",
			len(rom.alias), len(canonica.Almacenamiento.Alias))
	}
	if rom.arbol["/storage/emulated/0/test_files"] == nil {
		t.Error("el árbol perdió /storage/emulated/0/test_files: la ROM parcial sustituyó la sembrada")
	}

	if !rom.appsDefinidas || len(rom.apps) != 1 {
		t.Fatalf("la ROM trae %+v (definidas=%v) y se esperaba la única app de la página",
			rom.apps, rom.appsDefinidas)
	}
	app := rom.apps[0]
	if app.paquete != "org.ejemplo.notas" || app.etiqueta != "Notas reales" ||
		app.actividad != ".Main" {
		t.Errorf("la app sembrada es %+v y se esperaba la del JSON de la página", app)
	}

	// Falsación: la guarda sigue viva. Una ROM que SÍ declara almacenamiento vacío se rechaza
	// todavía con el mensaje del fallo reportado; antes del merge, la ROM parcial caía aquí porque
	// Almacenamiento.Ruta valía "" al no fusionar la sembrada.
	vacia := ficheroRomParcial(t, `{"almacenamiento":{"ruta":""}}`)
	_, errVacia := cargaRom(vacia, nil, "")
	if errVacia == nil || !strings.Contains(errVacia.Error(), "no declara almacenamiento") {
		t.Errorf("una ROM con almacenamiento vacío dio %v y se esperaba «no declara almacenamiento»",
			errVacia)
	}
}
