package main

import (
	"encoding/binary"
	"fmt"
)

// perfilVariantesPantalla is deliberately not connected to the experimental
// preview guard. Android's smallestScreenWidthDp and the available dimensions
// are separate facts, not inferred from physical pixels. The caller must also
// supply an explicit guest SDK to resolve the implicit version of dp qualifiers.
type perfilVariantesPantalla struct {
	menor, ancho, alto, sdk uint16
	orientacion             uint8 // ORIENTATION_PORT=1, ORIENTATION_LAND=2
}

type variantePantalla struct {
	menor, ancho, alto, sdk uint16
	orientacion             uint8
}

func (p perfilVariantesPantalla) valida() bool {
	return p.menor > 0 && p.ancho >= p.menor && p.alto >= p.menor && p.sdk > 0 &&
		(p.orientacion == 1 || p.orientacion == 2)
}

func calificadorPantallaAjeno(off int) string {
	switch {
	case off < 8:
		return "MCC/MNC"
	case off < 12:
		return "locale"
	case off == 13:
		return "touchscreen"
	case off < 16:
		return "density"
	case off < 20:
		return "input"
	case off < 24:
		return "screenSizePx"
	case off < 28:
		return "minorSdk"
	case off == 28:
		return "screenLayout/layoutDirection"
	case off == 29:
		return "uiMode"
	case off >= 36 && off < 48:
		return "localeScript/localeVariant"
	case off == 48:
		return "screenRound"
	case off == 49:
		return "colorMode"
	default:
		return "extension"
	}
}

// Scope: orientation, sw/w/h and SDK version (AAPT2 implicitly adds v13 to
// dp-screen qualifiers). Any other nonzero field is an explicit unsupported
// configuration, not a default. A resource with one of them must not enter
// this resolver even when it could appear to match the screen.
func leerVariantePantalla(config []byte) (variantePantalla, error) {
	var v variantePantalla
	if len(config) < 28 {
		return v, fmt.Errorf("ResTable_config incompleto: %d bytes", len(config))
	}
	n := int(binary.LittleEndian.Uint32(config))
	if n < 28 || n > len(config) || n > 128 || (n > 28 && n < 32) || (n > 32 && n < 36) {
		return v, fmt.Errorf("ResTable_config tamaño no admitido: %d/%d", n, len(config))
	}
	for i, b := range config[4:] {
		off := i + 4
		if b == 0 {
			continue
		}
		if off >= n {
			return v, fmt.Errorf("ResTable_config extensión fuera del tamaño declarado: byte %d", off)
		}
		switch off {
		case 12, 24, 25, 30, 31, 32, 33, 34, 35:
			// supported bytes
		default:
			return v, fmt.Errorf("calificador %s no modelado en ResTable_config: byte %d", calificadorPantallaAjeno(off), off)
		}
	}
	v.orientacion = config[12]
	if v.orientacion > 2 {
		return v, fmt.Errorf("orientación no modelada: %d", v.orientacion)
	}
	v.sdk = binary.LittleEndian.Uint16(config[24:26])
	if n >= 32 {
		v.menor = binary.LittleEndian.Uint16(config[30:32])
	}
	if n >= 36 {
		v.ancho = binary.LittleEndian.Uint16(config[32:34])
		v.alto = binary.LittleEndian.Uint16(config[34:36])
	}
	return v, nil
}

func (v variantePantalla) coincide(p perfilVariantesPantalla) bool {
	return v.menor <= p.menor && v.ancho <= p.ancho && v.alto <= p.alto && v.sdk <= p.sdk &&
		(v.orientacion == 0 || v.orientacion == p.orientacion)
}

// AOSP ResTable_config::isBetterThan, android13-release:
// after unsupported preceding qualifiers have been excluded, closest sw
// first, then the sum of available width and height deltas, then exact
// orientation rather than unspecified, finally compatible SDK version.
// A tie in the bounded subset is not resolved by file ordering.
func (v variantePantalla) compara(o variantePantalla) int {
	if v.menor != o.menor {
		if v.menor > o.menor {
			return 1
		}
		return -1
	}
	vm, om := uint32(v.ancho)+uint32(v.alto), uint32(o.ancho)+uint32(o.alto)
	if vm != om {
		if vm > om {
			return 1
		}
		return -1
	}
	if v.orientacion != o.orientacion {
		if v.orientacion != 0 {
			return 1
		}
		return -1
	}
	if v.sdk != o.sdk {
		if v.sdk > o.sdk {
			return 1
		}
		return -1
	}
	return 0
}

// Resolve by individual entry, never a block selected for an entire type.
// Sparse entries must not hide a lower-priority value. The caller receives
// a simple or complex entry unchanged; styles/arrays and bitmap decoding are
// not implemented here and must be audited independently before integration.
func entradaDeIdPorPantalla(tabla *tablaRecursos, id uint32, p perfilVariantesPantalla) (bloqueTipo, entradaRecurso, error) {
	var mejor *bloqueTipo
	var mejorVar variantePantalla
	empate := false
	if tabla == nil || !p.valida() {
		return bloqueTipo{}, entradaRecurso{}, fmt.Errorf("perfil o tabla no válida")
	}
	paquete, tipo, indice := id>>24, (id>>16)&0xff, int(id&0xffff)
	for i := range tabla.bloques {
		bl := &tabla.bloques[i]
		if bl.idPaquete != paquete || uint32(bl.id) != tipo || indice >= len(bl.entradas) || bl.entradas[indice].ausente {
			continue
		}
		v, e := leerVariantePantalla(bl.config)
		if e != nil {
			return bloqueTipo{}, entradaRecurso{}, fmt.Errorf("recurso %#08x (%s): %w", id, bl.nombre, e)
		}
		if !v.coincide(p) {
			continue
		}
		if mejor == nil || v.compara(mejorVar) > 0 {
			mejor = bl
			mejorVar = v
			empate = false
		} else if v.compara(mejorVar) == 0 {
			empate = true
		}
	}
	if mejor == nil {
		return bloqueTipo{}, entradaRecurso{}, fmt.Errorf("sin configuración compatible para %#08x", id)
	}
	if empate {
		return bloqueTipo{}, entradaRecurso{}, fmt.Errorf("configuraciones de pantalla ambiguas para %#08x", id)
	}
	return *mejor, mejor.entradas[indice], nil
}
