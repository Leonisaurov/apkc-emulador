package main

// La auditoría de permisos dejó un defecto CONFIRMADO (F2): el campo público copiaba también las
// peticiones que la actividad nunca entregó a su callback. Esa petición publicada hace que la página
// abra un diálogo esperando una respuesta imposible. Aquí se falsifican los dos lados del contrato:
// la petición entregada aparece con la misma forma de siempre; la que no se entregó no aparece,
// aunque el aviso `permisos-peticion` sigue en el registro.

import (
	"reflect"
	"strings"
	"testing"
)

// TestSolicitudesPermisosSoloEntregadas comprueba que `solicitudesPermisosPublicadas` publica solo
// las peticiones resueltas. El primer caso exige que la entrega conserve paquete, permisos,
// resultados y la marca `entregada`; el segundo usa una actividad real sin callback para exigir que
// la petición quede fuera del campo, sin inventar un estado «pendiente» en el JSON.
func TestSolicitudesPermisosSoloEntregadas(t *testing.T) {
	t.Run("entregada aparece", func(t *testing.T) {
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
	})

	t.Run("no entregada no aparece", func(t *testing.T) {
		m, actividad, _ := maquinaDePermisos()
		pidePermisos(t, m, actividad, permisoConectar, permisoEscanear)
		if len(m.peticionesPermisos) != 1 || m.peticionesPermisos[0].entregada {
			t.Fatalf("la actividad sin callback entregó la petición: %+v", m.peticionesPermisos)
		}
		if publicadas := solicitudesPermisosPublicadas(m); len(publicadas) != 0 {
			t.Errorf("se publicó la petición no entregada: %+v", publicadas)
		}
		if avisos := strings.Join(m.avisos, "\n"); !strings.Contains(avisos, "permisos-peticion") {
			t.Errorf("el aviso de compatibilidad desapareció: %s", avisos)
		}
	})
}
