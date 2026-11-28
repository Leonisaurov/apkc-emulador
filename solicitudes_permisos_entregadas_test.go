package main

// Contrato corregido: el campo público `solicitudesPermisos` trae TODAS las peticiones que la app
// hizo con `requestPermissions`. La entregada conserva su forma de siempre: paquete, permisos,
// resultados y `entregada:true`. La que la actividad no entregó a su callback se publica con
// `entregada:false` y los resultados que la ROM calculó al pedirlos; publicarla permite a la página abrir el diálogo
// de una app que sí pidió permisos (chatbt). Las peticiones reales NO llevan `helper`: ese campo
// se reserva para la ayuda del estudio que sintetiza el emulador ante un `canRead` denegado, como
// se comprueba en otra prueba. Niega aquí que una petición real se confunda con esa ayuda.

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

// TestSolicitudesPermisosEntregadaYNoEntregada falsifica los dos lados del contrato: la entrega
// mantiene el JSON de siempre y la ausencia de callback publica la petición sin resolver, con el
// aviso de compatibilidad intacto en ambos casos.
func TestSolicitudesPermisosEntregadaYNoEntregada(t *testing.T) {
	t.Run("entregada aparece con su forma de siempre", func(t *testing.T) {
		m := &maquinaDalvik{peticionesPermisos: []peticionPermisosGuardada{{
			codigo:     7,
			permisos:   []string{permisoConectar, permisoEscanear},
			resultados: []int32{0, 0},
			entregada:  true,
		}}}
		publicadas := solicitudesPermisosPublicadas(m)
		quiere := solicitudPermisoVista{
			Paquete:    "app",
			Permisos:   []string{permisoConectar, permisoEscanear},
			Resultados: []int32{0, 0},
			Entregada:  true,
		}
		if len(publicadas) != 1 || !reflect.DeepEqual(publicadas[0], quiere) {
			t.Errorf("se publicó %+v y se esperaba [%+v]", publicadas, quiere)
		}
		if publicadas[0].Helper {
			t.Errorf("una petición real de requestPermissions se marcó como helper: %+v", publicadas[0])
		}
	})

	t.Run("no entregada aparece con entregada:false", func(t *testing.T) {
		m, actividad, _ := maquinaDePermisos()
		pidePermisos(t, m, actividad, permisoConectar, permisoEscanear)
		if len(m.peticionesPermisos) != 1 || m.peticionesPermisos[0].entregada {
			t.Fatalf("la actividad sin callback entregó la petición: %+v", m.peticionesPermisos)
		}
		publicadas := solicitudesPermisosPublicadas(m)
		quiere := solicitudPermisoVista{
			Paquete:    "com.hola.chatbt",
			Permisos:   []string{permisoConectar, permisoEscanear},
			Resultados: []int32{-1, -1},
			Entregada:  false,
		}
		if len(publicadas) != 1 || !reflect.DeepEqual(publicadas[0], quiere) {
			t.Fatalf("se publicó %+v y se esperaba [%+v]", publicadas, quiere)
		}

		// El JSON publicado tiene que decir `false`, no dejar el campo ausente ni fingir que la
		// petición se resolvió. Si vuelve el filtro de `entregada`, esta lista sale vacía.
		bytes, err := json.Marshal(struct {
			Solicitudes []solicitudPermisoVista `json:"solicitudesPermisos"`
		}{publicadas})
		if err != nil {
			t.Fatalf("serializar las solicitudes: %v", err)
		}
		if !strings.Contains(string(bytes), `"entregada":false`) {
			t.Errorf("el JSON no declara la petición sin entregar: %s", bytes)
		}
		if strings.Contains(string(bytes), `"helper"`) {
			t.Errorf("una petición real se publicó con la marca helper del estudio: %s", bytes)
		}
		var documento struct {
			Solicitudes []struct {
				Permisos   []string `json:"permisos"`
				Resultados []int32  `json:"resultados"`
				Entregada  bool     `json:"entregada"`
			} `json:"solicitudesPermisos"`
		}
		if err := json.Unmarshal(bytes, &documento); err != nil {
			t.Fatalf("leer el JSON publicado: %v", err)
		}
		if len(documento.Solicitudes) != 1 || documento.Solicitudes[0].Entregada ||
			!reflect.DeepEqual(documento.Solicitudes[0].Permisos, quiere.Permisos) ||
			!reflect.DeepEqual(documento.Solicitudes[0].Resultados, quiere.Resultados) {
			t.Errorf("el JSON publicó %+v y se esperaba [%+v]", documento.Solicitudes, quiere)
		}
		if avisos := strings.Join(m.avisos, "\n"); !strings.Contains(avisos, "permisos-peticion") {
			t.Errorf("el aviso de compatibilidad desapareció: %s", avisos)
		}
	})
}
