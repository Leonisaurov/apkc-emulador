package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"strconv"
	"testing"
	"time"
)

func ofertaArchivoDePrueba(t *testing.T, m *maquinaDalvik, nombre string, b []byte) (string, *objetoDalvik) {
	t.Helper()
	r := m.romActiva()
	ruta := r.almacen + "/Android/data/" + m.apkPackage + "/files/" + nombre
	r.arbol[ruta] = &romNodo{ruta: ruta, binario: true, bytes: append([]byte(nil), b...)}
	uri, err := m.uriExportacion(m.providerLocal("org.ejemplo.alias"), ruta)
	if err != nil {
		t.Fatal(err)
	}
	return ruta, &objetoDalvik{clase: "Landroid/content/Intent;", campos: map[string]any{
		"intent.accion": "android.intent.action.SEND", "intent.mime": "text/plain",
		"intent.flags": int32(1), "intent.stream.local": uri,
	}}
}
func iniciarOferta(t *testing.T, m *maquinaDalvik, intent *objetoDalvik) *archivoCompartidoVista {
	t.Helper()
	if ok, err := m.startChooserExportacion(intent); !ok || err != nil || m.archivoCompartido == nil {
		t.Fatalf("no se ofreció archivo: %v", err)
	}
	return &m.archivoCompartido.vista
}

func TestPuenteCompartirCapacidadInmutableYRevocacion(t *testing.T) {
	m := maquinaExportacionPrueba(t, "androidx.core.content.FileProvider", 1)
	b := bytes.Repeat([]byte("copia local\n"), maxBloqueCompartido/8)
	ruta, intent := ofertaArchivoDePrueba(t, m, "Informe ñ.txt", b)
	sha := sha256.Sum256(b)
	o := iniciarOferta(t, m, intent)
	if len(o.ID) != 32 || o.Nombre != "Informe ñ.txt" || o.Tipo != "text/plain" || o.Bytes != len(b) || o.SHA256 != "" {
		t.Fatalf("metadatos no coinciden: %+v", o)
	}
	y, err := json.Marshal(o)
	if err != nil || bytes.Contains(y, []byte(ruta)) || bytes.Contains(y, []byte("copia local")) {
		t.Fatal("metadatos contienen ruta o bytes")
	}
	s := &sesionPreview{m: m}
	otro := maquinaExportacionPrueba(t, "androidx.core.content.FileProvider", 1)
	_, otroIntent := ofertaArchivoDePrueba(t, otro, "Otro.txt", []byte("otro"))
	iniciarOferta(t, otro, otroIntent)
	for _, args := range [][]string{{leerArchivoCompartido, o.ID, "-1"}, {leerArchivoCompartido, o.ID, "1"}, {leerArchivoCompartido, o.ID, "00"},
		{leerArchivoCompartido, o.ID, strconv.Itoa(o.Bytes + 1)}, {leerArchivoCompartido, o.ID, ruta},
		{retirarArchivoCompartido, "" + otro.archivoCompartido.vista.ID},
	} {
		if _, err := m.ordenArchivoCompartido(args); err == nil {
			t.Fatalf("aceptó argumentos inválidos: %v", args[0])
		}
	}
	if _, err := otro.ordenArchivoCompartido([]string{leerArchivoCompartido, o.ID, "0"}); err == nil {
		t.Fatal("la sesión ajena leyó la capacidad")
	}
	// Mutate/delete live guest storage after the offer; host reads exact immutable
	// bytes by ID, not a path that could now point to a different file.
	b[0] = 'X'
	m.romActiva().poneBinario(ruta, []byte("contenido de reemplazo"))
	delete(m.romActiva().arbol, ruta)
	var salida []byte
	for {
		var jsonLinea string
		if codigo := s.ejecutaOrden(7, []string{leerArchivoCompartido, o.ID, strconv.Itoa(len(salida))}, func(x string) { jsonLinea = x }); codigo != 0 {
			t.Fatalf("lectura vía sesión falló: %s", jsonLinea)
		}
		var wire map[string]bloqueCompartidoVista
		if err := json.Unmarshal([]byte(jsonLinea), &wire); err != nil {
			t.Fatal(err)
		}
		c := wire["archivoCompartidoBloque"]
		if len(salida) == 0 && c.SHA256 != hex.EncodeToString(sha[:]) || len(salida) != 0 && c.SHA256 != "" {
			t.Fatal("huella ausente al preparar o repetida en otro bloque")
		}
		if c.ID != o.ID || c.Offset != len(salida) || len(c.Datos) > maxBloqueCompartido {
			t.Fatal("fragmento inválido")
		}
		salida = append(salida, c.Datos...)
		if c.Fin {
			break
		}
		if len(c.Datos) == 0 {
			t.Fatal("no avanza")
		}
	}
	if sha256.Sum256(salida) != sha || m.pendiente != "" || len(m.peticionesRed) > 0 {
		t.Fatal("bytes cambiaron o hubo salida")
	}
	if s.ejecutaOrden(8, []string{retirarArchivoCompartido, o.ID}, func(string) {}) != 0 || m.archivoCompartido != nil {
		t.Fatal("no se retiró")
	}
	if s.ejecutaOrden(9, []string{leerArchivoCompartido, o.ID, "0"}, func(string) {}) != 2 {
		t.Fatal("se reutilizó capacidad retirada")
	}
}

func TestPuenteCompartirFronteras(t *testing.T) {
	for _, tema := range []string{"sin grant", "clip", "explicito", "falsificado", "varios", "mime", "apk falso", "enlace", "padre enlace", "grande", "dispositivo"} {
		t.Run(tema, func(t *testing.T) {
			m := maquinaExportacionPrueba(t, "android.support.v4.content.FileProvider", 1)
			ruta, i := ofertaArchivoDePrueba(t, m, "nota.txt", nil)
			a := iniciarOferta(t, m, i)
			if a.Bytes != 0 {
				t.Fatal("archivo vacío no conservado")
			}
			v, _ := m.ordenArchivoCompartido([]string{leerArchivoCompartido, a.ID, "0"})
			if c := v.(map[string]bloqueCompartidoVista)["archivoCompartidoBloque"]; !c.Fin || c.Datos == nil {
				t.Fatal("el bloque final vacío debe convertirse en base64 vacío")
			}
			switch tema {
			case "sin grant":
				i.campos["intent.flags"] = int32(2)
			case "clip":
				i.campos["intent.share.conflicto"] = true
			case "explicito":
				i.campos["intent.share.explicito"] = true
			case "falsificado":
				i.campos["intent.stream.local"] = &objetoDalvik{clase: "Landroid/net/Uri;", campos: map[string]any{"uri.raw": "content://org.ejemplo.alias/nota.txt"}}
			case "varios":
				i.campos["intent.accion"] = "android.intent.action.SEND_MULTIPLE"
			case "mime":
				i.campos["intent.mime"] = "text/html; charset=UTF-8"
			case "apk falso":
				_, i = ofertaArchivoDePrueba(t, m, "otro.apk", []byte("texto"))
			case "enlace":
				m.romActiva().arbol[ruta].enlace = "/sdcard/otro"
			case "padre enlace":
				m.romActiva().arbol[ruta[:len(ruta)-len("/nota.txt")]] = &romNodo{enlace: "/sdcard/otro"}
			case "grande":
				m.romActiva().arbol[ruta].bytes = make([]byte, maxArchivoCompartido+1)
			case "dispositivo":
				_, i = ofertaArchivoDePrueba(t, m, "CON.txt", nil)
			}
			if ok, err := m.startChooserExportacion(i); !ok || err == nil || m.archivoCompartido != nil {
				t.Fatalf("la solicitud inválida no revocó la anterior: %s", tema)
			}
		})
	}
}

func TestPuenteCompartirRaicesPropiasFileProvider(t *testing.T) {
	m := maquinaExportacionPrueba(t, "androidx.core.content.FileProvider", 1)
	p := m.providerLocal("org.ejemplo.alias")
	base := m.baseDatosPrivados()
	for _, caso := range []struct {
		ruta, nombreURI string
		bien            bool
	}{
		{base + "/files/salida/a.txt", "privados/a.txt", true},
		{base + "/cache/a.txt", "temporal/a.txt", true},
		{base + "/files/salida_otra/a.txt", "", false},
		{base + "/shared_prefs/a.xml", "", false},
		{"/data/data/org.otro/files/salida/a.txt", "", false},
	} {
		u, e := m.uriExportacion(p, caso.ruta)
		if !caso.bien {
			if e == nil {
				t.Fatalf("se autorizó %s", caso.ruta)
			}
			continue
		}
		if e != nil || u.campos["uri.raw"] != "content://org.ejemplo.alias/"+caso.nombreURI {
			t.Fatalf("ruta propia no disponible: %s: %v", caso.ruta, e)
		}
		m.romActiva().arbol[caso.ruta] = &romNodo{contenido: "test"}
		i := &objetoDalvik{clase: "Landroid/content/Intent;", campos: map[string]any{
			"intent.accion": "android.intent.action.SEND", "intent.mime": "text/plain",
			"intent.flags": int32(1), "intent.stream.local": u,
		}}
		if o := iniciarOferta(t, m, i); o.Bytes != 4 {
			t.Fatal("no conserva bytes privados")
		}
	}
}

func TestPuenteCompartirFlujosExternosConfinados(t *testing.T) {
	m := maquinaExportacionPrueba(t, "androidx.core.content.FileProvider", 1)
	r := m.romActiva()
	propio := r.almacen + "/Android/data/" + m.apkPackage + "/files"
	r.arbol[propio] = &romNodo{directorio: true}
	if !m.archivoExternoPropioDeStream(propio + "/nota.txt") {
		t.Fatal("archivo externo de la propia app no disponible sin permiso global")
	}
	for _, no := range []string{propio, propio + "/../fuga.txt", propio + "/x/falta", r.almacen + "/Android/data/otro.pkg/files/x"} {
		if m.archivoExternoPropioDeStream(no) {
			t.Fatalf("permiso de flujo externo fuera del alcance: %s", no)
		}
	}
	r.arbol[propio+"/nota.txt"] = &romNodo{enlace: propio + "/otro.txt"}
	if m.archivoExternoPropioDeStream(propio + "/nota.txt") {
		t.Fatal("flujo por enlace sigue permitido")
	}
	r.almacen = "relativo"
	if m.archivoExternoPropioDeStream(r.almacen+"/Android/data/"+m.apkPackage+"/files/x") || archivoRomSinEnlaces(r, "relativo/ruta") {
		t.Fatal("ruta no absoluta")
	}
}

// El DEX de una app real puede comenzar por las clases de una biblioteca
// incluida, pero Context siempre abre el almacenamiento de su manifiesto.
func TestExternalFilesDirRespetaPaqueteDelManifiesto(t *testing.T) {
	m := maquinaExportacionPrueba(t, "android.support.v4.content.FileProvider", 1)
	m.prog = &programaDalvik{clases: map[string]*claseDalvik{
		"Landroid/support/v4/content/FileProvider;": {}, "Lorg/ejemplo/exportador/MainActivity;": {},
	}}
	ctx := objDe("Landroid/content/Context;")
	v, ok, err := m.intentaStub([]string{"Landroid/content/Context;"}, "getExternalFilesDir", "(Ljava/lang/String;)Ljava/io/File;", []any{nil}, ctx)
	if err != nil || !ok {
		t.Fatalf("Context.getExternalFilesDir: %v %v", ok, err)
	}
	f, _ := v.(*objetoDalvik)
	ruta := m.rutaDeFichero(f)
	propia := m.romActiva().almacen + "/Android/data/" + m.apkPackage + "/files"
	if ruta != propia {
		t.Fatalf("almacenamiento ajeno: %q, esperaba %q", ruta, propia)
	}
	p := m.providerLocal("org.ejemplo.alias")
	if _, e := m.uriExportacion(p, ruta+"/app.apk"); e != nil {
		t.Fatalf("URI de archivo propio: %v", e)
	}
	if _, e := m.uriExportacion(p, m.romActiva().almacen+"/Android/data/android.support.v4.content/files/app.apk"); e == nil {
		t.Fatal("se autorizó el paquete de la dependencia")
	}
}

func TestLeeSourceDirPropioVerificadoSinPermisoGlobal(t *testing.T) {
	m := maquinaExportacionPrueba(t, "android.support.v4.content.FileProvider", 1)
	r := m.romActiva()
	apk := []byte("fixture APK")
	ruta := "/data/app/" + m.apkPackage + "/base.apk"
	r.poneBinario(ruta, apk)
	hash := sha256.Sum256(apk)
	r.apps = []appInstaladaSembrada{{paquete: m.apkPackage, apkRuta: ruta, sha256: hex.EncodeToString(hash[:])}}
	lector := objDe("Ljava/io/FileInputStream;")
	_, ok, err := m.intentaStub([]string{"Ljava/io/FileInputStream;"}, "<init>", "(Ljava/lang/String;)V", []any{cadenaObjeto(ruta)}, lector)
	if !ok || err != nil || !bytes.Equal(bytesDeStreamVirtual(lector), apk) {
		t.Fatalf("sourceDir propio: %v %v", ok, err)
	}
	lectorFile := objDe("Ljava/io/FileInputStream;")
	_, ok, err = m.intentaStub([]string{"Ljava/io/FileInputStream;"}, "<init>", "(Ljava/io/File;)V", []any{objetoDeRuta(ruta)}, lectorFile)
	if !ok || err != nil || !bytes.Equal(bytesDeStreamVirtual(lectorFile), apk) {
		t.Fatalf("sourceDir File propio: %v %v", ok, err)
	}
	ajena := "/data/app/org.otro/base.apk"
	r.poneBinario(ajena, apk)
	for _, no := range []string{ajena, ruta + "/../base.apk"} {
		if m.lecturaAPKInstaladaPropia(no) {
			t.Fatalf("ruta no autorizada: %s", no)
		}
	}
	r.poneBinario(ruta, []byte("modificado"))
	if m.lecturaAPKInstaladaPropia(ruta) {
		t.Fatal("aceptó APK adulterado")
	}
}
func TestPuenteCompartirLimiteYConsumoLineal(t *testing.T) {
	m := maquinaExportacionPrueba(t, "androidx.core.content.FileProvider", 1)
	b := make([]byte, maxArchivoCompartido)
	for i := range b {
		b[i] = byte(i ^ (i >> 18))
	}
	ruta, intent := ofertaArchivoDePrueba(t, m, "archivo.bin", b)
	o := iniciarOferta(t, m, intent)
	if o.Bytes != 16<<20 {
		t.Fatal("no acepta el límite público")
	}
	backing := m.romActiva().arbol[ruta].bytes
	if &backing[0] != &m.archivoCompartido.contenido[0] || o.SHA256 != "" || m.archivoCompartido.huella != "" {
		t.Fatal("duplicó respaldo completo")
	}
	h := sha256.New()
	var huella string
	for off := 0; off < o.Bytes; off += maxBloqueCompartido {
		v, err := m.ordenArchivoCompartido([]string{leerArchivoCompartido, o.ID, strconv.Itoa(off)})
		if err != nil {
			t.Fatal(err)
		}
		c := v.(map[string]bloqueCompartidoVista)["archivoCompartidoBloque"]
		if c.Offset != off || len(c.Datos) != maxBloqueCompartido || c.Fin != (off+len(c.Datos) == o.Bytes) ||
			&c.Datos[0] != &backing[off] {
			t.Fatal("bloque no acotado o duplicado")
		}
		if off == 0 {
			huella = c.SHA256
		}
		h.Write(c.Datos)
	}
	if hex.EncodeToString(h.Sum(nil)) != huella {
		t.Fatal("SHA diferente")
	}
	m.romActiva().arbol[ruta].bytes = make([]byte, maxArchivoCompartido+1)
	if _, err := m.startChooserExportacion(intent); err == nil || m.archivoCompartido != nil {
		t.Fatal("excedió límite")
	}
}

func TestPuenteCompartirPresupuesto(t *testing.T) {
	ahora := time.Unix(1234, 0)
	var p presupuestoArchivosCompartidos
	if !p.reserva(ahora, maxArchivoCompartido, false) || !p.reserva(ahora, maxArchivoCompartido, false) ||
		p.reserva(ahora, 1, false) || p.reserva(ahora.Add(ventanaOfertas-time.Millisecond), 1, false) {
		t.Fatal("presupuesto de bytes no acotado")
	}
	for i := 0; i < maxIntentosOfertaVentana; i++ {
		if !p.reserva(ahora.Add(ventanaOfertas), 0, true) {
			t.Fatal("no recuperó presupuesto")
		}
	}
	if p.reserva(ahora.Add(ventanaOfertas), 0, true) {
		t.Fatal("ofertas vacías sin límite")
	}
}

func TestPuenteCompartirRevisionAlReescribirDesdeProceso(t *testing.T) {
	m := maquinaExportacionPrueba(t, "androidx.core.content.FileProvider", 1)
	ruta := m.baseDatosPrivados() + "/files/salida/nota.txt"
	r := m.romActiva()
	r.poneBinario(ruta, []byte("original"))
	u, err := m.uriExportacion(m.providerLocal("org.ejemplo.alias"), ruta)
	if err != nil {
		t.Fatal(err)
	}
	i := &objetoDalvik{clase: "Landroid/content/Intent;", campos: map[string]any{
		"intent.accion": "android.intent.action.SEND", "intent.mime": "text/plain",
		"intent.flags": int32(1), "intent.stream.local": u,
	}}
	o := iniciarOferta(t, m, i)
	if err := (filesystemVirtualDalvik{maquina: m}).WriteProcessFile(ruta, []byte("segundo!"), 0600); err != nil {
		t.Fatal(err)
	}
	v, err := m.ordenArchivoCompartido([]string{leerArchivoCompartido, o.ID, "0"})
	if err != nil {
		t.Fatal(err)
	}
	c := v.(map[string]bloqueCompartidoVista)["archivoCompartidoBloque"]
	if string(c.Datos) != "original" || string(r.arbol[ruta].bytes) != "segundo!" {
		t.Fatal("el reemplazo desde proceso alteró la oferta")
	}
}

func TestPuenteCompartirIntentosFallidosSeDescuentanUnaVez(t *testing.T) {
	m := maquinaExportacionPrueba(t, "androidx.core.content.FileProvider", 1)
	_, intent := ofertaArchivoDePrueba(t, m, "nota.txt", []byte("prueba"))
	r := m.romActiva()
	for j := 0; j < maxIntentosOfertaVentana-1; j++ {
		rechazado := &objetoDalvik{clase: intent.clase, campos: map[string]any{
			"intent.accion": "android.intent.action.SEND", "intent.mime": "text/plain",
			"intent.flags": int32(1), "intent.stream.local": &objetoDalvik{clase: "Landroid/net/Uri;", campos: map[string]any{
				"uri.exportacionLocal": &uriExportacionDalvik{autoridad: "org.ejemplo.otro", ruta: "/datos/nota.txt"},
			}},
		}}
		if manejado, err := m.startChooserExportacion(rechazado); !manejado || err == nil {
			t.Fatal("se esperaba un intento denegado")
		}
	}
	if r.presupuestoArchivosCompartidos.intentos != maxIntentosOfertaVentana-1 {
		t.Fatal("un intento inválido no consume presupuesto")
	}
	chooser := &objetoDalvik{clase: intent.clase, campos: map[string]any{
		"intent.accion": "android.intent.action.CHOOSER", "intent.chooser.local": intent,
	}}
	iniciarOferta(t, m, chooser)
	if r.presupuestoArchivosCompartidos.intentos != maxIntentosOfertaVentana {
		t.Fatal("Chooser no consumió exactamente un intento")
	}
	if manejado, err := m.startChooserExportacion(intent); !manejado || err == nil || m.archivoCompartido != nil {
		t.Fatal("se excedió el presupuesto o se conservó una oferta antigua")
	}
}

// Text follows the same frozen revision and lazy digest contract as binary.
func TestPuenteCompartirTextoSinHuellaHastaConsentimiento(t *testing.T) {
	m := maquinaExportacionPrueba(t, "androidx.core.content.FileProvider", 1)
	ruta, intent := ofertaArchivoDePrueba(t, m, "nota.txt", nil)
	n := m.romActiva().arbol[ruta]
	original := "Marvin — café"
	n.binario, n.contenido = false, original
	o := iniciarOferta(t, m, intent)
	if o.SHA256 != "" || m.archivoCompartido.huella != "" || m.archivoCompartido.contenido != nil ||
		m.romActiva().presupuestoArchivosCompartidos.bytes != 0 {
		t.Fatal("oferta genérica leyó o duplicó contenido antes del consentimiento")
	}
	n.contenido = "cambio"
	v, err := m.ordenArchivoCompartido([]string{leerArchivoCompartido, o.ID, "0"})
	if err != nil {
		t.Fatal(err)
	}
	c := v.(map[string]bloqueCompartidoVista)["archivoCompartidoBloque"]
	digest := sha256.Sum256([]byte(original))
	if string(c.Datos) != original || c.SHA256 != hex.EncodeToString(digest[:]) || !c.Fin ||
		o.SHA256 != "" || m.romActiva().presupuestoArchivosCompartidos.bytes != len(original) {
		t.Fatal("texto no conserva la revisión y huella de lectura")
	}
}
