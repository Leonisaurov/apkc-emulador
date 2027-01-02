package main

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/url"
	"path"
	"strings"
	"time"
)

const pathsMetadata = "android.support.FILE_PROVIDER_PATHS"
const maxExportacionAPK = 32 << 20

type providerLocalDalvik struct {
	autoridad, paquete, clase string
	recursos                  map[string]uint32
}
type uriExportacionDalvik struct {
	autoridad, ruta string
}
type reciboExportacionVista struct {
	Paquete string `json:"paquete"`
	SHA256  string `json:"sha256"`
	Bytes   int    `json:"bytes"`
	Titulo  string `json:"titulo"`
}

type apkPreparadaCompartir struct {
	duenio, ruta string
	sha          [32]byte
	tamano       int
}

func autoridadLocalValida(a string) bool {
	if a == "" || len(a) > 255 {
		return false
	}
	for _, c := range a {
		if !(c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '.' || c == '_') {
			return false
		}
	}
	return true
}

// Resolve only the manifest belonging to this machine. An installed package or a
// guessed authority cannot grant access to any additional provider.
func (m *maquinaDalvik) providerLocal(a string) *providerLocalDalvik {
	if m.manifest == nil || m.manifest.axml == nil || !autoridadLocalValida(a) {
		return nil
	}
	c := m.manifest
	root, err := c.arbol()
	if err != nil || root == nil || root.nombre != "manifest" {
		return nil
	}
	pkg := c.textoDeAtributo(root, "", "package")
	if pkg == "" || pkg != m.apkPackage {
		return nil
	}
	app := root.hijo("application")
	if app == nil || c.textoDeAtributo(app, uriDeRecursos, "enabled") == "false" {
		return nil
	}
	var p *providerLocalDalvik
	for _, node := range app.hijos {
		if node.nombre != "provider" || node.ns != "" {
			continue
		}
		for _, auth := range strings.Split(c.textoDeAtributo(node, uriDeRecursos, "authorities"), ";") {
			if auth != a {
				continue
			}
			if p != nil {
				return nil
			}
			p = &providerLocalDalvik{autoridad: a, paquete: pkg, recursos: map[string]uint32{}}
			if c.textoDeAtributo(node, uriDeRecursos, "enabled") == "false" {
				return nil
			}
			p.clase = c.textoDeAtributo(node, uriDeRecursos, "name")
			if p.clase == "" {
				return nil
			}
			if strings.HasPrefix(p.clase, ".") {
				p.clase = pkg + p.clase
			} else if !strings.Contains(p.clase, ".") {
				p.clase = pkg + "." + p.clase
			}
			grant := c.textoDeAtributo(node, uriDeRecursos, "grantUriPermissions") == "true"
			exported := c.textoDeAtributo(node, uriDeRecursos, "exported")
			for _, meta := range node.hijos {
				if meta.nombre != "meta-data" || meta.ns != "" {
					continue
				}
				name := c.textoDeAtributo(meta, uriDeRecursos, "name")
				v, ok := meta.atributo(uriDeRecursos, "resource")
				if ok && name != "" && v.tipo == tipoReferencia && c.tabla != nil && c.tabla.nombrePaquete == pkg && v.datos>>24 == c.tabla.idPaquete {
					if _, dup := p.recursos[name]; dup {
						return nil
					}
					p.recursos[name] = v.datos
				}
			}
			if !grant || exported != "false" {
				delete(p.recursos, pathsMetadata)
			}
		}
	}
	return p
}

func (m *maquinaDalvik) providerLocalXml(p *providerLocalDalvik, nombre string) (*objetoDalvik, error) {
	if p == nil || m.tabla == nil || p.recursos[nombre] == 0 {
		return nil, nil
	}
	id := p.recursos[nombre]
	bl, e, ok := entradaDeIdPorDensidad(m.tabla, id, dpiPantalla)
	if !ok || bl.nombre != "xml" || e.ausente || e.compleja || e.valor.tipo != tipoCadena || m.apk == nil || int(e.valor.datos) >= len(m.tabla.global.cadenas) {
		return nil, nil
	}
	route := m.tabla.global.cadenas[e.valor.datos]
	if !strings.HasPrefix(route, "res/") || path.Clean(route) != route || strings.ContainsAny(route, "\\\x00") {
		return nil, nil
	}
	b := entradaProviderLocal(m.apk, route, 128<<10)
	if b == nil {
		return nil, nil
	}
	return openXMLProviderLocal(b, m.tabla)
}

func entradaProviderLocal(zr *zip.Reader, nombre string, limite int64) []byte {
	var entrada *zip.File
	for _, f := range zr.File {
		if f.Name != nombre {
			continue
		}
		if entrada != nil || f.UncompressedSize64 > uint64(limite) || !f.Mode().IsRegular() {
			return nil
		}
		entrada = f
	}
	if entrada == nil {
		return nil
	}
	rc, err := entrada.Open()
	if err != nil {
		return nil
	}
	defer rc.Close()
	b, err := io.ReadAll(io.LimitReader(rc, limite+1))
	if err != nil || int64(len(b)) > limite {
		return nil
	}
	return b
}

func openXMLProviderLocal(data []byte, tabla *tablaRecursos) (*objetoDalvik, error) {
	ax, err := leeAXML(data)
	if err != nil {
		return nil, err
	}
	c := &contextoVista{axml: ax, tabla: tabla}
	root, err := c.arbol()
	if err != nil {
		return nil, err
	}
	x := &xmlParserD17{context: c, events: []xmlEventD17{{kind: 0}}}
	var walk func(*elementoLeido, int32)
	walk = func(e *elementoLeido, depth int32) {
		x.events = append(x.events, xmlEventD17{kind: 2, depth: depth, node: e})
		for _, h := range e.hijos {
			walk(h, depth+1)
		}
		x.events = append(x.events, xmlEventD17{kind: 3, depth: depth, node: e})
	}
	walk(root, 1)
	x.events = append(x.events, xmlEventD17{kind: 1})
	o := &objetoDalvik{clase: "Landroid/content/res/XmlResourceParser;", campos: map[string]any{"xml.parserD17": x}}
	x.sync(o)
	return o, nil
}

func fileProviderConocido(clase string) bool {
	return clase == "android.support.v4.content.FileProvider" || clase == "androidx.core.content.FileProvider"
}

// Model just the virtual roots needed for local preparation; the real XML
// controls the public alias. Even external-path "." cannot leave the caller's
// virtual external files or obtain bytes from the host.
func (m *maquinaDalvik) uriExportacion(p *providerLocalDalvik, ruta string) (*objetoDalvik, error) {
	invalida := func() (*objetoDalvik, error) {
		return nil, nuevaExcepcion("Ljava/lang/IllegalArgumentException;", "FileProvider: no se encontró una raíz local permitida")
	}
	if p == nil || !fileProviderConocido(p.clase) || ruta == "" || path.Clean(ruta) != ruta || strings.ContainsAny(ruta, "\\\x00") {
		return invalida()
	}
	rom := m.romActiva()
	external := rom.almacen
	baseExterna := external + "/Android/data/" + p.paquete
	basePrivada := m.baseDatosPrivados()
	raices := map[string]string{"external-files-path": baseExterna + "/files", "external-cache-path": baseExterna + "/cache", "files-path": basePrivada + "/files", "cache-path": basePrivada + "/cache"}
	propia := false
	for _, base := range raices {
		if strings.HasPrefix(ruta, base+"/") {
			propia = true
			break
		}
	}
	if !propia {
		return invalida()
	}
	parser, err := m.providerLocalXml(p, pathsMetadata)
	if err != nil || parser == nil {
		return invalida()
	}
	x, _ := parser.campos["xml.parserD17"].(*xmlParserD17)
	if x == nil || len(x.events) < 4 || x.events[1].node == nil || x.events[1].node.nombre != "paths" || x.events[1].node.ns != "" {
		return invalida()
	}
	var alias, mejor string
	nombres := map[string]bool{}
	for _, n := range x.events[1].node.hijos {
		if n.ns != "" {
			continue
		}
		base := raices[n.nombre]
		if n.nombre == "external-path" {
			base = external
		}
		if base == "" {
			continue
		}
		tag := x.context.textoDeAtributo(n, "", "name")
		rel := x.context.textoDeAtributo(n, "", "path")
		if tag == "" || tag == "." || tag == ".." || strings.ContainsAny(tag, "/\\\x00") || nombres[tag] {
			return invalida()
		}
		nombres[tag] = true
		cleaned := path.Clean(rel)
		if strings.HasPrefix(rel, "/") || cleaned == ".." || strings.HasPrefix(cleaned, "../") || strings.ContainsAny(rel, "\\\x00") {
			continue
		}
		base = path.Join(base, cleaned)
		if strings.HasPrefix(ruta, base+"/") && len(base) > len(mejor) {
			alias, mejor = tag, base
		}
	}
	if mejor == "" {
		return invalida()
	}
	raw := (&url.URL{Scheme: "content", Host: p.autoridad, Path: "/" + alias + "/" + strings.TrimPrefix(ruta, mejor+"/")}).String()
	return &objetoDalvik{clase: "Landroid/net/Uri;", campos: map[string]any{"uri.raw": raw, "uri.exportacionLocal": &uriExportacionDalvik{p.autoridad, ruta}}}, nil
}

func (m *maquinaDalvik) atiendeExportacion(ref *dexMethod, receptor any, vals []any) (any, bool, error) {
	owner, nombre, proto := ref.owner, ref.name, descDeProto(ref.proto)
	o, _ := receptor.(*objetoDalvik)
	cadena := func(i int) string { s, _ := cadenaDe(vals[i]); return s }
	if owner == "Landroid/content/pm/PackageManager;" && o != nil && o.clase == owner && nombre == "resolveContentProvider" && proto == "(Ljava/lang/String;I)Landroid/content/pm/ProviderInfo;" && len(vals) == 2 {
		p := m.providerLocal(cadena(0))
		if p == nil {
			return nil, true, nil
		}
		c := "Landroid/content/pm/ProviderInfo;"
		return &objetoDalvik{clase: c, campos: map[string]any{"provider.local": p, c + ".authority": cadenaObjeto(p.autoridad), "Landroid/content/pm/PackageItemInfo;.packageName": cadenaObjeto(p.paquete), "Landroid/content/pm/PackageItemInfo;.name": cadenaObjeto(p.clase)}}, true, nil
	}
	if o != nil && o.clase == "Landroid/content/pm/ProviderInfo;" && nombre == "loadXmlMetaData" && proto == "(Landroid/content/pm/PackageManager;Ljava/lang/String;)Landroid/content/res/XmlResourceParser;" && len(vals) == 2 {
		if owner != "Landroid/content/pm/ProviderInfo;" && owner != "Landroid/content/pm/ComponentInfo;" && owner != "Landroid/content/pm/PackageItemInfo;" {
			return nil, false, nil
		}
		pm, _ := vals[0].(*objetoDalvik)
		if pm == nil || pm.clase != "Landroid/content/pm/PackageManager;" {
			return nil, true, nuevaExcepcion("Ljava/lang/IllegalArgumentException;", "PackageManager requerido")
		}
		p, _ := o.campos["provider.local"].(*providerLocalDalvik)
		xml, err := m.providerLocalXml(p, cadena(1))
		return xml, true, err
	}
	if o == nil && (owner == "Landroid/support/v4/content/FileProvider;" || owner == "Landroidx/core/content/FileProvider;") && nombre == "getUriForFile" && proto == "(Landroid/content/Context;Ljava/lang/String;Ljava/io/File;)Landroid/net/Uri;" && len(vals) == 3 {
		ctx, _ := vals[0].(*objetoDalvik)
		f, _ := vals[2].(*objetoDalvik)
		if ctx == nil || (ctx != m.actividad && ctx.campos["esContexto"] != true) || f == nil || f.clase != "Ljava/io/File;" {
			return nil, true, nuevaExcepcion("Ljava/lang/IllegalArgumentException;", "FileProvider requiere Context y File")
		}
		uri, err := m.uriExportacion(m.providerLocal(cadena(1)), m.rutaDeFichero(f))
		return uri, true, err
	}
	const intent = "Landroid/content/Intent;"
	if owner != intent {
		return nil, false, nil
	}
	if o == nil && nombre == "createChooser" && proto == "(Landroid/content/Intent;Ljava/lang/CharSequence;)Landroid/content/Intent;" && len(vals) == 2 {
		i, _ := vals[0].(*objetoDalvik)
		if i == nil || i.clase != intent {
			return nil, true, nuevaExcepcion("Ljava/lang/IllegalArgumentException;", "Intent requerido")
		}
		return &objetoDalvik{clase: intent, campos: map[string]any{"intent.accion": "android.intent.action.CHOOSER", "intent.chooser.local": i, "intent.chooser.titulo": cadena(1)}}, true, nil
	}
	if o == nil || o.clase != intent {
		return nil, false, nil
	}
	if o.campos == nil {
		o.campos = map[string]any{}
	}
	switch {
	case nombre == "setType" && proto == "(Ljava/lang/String;)"+intent && len(vals) == 1:
		o.campos["intent.mime"] = cadena(0)
		return o, true, nil
	case nombre == "setAction" && proto == "(Ljava/lang/String;)"+intent && len(vals) == 1:
		o.campos["intent.accion"] = cadena(0)
		return o, true, nil
	case nombre == "setPackage" && proto == "(Ljava/lang/String;)"+intent && len(vals) == 1:
		o.campos["intent.share.explicito"] = vals[0] != nil
		return o, true, nil
	case (nombre == "setClipData" && proto == "(Landroid/content/ClipData;)V" ||
		nombre == "setData" && proto == "(Landroid/net/Uri;)"+intent ||
		nombre == "setDataAndType" && proto == "(Landroid/net/Uri;Ljava/lang/String;)"+intent) && len(vals) > 0:
		o.campos["intent.share.conflicto"] = true
		if nombre == "setClipData" {
			return nil, true, nil
		}
		// Preserve the URI value for local, explicitly supported Intent handlers.
		// Still mark conflict above so sharing never accepts a second data source.
		o.campos["intent.data.local"] = vals[0]
		return o, true, nil
	case (nombre == "addFlags" || nombre == "setFlags") && proto == "(I)"+intent && len(vals) == 1:
		flags, err := aInt32(vals[0])
		if err != nil {
			return nil, true, err
		}
		if nombre == "addFlags" {
			old, _ := o.campos["intent.flags"].(int32)
			flags |= old
		}
		o.campos["intent.flags"] = flags
		return o, true, nil
	case nombre == "putExtra" && proto == "(Ljava/lang/String;Landroid/os/Parcelable;)"+intent && len(vals) == 2 && cadena(0) == "android.intent.extra.STREAM":
		u, _ := vals[1].(*objetoDalvik)
		if u == nil || u.clase != "Landroid/net/Uri;" {
			return nil, false, nil
		}
		o.campos["intent.stream.local"] = u
		return o, true, nil
	}
	return nil, false, nil
}

func (m *maquinaDalvik) startChooserExportacion(o *objetoDalvik) (bool, error) {
	if o == nil || o.clase != "Landroid/content/Intent;" {
		return false, nil
	}
	accion, _ := o.campos["intent.accion"].(string)
	if accion != "android.intent.action.SEND" && accion != "android.intent.action.CHOOSER" && accion != "android.intent.action.SEND_MULTIPLE" {
		return false, nil
	}
	if o.intentClase != "" && accion == "android.intent.action.SEND" {
		return false, nil
	}
	m.retiraArchivoCompartido()
	falla := func() (bool, error) {
		return true, nuevaExcepcion("Landroid/content/ActivityNotFoundException;", "se requiere un archivo propio verificado y un Intent de compartir implícito")
	}
	// Charge one recognized SEND/chooser attempt before provider work,
	// including invalid requests. One nested chooser is not charged twice.
	r := m.romActiva()
	if r == nil || !r.presupuestoArchivosCompartidos.reserva(time.Now(), 0, true) {
		return falla()
	}
	if o.intentClase != "" || o.campos["intent.share.explicito"] == true || o.campos["intent.share.conflicto"] == true {
		return falla()
	}
	i := o
	if accion == "android.intent.action.CHOOSER" {
		i, _ = o.campos["intent.chooser.local"].(*objetoDalvik)
	}
	if i == nil || i.clase != "Landroid/content/Intent;" || i.intentClase != "" || i.campos["intent.accion"] != "android.intent.action.SEND" || i.campos["intent.flags"] != int32(1) || i.campos["intent.share.explicito"] == true || i.campos["intent.share.conflicto"] == true {
		return falla()
	}
	u, _ := i.campos["intent.stream.local"].(*objetoDalvik)
	if u == nil || u.clase != "Landroid/net/Uri;" {
		return falla()
	}
	p, _ := u.campos["uri.exportacionLocal"].(*uriExportacionDalvik)
	mime, _ := i.campos["intent.mime"].(string)
	if !m.preparaArchivoCompartido(p, mime) {
		return falla()
	}
	if m.reciboExportacion != nil {
		titulo, _ := o.campos["intent.chooser.titulo"].(string)
		if len(titulo) <= 256 {
			m.reciboExportacion.Titulo = titulo
		}
	}
	return true, nil
}

// Read-only backing of a verified APK source/destination. No callers mutate
// the returned slice; all ROM writers replace storage. Refuse aliases/links.
func bytesNodoCompartir(r *romDalvik, ruta string) []byte {
	if r == nil || !path.IsAbs(ruta) || path.Clean(ruta) != ruta || r.canonica(ruta) != ruta ||
		!archivoRomSinEnlaces(r, ruta) {
		return nil
	}
	n := r.arbol[ruta]
	if n == nil || n.directorio || !n.binario {
		return nil
	}
	return n.bytes
}

func (m *maquinaDalvik) destinoExportacionCompartir(ruta string) bool {
	if m == nil || m.apkPackage == "" || ruta == "" || path.Clean(ruta) != ruta ||
		strings.ContainsAny(ruta, "\\\x00") || !strings.HasSuffix(strings.ToLower(ruta), ".apk") {
		return false
	}
	return path.Dir(ruta) == m.romActiva().almacen+"/Android/data/"+m.apkPackage+"/files"
}

// An export is eligible only when the guest wrote the exact bytes of its currently
// registered package APK into its own external-files directory. Merely naming a
// file .apk, or copying another installed package, does not create a receipt.
func (m *maquinaDalvik) fuenteAPKCompartir() (appInstaladaSembrada, []byte, bool) {
	r := m.romActiva()
	if r == nil || m.apkPackage == "" {
		return appInstaladaSembrada{}, nil, false
	}
	var app *appInstaladaSembrada
	for i := range r.apps {
		if r.apps[i].paquete != m.apkPackage {
			continue
		}
		if app != nil {
			return appInstaladaSembrada{}, nil, false
		}
		app = &r.apps[i]
	}
	if app == nil || app.apkRuta == "" || len(app.sha256) != 64 {
		return appInstaladaSembrada{}, nil, false
	}
	b := bytesNodoCompartir(r, app.apkRuta)
	if len(b) == 0 || len(b) > maxExportacionAPK {
		return appInstaladaSembrada{}, nil, false
	}
	h := sha256.Sum256(b)
	if hex.EncodeToString(h[:]) != strings.ToLower(app.sha256) || m.apk == nil {
		return appInstaladaSembrada{}, nil, false
	}
	return *app, b, true
}

func (m *maquinaDalvik) guardaPreparacionCompartir(ruta string, data []byte) bool {
	r := m.romActiva()
	if r == nil {
		return false
	}
	r.apkPreparada = apkPreparadaCompartir{}
	if !m.destinoExportacionCompartir(ruta) || len(data) == 0 || len(data) > maxExportacionAPK {
		return false
	}
	app, original, ok := m.fuenteAPKCompartir()
	if !ok || !bytes.Equal(original, data) {
		return false
	}
	h := sha256.Sum256(data)
	r.apkPreparada = apkPreparadaCompartir{duenio: app.paquete, ruta: ruta, sha: h, tamano: len(data)}
	return true
}

func (m *maquinaDalvik) exportacionApkPreparada(ruta string) (string, [32]byte, []byte, bool) {
	r := m.romActiva()
	if r == nil {
		return "", [32]byte{}, nil, false
	}
	p := r.apkPreparada
	if p.duenio != m.apkPackage || p.ruta != ruta || !m.destinoExportacionCompartir(ruta) {
		return "", [32]byte{}, nil, false
	}
	data := bytesNodoCompartir(r, ruta)
	app, original, ok := m.fuenteAPKCompartir()
	if !ok || app.paquete != p.duenio || len(data) != p.tamano || sha256.Sum256(data) != p.sha || !bytes.Equal(data, original) {
		return "", [32]byte{}, nil, false
	}
	return app.paquete, p.sha, original, true
}
