package main

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"fmt"
	"testing"
)

func maquinaExportacionPrueba(t *testing.T, clase string, flags uint32) *maquinaDalvik {
	t.Helper()
	paquete := "org.ejemplo.exportador"
	attr := func(ns, name, text string) atributoEscribir {
		var id uint32
		if ns == "android" {
			id = map[string]uint32{"name": 0x01010003, "authorities": 0x01010018}[name]
		}
		return atributoEscribir{ns: ns, nombre: name, id: id, tipo: tipoCadena, texto: text}
	}
	provider := &elementoEscribir{nombre: "provider", attrs: []atributoEscribir{
		attr("android", "name", clase), attr("android", "authorities", paquete+".archivos;org.ejemplo.alias"),
		{ns: "android", nombre: "exported", id: 0x01010010, tipo: tipoBooleano},
		{ns: "android", nombre: "grantUriPermissions", id: 0x0101001b, tipo: tipoBooleano, datos: flags},
	}, hijos: []*elementoEscribir{{nombre: "meta-data", attrs: []atributoEscribir{
		attr("android", "name", pathsMetadata), {ns: "android", nombre: "resource", id: 0x01010025, tipo: tipoReferencia, datos: 0x7f010000},
	}}}}
	manifest, err := escribeAXML(documentoAXML{ns: []declaracionNS{{prefijo: "android", uri: uriAndroid, linea: 1}}, raiz: &elementoEscribir{
		nombre: "manifest", attrs: []atributoEscribir{attr("", "package", paquete)},
		hijos: []*elementoEscribir{{nombre: "application", hijos: []*elementoEscribir{provider}}},
	}})
	if err != nil {
		t.Fatal(err)
	}
	config, err := escribeAXML(documentoAXML{raiz: &elementoEscribir{nombre: "paths", hijos: []*elementoEscribir{
		{nombre: "external-path", attrs: []atributoEscribir{attr("", "name", "amplio"), attr("", "path", ".")}},
		{nombre: "external-files-path", attrs: []atributoEscribir{attr("", "name", "exportados"), attr("", "path", ".")}},
		{nombre: "files-path", attrs: []atributoEscribir{attr("", "name", "privados"), attr("", "path", "salida")}},
		{nombre: "cache-path", attrs: []atributoEscribir{attr("", "name", "temporal"), attr("", "path", ".")}},
	}}})
	if err != nil {
		t.Fatal(err)
	}
	arsc, err := escribeTablaRecursos(tablaEscribir{idPaquete: 0x7f, nombrePaquete: paquete, global: []string{"res/xml/paths.xml"},
		nombresTipo: []string{"xml"}, claves: []string{"file_paths"}, tipos: []tipoEscribir{{id: 1, specFlags: []uint32{0},
			bloques: []bloqueEscribir{{entradas: []entradaEscribir{{clave: 0, valor: valorEscribir{tipo: tipoCadena, datos: 0}}}}},
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	data := zipDeEntradas(t, map[string][]byte{"AndroidManifest.xml": manifest, "resources.arsc": arsc, "res/xml/paths.xml": config})
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	tabla, err := leeTabla(arsc)
	if err != nil {
		t.Fatal(err)
	}
	xml, err := leeAXML(manifest)
	if err != nil {
		t.Fatal(err)
	}
	m := nuevaMaquina(nil, tabla)
	m.apk, m.apkPackage, m.manifest = zr, paquete, &contextoVista{axml: xml, tabla: tabla}
	return m
}

func TestExportacionLocalProviderYChooser(t *testing.T) {
	for _, clase := range []string{"android.support.v4.content.FileProvider", "androidx.core.content.FileProvider"} {
		t.Run(clase, func(t *testing.T) {
			m := maquinaExportacionPrueba(t, clase, 1)
			p := m.providerLocal("org.ejemplo.alias")
			if p == nil || p.clase != clase || p.paquete != m.apkPackage || m.providerLocal("org.ejemplo.no") != nil {
				t.Fatalf("resolución de manifiesto: %+v", p)
			}
			parser, err := m.providerLocalXml(p, pathsMetadata)
			if err != nil || parser == nil {
				t.Fatalf("XML: %v", err)
			}
			rp := parser.campos["xml.parserD17"].(*xmlParserD17)
			if rp.events[1].node.nombre != "paths" || rp.events[2].node.nombre != "external-path" {
				t.Fatal("no se leyó XML real")
			}
			for _, ruta := range []string{"/data/app/org.el.otro/base.apk", "/storage/emulated/0/Android/data/org.otro/files/juego.apk", "/storage/emulated/0/Android/data/org.ejemplo.exportador/files/../cache/juego.apk"} {
				if _, err := m.uriExportacion(p, ruta); err == nil {
					t.Fatalf("aceptó ruta ajena %q", ruta)
				}
			}
			ruta := m.romActiva().almacen + "/Android/data/" + m.apkPackage + "/files/Juego ñ.apk"
			uri, err := m.uriExportacion(p, ruta)
			if err != nil || uri.campos["uri.raw"] != "content://org.ejemplo.alias/exportados/Juego%20%C3%B1.apk" {
				t.Fatalf("URI local = %+v, %v", uri, err)
			}
			envio := &objetoDalvik{clase: "Landroid/content/Intent;", campos: map[string]any{"intent.accion": "android.intent.action.SEND"}}
			invoca := func(owner, nombre string, receptor any, vals ...any) any {
				proto := dexProto{returnType: "Landroid/content/Intent;"}
				switch nombre {
				case "setType":
					proto.params = []string{"Ljava/lang/String;"}
				case "addFlags":
					proto.params = []string{"I"}
				case "putExtra":
					proto.params = []string{"Ljava/lang/String;", "Landroid/os/Parcelable;"}
				case "createChooser":
					proto.params = []string{"Landroid/content/Intent;", "Ljava/lang/CharSequence;"}
				}
				v, atendido, err := m.atiendeExportacion(&dexMethod{owner: owner, name: nombre, proto: proto}, receptor, vals)
				if err != nil || !atendido {
					t.Fatalf("%s.%s: handled=%v err=%v", owner, nombre, atendido, err)
				}
				return v
			}
			invoca("Landroid/content/Intent;", "setType", envio, cadenaObjeto("application/vnd.android.package-archive"))
			invoca("Landroid/content/Intent;", "addFlags", envio, int32(1))
			invoca("Landroid/content/Intent;", "putExtra", envio,
				cadenaObjeto("android.intent.extra.STREAM"), uri)
			chooser := invoca("Landroid/content/Intent;", "createChooser", nil,
				envio, cadenaObjeto("Compartir con")).(*objetoDalvik)
			if ok, err := m.startChooserExportacion(chooser); !ok || err == nil || m.reciboExportacion != nil {
				t.Fatal("archivo no preparado fue aceptado")
			}
			r := m.romActiva()
			original := []byte("contenido de prueba")
			base := "/data/app/" + m.apkPackage + "/base.apk"
			r.poneBinario(base, original)
			r.apps = []appInstaladaSembrada{{paquete: m.apkPackage, apkRuta: base, sha256: fmt.Sprintf("%x", sha256.Sum256(original))}}
			if !m.guardaPreparacionCompartir(ruta, original) {
				t.Fatal("no se preparó archivo de prueba")
			}
			r.poneBinario(ruta, original)
			falsificada := &objetoDalvik{clase: uri.clase, campos: map[string]any{"uri.raw": uri.campos["uri.raw"]}}
			envio.campos["intent.stream.local"] = falsificada
			if ok, err := m.startChooserExportacion(chooser); !ok || err == nil || m.reciboExportacion != nil {
				t.Fatal("URI sin capacidad local fue aceptada")
			}
			envio.campos["intent.stream.local"] = uri
			if ok, err := m.startChooserExportacion(chooser); !ok || err != nil || m.reciboExportacion == nil {
				t.Fatalf("no se preparó el chooser: %v", err)
			}
			if rec := m.reciboExportacion; rec.Paquete != m.apkPackage || rec.Bytes != len(original) || len(rec.SHA256) != 64 || rec.Titulo != "Compartir con" {
				t.Fatalf("recibo: %+v", rec)
			}
			if m.pendiente != "" || len(m.peticionesRed) > 0 {
				t.Fatal("la preparación activó un destino externo")
			}
		})
	}
	m := maquinaExportacionPrueba(t, "androidx.core.content.FileProvider", 0)
	p := m.providerLocal("org.ejemplo.alias")
	if _, err := m.uriExportacion(p, m.romActiva().almacen+"/Android/data/"+m.apkPackage+"/files/x.apk"); err == nil {
		t.Fatal("sin grantUriPermissions")
	}
}
