package main

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
)

const banderaMetodoExacto = "--intercambiar-metodo-v1"
const banderaDeshacerMetodoExacto = "--deshacer-metodo-exacto-v1"

// Una sola revisión de la sesión; no lee archivos ni altera objetos o campos.
type revisionMetodoExacto struct {
	prog           *programaDalvik
	clase          *claseDalvik
	antes, despues *metodoDalvik
	firma          string
}

const maxDexMetodoExacto = 2 << 20

// Cada orden viaja directamente a la sesión viva que posee la app. No lee rutas,
// no combina eventos y no comparte el estado base de la operación masiva.
func esOrdenMetodoExacto(argv []string) bool {
	for _, v := range argv {
		if v == banderaMetodoExacto || strings.HasPrefix(v, banderaMetodoExacto+"=") ||
			v == banderaDeshacerMetodoExacto || strings.HasPrefix(v, banderaDeshacerMetodoExacto+"=") {
			return true
		}
	}
	return false
}

func (s *sesionPreview) preparaMetodoExacto(argv []string) (*claseDalvik, *metodoDalvik, error) {
	if len(argv) != 3 || argv[0] != banderaMetodoExacto || len(argv[1]) > 2048 {
		return nil, nil, fmt.Errorf("se necesita una orden separada: %s paquete:clase/metodo(proto) dex-base64", banderaMetodoExacto)
	}
	pkg, seleccion, ok := strings.Cut(argv[1], ":")
	if !ok || s.m == nil || s.m.prog == nil || s.paquete == "" || pkg != s.paquete {
		return nil, nil, fmt.Errorf("la selección no pertenece a la aplicación viva")
	}
	clase, metodo, proto, err := parteFirmaDeIntercambio(seleccion)
	prefijo := "L" + strings.ReplaceAll(pkg, ".", "/") + "/"
	if err != nil || proto == "" || !strings.HasPrefix(clase, prefijo) || strings.HasPrefix(metodo, "<") {
		return nil, nil, fmt.Errorf("se necesita un método concreto declarado en el paquete y un descriptor completo")
	}
	viva := s.m.prog.clases[clase]
	if viva == nil {
		return nil, nil, fmt.Errorf("la clase seleccionada no existe en la sesión")
	}
	anterior := viva.metodos[metodo+proto]
	if anterior == nil || anterior.item == nil || anterior.acceso&(0x100|0x400|0x10000) != 0 {
		return nil, nil, fmt.Errorf("el método seleccionado no está declarado directamente con cuerpo compatible")
	}
	if len(argv[2]) > base64.StdEncoding.EncodedLen(maxDexMetodoExacto) || strings.ContainsAny(argv[2], "\r\n") {
		return nil, nil, fmt.Errorf("DEX demasiado grande o codificación inválida")
	}
	raw, err := base64.StdEncoding.Strict().DecodeString(argv[2])
	if err != nil || len(raw) == 0 || len(raw) > maxDexMetodoExacto {
		return nil, nil, fmt.Errorf("DEX demasiado grande o codificación inválida")
	}
	nuevo, err := readDex(raw)
	if err != nil {
		return nil, nil, err
	}
	// Localiza el DEX de la declaración en el programa cargado desde el APK.
	// No uses anterior.dex: un intercambio previo puede haberlo sustituido.
	// Los DEX originales tampoco incorporan clases añadidas por el delta masivo.
	prog := s.m.prog
	var original *dexFile
	dexes := prog.dexes
	if len(dexes) == 0 && prog.dex != nil {
		dexes = []*dexFile{prog.dex}
	}
	for _, d := range dexes {
		for _, c := range d.classes {
			if c.name != clase {
				continue
			}
			if original != nil {
				return nil, nil, fmt.Errorf("declaración original de clase ambigua")
			}
			original = d
		}
	}
	base := original
	if original == prog.dex {
		// El delta masivo conserva su línea base únicamente para el DEX primario.
		base = s.base
	}
	if original == nil || base == nil {
		return nil, nil, fmt.Errorf("no hay DEX original de la aplicación")
	}
	declarado, err := metodoDeDex(original, clase, metodo, proto)
	if err != nil || declarado.item == nil || declarado.acceso != anterior.acceso {
		return nil, nil, fmt.Errorf("el método no coincide con una declaración original de esta aplicación")
	}
	bloque, err := metodoDeDex(nuevo, clase, metodo, proto)
	if err != nil || bloque.item == nil || bloque.acceso != anterior.acceso {
		return nil, nil, fmt.Errorf("el DEX no declara un cuerpo compatible para la selección")
	}
	if err := s.m.validaMetadatosHotSwap(nuevo, clase); err != nil {
		return nil, nil, err
	}
	formaBase, err := formaDexExacto(base)
	if err != nil {
		return nil, nil, err
	}
	formaNueva, err := formaDexExacto(nuevo)
	if err != nil {
		return nil, nil, err
	}
	if !reflect.DeepEqual(formaBase, formaNueva) {
		return nil, nil, fmt.Errorf("el DEX cambia declaraciones o metadatos fuera del cuerpo elegido")
	}
	cambios, err := deltaDeDexes(base, nuevo)
	if err != nil {
		return nil, nil, err
	}
	for _, c := range cambios {
		if c.Tipo != "cambio" || c.Clase != clase || c.Nombre != metodo || c.Proto != proto {
			return nil, nil, fmt.Errorf("el DEX incluye otro cambio de código")
		}
	}
	bloque.declarante = clase
	return viva, bloque, nil
}

type miembrosDexExacto struct {
	super      string
	acceso     uint32
	interfaces string
	campos     map[dexField]campoDexExacto
	metodos    map[string][2]uint32
}

type campoDexExacto struct {
	banderas uint32
	estatico bool
	inicial  any
}

func formaDexExacto(d *dexFile) (map[string]miembrosDexExacto, error) {
	datos, err := d.methodsDeCadaClase()
	if err != nil {
		return nil, err
	}
	salida := make(map[string]miembrosDexExacto, len(d.classes))
	for _, c := range d.classes {
		if _, duplicada := salida[c.name]; duplicada {
			return nil, fmt.Errorf("clase DEX duplicada")
		}
		m := miembrosDexExacto{c.super, c.access, strings.Join(c.interfaces, "\x00"), map[dexField]campoDexExacto{}, map[string][2]uint32{}}
		cd := datos[c.name]
		for grupo, fs := range [][]encodedField{cd.instanceFields, cd.staticFields} {
			for _, f := range fs {
				if uint64(f.fieldIdx) >= uint64(len(d.fields)) || d.fields[f.fieldIdx].owner != c.name {
					return nil, fmt.Errorf("declaración de campo DEX inválida")
				}
				ref := d.fields[f.fieldIdx]
				if _, duplicado := m.campos[ref]; duplicado {
					return nil, fmt.Errorf("campo DEX duplicado")
				}
				v := campoDexExacto{banderas: f.accessFlags, estatico: grupo == 1}
				if v.estatico {
					v.inicial = valorCodificadoDeDex(d, f.valueType, f.value, f.valueWidth)
				}
				m.campos[ref] = v
			}
		}
		for grupo, ms := range [][]encodedMethod{cd.directs, cd.virtuals} {
			for _, em := range ms {
				if uint64(em.methodIdx) >= uint64(len(d.methods)) || d.methods[em.methodIdx].owner != c.name {
					return nil, fmt.Errorf("declaración de método DEX inválida")
				}
				ref := d.methods[em.methodIdx]
				firma := ref.name + descDeProto(ref.proto)
				if _, duplicado := m.metodos[firma]; duplicado {
					return nil, fmt.Errorf("método DEX duplicado")
				}
				m.metodos[firma] = [2]uint32{em.accessFlags, uint32(grupo)}
			}
		}
		salida[c.name] = m
	}
	return salida, nil
}

func (s *sesionPreview) preparaDeshacerMetodoExacto(argv []string) (*claseDalvik, *metodoDalvik, error) {
	if len(argv) != 2 || argv[0] != banderaDeshacerMetodoExacto || len(argv[1]) > 2048 {
		return nil, nil, fmt.Errorf("se necesita una orden separada para deshacer un método")
	}
	r := s.ultimoMetodoExacto
	if r == nil || r.firma != argv[1] || s.m == nil || s.m.prog != r.prog || r.prog.clases[r.clase.nombre] != r.clase ||
		r.clase.metodos[r.despues.nombre+r.despues.proto] != r.despues {
		return nil, nil, fmt.Errorf("no hay revisión exacta vigente para deshacer")
	}
	return r.clase, r.antes, nil
}

func (s *sesionPreview) ejecutaMetodoExacto(argv []string, escribir func(string), publica func(int), falla func(string) int) int {
	deshacer := len(argv) > 0 && argv[0] == banderaDeshacerMetodoExacto
	var clase *claseDalvik
	var bloque *metodoDalvik
	var rechazo error
	if deshacer {
		clase, bloque, rechazo = s.preparaDeshacerMetodoExacto(argv)
	} else {
		clase, bloque, rechazo = s.preparaMetodoExacto(argv)
	}
	s.actualizaRes()
	if rechazo != nil {
		s.res.Error = rechazo.Error()
	}
	anteriores := s.res.Intercambios
	if rechazo == nil {
		s.res.Intercambios = append(anteriores, resultadoIntercambio{
			Clase: clase.nombre, Metodo: bloque.nombre, Proto: bloque.proto, Existia: true,
			Antes: clase.metodos[bloque.nombre+bloque.proto], Despues: bloque,
		})
	}
	modelo, err := s.modeloConLayoutD20(false)
	if err != nil {
		s.res.Intercambios = anteriores
		return falla(err.Error())
	}
	datos, err := json.Marshal(modelo)
	if err != nil {
		s.res.Intercambios = anteriores
		return falla(err.Error())
	}
	codigo := 2
	if rechazo == nil {
		previo := clase.metodos[bloque.nombre+bloque.proto]
		instalaMetodo(clase, bloque)
		s.m.invalidaIndicesMetodos()
		if deshacer {
			s.ultimoMetodoExacto = nil
		} else {
			s.ultimoMetodoExacto = &revisionMetodoExacto{s.m.prog, clase, previo, bloque, argv[1]}
		}
		codigo = 0
	}
	escribir(string(datos))
	publica(codigo)
	return codigo
}
