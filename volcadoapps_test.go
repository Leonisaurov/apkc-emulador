package main

// El volcado de `--guardar-rom` tiene que hacer round-trip con el campo `apps`: si la ROM traía
// apps instaladas reales, el JSON guardado conserva exactamente esas filas; si no traía el campo,
// no se inventa la lista sembrada de compatibilidad ni aparece una clave `apps` nueva.

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func TestVolcadoConservaLasAppsDeLaRom(t *testing.T) {
	apps := []appRomJSON{
		{Paquete: "org.ejemplo.notas", Etiqueta: "Notas reales", Actividad: ".NotasActivity"},
		{Paquete: "org.ejemplo.galeria", Etiqueta: "Galería real", Actividad: ".GaleriaActivity"},
	}

	t.Run("dos apps de la página sobreviven al volcado", func(t *testing.T) {
		rom, err := cargaRom(ficheroRomDePrueba(t, romJSONConApps(t, apps, true)), nil, "")
		if err != nil {
			t.Fatalf("cargaRom con apps: %v", err)
		}
		datos := rom.volcado()
		var salida romJSON
		if err := json.Unmarshal(datos, &salida); err != nil {
			t.Fatalf("el volcado no es JSON: %v", err)
		}
		if salida.Apps == nil {
			t.Fatalf("el volcado perdió la clave `apps`: %s", datos)
		}
		if !reflect.DeepEqual(*salida.Apps, apps) {
			t.Errorf("el volcado trae %+v y se esperaban exactamente %+v", *salida.Apps, apps)
		}
		for _, sembrada := range appsSembradas {
			if strings.Contains(string(datos), sembrada.paquete) {
				t.Errorf("la app sembrada %q se coló en el volcado: %s", sembrada.paquete, datos)
			}
		}
	})

	t.Run("sin campo apps no se inventa la lista sembrada", func(t *testing.T) {
		rom, err := cargaRom(ficheroRomDePrueba(t, romJSONConApps(t, nil, false)), nil, "")
		if err != nil {
			t.Fatalf("cargaRom sin apps: %v", err)
		}
		datos := rom.volcado()
		var salida romJSON
		if err := json.Unmarshal(datos, &salida); err != nil {
			t.Fatalf("el volcado no es JSON: %v", err)
		}
		if salida.Apps != nil {
			t.Errorf("el volcado añadió `apps` con %+v aunque la ROM no lo traía: %s",
				*salida.Apps, datos)
		}
		if strings.Contains(string(datos), `"apps"`) {
			t.Errorf("el volcado incluyó la clave `apps` aunque la ROM no la traía: %s", datos)
		}
		for _, sembrada := range appsSembradas {
			if strings.Contains(string(datos), sembrada.paquete) {
				t.Errorf("la app sembrada %q apareció en el volcado: %s", sembrada.paquete, datos)
			}
		}
	})

	t.Run("un array apps vacío se conserva como array vacío", func(t *testing.T) {
		rom, err := cargaRom(ficheroRomDePrueba(t, romJSONConApps(t, []appRomJSON{}, true)), nil, "")
		if err != nil {
			t.Fatalf("cargaRom con apps vacías: %v", err)
		}
		datos := rom.volcado()
		var salida romJSON
		if err := json.Unmarshal(datos, &salida); err != nil {
			t.Fatalf("el volcado no es JSON: %v", err)
		}
		if salida.Apps == nil || len(*salida.Apps) != 0 {
			t.Errorf("el volcado trae `apps`=%v y se esperaba un array vacío: %s", salida.Apps, datos)
		}
	})
}
