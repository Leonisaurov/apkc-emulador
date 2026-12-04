package main

// Recursos XML empaquetados y callbacks SAX del intérprete Dalvik. Todo el contenido se resuelve
// desde el ZIP de la APK; el parser corre en Go y entrega los eventos a los métodos DEX reales.

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"strconv"
	"strings"
)

const (
	maxElementosSAX   = 100000
	maxProfundidadSAX = 256
)

type atributoSAX struct {
	uri, local, qname, valor string
}

type tokenXMLAndroid struct {
	tipo        int32
	profundidad int32
	elemento    *elementoLeido
}

func coincideStub(candidatos []string, sufijo string) bool {
	for _, candidato := range candidatos {
		if strings.HasSuffix(candidato, sufijo) {
			return true
		}
	}
	return false
}

func nombreDeClaseManifest(paquete, nombre string) string {
	if strings.HasPrefix(nombre, ".") {
		return paquete + nombre
	}
	if !strings.Contains(nombre, ".") {
		return paquete + "." + nombre
	}
	return nombre
}

func descriptorClaseManifest(nombre string) string {
	return "L" + strings.ReplaceAll(nombre, ".", "/") + ";"
}

func (m *maquinaDalvik) infoServicioSintetico(componente *objetoDalvik) *objetoDalvik {
	metadata := &objetoDalvik{clase: "Landroid/os/Bundle;", campos: map[string]any{}, bundle: map[string]any{}}
	if m == nil || m.manifest == nil || m.manifest.axml == nil {
		return &objetoDalvik{clase: "Landroid/content/pm/ServiceInfo;", campos: map[string]any{
			"Landroid/content/pm/ServiceInfo;.metaData": metadata,
		}}
	}
	paquete := m.apkPackage
	clase := ""
	if componente != nil {
		if valor, ok := componente.campos["component.package"].(string); ok && valor != "" {
			paquete = valor
		}
		clase, _ = componente.campos["component.class"].(string)
	}
	if strings.HasPrefix(clase, "L") && strings.HasSuffix(clase, ";") {
		clase = strings.ReplaceAll(strings.TrimSuffix(strings.TrimPrefix(clase, "L"), ";"), "/", ".")
	}
	raiz, err := m.manifest.arbol()
	if err != nil {
		return &objetoDalvik{clase: "Landroid/content/pm/ServiceInfo;", campos: map[string]any{
			"Landroid/content/pm/ServiceInfo;.metaData": metadata,
		}}
	}
	app := raiz.hijo("application")
	if app != nil {
		for _, servicio := range app.hijos {
			if servicio.nombre != "service" {
				continue
			}
			nombre := m.manifest.textoDeAtributo(servicio, uriDeRecursos, "name")
			if descriptorClaseManifest(nombreDeClaseManifest(paquete, nombre)) != descriptorClaseManifest(clase) {
				continue
			}
			for _, hijo := range servicio.hijos {
				if hijo.nombre != "meta-data" {
					continue
				}
				clave := m.manifest.textoDeAtributo(hijo, uriDeRecursos, "name")
				if clave == "" {
					continue
				}
				for _, atributo := range []string{"value", "resource"} {
					if valor, ok := hijo.atributo(uriDeRecursos, atributo); ok {
						switch valor.tipo {
						case tipoReferencia, tipoEnteroDec, tipoEnteroHex:
							metadata.bundle[clave] = int32(valor.datos)
						case tipoBooleano:
							metadata.bundle[clave] = int32(valor.datos)
						case tipoCadena:
							metadata.bundle[clave] = m.manifest.texto(valor)
						}
						break
					}
				}
			}
			break
		}
	}
	return &objetoDalvik{clase: "Landroid/content/pm/ServiceInfo;", campos: map[string]any{
		"Landroid/content/pm/ServiceInfo;.packageName": cadenaObjeto(paquete),
		"Landroid/content/pm/ServiceInfo;.name":        cadenaObjeto(clase),
		"Landroid/content/pm/ServiceInfo;.metaData":    metadata,
	}}
}

func (m *maquinaDalvik) parserXMLDeRecurso(resources *objetoDalvik, valorID any) (*objetoDalvik, error) {
	tabla := tablaDeRecursosSinteticos(resources)
	id, err := aInt32(valorID)
	if err != nil {
		return nil, err
	}
	if tabla == nil || m.apk == nil {
		return nil, nuevaExcepcion("Landroid/content/res/Resources$NotFoundException;",
			"XML resource %#08x is unavailable in this APK preview", uint32(id))
	}
	tipo, clave, ok := tabla.nombreDeId(uint32(id))
	entrada, tieneValor := tabla.valorDeId(uint32(id))
	if !ok || tipo != "xml" || !tieneValor || entrada.tipo != tipoCadena ||
		int(entrada.datos) >= len(tabla.global.cadenas) {
		return nil, nuevaExcepcion("Landroid/content/res/Resources$NotFoundException;",
			"resource %#08x is not an XML file", uint32(id))
	}
	ruta := tabla.global.cadenas[entrada.datos]
	if ruta == "" {
		ruta = "res/xml/" + clave + ".xml"
	}
	data, err := entradaDeZip(m.apk, ruta)
	if err != nil {
		return nil, nuevaExcepcion("Landroid/content/res/Resources$NotFoundException;", "%s: %v", ruta, err)
	}
	axml, err := leeAXML(data)
	if err != nil {
		return nil, nuevaExcepcion("Landroid/content/res/Resources$NotFoundException;", "%s: %v", ruta, err)
	}
	ctx := &contextoVista{axml: axml, tabla: tabla}
	raiz, err := ctx.arbol()
	if err != nil {
		return nil, nuevaExcepcion("Landroid/content/res/Resources$NotFoundException;", "%s: %v", ruta, err)
	}
	tokens := []tokenXMLAndroid{{tipo: 0, profundidad: 0}}
	var agrega func(*elementoLeido, int32)
	agrega = func(elemento *elementoLeido, profundidad int32) {
		tokens = append(tokens, tokenXMLAndroid{tipo: 2, profundidad: profundidad, elemento: elemento})
		for _, hijo := range elemento.hijos {
			agrega(hijo, profundidad+1)
		}
		tokens = append(tokens, tokenXMLAndroid{tipo: 3, profundidad: profundidad, elemento: elemento})
	}
	agrega(raiz, 1)
	tokens = append(tokens, tokenXMLAndroid{tipo: 1, profundidad: 0})
	parser := &objetoDalvik{clase: "Landroid/content/res/XmlResourceParser;", campos: map[string]any{
		"xml.parser":  true,
		"xml.tokens":  tokens,
		"xml.index":   int32(0),
		"xml.context": ctx,
		"xml.path":    ruta,
	}}
	return parser, nil
}

func atiendeParserXML(parser *objetoDalvik, nombre, proto string, vals []any) (any, bool, error) {
	tokens, _ := parser.campos["xml.tokens"].([]tokenXMLAndroid)
	indice, _ := aInt32(parser.campos["xml.index"])
	if len(tokens) == 0 || indice < 0 || int(indice) >= len(tokens) {
		return nil, true, nuevaExcepcion("Ljava/lang/IllegalStateException;", "XmlResourceParser sin evento actual")
	}
	actual := tokens[indice]
	switch nombre {
	case "getEventType":
		if proto == "()I" && len(vals) == 0 {
			return actual.tipo, true, nil
		}
	case "getDepth":
		if proto == "()I" && len(vals) == 0 {
			return actual.profundidad, true, nil
		}
	case "getName":
		if proto == "()Ljava/lang/String;" && len(vals) == 0 {
			if actual.elemento == nil {
				return nil, true, nil
			}
			return cadenaObjeto(actual.elemento.nombre), true, nil
		}
	case "next":
		if proto == "()I" && len(vals) == 0 {
			if indice+1 < int32(len(tokens)) {
				indice++
				parser.campos["xml.index"] = indice
			}
			return tokens[indice].tipo, true, nil
		}
	case "getAttributeFloatValue", "getAttributeIntValue", "getAttributeBooleanValue", "getAttributeValue":
		if actual.elemento == nil || (actual.tipo != 2 && actual.tipo != 3) {
			cierre := strings.LastIndex(proto, ")")
			if cierre < 0 || cierre+1 >= len(proto) {
				return nil, true, nil
			}
			return valorCero(proto[cierre+1:]), true, nil
		}
		if len(vals) < 2 {
			return nil, false, nil
		}
		ctx, _ := parser.campos["xml.context"].(*contextoVista)
		uri, local := textoDe(vals[0]), textoDe(vals[1])
		var texto string
		for _, atributo := range actual.elemento.attrs {
			if atributo.ns == uri && atributo.nombre == local {
				if ctx != nil {
					texto = ctx.texto(atributo.valor)
				} else {
					texto = atributo.raw
				}
				break
			}
		}
		switch nombre {
		case "getAttributeValue":
			if proto == "(Ljava/lang/String;Ljava/lang/String;)Ljava/lang/String;" {
				if texto == "" {
					return nil, true, nil
				}
				return cadenaObjeto(texto), true, nil
			}
		case "getAttributeFloatValue":
			if len(vals) == 3 && proto == "(Ljava/lang/String;Ljava/lang/String;F)F" {
				defecto, _ := aFloat64(vals[2])
				if texto == "" {
					return float32(defecto), true, nil
				}
				n, err := strconv.ParseFloat(strings.TrimSpace(texto), 32)
				if err != nil {
					return float32(defecto), true, nil
				}
				return float32(n), true, nil
			}
		case "getAttributeIntValue":
			if len(vals) == 3 && proto == "(Ljava/lang/String;Ljava/lang/String;I)I" {
				defecto, _ := aInt32(vals[2])
				if texto == "" {
					return defecto, true, nil
				}
				n, err := strconv.ParseInt(strings.TrimSpace(texto), 0, 32)
				if err != nil {
					return defecto, true, nil
				}
				return int32(n), true, nil
			}
		case "getAttributeBooleanValue":
			if len(vals) == 3 && proto == "(Ljava/lang/String;Ljava/lang/String;Z)Z" {
				defecto := boolDe(vals[2])
				if texto == "" {
					return boolAInt(defecto), true, nil
				}
				return boolAInt(strings.EqualFold(texto, "true") || texto == "1"), true, nil
			}
		}
	}
	return nil, false, nil
}

// intentaStubXML resuelve las operaciones que enlazan recursos raw con un parser SAX. Las clases
// de la app (en particular el DefaultHandler) siguen ejecutándose desde su DEX.
func (m *maquinaDalvik) intentaStubXML(candidatos []string, nombre, proto string, vals []any, receptor any) (any, bool, error) {
	if !stubsFrameworkActivos {
		return nil, false, nil
	}
	obj, _ := receptor.(*objetoDalvik)
	switch nombre {
	case "<init>":
		if obj != nil && coincideStub(candidatos, "Landroid/content/ComponentName;") {
			switch proto {
			case "(Landroid/content/Context;Ljava/lang/Class;)V":
				if len(vals) == 2 {
					obj.campos["component.package"] = m.apkPackage
					obj.campos["component.class"] = claseDeLiteral(vals[1])
					return nil, true, nil
				}
			case "(Ljava/lang/String;Ljava/lang/String;)V":
				if len(vals) == 2 {
					obj.campos["component.package"] = textoDe(vals[0])
					obj.campos["component.class"] = textoDe(vals[1])
					return nil, true, nil
				}
			}
		}
		if obj != nil && coincideStub(candidatos, "Ljava/util/Stack;") && proto == "()V" && len(vals) == 0 {
			obj.lista = []any{}
			return nil, true, nil
		}
	case "getServiceInfo":
		if obj != nil && coincideStub(candidatos, "Landroid/content/pm/PackageManager;") &&
			proto == "(Landroid/content/ComponentName;I)Landroid/content/pm/ServiceInfo;" && len(vals) == 2 {
			componente, _ := vals[0].(*objetoDalvik)
			return m.infoServicioSintetico(componente), true, nil
		}
	case "getPackageName":
		if obj != nil && proto == "()Ljava/lang/String;" && len(vals) == 0 {
			if coincideStub(candidatos, "Landroid/content/Context;") {
				return cadenaObjeto(m.apkPackage), true, nil
			}
			if coincideStub(candidatos, "Landroid/content/ComponentName;") {
				valor, _ := obj.campos["component.package"].(string)
				return cadenaObjeto(valor), true, nil
			}
		}
	case "getClassName":
		if obj != nil && coincideStub(candidatos, "Landroid/content/ComponentName;") && proto == "()Ljava/lang/String;" && len(vals) == 0 {
			valor, _ := obj.campos["component.class"].(string)
			return cadenaObjeto(valor), true, nil
		}
	case "empty":
		if obj != nil && coincideStub(candidatos, "Ljava/util/Stack;") && proto == "()Z" && len(vals) == 0 {
			return boolAInt(len(obj.lista) == 0), true, nil
		}
	case "peek", "pop":
		if obj != nil && coincideStub(candidatos, "Ljava/util/Stack;") && proto == "()Ljava/lang/Object;" && len(vals) == 0 {
			if len(obj.lista) == 0 {
				return nil, true, nuevaExcepcion("Ljava/util/EmptyStackException;", "")
			}
			ultimo := len(obj.lista) - 1
			valor := obj.lista[ultimo]
			if nombre == "pop" {
				obj.lista = obj.lista[:ultimo]
			}
			return valor, true, nil
		}
	case "push":
		if obj != nil && coincideStub(candidatos, "Ljava/util/Stack;") &&
			proto == "(Ljava/lang/Object;)Ljava/lang/Object;" && len(vals) == 1 {
			obj.lista = append(obj.lista, vals[0])
			return vals[0], true, nil
		}
	case "newInstance":
		if proto == "()Ljavax/xml/parsers/SAXParserFactory;" &&
			coincideStub(candidatos, "Ljavax/xml/parsers/SAXParserFactory;") {
			return &objetoDalvik{clase: "Ljavax/xml/parsers/SAXParserFactory;", campos: map[string]any{
				"sax.factory": true,
			}}, true, nil
		}
	case "newSAXParser":
		if obj != nil && obj.campos["sax.factory"] == true && proto == "()Ljavax/xml/parsers/SAXParser;" {
			return &objetoDalvik{clase: "Ljavax/xml/parsers/SAXParser;", campos: map[string]any{
				"sax.parser": true,
			}}, true, nil
		}
	case "parse":
		if obj != nil && obj.campos["sax.parser"] == true &&
			proto == "(Ljava/io/InputStream;Lorg/xml/sax/helpers/DefaultHandler;)V" && len(vals) == 2 {
			stream, _ := vals[0].(*objetoDalvik)
			handler, _ := vals[1].(*objetoDalvik)
			if stream == nil || handler == nil {
				return nil, true, nuevaExcepcion("Ljava/lang/NullPointerException;", "SAXParser.parse requiere stream y handler")
			}
			data, ok := stream.campos["input.bytes"].([]byte)
			if !ok {
				return nil, true, nuevaExcepcion("Ljava/io/IOException;", "el InputStream no tiene bytes de APK")
			}
			m.intentosSAX++
			if err := m.parseaSAX(data, handler); err != nil {
				m.errorSAX = err.Error()
				if excepcionDe(err) != nil {
					return nil, true, err
				}
				return nil, true, nuevaExcepcion("Lorg/xml/sax/SAXException;", "%v", err)
			}
			return nil, true, nil
		}
	case "getIdentifier":
		if obj != nil && esRecursosSinteticos(obj) &&
			proto == "(Ljava/lang/String;Ljava/lang/String;Ljava/lang/String;)I" && len(vals) == 3 {
			tabla := tablaDeRecursosSinteticos(obj)
			if tabla == nil {
				return int32(0), true, nil
			}
			nombreRecurso, tipo, paquete := textoDe(vals[0]), textoDe(vals[1]), textoDe(vals[2])
			if m.apkPackage != "" && paquete != "" && paquete != m.apkPackage {
				return int32(0), true, nil
			}
			id, ok := tabla.idDeNombre(tipo, nombreRecurso)
			if !ok {
				return int32(0), true, nil
			}
			return int32(id), true, nil
		}
	case "getString":
		if obj != nil && esRecursosSinteticos(obj) && proto == "(I)Ljava/lang/String;" && len(vals) == 1 {
			tabla := tablaDeRecursosSinteticos(obj)
			id, err := aInt32(vals[0])
			if err != nil {
				return nil, true, err
			}
			if tabla != nil {
				if tipo, _, ok := tabla.nombreDeId(uint32(id)); ok && tipo == "string" {
					if valor, ok := tabla.valorDeId(uint32(id)); ok && valor.tipo == tipoCadena &&
						int(valor.datos) < len(tabla.global.cadenas) {
						return cadenaObjeto(tabla.global.cadenas[valor.datos]), true, nil
					}
				}
			}
		}
	case "openRawResource":
		if obj != nil && esRecursosSinteticos(obj) && proto == "(I)Ljava/io/InputStream;" && len(vals) == 1 {
			tabla := tablaDeRecursosSinteticos(obj)
			id, err := aInt32(vals[0])
			if err != nil {
				return nil, true, err
			}
			if tabla == nil || m.apk == nil {
				return nil, true, nuevaExcepcion("Landroid/content/res/Resources$NotFoundException;",
					"resource %#08x is unavailable in this APK preview", uint32(id))
			}
			tipo, clave, existe := tabla.nombreDeId(uint32(id))
			valor, tieneValor := tabla.valorDeId(uint32(id))
			if !existe || tipo != "raw" || !tieneValor || valor.tipo != tipoCadena ||
				int(valor.datos) >= len(tabla.global.cadenas) {
				return nil, true, nuevaExcepcion("Landroid/content/res/Resources$NotFoundException;",
					"resource %#08x is not a raw file", uint32(id))
			}
			ruta := tabla.global.cadenas[valor.datos]
			if ruta == "" {
				ruta = "res/raw/" + clave + ".xml"
			}
			data, err := entradaDeZip(m.apk, ruta)
			if err != nil {
				return nil, true, nuevaExcepcion("Landroid/content/res/Resources$NotFoundException;",
					"resource %s: %v", ruta, err)
			}
			m.recursosRawAbiertos = append(m.recursosRawAbiertos, ruta)
			return &objetoDalvik{clase: "Ljava/io/ByteArrayInputStream;", campos: map[string]any{
				"input.bytes":  data,
				"input.closed": false,
			}}, true, nil
		}
	case "getXml":
		if obj != nil && esRecursosSinteticos(obj) && proto == "(I)Landroid/content/res/XmlResourceParser;" && len(vals) == 1 {
			parser, err := m.parserXMLDeRecurso(obj, vals[0])
			if err != nil {
				return nil, true, err
			}
			return parser, true, nil
		}
	case "next", "getEventType", "getDepth", "getName", "getAttributeFloatValue", "getAttributeValue", "getAttributeIntValue", "getAttributeBooleanValue":
		if obj != nil && obj.campos["xml.parser"] == true {
			return atiendeParserXML(obj, nombre, proto, vals)
		}
	case "getLength", "getQName", "getValue", "getURI", "getLocalName", "getType":
		if obj != nil && obj.clase == "Lorg/xml/sax/Attributes;" {
			atributos, _ := obj.campos["sax.atributos"].([]atributoSAX)
			switch {
			case nombre == "getLength" && proto == "()I" && len(vals) == 0:
				return int32(len(atributos)), true, nil
			case len(vals) == 1 && proto == "(I)Ljava/lang/String;":
				indice, err := aInt32(vals[0])
				if err != nil {
					return nil, true, err
				}
				if indice < 0 || int(indice) >= len(atributos) {
					return nil, true, nil
				}
				a := atributos[indice]
				switch nombre {
				case "getQName":
					return cadenaObjeto(a.qname), true, nil
				case "getValue":
					return cadenaObjeto(a.valor), true, nil
				case "getURI":
					return cadenaObjeto(a.uri), true, nil
				case "getLocalName":
					return cadenaObjeto(a.local), true, nil
				case "getType":
					return cadenaObjeto("CDATA"), true, nil
				}
			case nombre == "getValue" && len(vals) == 1 && proto == "(Ljava/lang/String;)Ljava/lang/String;":
				buscado := textoDe(vals[0])
				for _, a := range atributos {
					if a.qname == buscado || a.local == buscado {
						return cadenaObjeto(a.valor), true, nil
					}
				}
				return nil, true, nil
			case nombre == "getValue" && len(vals) == 2 && proto == "(Ljava/lang/String;Ljava/lang/String;)Ljava/lang/String;":
				uri, local := textoDe(vals[0]), textoDe(vals[1])
				for _, a := range atributos {
					if a.uri == uri && a.local == local {
						return cadenaObjeto(a.valor), true, nil
					}
				}
				return nil, true, nil
			}
		}
	case "close":
		if obj != nil && obj.campos["input.bytes"] != nil && proto == "()V" && len(vals) == 0 {
			obj.campos["input.closed"] = true
			return nil, true, nil
		}
	}
	return nil, false, nil
}

func (m *maquinaDalvik) parseaSAX(data []byte, handler *objetoDalvik) error {
	if len(data) == 0 {
		return fmt.Errorf("XML vacío")
	}
	decoder := xml.NewDecoder(bytes.NewReader(data))
	decoder.Strict = true
	profundidad, elementos := 0, 0
	invoca := func(nombre, proto string, argumentos []any, tipos []string) error {
		metodo := m.buscaMetodo(handler.clase, nombre, proto)
		if metodo == nil {
			return nil // DefaultHandler hereda no-ops para los callbacks que la app no redefine.
		}
		_, err := m.ejecutaCuerpo(handler.clase, metodo,
			append([]any{handler}, argumentos...), append([]string{handler.clase}, tipos...))
		if err == nil {
			m.callbacksSAX++
		}
		return err
	}
	for {
		token, err := decoder.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
		switch elemento := token.(type) {
		case xml.StartElement:
			profundidad++
			elementos++
			if profundidad > maxProfundidadSAX || elementos > maxElementosSAX {
				return fmt.Errorf("el XML supera los límites de profundidad o elementos del parser")
			}
			atributos := make([]atributoSAX, 0, len(elemento.Attr))
			for _, atributo := range elemento.Attr {
				atributos = append(atributos, atributoSAX{
					uri: atributo.Name.Space, local: atributo.Name.Local,
					qname: atributo.Name.Local, valor: atributo.Value,
				})
			}
			attrs := &objetoDalvik{clase: "Lorg/xml/sax/Attributes;", campos: map[string]any{
				"sax.atributos": atributos,
			}}
			uri, local := elemento.Name.Space, elemento.Name.Local
			if err := invoca("startElement", "(Ljava/lang/String;Ljava/lang/String;Ljava/lang/String;Lorg/xml/sax/Attributes;)V",
				[]any{cadenaObjeto(uri), cadenaObjeto(local), cadenaObjeto(local), attrs},
				[]string{"Ljava/lang/String;", "Ljava/lang/String;", "Ljava/lang/String;", "Lorg/xml/sax/Attributes;"}); err != nil {
				return err
			}
		case xml.EndElement:
			uri, local := elemento.Name.Space, elemento.Name.Local
			if err := invoca("endElement", "(Ljava/lang/String;Ljava/lang/String;Ljava/lang/String;)V",
				[]any{cadenaObjeto(uri), cadenaObjeto(local), cadenaObjeto(local)},
				[]string{"Ljava/lang/String;", "Ljava/lang/String;", "Ljava/lang/String;"}); err != nil {
				return err
			}
			profundidad--
		case xml.CharData:
			unidades := unidadesDeCadena(string(elemento))
			if len(unidades) == 0 {
				continue
			}
			caracteres := make([]any, len(unidades))
			for i, unidad := range unidades {
				caracteres[i] = int32(unidad)
			}
			if err := invoca("characters", "([CII)V",
				[]any{&arregloDalvik{tipo: "[C", datos: caracteres}, int32(0), int32(len(caracteres))},
				[]string{"[C", "I", "I"}); err != nil {
				return err
			}
		case xml.Directive:
			// encoding/xml no resuelve entidades externas. Rechazar declaraciones evita que una
			// implementación futura del parser pueda abrir archivos o red por contenido del APK.
			return fmt.Errorf("XML con directiva no admitida: %s", strings.TrimSpace(string(elemento)))
		}
	}
	m.elementosSAX += elementos
	return nil
}
