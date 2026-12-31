package main

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"path"
	"strconv"
	"strings"
	"time"
	"unicode"
)

const (
	maxArchivoCompartido     = 16 << 20
	maxBytesOfertasVentana   = 2 * maxArchivoCompartido
	maxIntentosOfertaVentana = 32
	ventanaOfertas           = 5 * time.Second
	maxBloqueCompartido      = 256 << 10
	leerArchivoCompartido    = "--leer-archivo-compartido"
	retirarArchivoCompartido = "--retirar-archivo-compartido"
	mimeApkCompartido        = "application/vnd.android.package-archive"
)

type archivoCompartidoVista struct {
	ID     string `json:"id"`
	Nombre string `json:"nombre"`
	Tipo   string `json:"tipo"`
	Bytes  int    `json:"bytes"`
	SHA256 string `json:"sha256,omitempty"`
}
type bloqueCompartidoVista struct {
	ID     string `json:"id"`
	Offset int    `json:"offset"`
	Datos  []byte `json:"datos"`
	Fin    bool   `json:"fin"`
	SHA256 string `json:"sha256,omitempty"`
}

type archivoCompartidoInvitado struct {
	vista     archivoCompartidoVista
	contenido []byte
	texto     string
	huella    string
}

// Recovered from 7938515: bound even repeated rejected SENDs and large
// digest operations in a single live ROM. Guest code cannot reset this quota.
type presupuestoArchivosCompartidos struct {
	inicio          time.Time
	bytes, intentos int
}

func (p *presupuestoArchivosCompartidos) reserva(now time.Time, n int, intento bool) bool {
	if n < 0 || n > maxArchivoCompartido {
		return false
	}
	if p.inicio.IsZero() || now.Sub(p.inicio) >= ventanaOfertas {
		*p = presupuestoArchivosCompartidos{inicio: now}
	}
	if n > maxBytesOfertasVentana-p.bytes || intento && p.intentos >= maxIntentosOfertaVentana {
		return false
	}
	p.bytes += n
	if intento {
		p.intentos++
	}
	return true
}

func (m *maquinaDalvik) retiraArchivoCompartido() {
	m.archivoCompartido = nil
	m.reciboExportacion = nil
}

func mimeCompartidoSeguro(s string) bool {
	if len(s) == 0 || len(s) > 127 {
		return false
	}
	a, b, ok := strings.Cut(s, "/")
	if !ok || a == "" || b == "" {
		return false
	}
	for _, parte := range []string{a, b} {
		for i, c := range parte {
			if c >= 'a' && c <= 'z' || c >= '0' && c <= '9' ||
				i > 0 && strings.ContainsRune("!#$&^_.+-", c) {
				continue
			}
			return false
		}
	}
	return true
}

func nombreCompartidoSeguro(nombre string) bool {
	if len(nombre) == 0 || len(nombre) > 180 || nombre == "." || nombre == ".." ||
		nombre != strings.TrimSpace(nombre) || strings.HasSuffix(nombre, ".") ||
		strings.ContainsAny(nombre, "/\\<>:\"|?*") {
		return false
	}
	for _, c := range nombre {
		if unicode.IsControl(c) || unicode.Is(unicode.Cf, c) || c == unicode.ReplacementChar {
			return false
		}
	}
	base := nombre
	if n, _, ok := strings.Cut(base, "."); ok {
		base = n
	}
	switch strings.ToUpper(strings.TrimRight(base, " ")) {
	case "CON", "PRN", "AUX", "NUL", "COM1", "COM2", "COM3", "COM4", "COM5", "COM6", "COM7", "COM8", "COM9", "LPT1", "LPT2", "LPT3", "LPT4", "LPT5", "LPT6", "LPT7", "LPT8", "LPT9":
		return false
	}
	return true
}

// Android >=19 grants Java streams access to the app's own external
// files/cache without a global storage grant. Keep this exception local to
// Java streams; it does not change native-process or shared-storage policy.
func (m *maquinaDalvik) archivoExternoPropioDeStream(ruta string) bool {
	r := m.romActiva()
	if r == nil || r.almacen == "" || m.apkPackage == "" || !path.IsAbs(ruta) ||
		len(ruta) > maxVirtualGuestPathBytes || strings.ContainsAny(ruta, "\\\x00") ||
		path.Clean(ruta) != ruta || r.canonica(ruta) != ruta {
		return false
	}
	base := r.almacen + "/Android/data/" + m.apkPackage
	if !strings.HasPrefix(ruta, base+"/files/") && !strings.HasPrefix(ruta, base+"/cache/") {
		return false
	}
	parent := r.arbol[path.Dir(ruta)]
	return parent != nil && parent.directorio && archivoRomSinEnlaces(r, ruta)
}

// ApplicationInfo.sourceDir es legible para la propia aplicación sin
// permisos de almacenamiento externo. Sólo se admite la revisión real del
// APK registrado, sin enlaces ni alias; no abre /data/app en su conjunto.
func (m *maquinaDalvik) lecturaAPKInstaladaPropia(ruta string) bool {
	r := m.romActiva()
	if r == nil || !path.IsAbs(ruta) || path.Clean(ruta) != ruta || r.canonica(ruta) != ruta ||
		!archivoRomSinEnlaces(r, ruta) {
		return false
	}
	app, _, ok := m.fuenteAPKCompartir()
	return ok && app.apkRuta == ruta
}

func archivoRomSinEnlaces(r *romDalvik, ruta string) bool {
	if r == nil || !path.IsAbs(ruta) {
		return false
	}
	for p := ruta; p != "/"; p = path.Dir(p) {
		n := r.arbol[p]
		if n != nil && (n.enlace != "" || p != ruta && !n.directorio) {
			return false
		}
	}
	return true
}

func (m *maquinaDalvik) preparaArchivoCompartido(uri *uriExportacionDalvik, mime string) bool {
	if uri == nil || !mimeCompartidoSeguro(mime) || m.apkPackage == "" {
		return false
	}
	// Revalidate the issued URI against the current package manifest and its
	// FileProvider configuration. Never trust a string obtained via Uri.parse.
	if _, err := m.uriExportacion(m.providerLocal(uri.autoridad), uri.ruta); err != nil {
		return false
	}
	nombre := path.Base(uri.ruta)
	if !nombreCompartidoSeguro(nombre) {
		return false
	}
	r := m.romActiva()
	if r == nil {
		return false
	}
	// Requiring exact canonical equality also excludes aliases and all
	// intermediate/final symbolic links, even links to another app-owned file.
	canon, err := m.rutaCanonicaFile(uri.ruta)
	if err != nil || canon != uri.ruta {
		return false
	}
	// The general canonicalizer ignores some missing/impermissible ancestors
	// for Android API compatibility. Explicitly reject every ROM link anyway:
	// a valid content URI never grants traversing a different backing file.
	if !archivoRomSinEnlaces(r, canon) {
		return false
	}

	var contenido []byte
	var contenidoTexto string
	paquete, shaAPK := "", ""
	if mime == mimeApkCompartido || strings.HasSuffix(strings.ToLower(nombre), ".apk") {
		if mime != mimeApkCompartido || !strings.HasSuffix(strings.ToLower(nombre), ".apk") {
			return false
		}
		// APK provenance has to be checked before advertising a registered revision.
		// Charge both exact-byte digest passes, with the same ROM budget as lazy reads.
		size := r.apkPreparada.tamano
		if size <= 0 || size > maxArchivoCompartido ||
			!r.presupuestoArchivosCompartidos.reserva(time.Now(), size, false) ||
			!r.presupuestoArchivosCompartidos.reserva(time.Now(), size, false) {
			return false
		}
		p, sha, bytesAPK, ok := m.exportacionApkPreparada(uri.ruta)
		if !ok || len(bytesAPK) != size {
			return false
		}
		contenido = bytesAPK
		paquete, shaAPK = p, hex.EncodeToString(sha[:])
	} else {
		n := r.arbol[canon]
		if n == nil || n.directorio || n.enlace != "" {
			return false
		}
		if n.binario {
			contenido = n.bytes
		} else {
			contenidoTexto = n.contenido
		}
	}
	tamano := len(contenido) + len(contenidoTexto)
	if tamano > maxArchivoCompartido {
		return false
	}
	var cap [16]byte
	if _, err := rand.Read(cap[:]); err != nil {
		return false
	}
	// ROM writers replace backing slices instead of modifying them in place.
	// Lease this revision of a binary file or immutable Go string. No generic
	// content is read, copied or hashed until the first explicit host read.
	v := archivoCompartidoVista{ID: hex.EncodeToString(cap[:]), Nombre: nombre, Tipo: mime, Bytes: tamano, SHA256: shaAPK}
	m.archivoCompartido = &archivoCompartidoInvitado{vista: v, contenido: contenido, texto: contenidoTexto}
	if paquete != "" {
		m.reciboExportacion = &reciboExportacionVista{Paquete: paquete, SHA256: v.SHA256, Bytes: v.Bytes}
	}
	return true
}

// Processed only by the live emulator's trusted host queue, never as a
// standalone CLI mode or interpreted Android command. No URI/path, stdio or
// network service is exposed to the guest. Wire bytes in JSON are base64.
func (m *maquinaDalvik) ordenArchivoCompartido(argv []string) (any, error) {
	falla := errors.New("el archivo compartido ya no está disponible")
	if len(argv) < 2 || m == nil || m.archivoCompartido == nil || argv[1] != m.archivoCompartido.vista.ID {
		return nil, falla
	}
	a := m.archivoCompartido
	switch argv[0] {
	case retirarArchivoCompartido:
		if len(argv) != 2 {
			return nil, falla
		}
		m.retiraArchivoCompartido()
		return map[string]string{"archivoCompartidoRetirado": a.vista.ID}, nil
	case leerArchivoCompartido:
		if len(argv) != 3 || len(argv[2]) > 8 {
			return nil, falla
		}
		i, err := strconv.Atoi(argv[2])
		if err != nil || i < 0 || i > a.vista.Bytes || strconv.Itoa(i) != argv[2] {
			return nil, falla
		}
		if a.vista.SHA256 == "" && a.huella == "" {
			r := m.romActiva()
			if i != 0 || r == nil || !r.presupuestoArchivosCompartidos.reserva(time.Now(), a.vista.Bytes, false) {
				return nil, falla
			}
			h := sha256.New()
			if a.contenido != nil {
				_, _ = h.Write(a.contenido)
			} else {
				var scratch [16 << 10]byte
				for j := 0; j < len(a.texto); {
					n := copy(scratch[:], a.texto[j:])
					_, _ = h.Write(scratch[:n])
					j += n
				}
			}
			a.huella = hex.EncodeToString(h.Sum(nil))
		}
		huella := ""
		if i == 0 {
			huella = a.huella
			if huella == "" {
				huella = a.vista.SHA256
			}
		}
		j := min(i+maxBloqueCompartido, a.vista.Bytes)
		var datos []byte
		if a.contenido != nil {
			datos = a.contenido[i:j]
		} else {
			datos = make([]byte, j-i)
			copy(datos, a.texto[i:j])
		}
		return map[string]bloqueCompartidoVista{"archivoCompartidoBloque": {ID: a.vista.ID, Offset: i, Datos: datos, Fin: j == a.vista.Bytes, SHA256: huella}}, nil
	}
	return nil, falla
}
