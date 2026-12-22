package main

import (
	"archive/zip"
	"encoding/binary"
	"fmt"
	"strings"
)

// proyeccionPantalla selects once per APK startup, before any guest code runs.
// The legacy readers all receive the same single effective block per type.
// Original config bytes are kept per resource ID for provenance, not reused
// as an independent selection policy. No APK byte, key, pool or payload changes.
type proyeccionPantalla struct {
	tabla       *tablaRecursos
	configPorID map[uint32][]byte
}

func proyectaRecursosPantalla(tabla *tablaRecursos, zr *zip.Reader, p perfilVariantesPantalla) (*proyeccionPantalla, error) {
	if tabla == nil || zr == nil || !p.valida() || len(tabla.paquetes) != 1 || len(tabla.bibliotecas) != 0 || len(tabla.bloques) > 256 {
		return nil, fmt.Errorf("variantes de pantalla: tabla simple de un paquete y perfil válido requeridos")
	}
	copia := *tabla
	copia.bloques = nil
	resultado := &proyeccionPantalla{tabla: &copia, configPorID: make(map[uint32][]byte)}
	grupos := map[byte][]bloqueTipo{}
	orden := []byte{}
	rutas := map[string]bool{}
	total := 0
	for _, bl := range tabla.bloques {
		if bl.idPaquete != tabla.idPaquete || bl.id == 0 || len(bl.entradas) > 65536 {
			return nil, fmt.Errorf("variantes de pantalla: paquete/tipo no admitido")
		}
		if _, e := leerVariantePantalla(bl.config); e != nil {
			return nil, e
		}
		total += len(bl.entradas)
		if total > 200000 {
			return nil, fmt.Errorf("variantes de pantalla: demasiadas entradas")
		}
		if _, hay := grupos[bl.id]; !hay {
			orden = append(orden, bl.id)
		}
		grupos[bl.id] = append(grupos[bl.id], bl)
		if len(grupos[bl.id]) > 64 {
			return nil, fmt.Errorf("variantes de pantalla: demasiadas configuraciones")
		}
		// Only accept qualified zip paths if an actual resource-file entry names
		// them. A string resource containing a path is not a layout or drawable.
		for _, e := range bl.entradas {
			if e.ausente || e.compleja || e.valor.tipo != tipoCadena || int(e.valor.datos) >= len(tabla.global.cadenas) {
				continue
			}
			switch bl.nombre {
			case "layout", "drawable", "mipmap", "xml", "anim", "animator", "raw", "font", "menu", "color", "interpolator", "navigation", "transition":
				rutas[tabla.global.cadenas[e.valor.datos]] = true
			}
		}
	}
	archivos := map[string]bool{}
	for _, f := range zr.File {
		if archivos[f.Name] {
			return nil, fmt.Errorf("variantes de pantalla: ruta zip duplicada")
		}
		archivos[f.Name] = true
		trozos := strings.Split(f.Name, "/")
		if len(trozos) >= 3 && trozos[0] == "res" && !strings.HasSuffix(f.Name, "/") && !rutas[f.Name] {
			return nil, fmt.Errorf("variantes de pantalla: ruta de recursos sin entrada ARSC: %s", f.Name)
		}
	}
	for ruta := range rutas {
		if strings.HasPrefix(ruta, "res/") && !archivos[ruta] {
			return nil, fmt.Errorf("variantes de pantalla: archivo ARSC ausente: %s", ruta)
		}
	}
	for _, tipo := range orden {
		bloques := grupos[tipo]
		longitud := 0
		for _, bl := range bloques {
			if bl.nombre != bloques[0].nombre || bl.nombrePaquete != bloques[0].nombrePaquete {
				return nil, fmt.Errorf("variantes de pantalla: identidad de tipo incoherente")
			}
			if len(bl.entradas) > longitud {
				longitud = len(bl.entradas)
			}
		}
		efectivo := bloques[0]
		efectivo.config = make([]byte, 64)
		binary.LittleEndian.PutUint32(efectivo.config, uint32(len(efectivo.config)))
		efectivo.entradas = make([]entradaRecurso, longitud)
		subtabla := *tabla
		subtabla.bloques = bloques
		for i := 0; i < longitud; i++ {
			clave := int32(-1)
			presente := false
			for _, bl := range bloques {
				if i >= len(bl.entradas) || bl.entradas[i].ausente {
					continue
				}
				e := bl.entradas[i]
				if e.clave < 0 || int(e.clave) >= len(tabla.claves) || presente && clave != e.clave {
					return nil, fmt.Errorf("variantes de pantalla: identidad de recurso incoherente")
				}
				clave = e.clave
				presente = true
			}
			if !presente {
				efectivo.entradas[i].ausente = true
				continue
			}
			id := tabla.idPaquete<<24 | uint32(tipo)<<16 | uint32(i)
			bl, e, err := entradaDeIdPorPantalla(&subtabla, id, p)
			if err != nil {
				return nil, err
			} // no implicit missing-resource fallback
			if bl.nombre == "layout" {
				if e.compleja || e.valor.tipo != tipoCadena || int(e.valor.datos) >= len(tabla.global.cadenas) || !archivos[tabla.global.cadenas[e.valor.datos]] {
					return nil, fmt.Errorf("variantes de pantalla: layout sin XML seleccionado explícito")
				}
			}
			efectivo.entradas[i] = e
			resultado.configPorID[id] = append([]byte(nil), bl.config...)
		}
		copia.bloques = append(copia.bloques, efectivo)
	}
	return resultado, nil
}

func perfilPantallaDePreview(p rectVista) perfilVariantesPantalla {
	menor := p.Ancho
	orientacion := uint8(1)
	if p.Alto < p.Ancho {
		menor = p.Alto
		orientacion = 2
	}
	return perfilVariantesPantalla{menor: uint16(menor), ancho: uint16(p.Ancho), alto: uint16(p.Alto), orientacion: orientacion, sdk: uint16(sdkDelModelo)}
}
