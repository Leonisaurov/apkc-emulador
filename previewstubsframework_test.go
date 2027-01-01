package main

// Los stubs de framework que destapó la APK de ApkShare: Looper, Context, PackageManager, el builder
// de AlertDialog y el ExecutorService. Antes tenían voz en el registro de «no está en el dex ni en
// los stubs» y devolvían el cero; encadenarlos terminaba en «se llamó a
// java.util.concurrent.ExecutorService.execute sobre un objeto nulo», que es lo que estas pruebas
// falsifican con el interruptor apagado.
//
// Todas las pruebas son directas sobre `intentaStub`: no necesitan dex, jar ni compilación, y por eso
// corren en el despacho puntual sin calentar el portátil.

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"image"
	"image/color"
	"io"
	"io/fs"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/ajinasokan/apkc/nativearm64"
)

// maquinaDeStubs es una máquina mínima con el mapa de avisos puesto: `avisa` lo necesita.
func maquinaDeStubs() *maquinaDalvik {
	return &maquinaDalvik{vistos: map[string]bool{}}
}

func TestMessageDigestSHA256DevuelveArregloDalvik(t *testing.T) {
	m := maquinaDeStubs()
	valor, ok, err := m.intentaStub([]string{"Ljava/security/MessageDigest;"}, "getInstance",
		"(Ljava/lang/String;)Ljava/security/MessageDigest;", []any{cadenaObjeto("SHA-256")}, nil)
	if err != nil || !ok {
		t.Fatalf("MessageDigest.getInstance: valor=%v ok=%v err=%v", valor, ok, err)
	}
	digest, ok := valor.(*objetoDalvik)
	if !ok || digest == nil {
		t.Fatalf("getInstance devolvió %T %v", valor, valor)
	}
	entrada := arregloBytesDalvik([]byte("abc"))
	valor, ok, err = m.intentaStub([]string{"Ljava/security/MessageDigest;"}, "digest",
		"([B)[B", []any{entrada}, digest)
	if err != nil || !ok {
		t.Fatalf("MessageDigest.digest: valor=%v ok=%v err=%v", valor, ok, err)
	}
	salida, ok := valor.(*arregloDalvik)
	if !ok {
		t.Fatalf("digest devolvió %T %v, no [B", valor, valor)
	}
	gotBytes, err := bytesDeArregloDalvik(salida)
	if err != nil {
		t.Fatal(err)
	}
	esperado := sha256.Sum256([]byte("abc"))
	if !bytes.Equal(gotBytes, esperado[:]) {
		t.Fatalf("SHA-256=%x, esperado %x", gotBytes, esperado)
	}
}

// objDe es un objeto del framework con su clase y su mapa de campos listo.
func objDe(clase string) *objetoDalvik {
	return &objetoDalvik{clase: clase, campos: map[string]any{}}
}

// TestFileConClaseResidualUsaElAlmacenDeLaRom falsifica el origen del path del gestor: el dex
// encadena `System.getenv("EXTERNAL_STORAGE")` con un `getClass` sin stub, cuyo cero (`nil`) llegaba
// al constructor de File y se imprimía como «null». Tanto el nil como un Class residual deben
// sembrarse en la ruta de la ROM activa; una cadena real, en cambio, se conserva.
func TestFileConClaseResidualUsaElAlmacenDeLaRom(t *testing.T) {
	rom, err := cargaRom("", nil, "")
	if err != nil {
		t.Fatalf("cargaRom: %v", err)
	}
	rom.almacen = "/storage/emulated/0"
	m := maquinaDeStubs()
	m.prog = &programaDalvik{clases: map[string]*claseDalvik{}}
	m.rom = rom

	casos := []struct {
		nombre string
		valor  any
	}{
		{"getClass sin resolver", nil},
		{"Class residual", &objetoDalvik{clase: "Ljava/lang/Class;", campos: map[string]any{}}},
	}
	for _, c := range casos {
		f := objDe("Ljava/io/File;")
		if _, ok, err := m.intentaStub([]string{"Ljava/io/File;"}, "<init>", "(Ljava/lang/String;)V", []any{c.valor}, f); err != nil || !ok {
			t.Errorf("%s: ok=%v err=%v", c.nombre, ok, err)
			continue
		}
		if ruta := f.campos["file.ruta"]; ruta != rom.almacen {
			t.Errorf("%s: la ruta es %v y se esperaba %s", c.nombre, ruta, rom.almacen)
		}
	}

	f := objDe("Ljava/io/File;")
	if _, ok, err := m.intentaStub([]string{"Ljava/io/File;"}, "<init>", "(Ljava/lang/String;)V", []any{cadenaObjeto("/sdcard/Download")}, f); err != nil || !ok {
		t.Fatalf("cadena real: ok=%v err=%v", ok, err)
	}
	if ruta := f.campos["file.ruta"]; ruta != "/sdcard/Download" {
		t.Errorf("una cadena real se sobreescribió con %v", ruta)
	}
}

// TestStubsDelFrameworkDeApkShare comprueba, uno a uno, que cada método de la cadena devuelve un
// objeto no nulo (o el propio builder) y que no cae en el aviso de stub ausente.
func TestStubsDelFrameworkDeApkShare(t *testing.T) {
	m := maquinaDeStubs()
	actividad := objDe("Lshare/apps/util/MainActivity;")
	m.actividad = actividad

	casos := []struct {
		nombre     string
		candidatos []string
		proto      string
		vals       []any
		receptor   any
		clase      string
	}{
		{"getMainLooper", []string{"Landroid/os/Looper;"}, "()Landroid/os/Looper;", nil, nil,
			"Landroid/os/Looper;"},
		{"getPackageManager", []string{"Lshare/apps/util/MainActivity;"},
			"()Landroid/content/pm/PackageManager;", nil, actividad,
			"Landroid/content/pm/PackageManager;"},
		{"getApplicationContext", []string{"Lshare/apps/util/MainActivity;"},
			"()Landroid/content/Context;", nil, actividad, "Landroid/app/Application;"},
		{"newSingleThreadExecutor", []string{"Ljava/util/concurrent/Executors;"},
			"()Ljava/util/concurrent/ExecutorService;", nil, nil,
			"Ljava/util/concurrent/ExecutorService;"},
	}
	for _, c := range casos {
		v, ok, err := m.intentaStub(c.candidatos, c.nombre, c.proto, c.vals, c.receptor)
		if err != nil {
			t.Fatalf("%s devolvió error: %v", c.nombre, err)
		}
		if !ok {
			t.Fatalf("%s no lo atiende ningún stub", c.nombre)
		}
		o, esObjeto := v.(*objetoDalvik)
		if !esObjeto || o == nil {
			t.Errorf("%s devolvió %T y se esperaba un objeto no nulo", c.nombre, v)
			continue
		}
		if o.clase != c.clase {
			t.Errorf("%s devolvió %s y se esperaba %s", c.nombre, o.clase, c.clase)
		}
	}
	if avisos := strings.Join(m.avisos, "\n"); strings.Contains(avisos, "no está en el dex ni en los stubs") {
		t.Errorf("alguna llamada cayó en el aviso de stub ausente: %s", avisos)
	}
}

// TestElContextoDevueltoEncadena: `getApplicationContext()` tiene que devolver un contexto sobre el
// que `getPackageManager` también responda; si el Application no se marcara, la app recibiría el
// cero en la segunda llamada.
func TestElContextoDevueltoEncadena(t *testing.T) {
	m := maquinaDeStubs()
	actividad := objDe("Lshare/apps/util/MainActivity;")
	m.actividad = actividad
	ctx, ok, err := m.intentaStub([]string{"Lshare/apps/util/MainActivity;"},
		"getApplicationContext", "()Landroid/content/Context;", nil, actividad)
	if err != nil || !ok {
		t.Fatalf("getApplicationContext: ok=%v err=%v", ok, err)
	}
	// el contexto de la app no es la actividad: en el framework es un Application propio, y el
	// intérprete no debe devolver el mismo objeto que recibió
	if ctx == nil {
		t.Fatal("getApplicationContext devolvió el cero")
	}
	if ctx == actividad {
		t.Error("getApplicationContext devolvió la propia Activity en vez de un Application distinto")
	}
	pm, ok, err := m.intentaStub([]string{"Lshare/apps/util/MainActivity;"},
		"getPackageManager", "()Landroid/content/pm/PackageManager;", nil, ctx)
	if err != nil || !ok {
		t.Fatalf("getPackageManager sobre el Application: ok=%v err=%v", ok, err)
	}
	if pm == nil {
		t.Error("getPackageManager sobre el Application devolvió el cero")
	}
	avisos := strings.Join(m.avisos, "\n")
	if strings.Contains(avisos, "no está en el dex ni en los stubs") {
		t.Errorf("el encadenamiento cayó en el aviso de stub ausente: %s", avisos)
	}
}

// TestElBuilderEncadenaComoEnElFramework: `setView` y `setCancelable` tienen que devolver el MISMO
// builder para que `create()` y `show()` sigan la cadena, y `hide()` quita el diálogo de la capa.
func TestElBuilderEncadenaComoEnElFramework(t *testing.T) {
	m := maquinaDeStubs()
	builder := objDe("Landroid/app/AlertDialog$Builder;")
	vista := objDe("Landroid/view/View;")
	for _, c := range []struct {
		nombre string
		proto  string
		vals   []any
	}{
		{"setView", "(Landroid/view/View;)Landroid/app/AlertDialog$Builder;", []any{vista}},
		{"setCancelable", "(Z)Landroid/app/AlertDialog$Builder;", []any{int32(0)}},
	} {
		v, ok, err := m.intentaStub([]string{"Landroid/app/AlertDialog$Builder;"},
			c.nombre, c.proto, c.vals, builder)
		if err != nil || !ok {
			t.Fatalf("%s: ok=%v err=%v", c.nombre, ok, err)
		}
		if v != builder {
			t.Errorf("%s no devolvió el builder: %v", c.nombre, v)
		}
	}
	d := creaDialogo(builder)
	m.apilaDialogo(d)
	if !m.dialogoAbierto(d) {
		t.Fatal("el diálogo creado no estaba abierto")
	}
	if _, ok, err := m.intentaStub([]string{"Landroid/app/Dialog;"}, "hide", "()V", nil, d); err != nil || !ok {
		t.Fatalf("hide: ok=%v err=%v", ok, err)
	}
	if m.dialogoAbierto(d) {
		t.Error("hide no quitó el diálogo de la capa")
	}
}

func TestProgressDialogShowEntregaUnDialogCerrable(t *testing.T) {
	m := maquinaDeStubs()
	contexto := objDe("Landroid/content/Context;")
	valor, ok, err := m.intentaStub([]string{"Landroid/app/ProgressDialog;"}, "show",
		"(Landroid/content/Context;Ljava/lang/CharSequence;Ljava/lang/CharSequence;ZZ)Landroid/app/ProgressDialog;",
		[]any{contexto, nil, "Installing bootstrap", int32(1), int32(0)}, nil)
	if err != nil || !ok {
		t.Fatalf("ProgressDialog.show: ok=%v err=%v", ok, err)
	}
	dialogo := esperaObjetoDeStub(t, valor, "Landroid/app/ProgressDialog;")
	if !m.dialogoAbierto(dialogo) || dialogo.campos[campoDialogoMensaje] != "Installing bootstrap" {
		t.Fatalf("ProgressDialog.show no publicó un diálogo con su mensaje: %+v", dialogo)
	}
	if _, ok, err := m.intentaStub([]string{"Landroid/app/ProgressDialog;"}, "dismiss", "()V", nil, dialogo); err != nil || !ok {
		t.Fatalf("ProgressDialog.dismiss: ok=%v err=%v", ok, err)
	}
	if m.dialogoAbierto(dialogo) {
		t.Fatal("ProgressDialog.dismiss dejó el diálogo abierto")
	}
}

func TestListToArrayPreservaTipoDelArregloSolicitado(t *testing.T) {
	m := maquinaDeStubs()
	primero, segundo := cadenaObjeto("TERMUX"), cadenaObjeto("bootstrap")
	lista := &objetoDalvik{clase: "Ljava/util/ArrayList;", campos: map[string]any{}, lista: []any{primero, segundo}}
	proto := "([Ljava/lang/Object;)[Ljava/lang/Object;"
	arregloCorto := &arregloDalvik{tipo: "[Ljava/lang/String;", datos: []any{nil}}
	valor, ok, err := m.intentaStub([]string{"Ljava/util/List;", "Ljava/util/ArrayList;"},
		"toArray", proto, []any{arregloCorto}, lista)
	if err != nil || !ok {
		t.Fatalf("toArray(String[1]): ok=%v err=%v", ok, err)
	}
	resultado, ok := valor.(*arregloDalvik)
	if !ok || resultado.tipo != "[Ljava/lang/String;" || len(resultado.datos) != 2 ||
		resultado.datos[0] != primero || resultado.datos[1] != segundo {
		t.Fatalf("toArray(T[]) perdió tipo o elementos: %#v", valor)
	}

	arregloLargo := &arregloDalvik{tipo: "[Ljava/lang/String;", datos: []any{nil, nil, "sentinel"}}
	valor, ok, err = m.intentaStub([]string{"Ljava/util/List;", "Ljava/util/ArrayList;"},
		"toArray", proto, []any{arregloLargo}, lista)
	if err != nil || !ok || valor != arregloLargo || arregloLargo.datos[2] != nil {
		t.Fatalf("toArray(String[3]) debe reutilizar el arreglo y terminar en null: valor=%#v ok=%v err=%v",
			valor, ok, err)
	}

	valor, ok, err = m.intentaStub([]string{"Ljava/util/List;", "Ljava/util/ArrayList;"},
		"toArray", "()[Ljava/lang/Object;", nil, lista)
	resultado, okResultado := valor.(*arregloDalvik)
	if err != nil || !ok || !okResultado || resultado.tipo != "[Ljava/lang/Object;" || len(resultado.datos) != 2 {
		t.Fatalf("toArray() debe producir Object[]: valor=%#v ok=%v err=%v", valor, ok, err)
	}
}

func TestFilesystemVirtualDalvikResuelveEnlacesSoloEnLaROM(t *testing.T) {
	const directorio = "/data/data/com.termux/files/scripts"
	const destino = directorio + "/second-stage.sh"
	const enlace = directorio + "/current.sh"
	m := maquinaDeStubs()
	m.apkPackage = "com.termux"
	m.rom = &romDalvik{arbol: map[string]*romNodo{
		destino: {ruta: destino, contenido: "#!/system/bin/sh\necho guest\n", modo: 0700},
		enlace:  {ruta: enlace, enlace: "second-stage.sh", modo: 0777},
	}}
	filesystem := filesystemVirtualDalvik{maquina: m}
	contenido, err := filesystem.ReadFile(enlace)
	if err != nil || string(contenido) != "#!/system/bin/sh\necho guest\n" {
		t.Fatalf("ReadFile(%q) = %q, err=%v", enlace, contenido, err)
	}
	metadata, err := filesystem.Stat(enlace)
	if err != nil || metadata.IsDir || !metadata.IsExecutable || metadata.Size != uint64(len(contenido)) ||
		metadata.Mode&0xf000 != 0x8000 || metadata.Mode&0o777 != 0o700 {
		t.Fatalf("Stat(%q) = %+v, err=%v; want target file size and mode", enlace, metadata, err)
	}
	if _, err := filesystem.ReadFile("/etc/passwd"); !errors.Is(err, fs.ErrPermission) {
		t.Fatalf("una ruta fuera del paquete debe fallar sin consultar al host: %v", err)
	}
	if _, err := filesystem.ReadFile(directorio + "/missing"); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("una ruta ausente dentro del paquete debe devolver ENOENT: %v", err)
	}
}

func TestFilesystemVirtualDalvikCreaSymlinksRelativosConfinadosYPersistibles(t *testing.T) {
	const base = "/data/data/com.termux"
	const directorio = base + "/files/usr/etc/termux/bootstrap"
	const destino = directorio + "/termux-bootstrap-second-stage.sh"
	const enlace = directorio + "/termux-bootstrap-second-stage.sh.lock"
	m := maquinaDeStubs()
	m.apkPackage = "com.termux"
	rom := &romDalvik{almacen: "/storage/emulated/0", arbol: make(map[string]*romNodo)}
	for _, ruta := range []string{
		"/data", "/data/data", base, base + "/files", base + "/files/usr",
		base + "/files/usr/etc", base + "/files/usr/etc/termux", directorio,
	} {
		rom.pone(ruta, true, "")
	}
	rom.pone(destino, false, "#!/system/bin/bash\necho bootstrap\n")
	m.rom = rom
	filesystem := filesystemVirtualDalvik{maquina: m}

	if err := filesystem.Symlink("termux-bootstrap-second-stage.sh", enlace); err != nil {
		t.Fatalf("create relative symlink: %v", err)
	}
	nodo := rom.arbol[enlace]
	if nodo == nil || nodo.directorio || nodo.enlace != "termux-bootstrap-second-stage.sh" || nodo.modo != 0777 {
		t.Fatalf("symlink node = %+v, want exact relative target and mode 0777", nodo)
	}
	contenido, err := filesystem.ReadFile(enlace)
	if err != nil || string(contenido) != "#!/system/bin/bash\necho bootstrap\n" {
		t.Fatalf("ReadFile(relative symlink) = %q, err=%v", contenido, err)
	}
	info, err := filesystem.Stat(enlace)
	if err != nil || info.IsDir {
		t.Fatalf("Stat(file symlink) = %+v, err=%v, want a regular file", info, err)
	}
	const subdirectorio = directorio + "/subdir"
	const enlaceDirectorio = directorio + "/subdir-link"
	rom.pone(subdirectorio, true, "")
	if err := filesystem.Symlink("subdir", enlaceDirectorio); err != nil {
		t.Fatalf("create directory symlink: %v", err)
	}
	info, err = filesystem.Stat(enlaceDirectorio)
	if err != nil || !info.IsDir {
		t.Fatalf("Stat(directory symlink) = %+v, err=%v, want directory", info, err)
	}

	volcado := rom.volcado()
	var serializada romJSON
	if err := json.Unmarshal(volcado, &serializada); err != nil {
		t.Fatalf("unmarshal ROM dump: %v", err)
	}
	var guardada *romEntrada
	for indice := range serializada.Arbol {
		if serializada.Arbol[indice].Ruta == enlace {
			guardada = &serializada.Arbol[indice]
			break
		}
	}
	if guardada == nil || guardada.Enlace != "termux-bootstrap-second-stage.sh" || guardada.Modo != 0777 {
		t.Fatalf("serialized symlink = %+v, want target and mode 0777", guardada)
	}
	rutaROM := filepath.Join(t.TempDir(), "rom.json")
	if err := os.WriteFile(rutaROM, volcado, 0600); err != nil {
		t.Fatalf("write ROM dump: %v", err)
	}
	recargada, err := cargaRom(rutaROM, nil, "")
	if err != nil {
		t.Fatalf("reload ROM dump: %v", err)
	}
	recargado := recargada.arbol[enlace]
	if recargado == nil || recargado.enlace != "termux-bootstrap-second-stage.sh" || recargado.modo != 0777 {
		t.Fatalf("reloaded symlink = %+v, want target and mode 0777", recargado)
	}
	filesystemRecargado := filesystemVirtualDalvik{maquina: &maquinaDalvik{
		apkPackage: "com.termux", rom: recargada,
	}}
	contenido, err = filesystemRecargado.ReadFile(enlace)
	if err != nil || string(contenido) != "#!/system/bin/bash\necho bootstrap\n" {
		t.Fatalf("ReadFile(reloaded relative symlink) = %q, err=%v", contenido, err)
	}
}

func TestFilesystemVirtualDalvikSymlinkValidationIsAtomic(t *testing.T) {
	const base = "/data/data/com.termux"
	const directorio = base + "/files/usr/etc/termux/bootstrap"
	const archivo = directorio + "/file"
	m := maquinaDeStubs()
	m.apkPackage = "com.termux"
	rom := &romDalvik{almacen: "/storage/emulated/0", arbol: make(map[string]*romNodo)}
	for _, ruta := range []string{"/data", "/data/data", base, base + "/files", base + "/files/usr",
		base + "/files/usr/etc", base + "/files/usr/etc/termux", directorio} {
		rom.pone(ruta, true, "")
	}
	rom.pone(archivo, false, "existing")
	rom.arbol[archivo].modo = 0644
	rom.pone("/system/passwd", false, "system-data")
	m.rom = rom
	filesystem := filesystemVirtualDalvik{maquina: m}

	if err := filesystem.Symlink("missing-target", directorio+"/dangling"); err != nil {
		t.Fatalf("creating dangling symlink should succeed: %v", err)
	}
	if _, err := filesystem.Stat(directorio + "/dangling"); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("Stat(dangling symlink) = %v, want ENOENT", err)
	}
	antes := rom.arbol[directorio+"/dangling"].enlace
	if err := filesystem.Symlink("replacement", directorio+"/dangling"); !errors.Is(err, fs.ErrExist) {
		t.Fatalf("dangling final symlink collision error = %v, want EEXIST", err)
	}
	if rom.arbol[directorio+"/dangling"].enlace != antes {
		t.Fatal("EEXIST replaced the dangling link target")
	}
	if err := filesystem.Symlink("target", archivo); !errors.Is(err, fs.ErrExist) {
		t.Fatalf("regular final path collision error = %v, want EEXIST", err)
	}
	if err := filesystem.Symlink("target", directorio+"/missing-parent/link"); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("missing parent error = %v, want ENOENT", err)
	}
	if err := filesystem.Symlink("target", archivo+"/child"); !errors.Is(err, syscall.ENOTDIR) {
		t.Fatalf("file parent error = %v, want ENOTDIR", err)
	}
	for _, linkpath := range []string{
		"/data/data/com.other/files/link",
		base + "/files/../../com.other/link",
		base,
	} {
		if err := filesystem.Symlink("target", linkpath); !errors.Is(err, fs.ErrPermission) {
			t.Errorf("outside linkpath %q error = %v, want permission denied", linkpath, err)
		}
	}
	if err := filesystem.Symlink("/system/passwd", directorio+"/outside"); err != nil {
		t.Fatalf("absolute target is stored without resolving during creation: %v", err)
	}
	if _, err := filesystem.ReadFile(directorio + "/outside"); !errors.Is(err, fs.ErrPermission) {
		t.Fatalf("ReadFile followed a link out of the app package: %v", err)
	}
	if _, err := filesystem.Stat(directorio + "/outside"); !errors.Is(err, fs.ErrPermission) {
		t.Fatalf("Stat followed a link out of the app package: %v", err)
	}
	for _, ruta := range []string{"/system/passwd", "/etc/passwd", base + "/../../etc/passwd"} {
		if _, err := filesystem.ReadFile(ruta); !errors.Is(err, fs.ErrPermission) {
			t.Errorf("ReadFile outside app package %q error = %v, want permission denied", ruta, err)
		}
	}
	if err := filesystem.Symlink(strings.Repeat("x", maxVirtualSymlinkTargetBytes+1), directorio+"/too-long"); !errors.Is(err, fs.ErrInvalid) {
		t.Errorf("oversized target error = %v, want invalid argument", err)
	}
	if _, exists := rom.arbol[directorio+"/missing-parent"]; exists {
		t.Error("symlink created a missing parent directory")
	}
	if _, exists := rom.arbol[directorio+"/too-long"]; exists {
		t.Error("invalid symlink target mutated the ROM")
	}
}

func TestFilesystemVirtualDalvikInstalaAlternativaEnLaROMDelPaquete(t *testing.T) {
	const base = "/data/data/com.termux"
	const prefix = base + "/files/usr"
	const link = prefix + "/bin/editor"
	const target = prefix + "/bin/nano"
	const alternative = prefix + "/etc/alternatives/editor"
	const state = prefix + "/var/lib/dpkg/alternatives/editor"
	m := maquinaDeStubs()
	m.apkPackage = "com.termux"
	rom := &romDalvik{arbol: make(map[string]*romNodo)}
	for _, directory := range []string{
		"/data", "/data/data", base, base + "/files", prefix,
		prefix + "/bin", prefix + "/etc", prefix + "/var", prefix + "/var/lib", prefix + "/var/lib/dpkg",
	} {
		rom.pone(directory, true, "")
	}
	rom.pone(target, false, "#!/system/bin/sh\n")
	rom.arbol[target].modo = 0700
	m.rom = rom
	filesystem := filesystemVirtualDalvik{maquina: m}

	if err := filesystem.InstallAlternative("editor", link, target, 20); err != nil {
		t.Fatalf("install Go-modeled alternative: %v", err)
	}
	for _, linkPath := range []string{alternative, link} {
		node := rom.arbol[linkPath]
		if node == nil || node.directorio || node.modo != 0777 {
			t.Fatalf("alternative symlink %q = %+v", linkPath, node)
		}
	}
	if got := rom.arbol[alternative].enlace; got != target {
		t.Fatalf("group symlink target = %q, want %q", got, target)
	}
	if got := rom.arbol[link].enlace; got != alternative {
		t.Fatalf("public symlink target = %q, want %q", got, alternative)
	}
	if got := rom.arbol[state]; got == nil || got.directorio || got.contenido != "auto\n"+target+"\n20\n" {
		t.Fatalf("alternative state = %+v", got)
	}
	contents, err := filesystem.ReadFile(link)
	if err != nil || string(contents) != "#!/system/bin/sh\n" {
		t.Fatalf("read through alternative links = %q, err=%v", contents, err)
	}
	info, err := filesystem.Stat(link)
	if err != nil || !info.IsExecutable || info.IsDir {
		t.Fatalf("stat installed alternative = %+v, err=%v", info, err)
	}
	if !rom.modificada {
		t.Fatal("install did not mark the guest ROM modified")
	}
}

func TestFilesystemVirtualDalvikMkdirRemoveCopyYProcSonGuestBounded(t *testing.T) {
	const base = "/data/data/com.termux"
	const prefix = base + "/files/usr"
	const libraryDirectory = prefix + "/lib"
	const source = libraryDirectory + "/libtermux-exec-direct-ld-preload.so"
	const destination = libraryDirectory + "/libtermux-exec-ld-preload.so"
	m := maquinaDeStubs()
	m.apkPackage = "com.termux"
	rom := &romDalvik{arbol: make(map[string]*romNodo)}
	for _, directory := range []string{"/data", "/data/data", base, base + "/files", prefix} {
		rom.pone(directory, true, "")
	}
	rom.poneBinario(source, bytes.Repeat([]byte{0x7f, 'E', 'L', 'F'}, 16))
	rom.arbol[source].modo = 0700
	m.rom = rom
	filesystem := filesystemVirtualDalvik{maquina: m}

	if err := filesystem.MkdirAll(libraryDirectory); err != nil {
		t.Fatalf("mkdir guest library directory: %v", err)
	}
	if node := rom.arbol[libraryDirectory]; node == nil || !node.directorio {
		t.Fatalf("created library directory = %+v", node)
	}
	if err := filesystem.CopyFile(source, destination); err != nil {
		t.Fatalf("copy guest DSO: %v", err)
	}
	if copied := rom.arbol[destination]; copied == nil || !copied.binario || copied.modo != 0700 ||
		!bytes.Equal(copied.bytes, rom.arbol[source].bytes) {
		t.Fatalf("copied guest DSO = %+v", copied)
	}
	symlink := libraryDirectory + "/preload-link.so"
	rom.pone(symlink, false, "")
	rom.arbol[symlink].enlace = source
	if err := filesystem.CopyFile(symlink, libraryDirectory+"/copy-of-link.so"); !errors.Is(err, fs.ErrInvalid) {
		t.Fatalf("cp -a symlink source error = %v, want an explicit unsupported-form error", err)
	}
	if err := filesystem.RemoveFile(destination); err != nil {
		t.Fatalf("remove guest file: %v", err)
	}
	if rom.arbol[destination] != nil {
		t.Fatal("rm left the guest destination in the ROM")
	}
	if contents, found, err := filesystem.ReadPseudoFile("/proc/self/attr/current"); err != nil || !found || len(contents) != 0 {
		t.Fatalf("guest SELinux context pseudo-file = %q found=%v err=%v", contents, found, err)
	}
	if _, found, err := filesystem.ReadPseudoFile("/proc/version"); err != nil || found {
		t.Fatalf("unmodeled proc file = found %v err %v", found, err)
	}
	if err := filesystem.MkdirAll("/system/etc"); !errors.Is(err, fs.ErrPermission) {
		t.Fatalf("mkdir outside package error = %v, want permission denied", err)
	}
	if err := filesystem.CopyFile(source, "/system/lib/copied.so"); !errors.Is(err, fs.ErrPermission) {
		t.Fatalf("copy outside package error = %v, want permission denied", err)
	}
	if err := filesystem.RemoveFile(libraryDirectory); !errors.Is(err, syscall.EISDIR) {
		t.Fatalf("remove directory error = %v, want EISDIR", err)
	}
}

func TestFilesystemVirtualDalvikAlternativeValidationAndLimitsAreAtomic(t *testing.T) {
	const base = "/data/data/com.termux"
	const prefix = base + "/files/usr"
	const link = prefix + "/bin/editor"
	const target = prefix + "/bin/nano"
	newFixture := func() (*romDalvik, filesystemVirtualDalvik) {
		m := maquinaDeStubs()
		m.apkPackage = "com.termux"
		rom := &romDalvik{arbol: make(map[string]*romNodo)}
		for _, directory := range []string{base, base + "/files", prefix, prefix + "/bin"} {
			rom.pone(directory, true, "")
		}
		rom.pone(target, false, "nano")
		rom.arbol[target].modo = 0700
		m.rom = rom
		return rom, filesystemVirtualDalvik{maquina: m}
	}
	for _, tc := range []struct {
		name   string
		mutate func(*romDalvik)
		link   string
		target string
		want   error
	}{
		{name: "link_outside_rom", link: "/system/bin/editor", target: target, want: fs.ErrPermission},
		{name: "target_outside_rom", link: link, target: "/system/bin/nano", want: fs.ErrPermission},
		{name: "resolved_target_outside_prefix", link: link, target: target, mutate: func(rom *romDalvik) {
			outside := base + "/files/private/nano"
			rom.pone(base+"/files/private", true, "")
			rom.pone(outside, false, "nano")
			rom.arbol[outside].modo = 0700
			rom.arbol[target].enlace = outside
		}, want: fs.ErrPermission},
		{name: "target_not_executable", link: link, target: target, mutate: func(rom *romDalvik) { rom.arbol[target].modo = 0600 }, want: fs.ErrPermission},
		{name: "group_limit", link: link, target: target, mutate: func(rom *romDalvik) {
			directory := prefix + "/var/lib/dpkg/alternatives"
			rom.pone(directory, true, "")
			for index := 0; index < maxVirtualAlternativeGroups; index++ {
				rom.pone(fmt.Sprintf("%s/old-%03d", directory, index), false, "auto\n")
			}
		}, want: fs.ErrInvalid},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rom, filesystem := newFixture()
			if tc.mutate != nil {
				tc.mutate(rom)
			}
			linkPath, targetPath := tc.link, tc.target
			if linkPath == "" {
				linkPath = link
			}
			if targetPath == "" {
				targetPath = target
			}
			if err := filesystem.InstallAlternative("editor", linkPath, targetPath, 20); !errors.Is(err, tc.want) {
				t.Fatalf("InstallAlternative error = %v, want %v", err, tc.want)
			}
			if rom.arbol[link] != nil || rom.arbol[prefix+"/etc/alternatives/editor"] != nil || rom.modificada {
				t.Fatalf("failed install mutated guest ROM: link=%+v alternative=%+v modified=%v",
					rom.arbol[link], rom.arbol[prefix+"/etc/alternatives/editor"], rom.modificada)
			}
		})
	}
}

func TestFilesystemVirtualDalvikRejectsOversizedShellSourcesBeforeCopy(t *testing.T) {
	const base = "/data/data/com.termux"
	const texto = base + "/files/usr/bin/large-text.sh"
	const binario = base + "/files/usr/bin/large-binary.sh"
	m := maquinaDeStubs()
	m.apkPackage = "com.termux"
	rom := &romDalvik{arbol: make(map[string]*romNodo)}
	rom.pone(texto, false, strings.Repeat("#", nativearm64.MaxVirtualShellSourceBytes+1))
	rom.pone(binario, false, "")
	rom.arbol[binario].binario = true
	rom.arbol[binario].bytes = bytes.Repeat([]byte{'#'}, nativearm64.MaxVirtualShellSourceBytes+1)
	m.rom = rom
	filesystem := filesystemVirtualDalvik{maquina: m}
	for _, ruta := range []string{texto, binario} {
		contenido, err := filesystem.ReadFile(ruta)
		if !errors.Is(err, nativearm64.ErrVirtualShellSourceTooLarge) || len(contenido) != 0 {
			t.Errorf("ReadFile(%q) returned %d bytes and error %v; want no copy and the source limit error",
				ruta, len(contenido), err)
		}
		processContents, processErr := filesystem.ReadProcessFile(ruta)
		if processErr != nil || len(processContents) != nativearm64.MaxVirtualShellSourceBytes+1 {
			t.Errorf("ReadProcessFile(%q) returned %d bytes and error %v; want the bounded native-process file",
				ruta, len(processContents), processErr)
		}
	}
}

func TestFilesystemVirtualDalvikWritesProcessFilesOnlyInsidePrivateROM(t *testing.T) {
	const base = "/data/data/com.termux"
	const files = base + "/files"
	const original = files + "/usr/bin/editor"
	const created = files + "/written.bin"
	m := maquinaDeStubs()
	m.apkPackage = "com.termux"
	rom := &romDalvik{arbol: make(map[string]*romNodo)}
	for _, directory := range []string{"/data", "/data/data", base, files, files + "/usr", files + "/usr/bin"} {
		rom.pone(directory, true, "")
	}
	rom.pone(original, false, "old text")
	rom.arbol[original].modo = 0750
	rom.pone(files+"/usr/bin/editor-link", false, "")
	rom.arbol[files+"/usr/bin/editor-link"].enlace = original
	rom.pone(files+"/escape", false, "")
	rom.arbol[files+"/escape"].enlace = "/system/passwd"
	m.rom = rom
	filesystem := filesystemVirtualDalvik{maquina: m}

	linkInfo, linkErr := filesystem.Lstat(files + "/usr/bin/editor-link")
	if linkErr != nil || linkInfo.Mode&0xf000 != 0xa000 || linkInfo.Size != uint64(len(original)) {
		t.Fatalf("Lstat(editor-link) = %+v, %v; want symlink metadata without following", linkInfo, linkErr)
	}
	linkTargetInfo, linkTargetErr := filesystem.Stat(files + "/usr/bin/editor-link")
	if linkTargetErr != nil || linkTargetInfo.Mode&0xf000 != 0x8000 || linkTargetInfo.Size != uint64(len("old text")) {
		t.Fatalf("Stat(editor-link) = %+v, %v; want target file metadata", linkTargetInfo, linkTargetErr)
	}
	entries, dirErr := filesystem.ReadProcessDir(files + "/usr/bin")
	if dirErr != nil || len(entries) != 2 || entries[0].Name != "editor" || entries[1].Name != "editor-link" || entries[1].Mode&0xf000 != 0xa000 {
		t.Fatalf("ReadProcessDir(usr/bin) = %+v, %v; want sorted file and symlink", entries, dirErr)
	}
	if _, err := filesystem.ReadProcessDir("/system"); !errors.Is(err, fs.ErrPermission) {
		t.Fatalf("ReadProcessDir outside the app package = %v; want permission denied", err)
	}

	if err := filesystem.WriteProcessFile(files+"/missing/child", []byte("bad"), 0600); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("WriteProcessFile with missing parent = %v, want ENOENT", err)
	}
	if err := filesystem.WriteProcessFile(base+"/../../other/escape", []byte("bad"), 0600); !errors.Is(err, fs.ErrPermission) {
		t.Fatalf("WriteProcessFile outside package = %v, want permission denied", err)
	}
	if err := filesystem.WriteProcessFile(files+"/escape", []byte("bad"), 0600); !errors.Is(err, fs.ErrPermission) {
		t.Fatalf("WriteProcessFile through escaping symlink = %v, want permission denied", err)
	}
	if rom.modificada || rom.arbol[created] != nil {
		t.Fatalf("rejected writes mutated ROM: modified=%v created=%+v", rom.modificada, rom.arbol[created])
	}

	if err := filesystem.WriteProcessFile(original, []byte("replacement"), 0600); err != nil {
		t.Fatalf("overwrite existing guest file: %v", err)
	}
	if got, err := filesystem.ReadProcessFile(original); err != nil || string(got) != "replacement" {
		t.Fatalf("ReadProcessFile(existing) = %q, %v; want replacement", got, err)
	}
	if got := rom.arbol[original].modo; got != 0750 {
		t.Fatalf("overwriting changed existing mode to %#o, want 0750", got)
	}
	if err := filesystem.ChmodProcessFile(original, 0700); err != nil {
		t.Fatalf("chmod existing guest file: %v", err)
	}
	if got := rom.arbol[original].modo; got != 0700 || string(rom.arbol[original].bytes) != "replacement" {
		t.Fatalf("chmod existing file mode=%#o bytes=%q", got, rom.arbol[original].bytes)
	}
	if err := filesystem.WriteProcessFile(files+"/usr/bin/editor-link", []byte("through link"), 0600); err != nil {
		t.Fatalf("overwrite through private symlink: %v", err)
	}
	if got := string(rom.arbol[original].bytes); got != "through link" {
		t.Fatalf("symlink target bytes=%q, want through link", got)
	}
	if err := filesystem.WriteProcessFile(created, []byte{0, 1, 2, 255}, 0600); err != nil {
		t.Fatalf("create guest binary file: %v", err)
	}
	got, err := filesystem.ReadProcessFile(created)
	if err != nil || !bytes.Equal(got, []byte{0, 1, 2, 255}) {
		t.Fatalf("read created binary = %v, %v; want exact bytes", got, err)
	}
	info, err := filesystem.Stat(created)
	if err != nil || info.IsDir || info.Size != 4 || info.Mode&0777 != 0600 {
		t.Fatalf("Stat(created) = %+v, %v; want regular file size 4 mode 0600", info, err)
	}
	if !rom.modificada {
		t.Fatal("successful guest file writes did not mark the ROM modified")
	}
}

func TestFilesystemVirtualDalvikRenamesOnlyPackagePrivateROMPaths(t *testing.T) {
	const base = "/data/data/com.termux"
	const private = base + "/files/usr/etc/alternatives"
	m := maquinaDeStubs()
	m.apkPackage = "com.termux"
	rom := &romDalvik{arbol: make(map[string]*romNodo)}
	for _, directory := range []string{"/data", "/data/data", base, base + "/files", base + "/files/usr", base + "/files/usr/etc", private} {
		rom.pone(directory, true, "")
	}
	rom.pone(private+"/editor", false, "old")
	rom.pone(private+"/editor.dpkg-tmp", false, "")
	rom.arbol[private+"/editor.dpkg-tmp"].enlace = base + "/files/usr/bin/nano"
	rom.pone(base+"/files/usr/bin/nano", false, "nano")
	m.rom = rom
	filesystem := filesystemVirtualDalvik{maquina: m}
	if err := filesystem.RenameProcessPath(private+"/editor.dpkg-tmp", private+"/editor"); err != nil {
		t.Fatalf("rename temporary alternative over old link: %v", err)
	}
	if rom.arbol[private+"/editor.dpkg-tmp"] != nil || rom.arbol[private+"/editor"] == nil || rom.arbol[private+"/editor"].enlace != base+"/files/usr/bin/nano" {
		t.Fatalf("rename did not atomically replace the alternative: temp=%+v editor=%+v",
			rom.arbol[private+"/editor.dpkg-tmp"], rom.arbol[private+"/editor"])
	}
	if !rom.modificada {
		t.Fatal("successful guest rename did not mark the ROM modified")
	}
	if err := filesystem.RenameProcessPath(private+"/editor", "/system/escape"); !errors.Is(err, fs.ErrPermission) {
		t.Fatalf("rename outside package = %v; want permission denied", err)
	}
	if err := filesystem.RenameProcessPath(private+"/missing", private+"/other"); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("rename missing source = %v; want ENOENT", err)
	}
}

func TestFilesystemVirtualDalvikGlobEnumeraSoloHijosROMConOrdenYLimites(t *testing.T) {
	const base = "/data/data/com.termux"
	const directorio = base + "/files/usr/var/lib/dpkg/info"
	const patron = directorio + "/*.postinst"
	m := maquinaDeStubs()
	m.apkPackage = "com.termux"
	rom := &romDalvik{arbol: make(map[string]*romNodo)}
	for _, ruta := range []string{"/data", "/data/data", base, base + "/files", base + "/files/usr",
		base + "/files/usr/var", base + "/files/usr/var/lib", base + "/files/usr/var/lib/dpkg", directorio} {
		rom.pone(ruta, true, "")
	}
	rom.pone(directorio+"/zeta.postinst", false, "z")
	rom.pone(directorio+"/alpha.postinst", false, "a")
	rom.pone(directorio+"/ignored.list", false, "ignored")
	rom.pone("/data/data/com.other/files/escape.postinst", false, "outside")
	m.rom = rom
	filesystem := filesystemVirtualDalvik{maquina: m}

	got, err := filesystem.Glob(patron)
	want := []string{directorio + "/alpha.postinst", directorio + "/zeta.postinst"}
	if err != nil || strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("Glob(%q) = %q, err=%v; want ROM-only sorted matches %q", patron, got, err, want)
	}
	if got, err := filesystem.Glob(directorio + "/missing*.postinst"); err != nil || len(got) != 0 {
		t.Fatalf("Glob(unmatched) = %q, err=%v; want empty", got, err)
	}
	for _, invalid := range []string{
		"/data/data/com.other/files/*.postinst",
		base + "/files/usr/../../../com.other/*.postinst",
		directorio + "/bad[.postinst",
		directorio + "/subdir/*.postinst",
	} {
		if matches, err := filesystem.Glob(invalid); err == nil || len(matches) != 0 {
			t.Errorf("Glob(%q) = %q, err=%v; want bounded rejection", invalid, matches, err)
		}
	}
}

func TestFilesystemVirtualDalvikChmodOwnerExecuteConfinaYResuelveEnlace(t *testing.T) {
	const base = "/data/data/com.termux"
	const directorio = base + "/files/usr/var/lib/dpkg/info"
	const archivo = directorio + "/nano.postinst"
	const enlace = directorio + "/nano-current.postinst"
	const fuera = "/system/bin/foreign-tool"
	m := maquinaDeStubs()
	m.apkPackage = "com.termux"
	rom := &romDalvik{arbol: make(map[string]*romNodo)}
	for _, ruta := range []string{"/data", "/data/data", base, base + "/files", base + "/files/usr",
		base + "/files/usr/var", base + "/files/usr/var/lib", base + "/files/usr/var/lib/dpkg", directorio} {
		rom.pone(ruta, true, "")
	}
	rom.pone(archivo, false, "#!/system/bin/sh\n")
	rom.arbol[archivo].modo = 0644
	rom.pone(enlace, false, "")
	rom.arbol[enlace].enlace = "nano.postinst"
	rom.arbol[enlace].modo = 0777
	rom.pone(fuera, false, "system")
	rom.arbol[fuera].modo = 0644
	m.rom = rom
	filesystem := filesystemVirtualDalvik{maquina: m}

	if err := filesystem.ChmodOwnerExecute(enlace); err != nil {
		t.Fatalf("ChmodOwnerExecute(relative symlink) = %v", err)
	}
	if got := rom.arbol[archivo].modo; got != 0744 {
		t.Fatalf("resolved target mode = %#o, want 0744", got)
	}
	if got := rom.arbol[enlace].modo; got != 0777 {
		t.Fatalf("symlink mode changed to %#o; chmod must follow the link", got)
	}
	info, err := filesystem.Stat(enlace)
	if err != nil || info.IsDir || !info.IsExecutable {
		t.Fatalf("Stat(chmodded symlink) = %+v, err=%v; want executable target metadata", info, err)
	}
	if err := filesystem.ChmodOwnerExecute(directorio + "/missing.postinst"); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("missing path chmod error = %v, want ENOENT", err)
	}
	if err := filesystem.ChmodOwnerExecute(fuera); !errors.Is(err, fs.ErrPermission) {
		t.Fatalf("outside path chmod error = %v, want EPERM", err)
	}
	if got := rom.arbol[fuera].modo; got != 0644 {
		t.Fatalf("outside mode changed to %#o", got)
	}
	if err := filesystem.ChmodOwnerExecute(directorio); !errors.Is(err, syscall.EISDIR) {
		t.Fatalf("directory chmod error = %v, want EISDIR", err)
	}
	rom.pone(directorio+"/escape.postinst", false, "")
	rom.arbol[directorio+"/escape.postinst"].enlace = fuera
	if err := filesystem.ChmodOwnerExecute(directorio + "/escape.postinst"); !errors.Is(err, fs.ErrPermission) {
		t.Fatalf("escaping symlink chmod error = %v, want EPERM", err)
	}
	if _, err := filesystem.Stat(directorio + "/escape.postinst"); !errors.Is(err, fs.ErrPermission) {
		t.Fatalf("Stat(escaping symlink) = %v, want EPERM", err)
	}
}

func TestFilesystemVirtualDalvikModelaRaizSinteticaSoloParaStat(t *testing.T) {
	m := maquinaDeStubs()
	m.apkPackage = "com.termux"
	m.rom = &romDalvik{arbol: map[string]*romNodo{
		"/data/data/com.termux/files/usr": {ruta: "/data/data/com.termux/files/usr", directorio: true},
		"/system/passwd":                  {ruta: "/system/passwd", contenido: "host-like data"},
	}}
	filesystem := filesystemVirtualDalvik{maquina: m}
	info, err := filesystem.Stat("/")
	if err != nil || !info.IsDir {
		t.Fatalf("Stat(/) = %+v, err=%v; want synthetic empty directory", info, err)
	}
	for _, path := range []string{"/data", "/data/data", "/data/data/com.termux"} {
		info, err := filesystem.Stat(path)
		if err != nil || !info.IsDir {
			t.Errorf("Stat(%q) = %+v, err=%v; want Android/app directory metadata", path, info, err)
		}
	}
	for _, path := range []string{"/data", "/data/data"} {
		if err := filesystem.MkdirAll(path); !errors.Is(err, fs.ErrPermission) {
			t.Errorf("MkdirAll(%q) = %v, want permission denied", path, err)
		}
	}
	if _, err := filesystem.Stat("/system/passwd"); !errors.Is(err, fs.ErrPermission) {
		t.Fatalf("Stat(/system/passwd) = %v, want permission denied", err)
	}
	for _, path := range []string{"/", "/system/passwd"} {
		if _, err := filesystem.ReadFile(path); !errors.Is(err, fs.ErrPermission) {
			t.Errorf("ReadFile(%q) = %v, want permission denied", path, err)
		}
	}
	if _, err := filesystem.Glob("/system/*"); !errors.Is(err, fs.ErrPermission) {
		t.Fatalf("Glob(/system/*) = %v, want permission denied", err)
	}
	if err := filesystem.ChmodOwnerExecute("/system/passwd"); !errors.Is(err, fs.ErrPermission) {
		t.Fatalf("ChmodOwnerExecute(/system/passwd) = %v, want permission denied", err)
	}
	if err := filesystem.Symlink("target", "/system/link"); !errors.Is(err, fs.ErrPermission) {
		t.Fatalf("Symlink(/system/link) = %v, want permission denied", err)
	}
}

// TestElEjecutorEncolaElRunnable: `execute` tiene que encolar el Runnable en la cola lógica, como un
// `post`, en vez de devolver el cero y reventar al llamarlo.
func TestElEjecutorEncolaElRunnable(t *testing.T) {
	m := maquinaDeStubs()
	// el reloj y el mapa de clases son lo que necesita la cola para despachar el run() al vencer
	reloj := int64(0)
	m.reloj = &reloj
	m.prog = &programaDalvik{clases: map[string]*claseDalvik{}}
	ejecutor := objDe("Ljava/util/concurrent/ExecutorService;")
	runnable := objDe("Lshare/apps/util/MainActivity$1;")
	v, ok, err := m.intentaStub([]string{"Ljava/util/concurrent/ExecutorService;"},
		"execute", "(Ljava/lang/Runnable;)V", []any{runnable}, ejecutor)
	if err != nil || !ok {
		t.Fatalf("execute: ok=%v err=%v", ok, err)
	}
	if v != nil {
		t.Errorf("execute devolvió %v y es un método void", v)
	}
	if len(m.cola) != 1 {
		t.Fatalf("execute encoló %d tareas y se esperaba 1", len(m.cola))
	}
	if m.cola[0].runnable != runnable {
		t.Error("execute encoló un Runnable distinto del que recibió")
	}
	// execute solo encola: el Runnable no corre en la llamada, aunque la tarea venza en el instante
	// cero. Antes de mover el reloj no se ejecutó ninguna tarea ni se despachó ningún run().
	if m.tareas != 0 {
		t.Fatalf("execute ejecutó %d tareas de inmediato; el Runnable debe esperar al reloj", m.tareas)
	}
	if avisos := strings.Join(m.avisos, " "); strings.Contains(avisos, "no declara run()V") {
		t.Fatalf("execute despachó el run() antes de avanzar el reloj: %s", avisos)
	}
	if err := m.avanza(1); err != nil {
		t.Fatalf("avanzar el reloj falló: %v", err)
	}
	if !m.vence(m.ahora()) {
		t.Fatal("al avanzar el reloj no se ejecutó la tarea encolada")
	}
	if m.tareas != 1 {
		t.Errorf("tras avanzar se ejecutaron %d tareas y se esperaba 1", m.tareas)
	}
	if len(m.cola) != 0 {
		t.Errorf("tras avanzar quedan %d tareas en la cola", len(m.cola))
	}
	if avisos := strings.Join(m.avisos, " "); !strings.Contains(avisos, "no declara run()V") {
		t.Errorf("al vencer no se despachó el run() del Runnable: %s", avisos)
	}
}

func TestContextGetMainExecutorEntregaLaColaLogica(t *testing.T) {
	m := maquinaDeStubs()
	reloj := int64(0)
	m.reloj = &reloj
	m.prog = &programaDalvik{clases: map[string]*claseDalvik{}}
	contexto := objDe("Landroid/content/Context;")

	ejecutorValor, ok, err := m.intentaStub([]string{"Landroid/content/Context;"},
		"getMainExecutor", "()Ljava/util/concurrent/Executor;", nil, contexto)
	if err != nil || !ok {
		t.Fatalf("getMainExecutor: ok=%v err=%v", ok, err)
	}
	ejecutor := esperaObjetoDeStub(t, ejecutorValor, "Ljava/util/concurrent/Executor;")
	runnable := objDe("Ltest/MainActivity$1;")
	v, ok, err := m.intentaStub([]string{"Ljava/util/concurrent/Executor;"},
		"execute", "(Ljava/lang/Runnable;)V", []any{runnable}, ejecutor)
	if err != nil || !ok || v != nil {
		t.Fatalf("Executor.execute: valor=%v ok=%v err=%v", v, ok, err)
	}
	if len(m.cola) != 1 || m.cola[0].runnable != runnable || m.tareas != 0 {
		t.Fatalf("getMainExecutor no difirió el Runnable a la cola lógica: cola=%+v tareas=%d",
			m.cola, m.tareas)
	}
}

func TestJavaPropertiesLoggingAndLifecycleCallbacksHaveExplicitFallbacks(t *testing.T) {
	m := maquinaDeStubs()
	m.prog = &programaDalvik{clases: map[string]*claseDalvik{}}

	porDefecto, ok, err := m.intentaStub([]string{"Ljava/lang/System;"}, "getProperty",
		"(Ljava/lang/String;Ljava/lang/String;)Ljava/lang/String;",
		[]any{cadenaObjeto("app.setting"), cadenaObjeto("fallback")}, nil)
	if err != nil || !ok || textoDe(porDefecto) != "fallback" {
		t.Fatalf("System.getProperty default: valor=%v ok=%v err=%v", porDefecto, ok, err)
	}
	propiedad, ok, err := m.intentaStub([]string{"Ljava/lang/System;"}, "getProperty",
		"(Ljava/lang/String;)Ljava/lang/String;", []any{cadenaObjeto("app.setting")}, nil)
	if err != nil || !ok || propiedad != nil {
		t.Fatalf("System.getProperty sin default: valor=%v ok=%v err=%v", propiedad, ok, err)
	}
	for _, caso := range []struct{ key, want string }{
		{"os.name", "Linux"}, {"file.separator", "/"}, {"path.separator", ":"},
		{"java.vm.name", "Dalvik"},
	} {
		valor, ok, err := m.intentaStub([]string{"Ljava/lang/System;"}, "getProperty",
			"(Ljava/lang/String;)Ljava/lang/String;", []any{cadenaObjeto(caso.key)}, nil)
		if err != nil || !ok || textoDe(valor) != caso.want {
			t.Errorf("System.getProperty(%q) = %v, ok=%v, err=%v; want %q",
				caso.key, valor, ok, err, caso.want)
		}
	}

	for _, c := range []struct {
		texto  string
		quiere int32
	}{{"true", 1}, {"TrUe", 1}, {"true ", 0}, {"false", 0}} {
		v, ok, err := m.intentaStub([]string{"Ljava/lang/Boolean;"}, "parseBoolean",
			"(Ljava/lang/String;)Z", []any{cadenaObjeto(c.texto)}, nil)
		if err != nil || !ok || v != c.quiere {
			t.Errorf("Boolean.parseBoolean(%q) = %v, ok=%v err=%v; quiere %d",
				c.texto, v, ok, err, c.quiere)
		}
	}

	logger, ok, err := m.intentaStub([]string{"Ljava/util/logging/Logger;"}, "getLogger",
		"(Ljava/lang/String;)Ljava/util/logging/Logger;", []any{cadenaObjeto("app")}, nil)
	loggerObjeto, esObjeto := logger.(*objetoDalvik)
	if err != nil || !ok || !esObjeto || textoDe(loggerObjeto.campos["logger.nombre"]) != "app" {
		t.Fatalf("Logger.getLogger: valor=%v ok=%v err=%v", logger, ok, err)
	}

	activity := objDe("Landroid/app/Activity;")
	m.actividad = activity
	callback := objDe("Ltest/Callbacks;")
	_, ok, err = m.intentaStub([]string{"Landroid/app/Activity;"}, "registerActivityLifecycleCallbacks",
		"(Landroid/app/Application$ActivityLifecycleCallbacks;)V", []any{callback}, activity)
	if err != nil || !ok {
		t.Fatalf("Activity.registerActivityLifecycleCallbacks: ok=%v err=%v", ok, err)
	}
	_, ok, err = m.intentaStub([]string{activity.clase}, "postponeEnterTransition", "()V", nil, activity)
	if err != nil || !ok {
		t.Fatalf("Activity.postponeEnterTransition: ok=%v err=%v", ok, err)
	}

	view := objDe("Landroid/view/View;")
	uno, dos := objDe("Ltest/TagUno;"), objDe("Ltest/TagDos;")
	for _, tag := range []struct {
		id    int32
		valor any
	}{{10, uno}, {20, dos}} {
		_, ok, err = m.intentaStub([]string{view.clase}, "setTag", "(ILjava/lang/Object;)V",
			[]any{tag.id, tag.valor}, view)
		if err != nil || !ok {
			t.Fatalf("View.setTag(%d): ok=%v err=%v", tag.id, ok, err)
		}
	}
	for _, tag := range []struct {
		id    int32
		valor any
	}{{10, uno}, {20, dos}} {
		v, ok, err := m.intentaStub([]string{view.clase}, "getTag", "(I)Ljava/lang/Object;",
			[]any{tag.id}, view)
		if err != nil || !ok || v != tag.valor {
			t.Errorf("View.getTag(%d) = %v, ok=%v err=%v", tag.id, v, ok, err)
		}
	}
	packageManager := objDe("Landroid/content/pm/PackageManager;")
	v, ok, err := m.intentaStub([]string{packageManager.clase}, "hasSystemFeature",
		"(Ljava/lang/String;)Z", []any{cadenaObjeto("android.hardware.type.watch")}, packageManager)
	if err != nil || !ok || v != int32(0) {
		t.Fatalf("hasSystemFeature sin perfil: valor=%v ok=%v err=%v", v, ok, err)
	}
	m.prog.caracteristicasSistema = map[string]bool{"android.hardware.type.watch": true}
	v, ok, err = m.intentaStub([]string{packageManager.clase}, "hasSystemFeature",
		"(Ljava/lang/String;)Z", []any{cadenaObjeto("android.hardware.type.watch")}, packageManager)
	if err != nil || !ok || v != int32(1) {
		t.Fatalf("hasSystemFeature con perfil Wear: valor=%v ok=%v err=%v", v, ok, err)
	}

	opciones, argumentos, err := parsePreview([]string{"--caracteristica", "android.hardware.type.watch",
		"--caracteristica", "android.hardware.type.watch", "app.apk"})
	if err != nil || len(argumentos) != 1 || len(opciones.caracteristicas) != 1 ||
		opciones.caracteristicas[0] != "android.hardware.type.watch" {
		t.Fatalf("--caracteristica no fue parseada/deduplicada: opciones=%+v argumentos=%v err=%v",
			opciones, argumentos, err)
	}
	codigos := map[string]bool{}
	for _, d := range m.diagnosticos {
		codigos[d.Codigo] = true
	}
	for _, want := range []string{"propiedad-sistema-sintetica", "java-util-logging-sintetico",
		"callbacks-ciclo-vida-sinteticos", "caracteristicas-dispositivo-del-perfil",
		"transicion-actividad-sintetica"} {
		if !codigos[want] {
			t.Errorf("el fallback no publicó el diagnóstico %q: %+v", want, m.diagnosticos)
		}
	}
}

func TestTransicionJobSupportR8ReconoceSuEstructuraMinificada(t *testing.T) {
	const (
		job     = "Lt7/d1;"
		estado  = "Lt7/n0;"
		exc     = "Lt7/q;"
		objeto  = "Ljava/lang/Object;"
		updater = "Ljava/util/concurrent/atomic/AtomicReferenceFieldUpdater;"
	)
	d := &dexFile{fields: []dexField{
		{owner: job, typeOf: objeto, name: "_state"},
		{owner: job, typeOf: updater, name: "f"},
		{owner: estado, typeOf: "Z", name: "f"},
		{owner: exc, typeOf: "I", name: "_handled"},
		{owner: exc, typeOf: "Ljava/lang/Throwable;", name: "a"},
		{owner: exc, typeOf: "Ljava/util/concurrent/atomic/AtomicIntegerFieldUpdater;", name: "b"},
	}}
	proto := "(Ljava/lang/Object;Ljava/lang/Object;)Ljava/lang/Object;"
	p := &programaDalvik{
		dex: d, dexes: []*dexFile{d},
		clases: map[string]*claseDalvik{
			job: {metodos: map[string]*metodoDalvik{"g0" + proto: {proto: proto}}},
			estado: {
				interfaces: []string{"Lt7/v0;"},
				metodos:    map[string]*metodoDalvik{"b()Z": {proto: "()Z"}},
			},
			exc: {metodos: map[string]*metodoDalvik{}},
		},
	}
	ref := dexMethod{owner: job, name: "g0", proto: dexProto{
		returnType: objeto, params: []string{objeto, objeto},
	}}
	if !esTransicionDeCompletadoJob(p, ref) {
		t.Fatal("la firma R8 de JobSupport no se reconoció por _state y el updater atómico")
	}
	if got := campoEstadoJob(p, job); got != job+"._state" {
		t.Fatalf("el campo de estado minificado es %q", got)
	}
	empty := &objetoDalvik{clase: estado, campos: map[string]any{estado + ".f": int32(1)}}
	if !esEstadoVacioActivoJob(p, empty) {
		t.Fatal("el Empty activo minificado no se reconoció")
	}
	if esEstadoVacioActivoJob(p, &objetoDalvik{clase: estado, campos: map[string]any{estado + ".f": int32(0)}}) {
		t.Fatal("un Empty inactivo se confundió con el Empty activo")
	}
	propuesta := &objetoDalvik{clase: exc, campos: map[string]any{
		exc + "._handled": int32(0), exc + ".a": &objetoDalvik{clase: "Ljava/lang/Throwable;"},
	}}
	if !esPropuestaExcepcionalJob(p, propuesta) {
		t.Fatal("CompletedExceptionally minificado no se reconoció por su causa y flag")
	}
	delete(propuesta.campos, exc+".a")
	if esPropuestaExcepcionalJob(p, propuesta) {
		t.Fatal("una propuesta sin causa Throwable se confundió con CompletedExceptionally")
	}
}

// TestLaListaDePaquetesSembrados: la ROM por defecto entrega las seis apps del oráculo del cell,
// no una lista vacía, y su `iterator()` recorre las seis sin receptor nulo. Es la fuente con la que
// ApkShare llena su adaptador desde el `for (PackageInfo info : pm.getInstalledPackages(...))`.
func TestLaListaDePaquetesSembrados(t *testing.T) {
	m := maquinaDeStubs()
	pm := objDe("Landroid/content/pm/PackageManager;")
	lista, ok, err := m.intentaStub([]string{"Landroid/content/pm/PackageManager;"},
		"getInstalledPackages", "(I)Ljava/util/List;", []any{int32(0)}, pm)
	if err != nil || !ok || lista == nil {
		t.Fatalf("getInstalledPackages: v=%v ok=%v err=%v", lista, ok, err)
	}
	arreglo, esLista := lista.(*objetoDalvik)
	if !esLista || len(arreglo.lista) != len(appsSembradas) {
		t.Fatalf("la lista trae %v y se esperaban %d paquetes sembrados", lista, len(appsSembradas))
	}
	it, ok, err := m.intentaStub([]string{"Ljava/util/List;"}, "iterator", "()Ljava/util/Iterator;",
		nil, lista)
	if err != nil || !ok || it == nil {
		t.Fatalf("iterator: v=%v ok=%v err=%v", it, ok, err)
	}
	cuenta := 0
	for {
		v, ok, err := m.intentaStub([]string{"Ljava/util/Iterator;"}, "hasNext", "()Z", nil, it)
		if err != nil || !ok {
			t.Fatalf("hasNext: ok=%v err=%v", ok, err)
		}
		if v != int32(1) {
			break
		}
		siguiente, ok, err := m.intentaStub([]string{"Ljava/util/Iterator;"}, "next",
			"()Ljava/lang/Object;", nil, it)
		if err != nil || !ok || siguiente == nil {
			t.Fatalf("next: v=%v ok=%v err=%v", siguiente, ok, err)
		}
		cuenta++
	}
	if cuenta != len(appsSembradas) {
		t.Errorf("el iterador entregó %d paquetes y se esperaban %d", cuenta, len(appsSembradas))
	}
}

// TestFalsificacionConLosStubsApagados reproduce el fallo original: sin los stubs,
// `newSingleThreadExecutor` no se resuelve y el intérprete entrega el cero (nil); la llamada
// siguiente a `execute` sobre ese cero no casa con ningún stub y es el «se llamó a
// java.util.concurrent.ExecutorService.execute sobre un objeto nulo» del registro de la APK.
func TestFalsificacionConLosStubsApagados(t *testing.T) {
	stubsFrameworkActivos = false
	defer func() { stubsFrameworkActivos = true }()

	m := maquinaDeStubs()
	v, ok, err := m.intentaStub([]string{"Ljava/util/concurrent/Executors;"},
		"newSingleThreadExecutor", "()Ljava/util/concurrent/ExecutorService;", nil, nil)
	if err != nil || ok {
		t.Fatalf("con los stubs apagados newSingleThreadExecutor se resolvió: v=%v ok=%v err=%v",
			v, ok, err)
	}
	ejecutor := valorCero("Ljava/util/concurrent/ExecutorService;")
	if ejecutor != nil {
		t.Fatalf("el cero del tipo de retorno es %v y se esperaba el receptor nulo", ejecutor)
	}
	v, ok, err = m.intentaStub([]string{"Ljava/util/concurrent/ExecutorService;"},
		"execute", "(Ljava/lang/Runnable;)V", []any{objDe("Ljava/lang/Runnable;")}, ejecutor)
	if err != nil || ok {
		t.Fatalf("execute sobre el cero se resolvió: v=%v ok=%v err=%v", v, ok, err)
	}
}

// esperaObjetoDeStub comprueba el tipo del objeto que devuelve un stub y lo devuelve para poder
// mirar su estado después.
func esperaObjetoDeStub(t *testing.T, v any, clase string) *objetoDalvik {
	t.Helper()
	o, ok := v.(*objetoDalvik)
	if !ok || o == nil {
		t.Fatalf("se esperaba un objeto %s y llegó %T (%v)", clase, v, v)
	}
	if o.clase != clase {
		t.Errorf("el objeto es %s y se esperaba %s", o.clase, clase)
	}
	return o
}

func esperaArregloDeStub(t *testing.T, v any, tipo string) *arregloDalvik {
	t.Helper()
	a, ok := v.(*arregloDalvik)
	if !ok || a == nil {
		t.Fatalf("se esperaba un arreglo %s y llegó %T (%v)", tipo, v, v)
	}
	if a.tipo != tipo {
		t.Errorf("el arreglo es %s y se esperaba %s", a.tipo, tipo)
	}
	return a
}

// esperaCadenaDeStub comprueba que el stub devolvió una cadena no nula con el texto esperado.
func esperaCadenaDeStub(t *testing.T, v any, esperado string) {
	t.Helper()
	s, ok := cadenaDe(v)
	if !ok {
		t.Fatalf("se esperaba una cadena y llegó %T (%v)", v, v)
	}
	if s != esperado {
		t.Errorf("la cadena es %q y se esperaba %q", s, esperado)
	}
}

// TestLosStubsDelCuartoApk falsifica uno a uno los doce métodos de la línea base §366, más los que
// el flujo real pidió después de que `ejecucion.error` desapareciera. Cada caso comprueba su
// semántica: los objetos son no nulos, las cadenas llevan el valor plausible y los setters guardan
// estado en su vista o en su diálogo sin tocar el layout de la pantalla.
func TestLosStubsDelCuartoApk(t *testing.T) {
	m := maquinaDeStubs()
	m.tabla = &tablaRecursos{nombrePaquete: "com.martinmimigames.simplefileexplorer"}
	actividad := objDe("Lcom/martinmimigames/simplefileexplorer/MainActivity;")
	m.actividad = actividad
	m.layoutID = 0x7f050000

	intencion := objDe("Landroid/content/Intent;")
	parametros := objDe("Landroid/widget/RelativeLayout$LayoutParams;")
	dialogo := objDe("Landroid/app/Dialog;")
	vista := objDe("Landroid/view/View;")
	vista.id = 0x7f030005
	contenedor := objDe("Landroid/widget/LinearLayout;")
	recursos := objDe("Landroid/content/res/Resources;")
	fichero := objDe("Ljava/io/File;")
	fichero.campos["file.ruta"] = "/sdcard/Download"

	casos := []struct {
		nombre     string
		candidatos []string
		proto      string
		vals       []any
		receptor   any
		comprueba  func(t *testing.T, v any)
	}{
		{"newCachedThreadPool", []string{"Ljava/util/concurrent/Executors;"},
			"()Ljava/util/concurrent/ExecutorService;", nil, nil,
			func(t *testing.T, v any) {
				esperaObjetoDeStub(t, v, "Ljava/util/concurrent/ExecutorService;")
			}},
		{"getClass", []string{"Ljava/lang/Object;"}, "()Ljava/lang/Class;", nil,
			cadenaObjeto("android.intent.action.MAIN"),
			func(t *testing.T, v any) {
				o := esperaObjetoDeStub(t, v, "Ljava/lang/Class;")
				if tipo := o.campos["Ljava/lang/Class;.$tipo"]; tipo != "Ljava/lang/String;" {
					t.Errorf("el Class lleva %v y se esperaba Ljava/lang/String;", tipo)
				}
			}},
		{"getPackageName", []string{"Lcom/martinmimigames/simplefileexplorer/MainActivity;"},
			"()Ljava/lang/String;", nil, actividad,
			func(t *testing.T, v any) {
				esperaCadenaDeStub(t, v, "com.martinmimigames.simplefileexplorer")
			}},
		{"setTheme", []string{"Landroid/content/Context;"}, "(I)V", []any{int32(1)}, actividad,
			func(t *testing.T, v any) {
				if v != nil {
					t.Errorf("setTheme devolvió %v y es void", v)
				}
			}},
		{"setCancelable", []string{"Landroid/app/Dialog;"}, "(Z)V", []any{int32(0)}, dialogo,
			func(t *testing.T, v any) {
				if v != nil {
					t.Errorf("setCancelable devolvió %v y es void", v)
				}
			}},
		{"setTitle", []string{"Landroid/app/Dialog;"}, "(Ljava/lang/CharSequence;)V",
			[]any{cadenaObjeto("Titulo")}, dialogo,
			func(t *testing.T, v any) {
				if v != nil {
					t.Errorf("setTitle devolvió %v y es void", v)
				}
				if titulo := dialogo.campos[campoDialogoTitulo]; titulo != "Titulo" {
					t.Errorf("el título guardado es %v", titulo)
				}
			}},
		{"setLayoutParams", []string{"Landroid/view/View;"},
			"(Landroid/view/ViewGroup$LayoutParams;)V", []any{parametros}, vista,
			func(t *testing.T, v any) {
				if v != nil || vista.campos["vista.layoutParams"] != parametros {
					t.Errorf("setLayoutParams: v=%v campos=%v", v, vista.campos)
				}
			}},
		{"setId", []string{"Landroid/view/View;"}, "(I)V", []any{int32(0x7f030006)}, vista,
			func(t *testing.T, v any) {
				if v != nil || vista.id != 0x7f030006 {
					t.Errorf("setId: v=%v id=%#08x", v, vista.id)
				}
			}},
		{"addView", []string{"Landroid/view/ViewGroup;"}, "(Landroid/view/View;)V",
			[]any{vista}, contenedor,
			func(t *testing.T, v any) {
				if v != nil || contenedor.vistas[vista.id] != vista {
					t.Errorf("addView: v=%v hijos=%v", v, contenedor.vistas)
				}
			}},
		{"addRule", []string{"Landroid/widget/RelativeLayout$LayoutParams;"}, "(II)V",
			[]any{int32(3), int32(0x7f030005)}, parametros,
			func(t *testing.T, v any) {
				reglas, _ := parametros.campos["layoutParams.reglas"].([]string)
				if v != nil || len(reglas) != 1 {
					t.Errorf("addRule: v=%v reglas=%v", v, reglas)
				}
			}},
		{"setContentView", []string{"Landroid/app/Dialog;"}, "(Landroid/view/View;)V",
			[]any{vista}, dialogo,
			func(t *testing.T, v any) {
				if v != nil || dialogo.campos["dialogo.vista"] != vista {
					t.Errorf("setContentView del Dialog: v=%v campos=%v", v, dialogo.campos)
				}
				if m.layoutID != 0x7f050000 {
					t.Errorf("setContentView del Dialog cambió el layout a %#08x", m.layoutID)
				}
			}},
		{"getAction", []string{"Landroid/content/Intent;"}, "()Ljava/lang/String;", nil,
			intencion,
			func(t *testing.T, v any) {
				esperaCadenaDeStub(t, v, "android.intent.action.MAIN")
			}},
		// los que el cuarto APK pidió después de seguir por su camino real
		{"getSystem", []string{"Landroid/content/res/Resources;"},
			"()Landroid/content/res/Resources;", nil, nil,
			func(t *testing.T, v any) {
				esperaObjetoDeStub(t, v, "Landroid/content/res/Resources;")
			}},
		{"getDisplayMetrics", []string{"Landroid/content/res/Resources;"},
			"()Landroid/util/DisplayMetrics;", nil, recursos,
			func(t *testing.T, v any) {
				o := esperaObjetoDeStub(t, v, "Landroid/util/DisplayMetrics;")
				if ancho := o.campos["Landroid/util/DisplayMetrics;.widthPixels"]; ancho != int32(360) {
					t.Errorf("el ancho es %v y se esperaba 360", ancho)
				}
			}},
		{"getAbsoluteFile", []string{"Ljava/io/File;"}, "()Ljava/io/File;", nil, fichero,
			func(t *testing.T, v any) {
				o := esperaObjetoDeStub(t, v, "Ljava/io/File;")
				if o.campos["file.ruta"] != "/sdcard/Download" {
					t.Errorf("getAbsoluteFile perdió la ruta: %v", o.campos)
				}
			}},
		{"getPath", []string{"Ljava/io/File;"}, "()Ljava/lang/String;", nil, fichero,
			func(t *testing.T, v any) {
				esperaCadenaDeStub(t, v, "/sdcard/Download")
			}},
	}
	for _, c := range casos {
		v, ok, err := m.intentaStub(c.candidatos, c.nombre, c.proto, c.vals, c.receptor)
		if err != nil || !ok {
			t.Errorf("%s: v=%v ok=%v err=%v", c.nombre, v, ok, err)
			continue
		}
		c.comprueba(t, v)
	}

	// un Intent construido con `new Intent(String)` conserva su acción, en vez de recibir siempre
	// la acción genérica de la actividad lanzadora
	intencion.campos["intent.accion"] = "android.intent.action.VIEW"
	v, ok, err := m.intentaStub([]string{"Landroid/content/Intent;"}, "getAction",
		"()Ljava/lang/String;", nil, intencion)
	if err != nil || !ok {
		t.Fatalf("getAction con acción explícita: v=%v ok=%v err=%v", v, ok, err)
	}
	esperaCadenaDeStub(t, v, "android.intent.action.VIEW")

	if avisos := strings.Join(m.avisos, "\n"); strings.Contains(avisos, "no está en el dex ni en los stubs") {
		t.Errorf("algún stub del cuarto APK cayó en el aviso de familia: %s", avisos)
	}
}

// TestElGuardiánDeNuloSigueCortandoAntesDelStub comprueba que el stub de getClass NO relaja el
// guardián de `invoca`: con receptor nulo el error sigue siendo el de siempre.
func TestElGuardiánDeNuloSigueCortandoAntesDelStub(t *testing.T) {
	m := maquinaDeStubs()
	m.prog = &programaDalvik{clases: map[string]*claseDalvik{}}
	d := &dexFile{methods: []dexMethod{{
		owner: "Ljava/lang/Object;", name: "getClass",
		proto: dexProto{returnType: "Ljava/lang/Class;"},
	}}}
	_, err := m.invoca(0x6e, d, 0, []int{0}, []any{nil}, "")
	if err == nil {
		t.Fatal("getClass con receptor nulo no devolvió error")
	}
	if !strings.Contains(err.Error(), "se llamó a java.lang.Object.getClass sobre un objeto nulo") {
		t.Errorf("el error fue %q y se esperaba el del guardián de receptor nulo", err)
	}
}

// TestLaCadenaRealGetIntentGetActionGetClass recorre los tres invoke del dex del cuarto APK
// (dexdump 005694..0056a4): el nulo lo producía `getAction()`, no `getClass()`. Los tres pasos
// tienen que terminar sin error y sin avisos de la familia.
func TestLaCadenaRealGetIntentGetActionGetClass(t *testing.T) {
	m := maquinaDeStubs()
	m.prog = &programaDalvik{clases: map[string]*claseDalvik{}}
	actividad := objDe("Lcom/martinmimigames/simplefileexplorer/MainActivity;")
	m.actividad = actividad
	d := &dexFile{methods: []dexMethod{
		{owner: "Landroid/app/Activity;", name: "getIntent",
			proto: dexProto{returnType: "Landroid/content/Intent;"}},
		{owner: "Landroid/content/Intent;", name: "getAction",
			proto: dexProto{returnType: "Ljava/lang/String;"}},
		{owner: "Ljava/lang/Object;", name: "getClass",
			proto: dexProto{returnType: "Ljava/lang/Class;"}},
	}}

	intencion, err := m.invoca(0x6e, d, 0, []int{0}, []any{actividad}, "")
	if err != nil {
		t.Fatalf("getIntent falló: %v", err)
	}
	accion, err := m.invoca(0x6e, d, 1, []int{0}, []any{intencion}, "")
	if err != nil {
		t.Fatalf("getAction falló: %v", err)
	}
	esperaCadenaDeStub(t, accion, "android.intent.action.MAIN")
	clase, err := m.invoca(0x6e, d, 2, []int{0}, []any{accion}, "")
	if err != nil {
		t.Fatalf("getClass falló: %v", err)
	}
	esperaObjetoDeStub(t, clase, "Ljava/lang/Class;")
	if avisos := strings.Join(m.avisos, "\n"); strings.Contains(avisos, "no está en el dex ni en los stubs") {
		t.Errorf("la cadena real dejó avisos de familia: %s", avisos)
	}
}

// TestLaEvidenciaDelCuartoApk lee el JSON medido con el binario post-D y exige las dos condiciones
// que el criterio falsable no puede ver con solo mirar `m.layoutID`: el layout y los nodos siguen
// siendo los de la línea base §366, y la familia «llamada que no se sabe resolver» está a cero con
// `ejecucion.error` ausente. El centinela `sin-layout-xml:` de Fase C se excluye del recuento.
func TestLaEvidenciaDelCuartoApk(t *testing.T) {
	casa, err := os.UserHomeDir()
	if err != nil {
		t.Fatalf("no se pudo resolver el directorio de casa: %v", err)
	}
	ruta := filepath.Join(casa, ".cache", "apkc-web", "fase-d-evidencia", "preview-post.json")
	datos, err := os.ReadFile(ruta)
	if err != nil {
		if os.IsNotExist(err) {
			t.Skipf("falta el artefacto externo de evidencia %s", ruta)
		}
		t.Fatalf("no se pudo leer %s: %v", ruta, err)
	}
	var modelo struct {
		Layout    string `json:"layout"`
		Nodos     int    `json:"nodos"`
		Ejecucion struct {
			Avisos []string `json:"avisos"`
			Error  string   `json:"error"`
		} `json:"ejecucion"`
	}
	if err := json.Unmarshal(datos, &modelo); err != nil {
		t.Fatalf("%s no es JSON válido: %v", ruta, err)
	}
	if modelo.Layout != "res/R5.xml" {
		t.Errorf("el layout es %q y se esperaba res/R5.xml", modelo.Layout)
	}
	if modelo.Nodos != 30 {
		t.Errorf("los nodos son %d y se esperaban 30", modelo.Nodos)
	}
	familia := 0
	for _, aviso := range modelo.Ejecucion.Avisos {
		if strings.Contains(aviso, "no está en el dex ni en los stubs") &&
			!strings.Contains(aviso, "sin-layout-xml:") {
			familia++
		}
	}
	if familia != 0 {
		t.Errorf("queda %d aviso(s) de la familia: %v", familia, modelo.Ejecucion.Avisos)
	}
	if modelo.Ejecucion.Error != "" {
		t.Errorf("ejecucion.error no está ausente: %q", modelo.Ejecucion.Error)
	}
}

// --- familia 5: red registrada, sin una sola petición ----------------------------------------

// transportProhibido es la falsación de red: si algo en el intérprete intentara una petición con el
// cliente por omisión de Go, el bandera se enciende y la petición falla antes de salir del proceso.
type transportProhibido struct {
	usado *bool
}

func (tr transportProhibido) RoundTrip(*http.Request) (*http.Response, error) {
	*tr.usado = true
	return nil, errors.New("la vista previa no debe abrir peticiones de red")
}

// casoRedSinPeticion describe una llamada de la familia 5 y lo que debe devolver sin tocar red.
type casoRedSinPeticion struct {
	nombre     string
	candidatos []string
	proto      string
	vals       []any
	receptor   any
	comprueba  func(t *testing.T, v any)
}

// casosRedSinPeticion son los nueve métodos encargados: cinco de HttpURLConnection y cuatro de
// okhttp3. Comprueban el valor vacío y no nulo que la app necesita para seguir sin datos inventados.
func casosRedSinPeticion() []casoRedSinPeticion {
	conexion := objDe("Ljava/net/HttpURLConnection;")
	cliente := objDe("Lokhttp3/OkHttpClient;")
	llamada := objDe("Lokhttp3/Call;")
	respuesta := objDe("Lokhttp3/Response;")
	cuerpo := objDe("Lokhttp3/ResponseBody;")
	esperaNulo := func(t *testing.T, v any) {
		t.Helper()
		if v != nil {
			t.Errorf("el método devolvió %v y es void", v)
		}
	}
	return []casoRedSinPeticion{
		{"connect", []string{"Ljava/net/HttpURLConnection;"}, "()V", nil, conexion, esperaNulo},
		{"getResponseCode", []string{"Ljava/net/HttpURLConnection;"}, "()I", nil, conexion,
			func(t *testing.T, v any) {
				if v != int32(0) {
					t.Errorf("getResponseCode devolvió %v sin respuesta; se esperaba 0", v)
				}
			}},
		{"getHeaderField", []string{"Ljava/net/URLConnection;"},
			"(Ljava/lang/String;)Ljava/lang/String;", []any{cadenaObjeto("Content-Type")}, conexion,
			func(t *testing.T, v any) {
				esperaCadenaDeStub(t, v, "")
			}},
		{"getInputStream", []string{"Ljava/net/HttpURLConnection;"},
			"()Ljava/io/InputStream;", nil, conexion,
			func(t *testing.T, v any) {
				o := esperaObjetoDeStub(t, v, "Ljava/io/ByteArrayInputStream;")
				if cuerpo := o.campos["red.cuerpo"]; cuerpo != "" {
					t.Errorf("el cuerpo de la respuesta es %v y se esperaba vacío", cuerpo)
				}
				if o.lista == nil || len(o.lista) != 0 {
					t.Errorf("el cuerpo trae bytes %v y se esperaba vacío", o.lista)
				}
			}},
		{"disconnect", []string{"Ljava/net/URLConnection;"}, "()V", nil, conexion, esperaNulo},
		{"newCall", []string{"Lokhttp3/OkHttpClient;"},
			"(Lokhttp3/Request;)Lokhttp3/Call;", []any{objDe("Lokhttp3/Request;")}, cliente,
			func(t *testing.T, v any) {
				esperaObjetoDeStub(t, v, "Lokhttp3/Call;")
			}},
		{"execute", []string{"Lokhttp3/Call;"}, "()Lokhttp3/Response;", nil, llamada,
			func(t *testing.T, v any) {
				esperaObjetoDeStub(t, v, "Lokhttp3/Response;")
			}},
		{"body", []string{"Lokhttp3/Response;"}, "()Lokhttp3/ResponseBody;", nil, respuesta,
			func(t *testing.T, v any) {
				esperaObjetoDeStub(t, v, "Lokhttp3/ResponseBody;")
			}},
		{"string", []string{"Lokhttp3/ResponseBody;"}, "()Ljava/lang/String;", nil, cuerpo,
			func(t *testing.T, v any) {
				esperaCadenaDeStub(t, v, "")
			}},
	}
}

// TestRedSinPeticionDevuelveRespuestaVaciaYRegistraAviso falsifica el contrato de la familia 5: los
// nueve métodos se resuelven, su valor es vacío y determinista y cada uno deja su aviso
// `red-sin-peticion: <metodo>`. Ninguno cae en el aviso genérico de «no está en el dex ni en los
// stubs», que es el que delataba antes una llamada sin modelo.
func TestRedSinPeticionDevuelveRespuestaVaciaYRegistraAviso(t *testing.T) {
	m := maquinaDeStubs()
	for _, c := range casosRedSinPeticion() {
		v, ok, err := m.intentaStub(c.candidatos, c.nombre, c.proto, c.vals, c.receptor)
		if err != nil || !ok {
			t.Errorf("%s: v=%v ok=%v err=%v", c.nombre, v, ok, err)
			continue
		}
		c.comprueba(t, v)
		if aviso := "red-sin-peticion: " + c.nombre; !contieneTexto(m.avisos, aviso) {
			t.Errorf("%s no registró %q; avisos=%v", c.nombre, aviso, m.avisos)
		}
	}
	for _, aviso := range m.avisos {
		if strings.Contains(aviso, "no está en el dex ni en los stubs") {
			t.Errorf("alguna llamada de red cayó en el aviso genérico: %s", aviso)
		}
	}
}

// TestRedSinPeticionNoAbreTransporte inyecta un transporte de Go que falla y enciende un bandera si
// se usa, y lo deja instalado mientras corren los nueve stubs. Si el intérprete intentase una sola
// petición con el cliente por omisión, la bandera lo diría; no es una suposición sobre el código.
func TestRedSinPeticionNoAbreTransporte(t *testing.T) {
	usado := false
	anterior := http.DefaultTransport
	http.DefaultTransport = transportProhibido{usado: &usado}
	defer func() { http.DefaultTransport = anterior }()

	m := maquinaDeStubs()
	for _, c := range casosRedSinPeticion() {
		if _, ok, err := m.intentaStub(c.candidatos, c.nombre, c.proto, c.vals, c.receptor); err != nil || !ok {
			t.Fatalf("%s: ok=%v err=%v", c.nombre, ok, err)
		}
	}
	if usado {
		t.Fatal("se intentó una petición de red: el transporte prohibido fue invocado")
	}
	if len(m.avisos) == 0 {
		t.Fatal("las llamadas de red no dejaron ningún aviso registrado")
	}
}

// TestRedSinPeticionSinImportesDeRed cierra la otra vía: el intérprete no importa paquetes de red ni
// el puente de JavaScript, así que no hay socket, cliente HTTP ni llamada al navegador escondida en
// este fichero. Se analiza la copia materializada en apkc/, que es la que compila el binario.
func TestRedSinPeticionSinImportesDeRed(t *testing.T) {
	f, err := parser.ParseFile(token.NewFileSet(), "previewinterprete.go", nil, parser.ImportsOnly)
	if err != nil {
		t.Fatalf("no se pudo analizar previewinterprete.go: %v", err)
	}
	prohibidos := map[string]bool{"net": true, "net/http": true, "syscall/js": true}
	for _, imp := range f.Imports {
		ruta := strings.Trim(imp.Path.Value, "\"")
		if prohibidos[ruta] {
			t.Errorf("previewinterprete.go importa %s: la familia 5 no debe tener red", ruta)
		}
	}
}

// TestLifecycleDelCompanionAlObservador recorre los tres stubs que destaparon las dos APK reales:
// el Companion crea un controlador no nulo, Lifecycling elige el constructor por reflexión y el
// nombre canónico de un Class sin descriptor cae a su propia clase. Antes, el cero del primero
// llegaba como observador nulo a `LifecycleRegistry.addObserver` y reventaba en el `getClass()`
// de `Lifecycling.getObserverConstructorType`.
func TestLifecycleDelCompanionAlObservador(t *testing.T) {
	m := maquinaDeStubs()
	m.actividad = objDe("Lorg/schabi/newpipe/MainActivity;")
	m.metodoActual = "org.schabi.newpipe.MainActivity.onCreate()V"
	owner := objDe("Lorg/schabi/newpipe/MainActivity;")
	companion := objDe("Landroidx/savedstate/SavedStateRegistryController$Companion;")

	controlador, ok, err := m.intentaStub(
		[]string{"Landroidx/savedstate/SavedStateRegistryController$Companion;"},
		"create",
		"(Landroidx/savedstate/SavedStateRegistryOwner;)Landroidx/savedstate/SavedStateRegistryController;",
		[]any{owner}, companion)
	if err != nil || !ok {
		t.Fatalf("create del Companion: ok=%v err=%v", ok, err)
	}
	c := esperaObjetoDeStub(t, controlador,
		"Landroidx/savedstate/SavedStateRegistryController;")
	if c.campos["savedstate.owner"] != owner {
		t.Error("el controlador no guardó el owner que recibió en create")
	}
	// Kotlin emite el `create` del Companion como estático: sin receptor también tiene que casa.
	estatico, ok, err := m.intentaStub(
		[]string{"Landroidx/savedstate/SavedStateRegistryController$Companion;"},
		"create",
		"(Landroidx/savedstate/SavedStateRegistryOwner;)Landroidx/savedstate/SavedStateRegistryController;",
		[]any{owner}, nil)
	if err != nil || !ok {
		t.Fatalf("create estático del Companion: ok=%v err=%v", ok, err)
	}
	esperaObjetoDeStub(t, estatico, "Landroidx/savedstate/SavedStateRegistryController;")

	tipo, ok, err := m.intentaStub([]string{"Landroidx/lifecycle/Lifecycling;"},
		"getObserverConstructorType", "(Ljava/lang/Object;)I", []any{owner}, nil)
	if err != nil || !ok {
		t.Fatalf("getObserverConstructorType: ok=%v err=%v", ok, err)
	}
	if tipo != int32(1) {
		t.Errorf("getObserverConstructorType devolvió %v y se esperaba 1 (reflexión)", tipo)
	}
	if len(m.diagnosticos) != 2 {
		t.Fatalf("create y getObserverConstructorType publicaron %d diagnósticos: %+v", len(m.diagnosticos), m.diagnosticos)
	}
	for _, esperado := range []struct {
		origen string
		codigo string
	}{
		{"androidx.savedstate.SavedStateRegistryController$Companion.create(Landroidx/savedstate/SavedStateRegistryOwner;)Landroidx/savedstate/SavedStateRegistryController;", "savedstate-controlador-sintetico"},
		{"androidx.lifecycle.Lifecycling.getObserverConstructorType(Ljava/lang/Object;)I", "lifecycle-observer-reflexion"},
	} {
		encontrado := false
		for _, d := range m.diagnosticos {
			if d.Categoria == "api-aproximada" && d.Codigo == esperado.codigo &&
				d.Origen == esperado.origen && d.Actividad == "org.schabi.newpipe.MainActivity" &&
				d.Metodo == m.metodoActual && contieneTexto(m.avisos, d.Mensaje) {
				encontrado = true
			}
		}
		if !encontrado {
			t.Errorf("falta diagnóstico %s/%s con caller: %+v", esperado.codigo, esperado.origen, m.diagnosticos)
		}
	}

	// un Class sin el campo `$tipo` no debe dejar una cadena vacía: eso era lo que hacía caer el
	// `HashMap.get` siguiente en NewPipe.
	clase := objDe("Ljava/lang/Class;")
	nombre, ok, err := m.intentaStub([]string{"Ljava/lang/Class;"}, "getCanonicalName",
		"()Ljava/lang/String;", nil, clase)
	if err != nil || !ok {
		t.Fatalf("getCanonicalName: ok=%v err=%v", ok, err)
	}
	esperaCadenaDeStub(t, nombre, "java.lang.Class")

	if avisos := strings.Join(m.avisos, "\n"); strings.Contains(avisos, "no está en el dex ni en los stubs") {
		t.Errorf("la cadena de lifecycle cayó en el aviso de stub ausente: %s", avisos)
	}
}

// maquinaConTiposDeForName arma una máquina con la tabla de tipos que trae Libre Memory Game:
// `GodotApp` y `GeneratedAdapter` están escritos en el dex, y el adaptador `_LifecycleAdapter`
// que Lifecycling busca por nombre no está. Es lo que distingue un Class legítimo de un nombre
// que el APK no contiene.
func maquinaConTiposDeForName() *maquinaDalvik {
	d := &dexFile{types: []string{
		"",
		"Lcom/godot/game/GodotApp;",
		"Landroidx/lifecycle/GeneratedAdapter;",
		"Ljava/lang/String;",
		"Lcom/example/ReferencedButAbsent;",
	}}
	return nuevaMaquina(&programaDalvik{dex: d, clases: map[string]*claseDalvik{
		"Lcom/godot/game/GodotApp;":             {nombre: "Lcom/godot/game/GodotApp;"},
		"Landroidx/lifecycle/GeneratedAdapter;": {nombre: "Landroidx/lifecycle/GeneratedAdapter;"},
	}}, nil)
}

// TestForNameConNombreDelDexDevuelveUnaClaseNoNula cierra la mitad fail-open: los nombres que sí
// están en la tabla de tipos se resuelven al Class sintético que ya usa `getClass`, con su
// descriptor, sin aviso de excepción y sin devolver nunca el cero.
func TestForNameConNombreDelDexDevuelveUnaClaseNoNula(t *testing.T) {
	m := maquinaConTiposDeForName()
	for _, nombre := range []string{"com.godot.game.GodotApp", "androidx.lifecycle.GeneratedAdapter"} {
		t.Run(nombre, func(t *testing.T) {
			m.avisos = nil
			m.vistos = map[string]bool{}
			v, ok, err := m.intentaStub([]string{"Ljava/lang/Class;"}, "forName",
				"(Ljava/lang/String;)Ljava/lang/Class;", []any{nombre}, nil)
			if err != nil || !ok {
				t.Fatalf("forName(%s): ok=%v err=%v", nombre, ok, err)
			}
			clase := esperaObjetoDeStub(t, v, "Ljava/lang/Class;")
			esperado := "L" + strings.ReplaceAll(nombre, ".", "/") + ";"
			if got := claseDeLiteral(clase); got != esperado {
				t.Errorf("forName(%s) guardó el descriptor %q y tenía que guardar %q", nombre, got, esperado)
			}
			if avisos := strings.Join(m.avisos, "\n"); strings.Contains(avisos, "ClassNotFoundException") {
				t.Errorf("forName(%s) lanzó una excepción para un nombre que sí está: %s", nombre, avisos)
			}
		})
	}
}

// TestForNameConNombreAusenteLanzaClassNotFoundException cierra la mitad fail-closed: un nombre
// que no está en el dex —en especial el `*_LifecycleAdapter` que buscaba Lifecycling— no se
// fabrica. Se lanza la excepción que el propio dex catcha y se registra el aviso, en vez de
// devolver el nulo que acababa en el cast a `Class<out GeneratedAdapter>`.
func TestForNameConNombreAusenteLanzaClassNotFoundException(t *testing.T) {
	m := maquinaConTiposDeForName()
	ausentes := []string{
		"com.godot.game.GodotApp_LifecycleAdapter",
		"androidx.lifecycle.GeneratedAdapter_LifecycleAdapter",
		"no.esta.EnElDex",
		"com.example.ReferencedButAbsent",
		"",
	}
	for _, nombre := range ausentes {
		t.Run(nombre, func(t *testing.T) {
			m.avisos = nil
			m.vistos = map[string]bool{}
			v, ok, err := m.intentaStub([]string{"Ljava/lang/Class;"}, "forName",
				"(Ljava/lang/String;)Ljava/lang/Class;", []any{nombre}, nil)
			if !ok {
				t.Fatalf("forName(%q) tiene que resolverse dentro del stub", nombre)
			}
			if v != nil {
				t.Errorf("forName(%q) devolvió %v junto a la excepción", nombre, v)
			}
			ex := excepcionDe(err)
			if ex == nil || ex.tipo != "Ljava/lang/ClassNotFoundException;" {
				t.Fatalf("forName(%q) dio %v y tenía que lanzar ClassNotFoundException", nombre, err)
			}
			if !m.tipoAcepta("Ljava/lang/ClassNotFoundException;", ex.tipo) {
				t.Errorf("el catch del dex no aceptaría la excepción de forName(%q)", nombre)
			}
			if len(m.avisos) != 1 || !strings.Contains(m.avisos[0], "ClassNotFoundException") {
				t.Errorf("el aviso de forName(%q) es %v y tenía que registrar la excepción", nombre, m.avisos)
			}
		})
	}
}

func TestClassLoaderLoadClassSoloResuelveTiposDelDex(t *testing.T) {
	m := maquinaConTiposDeForName()
	loader := m.classLoaderSintetico()
	for _, tc := range []struct {
		proto string
		args  []any
	}{
		{"(Ljava/lang/String;)Ljava/lang/Class;", []any{"androidx.lifecycle.GeneratedAdapter"}},
		{"(Ljava/lang/String;Z)Ljava/lang/Class;", []any{"com.godot.game.GodotApp", int32(1)}},
	} {
		v, ok, err := m.intentaStub([]string{"Ljava/lang/ClassLoader;"}, "loadClass", tc.proto, tc.args, loader)
		if err != nil || !ok {
			t.Fatalf("loadClass%s: ok=%v err=%v", tc.proto, ok, err)
		}
		if _, ok := v.(*objetoDalvik); !ok || claseDeLiteral(v) == "" {
			t.Fatalf("loadClass%s devolvió %T %#v, se esperaba un Class del DEX", tc.proto, v, v)
		}
	}
	v, ok, err := m.intentaStub([]string{"Ljava/lang/ClassLoader;"}, "loadClass",
		"(Ljava/lang/String;)Ljava/lang/Class;", []any{"com.example.NotInDex"}, loader)
	if !ok || v != nil {
		t.Fatalf("loadClass de tipo ausente: ok=%v valor=%#v err=%v", ok, v, err)
	}
	ex := excepcionDe(err)
	if ex == nil || ex.tipo != "Ljava/lang/ClassNotFoundException;" {
		t.Fatalf("loadClass de tipo ausente devolvió %v, se esperaba ClassNotFoundException", err)
	}
}

// TestForNameNoAbreLaReflexionRestante fija que el stub nuevo no abre la puerta a fabricar el
// adaptador: `newInstance` sigue rechazándose por nombre, y `getDeclaredConstructor`,
// `isAccessible`, `setAccessible` y los `Field`/`Method` siguen sin tener stub (el aviso lo pone
// `invoca` al no resolverlos). Ninguno devuelve un Class ni una excepción nueva.
func TestForNameNoAbreLaReflexionRestante(t *testing.T) {
	m := maquinaConTiposDeForName()
	for _, nombre := range []string{
		"getMethod", "getDeclaredMethod", "newInstance", "invoke",
		"getDeclaredConstructor", "isAccessible", "setAccessible", "getField", "getDeclaredField",
	} {
		t.Run(nombre, func(t *testing.T) {
			m.avisos = nil
			m.vistos = map[string]bool{}
			v, ok, err := m.intentaStub([]string{"Ljava/lang/Class;", "Ljava/lang/reflect/Constructor;"},
				nombre, "()Ljava/lang/Object;", nil, nil)
			if err != nil {
				t.Fatalf("%s lanzó %v y tenía que rechazarse con aviso", nombre, err)
			}
			if ok && v != nil {
				t.Errorf("%s devolvió %v y no tiene stub", nombre, v)
			}
			if ok && len(m.avisos) == 0 {
				t.Errorf("%s se aceptó sin aviso", nombre)
			}
		})
	}
}

// TestMetodosVaciosDelObservadorSinClassDef fija el stub de `Class.getDeclaredMethods`: para una
// clase sintética sin `class_def` en el dex devuelve un arreglo vacío tipado, con aviso explícito de
// aproximación y sin fabricar ningún `Method`. Es lo que deja a `ClassesInfoCache.hasLifecycleMethods`
// escribir `false` sin llegar al `array-length` de un registro nulo.
func TestMetodosVaciosDelObservadorSinClassDef(t *testing.T) {
	m := maquinaConTiposDeForName()
	m.avisos = nil
	m.vistos = map[string]bool{}
	sintetica := &objetoDalvik{clase: "Ljava/lang/Class;", campos: map[string]any{
		"Ljava/lang/Class;.$tipo": "Landroidx/activity46ComponentActivity$2_LifecycleAdapter;",
	}}
	v, ok, err := m.intentaStub([]string{"Ljava/lang/Class;"}, "getDeclaredMethods",
		"()[Ljava/lang/reflect/Method;", nil, sintetica)
	if err != nil || !ok {
		t.Fatalf("getDeclaredMethods sobre una clase sintética: ok=%v err=%v", ok, err)
	}
	arr, ok := v.(*arregloDalvik)
	if !ok || arr == nil {
		t.Fatalf("se esperaba un arreglo y llegó %T (%v)", v, v)
	}
	if arr.tipo != "[Ljava/lang/reflect/Method;" {
		t.Errorf("el arreglo es %q y tenía que ser [Ljava/lang/reflect/Method;", arr.tipo)
	}
	if len(arr.datos) != 0 {
		t.Errorf("el arreglo trae %d elementos y tenía que estar vacío (no se fabrica Method)", len(arr.datos))
	}
	avisos := strings.Join(m.avisos, "\n")
	if !strings.Contains(avisos, "getDeclaredMethods") || !strings.Contains(avisos, "aproximación") {
		t.Errorf("el aviso %q no nombra el stub y la aproximación", avisos)
	}
}

// TestMetodosDeClaseDelDexNoSeStubbean comprueba la frontera: una clase con `class_def` en el dex
// NO recibe el arreglo vacío, para no ocultar los callbacks reales que la app haya escrito.
func TestMetodosDeClaseDelDexNoSeStubbean(t *testing.T) {
	m := maquinaConTiposDeForName()
	m.avisos = nil
	m.vistos = map[string]bool{}
	conDef := &objetoDalvik{clase: "Ljava/lang/Class;", campos: map[string]any{
		"Ljava/lang/Class;.$tipo": "Lcom/godot/game/GodotApp;",
	}}
	v, ok, err := m.intentaStub([]string{"Ljava/lang/Class;"}, "getDeclaredMethods",
		"()[Ljava/lang/reflect/Method;", nil, conDef)
	if err != nil {
		t.Fatalf("getDeclaredMethods sobre una clase del dex lanzó %v", err)
	}
	if ok && v != nil {
		t.Errorf("la clase del dex recibió el arreglo vacío: %v", v)
	}
	if avisos := strings.Join(m.avisos, "\n"); strings.Contains(avisos, "aproximación") {
		t.Errorf("la clase del dex se stubbeó con aviso de aproximación: %s", avisos)
	}
}

// TestMetodosDelObservadorDelFrameworkConClassDev fija la otra mitad de la frontera: el observador
// anónimo de AndroidX sí tiene `class_def` en el dex, pero su notificación ya la modela
// `getObserverConstructorType`. Se devuelve el arreglo vacío sin fabricar `Method` ni adaptador.
func TestMetodosDelObservadorDelFrameworkConClassDev(t *testing.T) {
	m := maquinaConTiposDeForName()
	m.avisos = nil
	m.vistos = map[string]bool{}
	framework := &objetoDalvik{clase: "Ljava/lang/Class;", campos: map[string]any{
		"Ljava/lang/Class;.$tipo": "Landroidx/activity/ComponentActivity$2;",
	}}
	v, ok, err := m.intentaStub([]string{"Ljava/lang/Class;"}, "getDeclaredMethods",
		"()[Ljava/lang/reflect/Method;", nil, framework)
	if err != nil || !ok {
		t.Fatalf("getDeclaredMethods sobre el observador de AndroidX: ok=%v err=%v", ok, err)
	}
	arr, ok := v.(*arregloDalvik)
	if !ok || arr == nil {
		t.Fatalf("se esperaba un arreglo y llegó %T (%v)", v, v)
	}
	if arr.tipo != "[Ljava/lang/reflect/Method;" || len(arr.datos) != 0 {
		t.Errorf("el arreglo es %v con %d elementos y tenía que estar vacío y tipado", arr.tipo, len(arr.datos))
	}
	if avisos := strings.Join(m.avisos, "\n"); !strings.Contains(avisos, "aproximación") {
		t.Errorf("el aviso %q no declara la aproximación", avisos)
	}
}

// TestLifecycleElPoolFijoDevuelveUnEjecutor añade `newFixedThreadPool` a la familia de ejecutores:
// recibe argumentos (a diferencia de los otros dos) y por eso la condición de aridad tuvo que
// ampliarse. Sin esto, NewPipe y Libre Memory Game seguían con un ExecutorService nulo.
func TestLifecycleElPoolFijoDevuelveUnEjecutor(t *testing.T) {
	m := maquinaDeStubs()
	fabrica := objDe("Ljava/util/concurrent/ThreadFactory;")
	for _, c := range []struct {
		proto string
		vals  []any
	}{
		{"(I)Ljava/util/concurrent/ExecutorService;", []any{int32(4)}},
		{"(ILjava/util/concurrent/ThreadFactory;)Ljava/util/concurrent/ExecutorService;",
			[]any{int32(4), fabrica}},
	} {
		v, ok, err := m.intentaStub([]string{"Ljava/util/concurrent/Executors;"},
			"newFixedThreadPool", c.proto, c.vals, nil)
		if err != nil || !ok {
			t.Fatalf("newFixedThreadPool%s: ok=%v err=%v", c.proto, ok, err)
		}
		esperaObjetoDeStub(t, v, "Ljava/util/concurrent/ExecutorService;")
	}
	if avisos := strings.Join(m.avisos, "\n"); strings.Contains(avisos, "no está en el dex ni en los stubs") {
		t.Errorf("newFixedThreadPool cayó en el aviso de stub ausente: %s", avisos)
	}
}

// TestInertesLoadLibraryNoCargaNada falsifica §4 R9: System.loadLibrary se acepta sin abrir un .so,
// sin ejecutar código nativo y sin dejar un objeto que pretenda ser la biblioteca cargada. El único
// efecto observable es el aviso de la familia.
func TestInertesLoadLibraryNoCargaNada(t *testing.T) {
	m := maquinaDeStubs()
	m.actividad = objDe("Lcom/ejemplo/MainActivity;")
	m.metodoActual = "com.ejemplo.MainActivity.onCreate()V"
	v, ok, err := m.intentaStub([]string{"Ljava/lang/System;"}, "loadLibrary",
		"(Ljava/lang/String;)V", []any{cadenaObjeto("godot_android")}, nil)
	if err != nil || !ok {
		t.Fatalf("loadLibrary: v=%v ok=%v err=%v", v, ok, err)
	}
	if v != nil {
		t.Errorf("loadLibrary devolvió %v y es void", v)
	}
	avisos := strings.Join(m.avisos, "\n")
	if !strings.Contains(avisos, "nativo-inerte: java.lang.System.loadLibrary") {
		t.Errorf("loadLibrary no registró su aviso: %q", m.avisos)
	}
	if strings.Contains(avisos, "no está en el dex ni en los stubs") {
		t.Errorf("loadLibrary cayó en el aviso genérico: %q", m.avisos)
	}
	// la forma System.load es la misma familia y tampoco carga nada
	if v, ok, err := m.intentaStub([]string{"Ljava/lang/System;"}, "load",
		"(Ljava/lang/String;)V", []any{cadenaObjeto("/sdcard/libgodot_android.so")}, nil); err != nil ||
		!ok || v != nil {
		t.Errorf("System.load: v=%v ok=%v err=%v", v, ok, err)
	}
	if !strings.Contains(strings.Join(m.avisos, "\n"), "nativo-inerte: java.lang.System.load") {
		t.Errorf("System.load no registró su aviso: %q", m.avisos)
	}
	if len(m.intentosNativos) != 2 {
		t.Fatalf("se registraron %d intentos nativos, se esperaban dos: %+v", len(m.intentosNativos), m.intentosNativos)
	}
	primero, segundo := m.intentosNativos[0], m.intentosNativos[1]
	if primero.Funcion != "loadLibrary" || primero.Solicitada != "godot_android" ||
		primero.Biblioteca != "libgodot_android.so" || primero.Actividad != "com.ejemplo.MainActivity" ||
		primero.Metodo != m.metodoActual || primero.Estado != "no_cargada" {
		t.Errorf("loadLibrary perdió solicitud o contexto: %+v", primero)
	}
	if segundo.Funcion != "load" || segundo.Solicitada != "/sdcard/libgodot_android.so" ||
		segundo.Biblioteca != "libgodot_android.so" || segundo.Estado != "no_cargada" {
		t.Errorf("System.load perdió el nombre de biblioteca o su frontera inerte: %+v", segundo)
	}
	publicado, err := json.Marshal(resultadoEjecucion{IntentosNativos: m.intentosNativos})
	if err != nil || !strings.Contains(string(publicado), `"intentosNativos":[`) ||
		!strings.Contains(string(publicado), `"biblioteca":"libgodot_android.so"`) {
		t.Errorf("el JSON no publica los intentos nativos: %s, err=%v", publicado, err)
	}
}

// TestInertesWebViewNoPideRed recorre la cadena WebView → WebSettings → WebChromeClient y comprueba
// que cada llamada entrega un objeto no nulo o void, con aviso de familia, y sin el aviso genérico.
// Ningún stub de esta cadena abre una conexión: la garantía de red se falsifica además en el test de
// importaciones de más abajo.
func TestInertesWebViewNoPideRed(t *testing.T) {
	m := maquinaDeStubs()
	// el `<init>` consulta la jerarquía del dex para decidir si el receptor es un Throwable: sin
	// programa cargado el mapa tiene que existir, aunque esté vacío
	m.prog = &programaDalvik{clases: map[string]*claseDalvik{}}
	vista := objDe("Landroid/webkit/WebView;")
	if v, ok, err := m.intentaStub([]string{"Landroid/webkit/WebView;"}, "<init>",
		"(Landroid/content/Context;)V", []any{objDe("Landroid/app/Activity;")}, vista); err != nil ||
		!ok || v != nil {
		t.Fatalf("WebView.<init>: v=%v ok=%v err=%v", v, ok, err)
	}
	if vista.campos[markerInerteWeb] == nil {
		t.Fatal("el WebView no quedó marcado como inerte")
	}
	ajustes := esperaObjetoDeStub(t, mustStub(t, m, []string{"Landroid/webkit/WebView;"},
		"getSettings", "()Landroid/webkit/WebSettings;", nil, vista), "Landroid/webkit/WebSettings;")
	if ajustes.campos[markerInerteWeb] == nil {
		t.Error("los WebSettings devueltos no quedaron marcados como inertes")
	}
	if v, ok, err := m.intentaStub([]string{"Landroid/webkit/WebSettings;"}, "setJavaScriptEnabled",
		"(Z)V", []any{int32(1)}, ajustes); err != nil || !ok || v != nil {
		t.Errorf("setJavaScriptEnabled: v=%v ok=%v err=%v", v, ok, err)
	}
	if v, ok, err := m.intentaStub([]string{"Landroid/webkit/WebView;"}, "loadUrl",
		"(Ljava/lang/String;)V", []any{cadenaObjeto("https://ejemplo.invalido")}, vista); err != nil ||
		!ok || v != nil {
		t.Errorf("loadUrl: v=%v ok=%v err=%v", v, ok, err)
	}
	cliente := objDe("Landroid/webkit/WebChromeClient;")
	if v, ok, err := m.intentaStub([]string{"Landroid/webkit/WebChromeClient;"}, "<init>",
		"()V", nil, cliente); err != nil || !ok || v != nil {
		t.Fatalf("WebChromeClient.<init>: v=%v ok=%v err=%v", v, ok, err)
	}
	if v, ok, err := m.intentaStub([]string{"Landroid/webkit/WebChromeClient;"}, "onProgressChanged",
		"(Landroid/webkit/WebView;I)V", []any{vista, int32(100)}, cliente); err != nil || !ok || v != nil {
		t.Errorf("onProgressChanged: v=%v ok=%v err=%v", v, ok, err)
	}
	avisos := strings.Join(m.avisos, "\n")
	for _, esperado := range []string{
		"webview-inerte: android.webkit.WebView.<init>",
		"webview-inerte: android.webkit.WebView.getSettings",
		"webview-inerte: android.webkit.WebSettings.setJavaScriptEnabled",
		"webview-inerte: android.webkit.WebView.loadUrl",
		"webview-inerte: android.webkit.WebChromeClient.onProgressChanged",
	} {
		if !strings.Contains(avisos, esperado) {
			t.Errorf("falta el aviso %q en %q", esperado, m.avisos)
		}
	}
	if strings.Contains(avisos, "no está en el dex ni en los stubs") {
		t.Errorf("la cadena WebView cayó en el aviso genérico: %q", m.avisos)
	}
	// sin página cargada, getUrl() y getTitle() son texto vacío, nunca una URL inventada
	for _, nombre := range []string{"getUrl", "getTitle"} {
		v, ok, err := m.intentaStub([]string{"Landroid/webkit/WebView;"}, nombre,
			"()Ljava/lang/String;", nil, vista)
		if err != nil || !ok {
			t.Errorf("%s: ok=%v err=%v", nombre, ok, err)
			continue
		}
		esperaCadenaDeStub(t, v, "")
	}
}

// mustStub es el atajo de las pruebas de inertes cuando el valor devuelto tiene que ser un objeto.
func mustStub(t *testing.T, m *maquinaDalvik, candidatos []string, nombre, proto string,
	vals []any, receptor any) any {
	t.Helper()
	v, ok, err := m.intentaStub(candidatos, nombre, proto, vals, receptor)
	if err != nil || !ok {
		t.Fatalf("%s: v=%v ok=%v err=%v", nombre, v, ok, err)
	}
	return v
}

// TestInertesExoPlayerDevuelveObjetoInerte falsifica la familia de NewPipe: las fábricas de
// ExoPlayer/Media3 devuelven referencias no nulas, los primitivos devuelven su cero y los objetos
// encadenados siguen siendo inertes, sin aviso genérico.
func TestInertesExoPlayerDevuelveObjetoInerte(t *testing.T) {
	m := maquinaDeStubs()
	builder := esperaObjetoDeStub(t, mustStub(t, m,
		[]string{"Landroidx/media3/exoplayer/ExoPlayer$Builder;"}, "Builder",
		"(Landroid/content/Context;)Landroidx/media3/exoplayer/ExoPlayer$Builder;",
		[]any{objDe("Landroid/app/Activity;")}, nil), "Landroidx/media3/exoplayer/ExoPlayer$Builder;")
	if builder.campos[markerInerteNativo] == nil {
		t.Error("el builder de Media3 no quedó marcado como inerte")
	}
	reproductor := esperaObjetoDeStub(t, mustStub(t, m,
		[]string{"Landroidx/media3/exoplayer/ExoPlayer$Builder;"}, "build",
		"()Landroidx/media3/exoplayer/ExoPlayer;", nil, builder), "Landroidx/media3/exoplayer/ExoPlayer;")
	if reproductor.campos[markerInerteNativo] == nil {
		t.Error("el reproductor devuelto no quedó marcado como inerte")
	}
	item := mustStub(t, m, []string{"Landroidx/media3/common/MediaItem;"}, "fromUri",
		"(Ljava/lang/String;)Landroidx/media3/common/MediaItem;",
		[]any{cadenaObjeto("https://ejemplo.invalido")}, nil)
	esperaObjetoDeStub(t, item, "Landroidx/media3/common/MediaItem;")
	if v, ok, err := m.intentaStub([]string{"Landroidx/media3/common/Player;"}, "setMediaItem",
		"(Landroidx/media3/common/MediaItem;)V", []any{item}, reproductor); err != nil || !ok || v != nil {
		t.Errorf("setMediaItem: v=%v ok=%v err=%v", v, ok, err)
	}
	if v := mustStub(t, m, []string{"Landroidx/media3/common/Player;"}, "getCurrentPosition",
		"()J", nil, reproductor); v != int64(0) {
		t.Errorf("getCurrentPosition devolvió %v y se esperaba 0", v)
	}
	esperaObjetoDeStub(t, mustStub(t, m, []string{"Landroidx/media3/common/Player;"}, "getMediaItem",
		"()Landroidx/media3/common/MediaItem;", nil, reproductor), "Landroidx/media3/common/MediaItem;")
	// la generación anterior (ExoPlayer 2) se atiende con la misma familia
	antiguo := esperaObjetoDeStub(t, mustStub(t, m,
		[]string{"Lcom/google/android/exoplayer2/ExoPlayerFactory;"}, "newSimpleInstance",
		"(Landroid/content/Context;)Lcom/google/android/exoplayer2/ExoPlayer;",
		[]any{objDe("Landroid/app/Activity;")}, nil), "Lcom/google/android/exoplayer2/ExoPlayer;")
	if antiguo.campos[markerInerteNativo] == nil {
		t.Error("el ExoPlayer 2 devuelto no quedó marcado como inerte")
	}
	avisos := strings.Join(m.avisos, "\n")
	for _, esperado := range []string{
		"nativo-inerte: androidx.media3.exoplayer.ExoPlayer$Builder.Builder",
		"nativo-inerte: androidx.media3.exoplayer.ExoPlayer$Builder.build",
		"nativo-inerte: androidx.media3.common.MediaItem.fromUri",
		"nativo-inerte: androidx.media3.exoplayer.ExoPlayer.setMediaItem",
		"nativo-inerte: androidx.media3.exoplayer.ExoPlayer.getCurrentPosition",
		"nativo-inerte: androidx.media3.exoplayer.ExoPlayer.getMediaItem",
		"nativo-inerte: com.google.android.exoplayer2.ExoPlayerFactory.newSimpleInstance",
	} {
		if !strings.Contains(avisos, esperado) {
			t.Errorf("falta el aviso %q en %q", esperado, m.avisos)
		}
	}
	if strings.Contains(avisos, "no está en el dex ni en los stubs") {
		t.Errorf("la cadena ExoPlayer cayó en el aviso genérico: %q", m.avisos)
	}
}

// TestInertesSinCargaNativaNiRedEnElCodigo garantiza la frontera en el propio origen: el intérprete
// no importa paquetes de red, procesos, carga dinámica ni cgo, y no contiene llamadas a ellos. Sin
// esta prueba, un «no pedimos red» sería solo una frase en un comentario.
func TestInertesSinCargaNativaNiRedEnElCodigo(t *testing.T) {
	datos, err := os.ReadFile("previewinterprete.go")
	if err != nil {
		t.Fatalf("no se pudo leer el intérprete: %v", err)
	}
	file, err := parser.ParseFile(token.NewFileSet(), "previewinterprete.go", datos, 0)
	if err != nil {
		t.Fatalf("no se pudo analizar el intérprete: %v", err)
	}
	paquetes := map[string]string{}
	for _, spec := range file.Imports {
		ruta := strings.Trim(spec.Path.Value, `"`)
		nombre := ruta[strings.LastIndex(ruta, "/")+1:]
		if spec.Name != nil {
			nombre = spec.Name.Name
		}
		paquetes[nombre] = ruta
	}
	for _, ruta := range paquetes {
		if ruta == "net" || ruta == "net/http" || ruta == "os/exec" || ruta == "plugin" ||
			ruta == "syscall" || ruta == "unsafe" || ruta == "C" {
			t.Errorf("el intérprete importa %s, fuera de la frontera inerte", ruta)
		}
	}
	osUsos := 0
	ast.Inspect(file, func(nodo ast.Node) bool {
		selector, ok := nodo.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		receptor, ok := selector.X.(*ast.Ident)
		if !ok {
			return true
		}
		ruta, importado := paquetes[receptor.Name]
		if !importado {
			return true
		}
		if ruta == "os" {
			osUsos++
			if selector.Sel.Name != "LookupEnv" {
				t.Errorf("el intérprete usa os.%s: solo se permite os.LookupEnv en la frontera inerte",
					selector.Sel.Name)
			}
		}
		if ruta == "net" || ruta == "net/http" || ruta == "os/exec" || ruta == "syscall" || ruta == "plugin" {
			t.Errorf("el intérprete llama %s.%s, fuera de la frontera inerte", receptor.Name, selector.Sel.Name)
		}
		return true
	})
	if osUsos == 0 {
		t.Error("el intérprete no usa os.LookupEnv: la puerta del consentimiento desapareció")
	}
}

// TestInertesConsentimientoSinFicherosNiRed comprueba el comportamiento de esa frontera estrecha:
// con HOME apuntando a un directorio que no existe y sin la variable del hospedador, no hay
// consentimiento simulado aunque no haya ni un fichero de configuración que leer. La variable
// definida y la orden del guion siguen siendo las dos únicas puertas.
func TestInertesConsentimientoSinFicherosNiRed(t *testing.T) {
	inexistente := filepath.Join(t.TempDir(), "sin-config")
	t.Setenv("HOME", inexistente)
	if _, err := os.Stat(inexistente); !os.IsNotExist(err) {
		t.Fatalf("la ruta %s debería no existir: %v", inexistente, err)
	}
	anterior, habia := os.LookupEnv(claveConcederTrasPeticion)
	if err := os.Unsetenv(claveConcederTrasPeticion); err != nil {
		t.Fatalf("no se pudo retirar la variable del hospedador: %v", err)
	}
	t.Cleanup(func() {
		if habia {
			_ = os.Setenv(claveConcederTrasPeticion, anterior)
		} else {
			_ = os.Unsetenv(claveConcederTrasPeticion)
		}
	})
	if quiereConcesionTrasPeticion(nil) {
		t.Error("sin variable ni eventos no se debe fingir el diálogo de permisos")
	}
	if quiereConcesionTrasPeticion([]eventoUsuario{{Tipo: "otra-orden"}}) {
		t.Error("una orden ajena no debe abrir el consentimiento simulado")
	}
	if !quiereConcesionTrasPeticion([]eventoUsuario{{Tipo: ordenConcederTrasPeticionTipo}}) {
		t.Error("la orden del guion debe abrir el consentimiento simulado")
	}
	if err := os.Setenv(claveConcederTrasPeticion, "1"); err != nil {
		t.Fatalf("no se pudo definir la variable del hospedador: %v", err)
	}
	if !quiereConcesionTrasPeticion(nil) {
		t.Error("la variable del hospedador debe abrir el consentimiento simulado")
	}
}

// TestInertesMarcaAvisosRecortados falsifica el tope con llamadas inertes DISTINTAS: los 24 primeros
// avisos caben, los tres siguientes se recortan y el modelo tiene que decir cuántos faltan. Sin el
// marcador, un registro recortado parecería completo.
func TestInertesMarcaAvisosRecortados(t *testing.T) {
	m := maquinaDeStubs()
	vista := objDe("Landroid/webkit/WebView;")
	vista.campos[markerInerteWeb] = vista.clase
	for i := 0; i < avisosMaximos+3; i++ {
		nombre := fmt.Sprintf("metodoInerte%02d", i)
		v, ok, err := m.intentaStub([]string{"Landroid/webkit/WebView;"}, nombre, "()V", nil, vista)
		if err != nil || !ok || v != nil {
			t.Fatalf("%s: v=%v ok=%v err=%v", nombre, v, ok, err)
		}
	}
	if m.avisosRecortados != 3 {
		t.Errorf("se recortaron %d avisos y se esperaban 3", m.avisosRecortados)
	}
	cabidos := 0
	for _, aviso := range m.avisos {
		if strings.HasPrefix(aviso, "webview-inerte: android.webkit.WebView.metodoInerte") {
			cabidos++
		}
	}
	if cabidos != avisosMaximos {
		t.Errorf("quedan %d avisos de la app y se esperaban los %d del tope", cabidos, avisosMaximos)
	}
	ultimo := m.avisos[len(m.avisos)-1]
	if ultimo != "avisos-recortados: 3" {
		t.Errorf("el último aviso es %q y se esperaba el marcador", ultimo)
	}
	if !strings.Contains(strings.Join(m.avisos, "\n"), "avisos-recortados: 3") {
		t.Errorf("no aparece el marcador en %q", m.avisos)
	}
	// el tope sigue siendo el mismo: el marcador no abre hueco para un aviso nuevo de la app
	if _, ok, err := m.intentaStub([]string{"Landroid/webkit/WebView;"}, "metodoInerteTardio",
		"()V", nil, vista); err != nil || !ok {
		t.Fatalf("metodoInerteTardio: ok=%v err=%v", ok, err)
	}
	if m.avisosRecortados != 4 || m.avisos[len(m.avisos)-1] != "avisos-recortados: 4" {
		t.Errorf("el marcador no se actualizó: recortados=%d último=%q", m.avisosRecortados,
			m.avisos[len(m.avisos)-1])
	}
}

// TestInertesRetornoArregloEsVacio comprueba el retorno de tipo arreglo del fallback: es un objeto
// con la clase del arreglo y `lista` vacía, y `array-length` lo lee como cero en vez de fallar con
// «no es arreglo». El índice cero, al estar vacío, da un error de rango honesto en `aget`.
func TestInertesRetornoArregloEsVacio(t *testing.T) {
	m := maquinaDeStubs()
	reproductor := objDe("Landroidx/media3/exoplayer/ExoPlayer;")
	reproductor.campos[markerInerteNativo] = reproductor.clase
	arreglo := mustStub(t, m, []string{"Landroidx/media3/common/Player;"}, "getTrackList",
		"()[I", nil, reproductor)
	o, esObjeto := arreglo.(*objetoDalvik)
	if !esObjeto || o == nil {
		t.Fatalf("el retorno es %T y se esperaba un objeto de arreglo", arreglo)
	}
	if o.clase != "[I" {
		t.Errorf("la clase es %q y se esperaba [I", o.clase)
	}
	if o.lista == nil || len(o.lista) != 0 {
		t.Errorf("el arreglo inerte lleva %v y se esperaba una lista vacía no nula", o.lista)
	}
	if o.campos[markerInerteNativo] == nil {
		t.Error("el arreglo inerte perdió la marca de su familia")
	}
	// `array-length v0, v1` sobre el argumento, seguido de `return v0`
	m.prog = &programaDalvik{clases: map[string]*claseDalvik{}}
	met := unMetodoDePrueba("longitud", &codeItem{registersSize: 2, insSize: 1, insnsSize: 2,
		insns: []uint16{0x1021, 0x000f}})
	n, err := m.ejecutaCuerpo("Lcom/prueba/A;", met, []any{o}, []string{"[I"})
	if err != nil {
		t.Fatalf("array-length sobre el arreglo inerte falló: %v", err)
	}
	if n != int32(0) {
		t.Errorf("array-length devolvió %v y se esperaba 0", n)
	}
	// `aget v0, v1, v2` con índice cero: el error tiene que ser de rango, no de tipo
	met = unMetodoDePrueba("lee", &codeItem{registersSize: 3, insSize: 2, insnsSize: 3,
		insns: []uint16{0x0044, 0x0201, 0x000e}})
	_, err = m.ejecutaCuerpo("Lcom/prueba/A;", met, []any{o, int32(0)}, []string{"[I", "I"})
	if ex := excepcionDe(err); ex == nil || ex.tipo != "Ljava/lang/ArrayIndexOutOfBoundsException;" {
		t.Errorf("aget sobre el arreglo vacío dio %v y se esperaba el error de rango", err)
	}
}

// TestClasesReflexionDevuelvenArregloVacio comprueba los dos arreglos que `ClassesInfoCache.createInfo`
// lee en el dex de NewPipe: getInterfaces y getDeclaredMethods devuelven un arreglo vacío NO nulo,
// `array-length` da cero y el aviso dice que es una aproximación. El guardián de receptor nulo de
// `invoca` sigue cortando antes de llegar al stub.
func TestClasesReflexionDevuelvenArregloVacio(t *testing.T) {
	casos := []struct {
		nombre string
		proto  string
		tipo   string
	}{
		{"getInterfaces", "()[Ljava/lang/Class;", "[Ljava/lang/Class;"},
		{"getDeclaredMethods", "()[Ljava/lang/reflect/Method;", "[Ljava/lang/reflect/Method;"},
	}
	for _, caso := range casos {
		t.Run(caso.nombre, func(t *testing.T) {
			m := maquinaDeStubs()
			m.prog = &programaDalvik{clases: map[string]*claseDalvik{}}
			m.actividad = objDe("Lcom/ejemplo/GameActivity;")
			m.metodoActual = "com.ejemplo.GameActivity.onCreate()V"
			clase := objDe("Ljava/lang/Class;")
			clase.campos["Ljava/lang/Class;.$tipo"] = "Landroidx/activity/ComponentActivity$$ExternalSyntheticLambda3;"
			arreglo := mustStub(t, m, []string{"Ljava/lang/Class;"}, caso.nombre, caso.proto, nil, clase)
			a, ok := arreglo.(*arregloDalvik)
			if !ok || a == nil {
				t.Fatalf("el retorno es %T y se esperaba un arreglo", arreglo)
			}
			if a.tipo != caso.tipo {
				t.Errorf("el tipo es %q y se esperaba %q", a.tipo, caso.tipo)
			}
			if a.datos == nil || len(a.datos) != 0 {
				t.Errorf("el arreglo lleva %v y se esperaban cero huecos no nulos", a.datos)
			}
			if avisos := strings.Join(m.avisos, "\n"); !strings.Contains(avisos, caso.nombre) ||
				!strings.Contains(avisos, "aproximación") {
				t.Errorf("el aviso de aproximación falta en %q", avisos)
			}
			if len(m.diagnosticos) != 1 ||
				m.diagnosticos[0].Categoria != "api-aproximada" ||
				m.diagnosticos[0].Codigo != "reflexion-sin-runtime" ||
				m.diagnosticos[0].Origen != "java.lang.Class."+caso.nombre+caso.proto ||
				m.diagnosticos[0].Actividad != "com.ejemplo.GameActivity" ||
				m.diagnosticos[0].Metodo != m.metodoActual ||
				m.diagnosticos[0].Mensaje != m.avisos[len(m.avisos)-1] {
				t.Errorf("%s no publicó su aproximación con caller: avisos=%v diagnósticos=%+v",
					caso.nombre, m.avisos, m.diagnosticos)
			}
			// `array-length v0, v1` seguido de `return v0`, como en createInfo
			met := unMetodoDePrueba("longitud", &codeItem{registersSize: 2, insSize: 1, insnsSize: 2,
				insns: []uint16{0x1021, 0x000f}})
			n, err := m.ejecutaCuerpo("Lcom/prueba/A;", met, []any{a}, []string{caso.tipo})
			if err != nil {
				t.Fatalf("array-length sobre el arreglo de reflexión falló: %v", err)
			}
			if n != int32(0) {
				t.Errorf("array-length devolvió %v y se esperaba 0", n)
			}
		})
	}
	m := maquinaDeStubs()
	d := &dexFile{methods: []dexMethod{{
		owner: "Ljava/lang/Class;", name: "getInterfaces",
		proto: dexProto{returnType: "[Ljava/lang/Class;"},
	}}}
	_, err := m.invoca(0x6e, d, 0, []int{0}, []any{nil}, "")
	if err == nil || !strings.Contains(err.Error(), "java.lang.Class.getInterfaces sobre un objeto nulo") {
		t.Errorf("getInterfaces con receptor nulo dio %v y se esperaba el error del guardián", err)
	}
}

// TestInertesCuentaUnaVezAvisosRecortadosRepetidos falsifica el doble conteo: un aviso distinto que
// no cupo se marca como visto, así que cien llamadas al mismo método recortado cuentan UNO y no cien.
func TestInertesCuentaUnaVezAvisosRecortadosRepetidos(t *testing.T) {
	m := maquinaDeStubs()
	vista := objDe("Landroid/webkit/WebView;")
	vista.campos[markerInerteWeb] = vista.clase
	// se llena el tope con métodos distintos, sin recortar ninguno todavía
	for i := 0; i < avisosMaximos; i++ {
		nombre := fmt.Sprintf("metodoInerte%02d", i)
		if _, ok, err := m.intentaStub([]string{"Landroid/webkit/WebView;"}, nombre,
			"()V", nil, vista); err != nil || !ok {
			t.Fatalf("%s: ok=%v err=%v", nombre, ok, err)
		}
	}
	if m.avisosRecortados != 0 {
		t.Fatalf("el tope se recortó antes de tiempo: %d", m.avisosRecortados)
	}
	// el mismo método recortado, cien veces: solo la primera cuenta
	for i := 0; i < 100; i++ {
		if _, ok, err := m.intentaStub([]string{"Landroid/webkit/WebView;"}, "loadUrl",
			"(Ljava/lang/String;)V", []any{cadenaObjeto("https://ejemplo.invalido")}, vista); err != nil || !ok {
			t.Fatalf("loadUrl repetido %d: ok=%v err=%v", i, ok, err)
		}
	}
	if m.avisosRecortados != 1 {
		t.Errorf("se contaron %d avisos recortados y se esperaba 1", m.avisosRecortados)
	}
	marcadores := 0
	for _, aviso := range m.avisos {
		if strings.HasPrefix(aviso, "avisos-recortados: ") {
			marcadores++
		}
	}
	if marcadores != 1 {
		t.Errorf("hay %d marcadores y se esperaba uno: %q", marcadores, m.avisos)
	}
	if ultimo := m.avisos[len(m.avisos)-1]; ultimo != "avisos-recortados: 1" {
		t.Errorf("el último aviso es %q y se esperaba el marcador", ultimo)
	}
}

// --- mapas, cadenas y trazas que aparecieron tras ejecutar <clinit> ---------------------------
//
// Los cinco métodos de abajo llegaban a la fase 3 de `invoca` («no está en el dex ni en los
// stubs») con el frente de clinit (evidencia en clinit/salida2) y, en el de lifecycle, el getter de
// StackTraceElement era el único aviso vivo de Libre Memory Game (`lifecycle/post`). Se comprueban
// directamente sobre `intentaStub`, sin dex ni compilación: la semántica es sobre los objetos que el
// intérprete ya modela, no sobre un jar ajeno.

// TestColeccionesMapGetLeeLaEntradaSinInventar: la entrada sembrada se devuelve y la ausente es
// `null` con un aviso que dice que es una aproximación, nunca el cero silencioso de antes.
func TestColeccionesMapGetLeeLaEntradaSinInventar(t *testing.T) {
	m := maquinaDeStubs()
	mapa := objDe("Ljava/util/HashMap;")
	mapa.campos["mapa.clave"] = cadenaObjeto("valor")
	candidatos := []string{"Ljava/util/Map;"} // el invoke declara la interfaz

	v, ok, err := m.intentaStub(candidatos, "get", "(Ljava/lang/Object;)Ljava/lang/Object;",
		[]any{cadenaObjeto("clave")}, mapa)
	if err != nil || !ok {
		t.Fatalf("get de una entrada sembrada: v=%v ok=%v err=%v", v, ok, err)
	}
	esperaCadenaDeStub(t, v, "valor")

	v, ok, err = m.intentaStub(candidatos, "get", "(Ljava/lang/Object;)Ljava/lang/Object;",
		[]any{cadenaObjeto("ausente")}, mapa)
	if err != nil || !ok {
		t.Fatalf("get de una entrada ausente: v=%v ok=%v err=%v", v, ok, err)
	}
	if v != nil {
		t.Errorf("una clave ausente devolvió %v y se esperaba el receptor nulo", v)
	}
	avisos := strings.Join(m.avisos, "\n")
	if !strings.Contains(avisos, "aproximación") {
		t.Errorf("la clave ausente no registró que es una aproximación: %s", avisos)
	}
	if strings.Contains(avisos, "no está en el dex ni en los stubs") {
		t.Errorf("Map.get cayó en el aviso genérico: %s", avisos)
	}
}

// TestCadenasSubstringCuentaUnidadesYRespetaLimites: recorta en unidades UTF-16, acepta las dos
// firmas que usa javac (`substring(I)` y `substring(II)`) y lanza la excepción del framework cuando
// el rango no es válido, para que un `catch` del proyecto pueda seguir.
func TestCadenasSubstringCuentaUnidadesYRespetaLimites(t *testing.T) {
	m := maquinaDeStubs()
	candidatos := []string{"Ljava/lang/String;"}

	casos := []struct {
		receptor any
		vals     []any
		esperado string
	}{
		{cadenaObjeto("abcdef"), []any{int32(2)}, "cdef"},
		{"abcdef", []any{int32(1), int32(4)}, "bcd"},
		{cadenaObjeto("aéb"), []any{int32(1), int32(2)}, "é"},
		{"abcdef", []any{int32(2), int32(2)}, ""},
	}
	for _, c := range casos {
		v, ok, err := m.intentaStub(candidatos, "substring", "(I)Ljava/lang/String;", c.vals, c.receptor)
		if err != nil || !ok {
			t.Errorf("substring(%v) sobre %v: v=%v ok=%v err=%v", c.vals, c.receptor, v, ok, err)
			continue
		}
		esperaCadenaDeStub(t, v, c.esperado)
	}

	malos := [][]any{{int32(-1)}, {int32(1), int32(0)}, {int32(1), int32(9)}}
	for _, vals := range malos {
		v, ok, err := m.intentaStub(candidatos, "substring", "(I)Ljava/lang/String;", vals, "abc")
		if !ok {
			t.Errorf("substring(%v) no fue atendido", vals)
			continue
		}
		var ex *excepcionDalvik
		if !errors.As(err, &ex) {
			t.Errorf("substring(%v) devolvió v=%v err=%v y se esperaba una excepción", vals, v, err)
			continue
		}
		if ex.tipo != "Ljava/lang/StringIndexOutOfBoundsException;" {
			t.Errorf("substring(%v) lanzó %s y se esperaba StringIndexOutOfBoundsException", vals, ex.tipo)
		}
	}
	if avisos := strings.Join(m.avisos, "\n"); strings.Contains(avisos, "no está en el dex ni en los stubs") {
		t.Errorf("substring cayó en el aviso genérico: %s", avisos)
	}
}

// TestCadenasIntegerValueOfYIntValue: el boxeo devuelve un Integer no nulo con el valor guardado,
// que `intValue` lee sin caer en el guardián de receptor nulo del invoke siguiente.
func TestCadenasIntegerValueOfYIntValue(t *testing.T) {
	m := maquinaDeStubs()
	candidatos := []string{"Ljava/lang/Integer;"}

	v, ok, err := m.intentaStub(candidatos, "valueOf", "(I)Ljava/lang/Integer;", []any{int32(42)}, nil)
	if err != nil || !ok {
		t.Fatalf("Integer.valueOf: v=%v ok=%v err=%v", v, ok, err)
	}
	entero := esperaObjetoDeStub(t, v, "Ljava/lang/Integer;")

	v, ok, err = m.intentaStub(candidatos, "intValue", "()I", nil, entero)
	if err != nil || !ok {
		t.Fatalf("Integer.intValue: v=%v ok=%v err=%v", v, ok, err)
	}
	if v != int32(42) {
		t.Errorf("intValue devolvió %v y se esperaba 42", v)
	}
	if avisos := strings.Join(m.avisos, "\n"); strings.Contains(avisos, "no está en el dex ni en los stubs") {
		t.Errorf("el boxeo cayó en el aviso genérico: %s", avisos)
	}
}

// TestStackTraceGetStackTraceYGetters: conserva elementos de la traza, copia el arreglo y no inventa marcos.
func TestStackTraceGetStackTraceYGetters(t *testing.T) {
	m := maquinaDeStubs()
	m.prog = &programaDalvik{clases: map[string]*claseDalvik{}}
	candidatos := []string{"Ljava/lang/Throwable;"}
	proto := "()[Ljava/lang/StackTraceElement;"

	elemento := &objetoDalvik{clase: "Ljava/lang/StackTraceElement;", campos: map[string]any{
		"StackTraceElement.clase":  "com.ejemplo.Main",
		"StackTraceElement.metodo": "onCreate",
		"StackTraceElement.linea":  int32(17),
	}}
	sembrada := &arregloDalvik{tipo: "[Ljava/lang/StackTraceElement;", datos: []any{elemento}}
	ex := objDe("Ljava/lang/IllegalStateException;")
	ex.campos["throwable.stackTrace"] = sembrada

	v, ok, err := m.intentaStub(candidatos, "getStackTrace", proto, nil, ex)
	if err != nil || !ok {
		t.Fatalf("getStackTrace con traza sembrada: v=%v ok=%v err=%v", v, ok, err)
	}
	arreglo, esArreglo := v.(*arregloDalvik)
	if !esArreglo || arreglo == sembrada || len(arreglo.datos) != 1 || arreglo.datos[0] != elemento {
		t.Fatalf("getStackTrace devolvió %T y se esperaba la traza sembrada", v)
	}

	getters := []struct {
		nombre   string
		proto    string
		esperado any
	}{
		{"getClassName", "()Ljava/lang/String;", "com.ejemplo.Main"},
		{"getMethodName", "()Ljava/lang/String;", "onCreate"},
		{"getLineNumber", "()I", int32(17)},
	}
	for _, g := range getters {
		v, ok, err := m.intentaStub([]string{"Ljava/lang/StackTraceElement;"}, g.nombre, g.proto, nil, elemento)
		if err != nil || !ok {
			t.Errorf("%s: v=%v ok=%v err=%v", g.nombre, v, ok, err)
			continue
		}
		if texto, esTexto := g.esperado.(string); esTexto {
			esperaCadenaDeStub(t, v, texto)
		} else if v != g.esperado {
			t.Errorf("%s devolvió %v y se esperaba %v", g.nombre, v, g.esperado)
		}
	}

	// sin traza capturada ni sembrada: arreglo vacío
	otra := objDe("Ljava/lang/RuntimeException;")
	m.actividad = objDe("Lcom/ejemplo/GameActivity;")
	m.metodoActual = "com.ejemplo.GameActivity.onCreate()V"
	v, ok, err = m.intentaStub(candidatos, "getStackTrace", proto, nil, otra)
	if err != nil || !ok {
		t.Fatalf("getStackTrace sin traza: v=%v ok=%v err=%v", v, ok, err)
	}
	sintetica, esArreglo := v.(*arregloDalvik)
	if !esArreglo || sintetica == nil || sintetica.tipo != protoReturn(proto) || len(sintetica.datos) != 0 {
		t.Fatalf("sin marco real no debe inventarse una traza: %v", v)
	}

}

// protoReturn es el descriptor del arreglo que devuelve getStackTrace, sin depender de un dex.
func protoReturn(proto string) string {
	return strings.TrimPrefix(proto, "()")
}

// Un StackTraceElement sin ubicación conserva línea desconocida (-1) y nombre de archivo nulo.
// Las clases y métodos sin metadatos son el caso residual del modelo antiguo, no una traza real.
func TestStackTraceGettersConCamposVacios(t *testing.T) {
	m := maquinaDeStubs()
	elemento := objDe("Ljava/lang/StackTraceElement;")
	candidatos := []string{"Ljava/lang/StackTraceElement;"}
	casos := []struct {
		nombre   string
		proto    string
		esperado any
	}{
		{"getClassName", "()Ljava/lang/String;", ""},
		{"getMethodName", "()Ljava/lang/String;", ""},
		{"getLineNumber", "()I", int32(-1)},
		{"isNativeMethod", "()Z", int32(0)},
	}
	for _, c := range casos {
		v, ok, err := m.intentaStub(candidatos, c.nombre, c.proto, nil, elemento)
		if err != nil || !ok {
			t.Fatalf("%s con campos vacíos: v=%v ok=%v err=%v", c.nombre, v, ok, err)
		}
		if v == nil {
			t.Errorf("%s con campos vacíos devolvió el receptor nulo", c.nombre)
			continue
		}
		if texto, esTexto := c.esperado.(string); esTexto {
			esperaCadenaDeStub(t, v, texto)
		} else if v != c.esperado {
			t.Errorf("%s con campos vacíos devolvió %v y se esperaba %v", c.nombre, v, c.esperado)
		}
	}
	if v, ok, err := m.intentaStub(candidatos, "getFileName", "()Ljava/lang/String;", nil, elemento); v != nil || !ok || err != nil {
		t.Fatalf("archivo desconocido: %v %v %v", v, ok, err)
	}
	if avisos := strings.Join(m.avisos, "\n"); avisos != "" {
		t.Errorf("los getters con campos vacíos registraron avisos: %s", avisos)
	}
}

// TestCadenasSubstringCortaParesSurrogate: un emoji son dos unidades de 16 bits y una sola runa.
// Si `substring` contara runas, el corte (1,2) lanzaría StringIndexOutOfBoundsException; al cortar
// unidades devuelve una casilla suelta. El par completo y el fin también se comprueban.
func TestCadenasSubstringCortaParesSurrogate(t *testing.T) {
	m := maquinaDeStubs()
	candidatos := []string{"Ljava/lang/String;"}
	emoji := "😀"
	if unidades := unidadesDeCadena(emoji); len(unidades) != 2 {
		t.Fatalf("el emoji tiene %d unidades y se esperaban 2", len(unidades))
	}
	casos := []struct {
		vals     []any
		unidades int
	}{
		{[]any{int32(0), int32(1)}, 1},
		{[]any{int32(1), int32(2)}, 1},
		{[]any{int32(0), int32(2)}, 2},
		{[]any{int32(2), int32(2)}, 0},
	}
	for _, c := range casos {
		v, ok, err := m.intentaStub(candidatos, "substring", "(II)Ljava/lang/String;", c.vals, emoji)
		if err != nil || !ok {
			t.Errorf("substring(%v): v=%v ok=%v err=%v", c.vals, v, ok, err)
			continue
		}
		s, esCadena := cadenaDe(v)
		if !esCadena {
			t.Errorf("substring(%v) devolvió %T y se esperaba una cadena", c.vals, v)
			continue
		}
		if n := len(unidadesDeCadena(s)); n != c.unidades {
			t.Errorf("substring(%v) devolvió %d unidades y se esperaban %d", c.vals, n, c.unidades)
		}
	}
	v, ok, err := m.intentaStub(candidatos, "substring", "(II)Ljava/lang/String;",
		[]any{int32(0), int32(3)}, emoji)
	if !ok {
		t.Fatal("substring(0,3) sobre un emoji no fue atendido")
	}
	var ex *excepcionDalvik
	if !errors.As(err, &ex) {
		t.Errorf("substring(0,3) devolvió v=%v err=%v y se esperaba una excepción", v, err)
	} else if ex.tipo != "Ljava/lang/StringIndexOutOfBoundsException;" {
		t.Errorf("substring(0,3) lanzó %s y se esperaba StringIndexOutOfBoundsException", ex.tipo)
	}
}

// TestArraysAsListCopiaLosElementosYEsInmutable: la lista no comparte el arreglo original y rechaza
// add/clear con la excepción del framework, en vez de mutarse en silencio.
func TestArraysAsListCopiaLosElementosYEsInmutable(t *testing.T) {
	m := maquinaDeStubs()
	arr := &arregloDalvik{tipo: "[Ljava/lang/Object;", datos: []any{cadenaObjeto("a"), int32(2)}}
	candidatos := []string{"Ljava/util/Arrays;"}

	v, ok, err := m.intentaStub(candidatos, "asList",
		"([Ljava/lang/Object;)Ljava/util/List;", []any{arr}, nil)
	if err != nil || !ok {
		t.Fatalf("Arrays.asList: v=%v ok=%v err=%v", v, ok, err)
	}
	lista := esperaObjetoDeStub(t, v, "Ljava/util/ArrayList;")
	if len(lista.lista) != 2 {
		t.Fatalf("la lista tiene %d elementos y se esperaban 2", len(lista.lista))
	}
	if !boolDe(lista.campos["lista.inmutable"]) {
		t.Error("la lista no quedó marcada como inmutable")
	}
	arr.datos[0] = cadenaObjeto("z")
	esperaCadenaDeStub(t, lista.lista[0], "a")

	for _, caso := range []struct {
		nombre string
		proto  string
		vals   []any
	}{
		{"add", "(Ljava/lang/Object;)Z", []any{cadenaObjeto("x")}},
		{"clear", "()V", nil},
	} {
		_, ok, err := m.intentaStub([]string{"Ljava/util/ArrayList;"}, caso.nombre, caso.proto,
			caso.vals, lista)
		if !ok {
			t.Errorf("%s sobre la lista inmutable no fue atendido", caso.nombre)
			continue
		}
		var ex *excepcionDalvik
		if !errors.As(err, &ex) {
			t.Errorf("%s devolvió err=%v y se esperaba UnsupportedOperationException", caso.nombre, err)
		} else if ex.tipo != "Ljava/lang/UnsupportedOperationException;" {
			t.Errorf("%s lanzó %s y se esperaba UnsupportedOperationException", caso.nombre, ex.tipo)
		}
	}
	if len(lista.lista) != 2 {
		t.Errorf("add/clear mutaron la lista: quedan %d elementos", len(lista.lista))
	}
	if avisos := strings.Join(m.avisos, "\n"); strings.Contains(avisos, "no está en el dex ni en los stubs") {
		t.Errorf("Arrays.asList cayó en el aviso genérico: %s", avisos)
	}
}

// TestArraysCopyOfRangeRespetaLimites: copia el rango pedido, rellena con null si `hasta` pasa de
// la longitud y lanza la excepción del framework si el rango va hacia atrás o empieza antes del cero.
func TestArraysCopyOfRangeRespetaLimites(t *testing.T) {
	m := maquinaDeStubs()
	arr := &arregloDalvik{tipo: "[Ljava/lang/Object;", datos: []any{int32(1), int32(2), int32(3)}}
	candidatos := []string{"Ljava/util/Arrays;"}
	proto := "([Ljava/lang/Object;II)[Ljava/lang/Object;"

	v, ok, err := m.intentaStub(candidatos, "copyOfRange", proto,
		[]any{arr, int32(1), int32(3)}, nil)
	if err != nil || !ok {
		t.Fatalf("copyOfRange(1,3): v=%v ok=%v err=%v", v, ok, err)
	}
	copia, esArreglo := v.(*arregloDalvik)
	if !esArreglo || copia.tipo != arr.tipo || len(copia.datos) != 2 {
		t.Fatalf("la copia es %T (%v) y se esperaba un arreglo de dos elementos", v, v)
	}
	if copia.datos[0] != int32(2) || copia.datos[1] != int32(3) {
		t.Errorf("la copia trae %v y se esperaba [2 3]", copia.datos)
	}

	v, ok, err = m.intentaStub(candidatos, "copyOfRange", proto,
		[]any{arr, int32(1), int32(5)}, nil)
	if err != nil || !ok {
		t.Fatalf("copyOfRange(1,5): v=%v ok=%v err=%v", v, ok, err)
	}
	relleno := v.(*arregloDalvik)
	if len(relleno.datos) != 4 || relleno.datos[2] != nil || relleno.datos[3] != nil {
		t.Errorf("el relleno con null salió mal: %v", relleno.datos)
	}

	// Los tipos y los mensajes son los del JDK 17, medidos con CheckRange.java (y CheckNeg.java
	// para el origen negativo): un rango invertido NO es ArrayIndexOutOfBoundsException.
	casosMalos := []struct {
		vals    []any
		tipo    string
		mensaje string
	}{
		{[]any{arr, int32(-1), int32(2)}, "Ljava/lang/ArrayIndexOutOfBoundsException;",
			"arraycopy: source index -1 out of bounds for object array[3]"},
		{[]any{arr, int32(2), int32(1)}, "Ljava/lang/IllegalArgumentException;", "2 > 1"},
		{[]any{arr, int32(5), int32(6)}, "Ljava/lang/ArrayIndexOutOfBoundsException;",
			"arraycopy: length -2 is negative"},
	}
	for _, c := range casosMalos {
		v, ok, err := m.intentaStub(candidatos, "copyOfRange", proto, c.vals, nil)
		if !ok {
			t.Errorf("copyOfRange(%v) no fue atendido", c.vals)
			continue
		}
		var ex *excepcionDalvik
		if !errors.As(err, &ex) {
			t.Errorf("copyOfRange(%v) devolvió v=%v err=%v y se esperaba una excepción", c.vals, v, err)
			continue
		}
		if ex.tipo != c.tipo {
			t.Errorf("copyOfRange(%v) lanzó %s y se esperaba %s", c.vals, ex.tipo, c.tipo)
		}
		if ex.objeto != nil && ex.objeto.mensajeExcepcion != c.mensaje {
			t.Errorf("copyOfRange(%v) dijo %q y se esperaba %q", c.vals,
				ex.objeto.mensajeExcepcion, c.mensaje)
		}
	}
	if avisos := strings.Join(m.avisos, "\n"); strings.Contains(avisos, "no está en el dex ni en los stubs") {
		t.Errorf("Arrays.copyOfRange cayó en el aviso genérico: %s", avisos)
	}
}

// TestIteradorDelSetRecorreClavesOrdenadas reutiliza `clavesDelMapa`: el mismo iterador de siempre
// entrega las claves que el objeto ya guardó, en orden determinista y sin inventar ninguna.
func TestIteradorDelSetRecorreClavesOrdenadas(t *testing.T) {
	m := maquinaDeStubs()
	set := objDe("Ljava/util/Set;")
	set.campos["mapa.b"] = int32(2)
	set.campos["mapa.a"] = int32(1)

	v, ok, err := m.intentaStub([]string{"Ljava/util/Set;"}, "iterator",
		"()Ljava/util/Iterator;", nil, set)
	if err != nil || !ok {
		t.Fatalf("Set.iterator: v=%v ok=%v err=%v", v, ok, err)
	}
	it := esperaObjetoDeStub(t, v, "Ljava/util/Iterator;")
	for _, esperado := range []string{"a", "b"} {
		siguiente, ok, err := m.intentaStub([]string{"Ljava/util/Iterator;"}, "next",
			"()Ljava/lang/Object;", nil, it)
		if err != nil || !ok {
			t.Fatalf("next: v=%v ok=%v err=%v", siguiente, ok, err)
		}
		esperaCadenaDeStub(t, siguiente, esperado)
	}
	hay, ok, err := m.intentaStub([]string{"Ljava/util/Iterator;"}, "hasNext", "()Z", nil, it)
	if err != nil || !ok || hay != int32(0) {
		t.Errorf("hasNext al final devolvió %v ok=%v err=%v y se esperaba 0", hay, ok, err)
	}
	if avisos := strings.Join(m.avisos, "\n"); strings.Contains(avisos, "no está en el dex ni en los stubs") {
		t.Errorf("Set.iterator cayó en el aviso genérico: %s", avisos)
	}
}

// TestIteradorDelSetVacioNoEsNuelo falsifica el caso de Termux: un HashSet sin claves guardadas
// devuelve un iterador no nulo que no recorre nada, nunca el cero ni una clave inventada.
func TestIteradorDelSetVacioNoEsNulo(t *testing.T) {
	m := maquinaDeStubs()
	vacio := objDe("Ljava/util/HashSet;")
	v, ok, err := m.intentaStub([]string{"Ljava/util/HashSet;", "Ljava/util/Set;"},
		"iterator", "()Ljava/util/Iterator;", nil, vacio)
	if err != nil || !ok {
		t.Fatalf("iterator sobre un HashSet vacío: v=%v ok=%v err=%v", v, ok, err)
	}
	it := esperaObjetoDeStub(t, v, "Ljava/util/Iterator;")
	if it.iterando == nil || len(it.iterando) != 0 {
		t.Errorf("el iterador vacío trae %v y se esperaba una lista vacía no nula", it.iterando)
	}
	hay, ok, err := m.intentaStub([]string{"Ljava/util/Iterator;"}, "hasNext", "()Z", nil, it)
	if err != nil || !ok || hay != int32(0) {
		t.Errorf("hasNext devolvió %v ok=%v err=%v y se esperaba 0", hay, ok, err)
	}
	if avisos := strings.Join(m.avisos, "\n"); strings.Contains(avisos, "no está en el dex ni en los stubs") {
		t.Errorf("el conjunto vacío cayó en el aviso genérico: %s", avisos)
	}
}

func TestCopyOnWriteArraySetAddYIteratorSnapshot(t *testing.T) {
	m := maquinaDeStubs()
	conjunto := &objetoDalvik{clase: "Ljava/util/concurrent/CopyOnWriteArraySet;", campos: map[string]any{}, conjunto: []any{}}
	listenerUno := objDe("Landroidx/fragment/app/r;")
	listenerDos := objDe("Landroidx/fragment/app/r;")
	add := func(listener *objetoDalvik, esperado int32) {
		t.Helper()
		valor, atendida, err := m.intentaStub([]string{conjunto.clase}, "add", "(Ljava/lang/Object;)Z",
			[]any{listener}, conjunto)
		if err != nil || !atendida || valor != esperado {
			t.Fatalf("CopyOnWriteArraySet.add = %v atendida=%v err=%v; se esperaba %d", valor, atendida, err, esperado)
		}
	}
	add(listenerUno, 1)
	valorIterador, atendida, err := m.intentaStub([]string{conjunto.clase}, "iterator", "()Ljava/util/Iterator;", nil, conjunto)
	if err != nil || !atendida {
		t.Fatalf("CopyOnWriteArraySet.iterator: atendida=%v err=%v", atendida, err)
	}
	iterador := esperaObjetoDeStub(t, valorIterador, "Ljava/util/Iterator;")
	add(listenerUno, 0)
	add(listenerDos, 1)
	if len(conjunto.conjunto) != 2 {
		t.Fatalf("el conjunto guardó %d listeners; se esperaban 2", len(conjunto.conjunto))
	}
	primero, atendida, err := m.intentaStub([]string{iterador.clase}, "next", "()Ljava/lang/Object;", nil, iterador)
	if err != nil || !atendida || primero != listenerUno {
		t.Fatalf("el snapshot del iterator devolvió %v; se esperaba la primera instancia; atendida=%v err=%v", primero, atendida, err)
	}
	haySiguiente, atendida, err := m.intentaStub([]string{iterador.clase}, "hasNext", "()Z", nil, iterador)
	if err != nil || !atendida || haySiguiente != int32(0) {
		t.Errorf("el iterator COW no conservó el snapshot: hasNext=%v atendida=%v err=%v", haySiguiente, atendida, err)
	}
}

func TestCancellationExceptionDelDexEsThrowable(t *testing.T) {
	m := maquinaDeStubs()
	m.prog = &programaDalvik{clases: map[string]*claseDalvik{
		"Lt7/z0;": {nombre: "Lt7/z0;", super: "Ljava/util/concurrent/CancellationException;"},
	}}
	if !m.esThrowableDe("Lt7/z0;") {
		t.Fatal("la subclase DEX de CancellationException no se reconoce como Throwable")
	}
	for _, catch := range []string{"Ljava/util/concurrent/CancellationException;", "Ljava/lang/IllegalStateException;", "Ljava/lang/RuntimeException;", "Ljava/lang/Exception;", "Ljava/lang/Throwable;"} {
		if !m.tipoAcepta(catch, "Lt7/z0;") {
			t.Errorf("el catch %s no recibe a una CancellationException DEX", catch)
		}
	}
	if m.tipoAcepta("Ljava/lang/Error;", "Lt7/z0;") {
		t.Error("CancellationException se clasificó como Error")
	}
}

func TestThreadUncaughtExceptionHandlerExponeElErrorOriginal(t *testing.T) {
	m := maquinaDeStubs()
	m.prog = &programaDalvik{clases: map[string]*claseDalvik{}}
	hiloValor, atendida, err := m.intentaStub([]string{"Ljava/lang/Thread;"}, "currentThread",
		"()Ljava/lang/Thread;", nil, nil)
	if err != nil || !atendida {
		t.Fatalf("Thread.currentThread: atendida=%v err=%v", atendida, err)
	}
	hilo := esperaObjetoDeStub(t, hiloValor, "Ljava/lang/Thread;")
	handlerValor, atendida, err := m.intentaStub([]string{hilo.clase}, "getUncaughtExceptionHandler",
		"()Ljava/lang/Thread$UncaughtExceptionHandler;", nil, hilo)
	if err != nil || !atendida {
		t.Fatalf("Thread.getUncaughtExceptionHandler: atendida=%v err=%v", atendida, err)
	}
	handler := esperaObjetoDeStub(t, handlerValor, "Ljava/lang/ThreadGroup;")
	causa := objDe("Ljava/lang/NullPointerException;")
	causa.mensajeExcepcion = "receptor nulo"
	throwable := objDe("Ljava/lang/IllegalStateException;")
	_, atendida, err = m.intentaStub([]string{"Ljava/lang/IllegalStateException;", "Ljava/lang/Throwable;"},
		"<init>", "(Ljava/lang/String;Ljava/lang/Throwable;)V",
		[]any{cadenaObjeto("fallo original"), causa}, throwable)
	if err != nil || !atendida {
		t.Fatalf("Throwable(String, Throwable): atendida=%v err=%v", atendida, err)
	}
	_, atendida, err = m.intentaStub([]string{"Ljava/lang/Thread$UncaughtExceptionHandler;"},
		"uncaughtException", "(Ljava/lang/Thread;Ljava/lang/Throwable;)V", []any{hilo, throwable}, handler)
	if !atendida || err == nil || !strings.Contains(err.Error(), "uncaught exception on main: java.lang.IllegalStateException: fallo original (caused by java.lang.NullPointerException: receptor nulo)") {
		t.Fatalf("el handler no expuso la excepción original: atendida=%v err=%v", atendida, err)
	}
}

func TestExceptionInInitializerErrorDexPreservesThrowableCause(t *testing.T) {
	m := maquinaDeStubs()
	m.prog = &programaDalvik{clases: map[string]*claseDalvik{}}
	cause := objDe("Ljava/lang/NoSuchFieldException;")
	cause.mensajeExcepcion = "artMethod"
	wrapped := objDe("Ljava/lang/ExceptionInInitializerError;")
	_, atendida, err := m.intentaStub([]string{"Ljava/lang/ExceptionInInitializerError;", "Ljava/lang/Throwable;"},
		"<init>", "(Ljava/lang/Throwable;)V", []any{cause}, wrapped)
	if err != nil || !atendida {
		t.Fatalf("ExceptionInInitializerError(Throwable): atendida=%v err=%v", atendida, err)
	}
	if got := wrapped.campos["Ljava/lang/Throwable;.cause"]; got != cause {
		t.Fatalf("ExceptionInInitializerError perdió la causa DEX: got=%v want=%v", got, cause)
	}
	if got := wrapped.campos["Ljava/lang/ExceptionInInitializerError;.exception"]; got != cause {
		t.Fatalf("ExceptionInInitializerError.getException no tendría su causa: got=%v want=%v", got, cause)
	}
	if wrapped.mensajeExcepcion != "java.lang.NoSuchFieldException: artMethod" {
		t.Fatalf("ExceptionInInitializerError message = %q", wrapped.mensajeExcepcion)
	}
}

func TestHandlerPostDevuelveTrueAlEncolarRunnable(t *testing.T) {
	m := maquinaDeStubs()
	handler := objDe("Landroid/os/Handler;")
	primero := objDe("Lfixture/Tarea;")
	segundo := objDe("Lfixture/Tarea;")

	valor, ok, err := m.intentaStub([]string{handler.clase}, "post",
		"(Ljava/lang/Runnable;)Z", []any{primero}, handler)
	if err != nil || !ok || valor != int32(1) {
		t.Fatalf("Handler.post: valor=%v ok=%v err=%v; se esperaba true", valor, ok, err)
	}
	if len(m.cola) != 1 || m.cola[0].runnable != primero || m.cola[0].instante != 0 {
		t.Fatalf("Handler.post no dejó la tarea aceptada en cola: %+v", m.cola)
	}

	valor, ok, err = m.intentaStub([]string{handler.clase}, "postDelayed",
		"(Ljava/lang/Runnable;J)Z", []any{segundo, int64(25)}, handler)
	if err != nil || !ok || valor != int32(1) {
		t.Fatalf("Handler.postDelayed: valor=%v ok=%v err=%v; se esperaba true", valor, ok, err)
	}
	if len(m.cola) != 2 || m.cola[1].runnable != segundo || m.cola[1].instante != 25 {
		t.Fatalf("Handler.postDelayed no guardó el retraso solicitado: %+v", m.cola)
	}
}

func TestRuntimeYLooperSinteticosConservanIdentidadYValoresPorDefecto(t *testing.T) {
	m := maquinaDeStubs()

	looperA, ok, err := m.intentaStub([]string{"Landroid/os/Looper;"}, "getMainLooper",
		"()Landroid/os/Looper;", nil, nil)
	if err != nil || !ok {
		t.Fatalf("Looper.getMainLooper: ok=%v err=%v", ok, err)
	}
	looperB, ok, err := m.intentaStub([]string{"Landroid/os/Looper;"}, "myLooper",
		"()Landroid/os/Looper;", nil, nil)
	if err != nil || !ok || looperA != looperB {
		t.Fatalf("Looper.myLooper no conservó la identidad principal: a=%p b=%p ok=%v err=%v",
			looperA, looperB, ok, err)
	}
	handler := objDe("Landroid/os/Handler;")
	if _, ok, err := m.intentaStub([]string{handler.clase}, "<init>",
		"(Landroid/os/Looper;)V", []any{looperA}, handler); err != nil || !ok {
		t.Fatalf("Handler(Looper): ok=%v err=%v", ok, err)
	}
	looperHandler, ok, err := m.intentaStub([]string{handler.clase}, "getLooper",
		"()Landroid/os/Looper;", nil, handler)
	if err != nil || !ok || looperHandler != looperA {
		t.Fatalf("Handler.getLooper no devolvió su Looper: %p != %p; ok=%v err=%v",
			looperHandler, looperA, ok, err)
	}

	runtimeA, ok, err := m.intentaStub([]string{"Ljava/lang/Runtime;"}, "getRuntime",
		"()Ljava/lang/Runtime;", nil, nil)
	if err != nil || !ok {
		t.Fatalf("Runtime.getRuntime: ok=%v err=%v", ok, err)
	}
	runtimeB, ok, err := m.intentaStub([]string{"Ljava/lang/Runtime;"}, "getRuntime",
		"()Ljava/lang/Runtime;", nil, nil)
	if err != nil || !ok || runtimeA != runtimeB {
		t.Fatalf("Runtime.getRuntime no conservó la identidad: %p != %p; ok=%v err=%v",
			runtimeA, runtimeB, ok, err)
	}
	cores, ok, err := m.intentaStub([]string{"Ljava/lang/Runtime;"}, "availableProcessors",
		"()I", nil, runtimeA)
	if err != nil || !ok || cores != int32(1) {
		t.Fatalf("Runtime.availableProcessors: cores=%v ok=%v err=%v", cores, ok, err)
	}

	porDefecto, ok, err := m.intentaStub([]string{"Ljava/lang/System;"}, "getProperty",
		"(Ljava/lang/String;Ljava/lang/String;)Ljava/lang/String;",
		[]any{cadenaObjeto("kotlinx.coroutines.scheduler.core.pool.size"), cadenaObjeto("1")}, nil)
	if err != nil || !ok || textoDe(porDefecto) != "1" {
		t.Fatalf("System.getProperty con default: valor=%v ok=%v err=%v", porDefecto, ok, err)
	}

	segundosA, err := m.leeEstatico(dexField{owner: "Ljava/util/concurrent/TimeUnit;", name: "SECONDS",
		typeOf: "Ljava/util/concurrent/TimeUnit;"})
	if err != nil {
		t.Fatalf("TimeUnit.SECONDS: %v", err)
	}
	segundosB, err := m.leeEstatico(dexField{owner: "Ljava/util/concurrent/TimeUnit;", name: "SECONDS",
		typeOf: "Ljava/util/concurrent/TimeUnit;"})
	if err != nil || segundosA != segundosB {
		t.Fatalf("TimeUnit.SECONDS no conservó identidad: %p != %p; err=%v", segundosA, segundosB, err)
	}
	nanos, ok, err := m.intentaStub([]string{"Ljava/util/concurrent/TimeUnit;"}, "toNanos",
		"(J)J", []any{int64(60)}, segundosA)
	if err != nil || !ok || nanos != int64(60_000_000_000) {
		t.Fatalf("TimeUnit.SECONDS.toNanos: valor=%v ok=%v err=%v", nanos, ok, err)
	}
	maximo := int64(^uint64(0) >> 1)
	nanos, ok, err = m.intentaStub([]string{"Ljava/util/concurrent/TimeUnit;"}, "toNanos",
		"(J)J", []any{maximo}, segundosA)
	if err != nil || !ok || nanos != maximo {
		t.Fatalf("TimeUnit.toNanos no saturó el desbordamiento: valor=%v ok=%v err=%v", nanos, ok, err)
	}

	boxed, ok, err := m.intentaStub([]string{"Ljava/lang/Long;"}, "getLong",
		"(Ljava/lang/String;J)Ljava/lang/Long;",
		[]any{cadenaObjeto("kotlinx.coroutines.DefaultExecutor.keepAlive"), int64(1000)}, nil)
	if err != nil || !ok {
		t.Fatalf("Long.getLong: ok=%v err=%v", ok, err)
	}
	longValue, ok, err := m.intentaStub([]string{"Ljava/lang/Long;"}, "longValue", "()J", nil, boxed)
	if err != nil || !ok || longValue != int64(1000) {
		t.Fatalf("Long.longValue: valor=%v ok=%v err=%v", longValue, ok, err)
	}
}

func TestCollectionsModelaSingletonRemoveAllYSynchronizedMap(t *testing.T) {
	m := maquinaDeStubs()
	valores := &objetoDalvik{clase: "Ljava/util/ArrayList;", campos: map[string]any{}, lista: []any{
		cadenaObjeto("uno"), cadenaObjeto("dos"), cadenaObjeto("tres"),
	}}
	mapa := objDe("Ljava/util/HashMap;")
	mapaSincronizado, ok, err := m.intentaStub([]string{"Ljava/util/Collections;"}, "synchronizedMap",
		"(Ljava/util/Map;)Ljava/util/Map;", []any{mapa}, nil)
	if err != nil || !ok || mapaSincronizado != mapa {
		t.Fatalf("Collections.synchronizedMap no conservó el Map: resultado=%p mapa=%p ok=%v err=%v",
			mapaSincronizado, mapa, ok, err)
	}

	singleton, ok, err := m.intentaStub([]string{"Ljava/util/Collections;"}, "singleton",
		"(Ljava/lang/Object;)Ljava/util/Set;", []any{valores.lista[1]}, nil)
	if err != nil || !ok {
		t.Fatalf("Collections.singleton: ok=%v err=%v", ok, err)
	}
	set := esperaObjetoDeStub(t, singleton, "Ljava/util/Collections$SingletonSet;")
	iterador, ok, err := m.intentaStub([]string{set.clase}, "iterator", "()Ljava/util/Iterator;", nil, set)
	if err != nil || !ok {
		t.Fatalf("SingletonSet.iterator: ok=%v err=%v", ok, err)
	}
	item, ok, err := m.intentaStub([]string{"Ljava/util/Iterator;"}, "next", "()Ljava/lang/Object;", nil, iterador)
	if err != nil || !ok || item != valores.lista[1] {
		t.Fatalf("SingletonSet.iterator.next: item=%p esperado=%p ok=%v err=%v", item, valores.lista[1], ok, err)
	}

	cambio, ok, err := m.intentaStub([]string{"Ljava/util/Collection;"}, "removeAll",
		"(Ljava/util/Collection;)Z", []any{set}, valores)
	if err != nil || !ok || cambio != int32(1) || len(valores.lista) != 2 ||
		textoDe(valores.lista[0]) != "uno" || textoDe(valores.lista[1]) != "tres" {
		t.Fatalf("Collection.removeAll: cambio=%v lista=%v ok=%v err=%v", cambio, valores.lista, ok, err)
	}
}

func TestReflexionInstanciaClaseDexConConstructorPublico(t *testing.T) {
	const descriptor = "Lkotlin/internal/Fixture;"
	d := &dexFile{}
	constructor := &metodoDalvik{nombre: "<init>", proto: "()V", retorno: "V", acceso: 0x0001,
		dex: d, item: &codeItem{registersSize: 1, insSize: 1, insnsSize: 1, insns: []uint16{0x000e}}}
	clase := &claseDalvik{nombre: descriptor, super: "Ljava/lang/Object;", acceso: 0x0001,
		metodos: map[string]*metodoDalvik{"<init>()V": constructor}}
	prog := &programaDalvik{dex: d, clases: map[string]*claseDalvik{descriptor: clase}}
	m := nuevaMaquina(prog, nil)
	literal := &objetoDalvik{clase: "Ljava/lang/Class;", campos: map[string]any{
		"Ljava/lang/Class;.$tipo": descriptor,
	}}
	instancia, ok, err := m.intentaStub([]string{"Ljava/lang/Class;"}, "newInstance",
		"()Ljava/lang/Object;", nil, literal)
	if err != nil || !ok {
		t.Fatalf("Class.newInstance: ok=%v err=%v", ok, err)
	}
	objeto := esperaObjetoDeStub(t, instancia, descriptor)
	if objeto == nil || clase.clinitEstado != 2 {
		t.Fatalf("Class.newInstance no creó la instancia o inicializó la clase: objeto=%v estado=%d",
			objeto, clase.clinitEstado)
	}

	loaderA, ok, err := m.intentaStub([]string{"Ljava/lang/Class;"}, "getClassLoader",
		"()Ljava/lang/ClassLoader;", nil, literal)
	if err != nil || !ok {
		t.Fatalf("Class.getClassLoader: ok=%v err=%v", ok, err)
	}
	loaderB, ok, err := m.intentaStub([]string{"Ljava/lang/Class;"}, "getClassLoader",
		"()Ljava/lang/ClassLoader;", nil, literal)
	if err != nil || !ok || loaderA != loaderB {
		t.Fatalf("Class.getClassLoader no conservó el cargador de la APK: %p != %p; ok=%v err=%v",
			loaderA, loaderB, ok, err)
	}
}

func TestReflectionReadsAndWritesFieldsDeclaredInDex(t *testing.T) {
	d := dexDeFuentes(t, fuenteJava{nombre: "Campos.java", contenido: "package com.ejemplo;\n" +
		"public class Campos { private String nombre; private static int contador; }\n"})
	dex, err := readDex(d)
	if err != nil {
		t.Fatal(err)
	}
	prog, err := cargaPrograma(dex)
	if err != nil {
		t.Fatalf("cargar clase de prueba: %v", err)
	}
	m := nuevaMaquina(prog, nil)
	const descriptor = "Lcom/ejemplo/Campos;"
	clase := &objetoDalvik{clase: "Ljava/lang/Class;", campos: map[string]any{
		"Ljava/lang/Class;.$tipo": descriptor,
	}}
	lectura := func(campo string) *objetoDalvik {
		t.Helper()
		valor, ok, err := m.intentaStub([]string{"Ljava/lang/Class;"}, "getDeclaredField",
			"(Ljava/lang/String;)Ljava/lang/reflect/Field;", []any{cadenaObjeto(campo)}, clase)
		if err != nil || !ok {
			t.Fatalf("Class.getDeclaredField(%q): ok=%v err=%v", campo, ok, err)
		}
		field, ok := valor.(*objetoDalvik)
		if !ok || field.clase != "Ljava/lang/reflect/Field;" {
			t.Fatalf("getDeclaredField(%q) devolvió %T (%v)", campo, valor, valor)
		}
		if _, ok, err := m.intentaStub([]string{"Ljava/lang/reflect/Field;"}, "setAccessible",
			"(Z)V", []any{int32(1)}, field); err != nil || !ok {
			t.Fatalf("Field.setAccessible(%q): ok=%v err=%v", campo, ok, err)
		}
		return field
	}
	instancia := &objetoDalvik{clase: descriptor, campos: map[string]any{
		descriptor + ".nombre": cadenaObjeto("Ana"),
	}}
	campoNombre := lectura("nombre")
	valor, ok, err := m.intentaStub([]string{"Ljava/lang/reflect/Field;"}, "get",
		"(Ljava/lang/Object;)Ljava/lang/Object;", []any{instancia}, campoNombre)
	if err != nil || !ok || textoDe(valor) != "Ana" {
		t.Fatalf("Field.get(nombre) = %v, ok=%v err=%v", valor, ok, err)
	}
	nuevoNombre := cadenaObjeto("Grace")
	if _, ok, err = m.intentaStub([]string{"Ljava/lang/reflect/Field;"}, "set",
		"(Ljava/lang/Object;Ljava/lang/Object;)V", []any{instancia, nuevoNombre}, campoNombre); err != nil || !ok {
		t.Fatalf("Field.set(nombre): ok=%v err=%v", ok, err)
	}
	if instancia.campos[descriptor+".nombre"] != nuevoNombre {
		t.Fatal("Field.set no escribió el campo privado de la instancia")
	}
	campoContador := lectura("contador")
	valor, ok, err = m.intentaStub([]string{"Ljava/lang/reflect/Field;"}, "get",
		"(Ljava/lang/Object;)Ljava/lang/Object;", []any{int32(0)}, campoContador)
	if err != nil || !ok {
		t.Fatalf("Field.get(contador): ok=%v err=%v", ok, err)
	}
	contador, ok := valor.(*objetoDalvik)
	if !ok || contador.clase != "Ljava/lang/Integer;" || contador.campos["Ljava/lang/Integer;.value"] != int32(0) {
		t.Fatalf("Field.get no boxeó el campo int estático: %#v", valor)
	}
	nuevoContador := &objetoDalvik{clase: "Ljava/lang/Integer;", campos: map[string]any{
		"Ljava/lang/Integer;.value": int32(12),
	}}
	if _, ok, err = m.intentaStub([]string{"Ljava/lang/reflect/Field;"}, "set",
		"(Ljava/lang/Object;Ljava/lang/Object;)V", []any{int32(0), nuevoContador}, campoContador); err != nil || !ok {
		t.Fatalf("Field.set(contador): ok=%v err=%v", ok, err)
	}
	if got := prog.clases[descriptor].estaticos[descriptor+".contador"]; got != int32(12) {
		t.Fatalf("Field.set no escribió el campo estático: %v", got)
	}
}

func TestReflectionWrapsVirtualFileDescriptorForTermux(t *testing.T) {
	m := maquinaDeStubs()
	class := &objetoDalvik{clase: "Ljava/lang/Class;", campos: map[string]any{
		"Ljava/lang/Class;.$tipo": "Ljava/io/FileDescriptor;",
	}}
	fieldValue, ok, err := m.intentaStub([]string{"Ljava/lang/Class;"}, "getDeclaredField",
		"(Ljava/lang/String;)Ljava/lang/reflect/Field;", []any{cadenaObjeto("descriptor")}, class)
	if err != nil || !ok {
		t.Fatalf("FileDescriptor.getDeclaredField(descriptor): ok=%v err=%v", ok, err)
	}
	field := esperaObjetoDeStub(t, fieldValue, "Ljava/lang/reflect/Field;")
	if field.campos["reflection.field.type"] != "I" || field.campos["reflection.field.static"] != false {
		t.Fatalf("FileDescriptor.descriptor reflection metadata=%v", field.campos)
	}
	if _, ok, err := m.intentaStub([]string{"Ljava/lang/reflect/Field;"}, "setAccessible", "(Z)V",
		[]any{int32(1)}, field); err != nil || !ok {
		t.Fatalf("FileDescriptor.descriptor.setAccessible: ok=%v err=%v", ok, err)
	}
	fileDescriptor := &objetoDalvik{clase: "Ljava/io/FileDescriptor;", campos: map[string]any{}}
	if _, ok, err := m.intentaStub([]string{"Ljava/lang/reflect/Field;"}, "setInt",
		"(Ljava/lang/Object;I)V", []any{fileDescriptor, int32(64)}, field); err != nil || !ok {
		t.Fatalf("FileDescriptor.descriptor.setInt: ok=%v err=%v", ok, err)
	}
	value, ok, err := m.intentaStub([]string{"Ljava/lang/reflect/Field;"}, "getInt",
		"(Ljava/lang/Object;)I", []any{fileDescriptor}, field)
	if err != nil || !ok || value != int32(64) {
		t.Fatalf("FileDescriptor.descriptor.getInt=%v ok=%v err=%v; want 64", value, ok, err)
	}
}

func TestReflectionApplicationInfoSeInfoVirtual(t *testing.T) {
	m := nuevaMaquina(&programaDalvik{clases: map[string]*claseDalvik{}}, nil)
	clase := &objetoDalvik{clase: "Ljava/lang/Class;", campos: map[string]any{
		"Ljava/lang/Class;.$tipo": "Landroid/content/pm/ApplicationInfo;",
	}}
	const valorEsperado = "default:targetSdkVersion=28:complete"
	info := &objetoDalvik{clase: "Landroid/content/pm/ApplicationInfo;", campos: map[string]any{
		"Landroid/content/pm/ApplicationInfo;.seInfo":     cadenaObjeto(valorEsperado),
		"Landroid/content/pm/ApplicationInfo;.seinfo":     cadenaObjeto(valorEsperado),
		"Landroid/content/pm/ApplicationInfo;.seInfoUser": cadenaObjeto(valorEsperado),
	}}
	for _, nombre := range []string{"seInfo", "seinfo", "seInfoUser"} {
		fieldValue, ok, err := m.intentaStub([]string{"Ljava/lang/Class;"}, "getDeclaredField",
			"(Ljava/lang/String;)Ljava/lang/reflect/Field;", []any{cadenaObjeto(nombre)}, clase)
		if err != nil || !ok {
			t.Fatalf("ApplicationInfo.getDeclaredField(%s): ok=%v err=%v", nombre, ok, err)
		}
		field := esperaObjetoDeStub(t, fieldValue, "Ljava/lang/reflect/Field;")
		if _, ok, err = m.intentaStub([]string{"Ljava/lang/reflect/Field;"}, "setAccessible",
			"(Z)V", []any{int32(1)}, field); err != nil || !ok {
			t.Fatalf("ApplicationInfo.%s.setAccessible: ok=%v err=%v", nombre, ok, err)
		}
		valor, ok, err := m.intentaStub([]string{"Ljava/lang/reflect/Field;"}, "get",
			"(Ljava/lang/Object;)Ljava/lang/Object;", []any{info}, field)
		if err != nil || !ok || textoDe(valor) != valorEsperado {
			t.Fatalf("ApplicationInfo.%s reflection = %v, ok=%v err=%v", nombre, valor, ok, err)
		}
	}
}

func TestRuntimeExecUsaProcesoVirtualYConservaStreamsYPID(t *testing.T) {
	m := nuevaMaquina(&programaDalvik{clases: map[string]*claseDalvik{}}, nil)
	comando := &arregloDalvik{tipo: "[Ljava/lang/String;", datos: []any{
		cadenaObjeto("/system/bin/sh"), cadenaObjeto("-c"), cadenaObjeto("printf guest"),
	}}
	entorno := &arregloDalvik{tipo: "[Ljava/lang/String;", datos: []any{}}
	directorio := &objetoDalvik{clase: "Ljava/io/File;", campos: map[string]any{"file.ruta": "/"}}
	valor, ok, err := m.intentaStub([]string{"Ljava/lang/Runtime;"}, "exec",
		"([Ljava/lang/String;[Ljava/lang/String;Ljava/io/File;)Ljava/lang/Process;",
		[]any{comando, entorno, directorio}, m.runtimeSintetico())
	if err != nil || !ok {
		t.Fatalf("Runtime.exec: ok=%v err=%v", ok, err)
	}
	proceso := esperaObjetoDeStub(t, valor, "Ljava/lang/ProcessImpl;")
	clase, ok, err := m.intentaStub([]string{"Ljava/lang/Object;"}, "getClass",
		"()Ljava/lang/Class;", nil, proceso)
	if err != nil || !ok {
		t.Fatalf("Process.getClass: ok=%v err=%v", ok, err)
	}
	fieldValue, ok, err := m.intentaStub([]string{"Ljava/lang/Class;"}, "getDeclaredField",
		"(Ljava/lang/String;)Ljava/lang/reflect/Field;", []any{cadenaObjeto("pid")}, clase)
	if err != nil || !ok {
		t.Fatalf("ProcessImpl.getDeclaredField(pid): ok=%v err=%v", ok, err)
	}
	field := esperaObjetoDeStub(t, fieldValue, "Ljava/lang/reflect/Field;")
	if _, ok, err = m.intentaStub([]string{"Ljava/lang/reflect/Field;"}, "setAccessible",
		"(Z)V", []any{int32(1)}, field); err != nil || !ok {
		t.Fatalf("Field.setAccessible(pid): ok=%v err=%v", ok, err)
	}
	pid, ok, err := m.intentaStub([]string{"Ljava/lang/reflect/Field;"}, "getInt",
		"(Ljava/lang/Object;)I", []any{proceso}, field)
	if err != nil || !ok || pid != int32(10000) {
		t.Fatalf("Field.getInt(pid) = %v, ok=%v err=%v", pid, ok, err)
	}
	streamValue, ok, err := m.intentaStub([]string{"Ljava/lang/Process;"}, "getInputStream",
		"()Ljava/io/InputStream;", nil, proceso)
	if err != nil || !ok {
		t.Fatalf("Process.getInputStream: ok=%v err=%v", ok, err)
	}
	stream := esperaObjetoDeStub(t, streamValue, "Ljava/io/ByteArrayInputStream;")
	bytes := &arregloDalvik{tipo: "[B", datos: make([]any, 16)}
	read, ok, err := m.intentaStub([]string{"Ljava/io/InputStream;"}, "read",
		"([B)I", []any{bytes}, stream)
	if err != nil || !ok || read != int32(5) {
		t.Fatalf("InputStream.read = %v, ok=%v err=%v; want five bytes", read, ok, err)
	}
	stdout, err := bytesDeArregloDalvik(&arregloDalvik{tipo: "[B", datos: bytes.datos[:5]})
	if err != nil {
		t.Fatal(err)
	}
	if got, want := string(stdout[:5]), "guest"; got != want {
		t.Fatalf("virtual process stdout = %q, want %q", got, want)
	}
	status, ok, err := m.intentaStub([]string{"Ljava/lang/Process;"}, "waitFor", "()I", nil, proceso)
	if err != nil || !ok || status != int32(0) {
		t.Fatalf("Process.waitFor = %v, ok=%v err=%v", status, ok, err)
	}
	builder := &objetoDalvik{clase: "Ljava/lang/ProcessBuilder;", campos: map[string]any{}}
	if _, ok, err = m.intentaStub([]string{"Ljava/lang/ProcessBuilder;"}, "<init>",
		"([Ljava/lang/String;)V", []any{&arregloDalvik{tipo: "[Ljava/lang/String;", datos: []any{}}}, builder); err != nil || !ok {
		t.Fatalf("ProcessBuilder.<init>: ok=%v err=%v", ok, err)
	}
	command := &arregloDalvik{tipo: "[Ljava/lang/String;", datos: []any{
		cadenaObjeto("/system/bin/sh"), cadenaObjeto("-c"), cadenaObjeto("printf builder"),
	}}
	if _, ok, err = m.intentaStub([]string{"Ljava/lang/ProcessBuilder;"}, "command",
		"([Ljava/lang/String;)Ljava/lang/ProcessBuilder;", []any{command}, builder); err != nil || !ok {
		t.Fatalf("ProcessBuilder.command: ok=%v err=%v", ok, err)
	}
	if _, ok, err = m.intentaStub([]string{"Ljava/lang/ProcessBuilder;"}, "redirectErrorStream",
		"(Z)Ljava/lang/ProcessBuilder;", []any{int32(1)}, builder); err != nil || !ok {
		t.Fatalf("ProcessBuilder.redirectErrorStream: ok=%v err=%v", ok, err)
	}
	builtProcess, ok, err := m.intentaStub([]string{"Ljava/lang/ProcessBuilder;"}, "start",
		"()Ljava/lang/Process;", nil, builder)
	if err != nil || !ok {
		t.Fatalf("ProcessBuilder.start: ok=%v err=%v", ok, err)
	}
	built := esperaObjetoDeStub(t, builtProcess, "Ljava/lang/ProcessImpl;")
	if got := string(built.campos["process.stdout"].([]byte)); got != "builder" {
		t.Fatalf("ProcessBuilder stdout = %q, want builder", got)
	}
}

func TestRuntimeExecEjecutaELFTermuxConLibcInvitadoReal(t *testing.T) {
	termuxPath := os.Getenv("APKC_TERMUX_UPDATE_ALTERNATIVES_FIXTURE")
	libcPath := os.Getenv("APKC_ANDROID_BIONIC_LIBC_FIXTURE")
	if termuxPath == "" || libcPath == "" {
		t.Skip("set real Termux update-alternatives and Android Bionic libc fixtures to test Runtime.exec ELF linking")
	}
	termux, err := os.ReadFile(termuxPath)
	if err != nil {
		t.Fatal(err)
	}
	libc, err := os.ReadFile(libcPath)
	if err != nil {
		t.Fatal(err)
	}
	const prefix = "/data/data/com.termux/files/usr"
	binary := prefix + "/bin/update-alternatives"
	libcGuestPath := prefix + "/lib/libc.so"
	m := maquinaDeStubs()
	m.apkPackage = "com.termux"
	m.rom = &romDalvik{arbol: make(map[string]*romNodo)}
	for _, directory := range []string{"/data", "/data/data", "/data/data/com.termux",
		"/data/data/com.termux/files", prefix, prefix + "/bin", prefix + "/lib", prefix + "/home",
		prefix + "/etc", prefix + "/etc/alternatives", prefix + "/var", prefix + "/var/lib",
		prefix + "/var/lib/dpkg", prefix + "/var/lib/dpkg/alternatives", prefix + "/var/log"} {
		m.rom.pone(directory, true, "")
	}
	m.rom.poneBinario(binary, termux)
	m.rom.arbol[binary].modo = 0o755
	m.rom.poneBinario(libcGuestPath, libc)
	nano := prefix + "/bin/nano"
	m.rom.pone(nano, false, "#!/system/bin/sh\n")
	m.rom.arbol[nano].modo = 0o755

	command := &arregloDalvik{tipo: "[Ljava/lang/String;", datos: []any{
		cadenaObjeto(binary), cadenaObjeto("--help"),
	}}
	environment := &arregloDalvik{tipo: "[Ljava/lang/String;", datos: []any{
		cadenaObjeto("HOME=" + prefix + "/home"), cadenaObjeto("PREFIX=" + prefix),
		cadenaObjeto("PATH=" + prefix + "/bin"),
	}}
	workingDirectory := &objetoDalvik{clase: "Ljava/io/File;", campos: map[string]any{"file.ruta": prefix}}
	value, ok, err := m.intentaStub([]string{"Ljava/lang/Runtime;"}, "exec",
		"([Ljava/lang/String;[Ljava/lang/String;Ljava/io/File;)Ljava/lang/Process;",
		[]any{command, environment, workingDirectory}, m.runtimeSintetico())
	if err != nil || !ok {
		t.Fatalf("Runtime.exec real guest ELF: ok=%v err=%v", ok, err)
	}
	process := esperaObjetoDeStub(t, value, "Ljava/lang/ProcessImpl;")
	gotExitCode, ok := process.campos["process.exitCode"].(int32)
	if !ok || gotExitCode != 0 {
		t.Fatalf("Termux Runtime.exec exit code=%v stdout=%q stderr=%q", process.campos["process.exitCode"],
			process.campos["process.stdout"], process.campos["process.stderr"])
	}
	stdout, _ := process.campos["process.stdout"].([]byte)
	stderr, _ := process.campos["process.stderr"].([]byte)
	if !strings.Contains(string(stdout), "Usage: update-alternatives") || len(stderr) != 0 {
		t.Fatalf("Termux Runtime.exec streams: stdout=%q stderr=%q", stdout, stderr)
	}
	if len(m.virtualProcesses) != 1 || m.virtualProcesses[0].Steps < 12_000 || m.virtualProcesses[0].ExitCode != 0 {
		t.Fatalf("Runtime.exec process evidence=%+v; want one successful process with ARM64 execution steps", m.virtualProcesses)
	}
	builder := &objetoDalvik{clase: "Ljava/lang/ProcessBuilder;", campos: map[string]any{
		"processBuilder.command":   command,
		"processBuilder.directory": workingDirectory,
	}}
	builtValue, ok, err := m.intentaStub([]string{"Ljava/lang/ProcessBuilder;"}, "start",
		"()Ljava/lang/Process;", nil, builder)
	if err != nil || !ok {
		t.Fatalf("ProcessBuilder.start real guest ELF: ok=%v err=%v", ok, err)
	}
	built := esperaObjetoDeStub(t, builtValue, "Ljava/lang/ProcessImpl;")
	builtStdout, _ := built.campos["process.stdout"].([]byte)
	builtExit, _ := built.campos["process.exitCode"].(int32)
	if builtExit != 0 || !strings.Contains(string(builtStdout), "Usage: update-alternatives") ||
		len(m.virtualProcesses) != 2 || m.virtualProcesses[1].Steps < 12_000 {
		t.Fatalf("ProcessBuilder.start result: exit=%d stdout=%q history=%+v", builtExit, builtStdout, m.virtualProcesses)
	}
	installCommand := &arregloDalvik{tipo: "[Ljava/lang/String;", datos: []any{
		cadenaObjeto(binary), cadenaObjeto("--install"), cadenaObjeto(prefix + "/bin/editor"),
		cadenaObjeto("editor"), cadenaObjeto(nano), cadenaObjeto("20"),
	}}
	installedValue, ok, err := m.intentaStub([]string{"Ljava/lang/Runtime;"}, "exec",
		"([Ljava/lang/String;[Ljava/lang/String;Ljava/io/File;)Ljava/lang/Process;",
		[]any{installCommand, environment, workingDirectory}, m.runtimeSintetico())
	if err != nil || !ok {
		t.Fatalf("Runtime.exec real Termux --install: ok=%v err=%v", ok, err)
	}
	installed := esperaObjetoDeStub(t, installedValue, "Ljava/lang/ProcessImpl;")
	installExit, _ := installed.campos["process.exitCode"].(int32)
	installStdout, _ := installed.campos["process.stdout"].([]byte)
	installStderr, _ := installed.campos["process.stderr"].([]byte)
	wantInstallOutput := "update-alternatives: using " + nano + " to provide " + prefix + "/bin/editor (editor) in auto mode\n"
	if installExit != 0 || string(installStdout) != wantInstallOutput || len(installStderr) != 0 {
		t.Fatalf("Runtime.exec --install result: exit=%d stdout=%q stderr=%q", installExit, installStdout, installStderr)
	}
	filesystem := filesystemVirtualDalvik{maquina: m}
	contents, readErr := filesystem.ReadProcessFile(prefix + "/var/lib/dpkg/alternatives/editor")
	if readErr != nil || len(contents) != 94 {
		t.Fatalf("Runtime.exec persisted alternatives state with %d bytes, err=%v; want 94", len(contents), readErr)
	}
	logContents, readErr := filesystem.ReadProcessFile(prefix + "/var/log/alternatives.log")
	wantLog := "update-alternatives 2023-11-14 22:13:20: run with --install " +
		prefix + "/bin/editor editor " + nano + " 20\n" +
		"update-alternatives 2023-11-14 22:13:20: link group editor updated to point to " + nano + "\n"
	if readErr != nil || string(logContents) != wantLog {
		t.Fatalf("Runtime.exec persisted alternatives log %q, err=%v; want deterministic guest-clock entries %q",
			logContents, readErr, wantLog)
	}
	wantLinks := map[string]string{
		prefix + "/etc/alternatives/editor": prefix + "/bin/nano",
		prefix + "/bin/editor":              prefix + "/etc/alternatives/editor",
	}
	for guestPath, target := range wantLinks {
		if got := m.rom.arbol[guestPath]; got == nil || got.enlace != target {
			t.Fatalf("Runtime.exec symlink %q = %+v; want target %q", guestPath, got, target)
		}
	}
	if len(m.virtualProcesses) != 3 || m.virtualProcesses[2].ExitCode != 0 || m.virtualProcesses[2].Steps < 100_000 {
		t.Fatalf("Runtime.exec --install evidence=%+v", m.virtualProcesses)
	}
	t.Logf("Java Runtime.exec and ProcessBuilder.start ran real Termux PIE plus Bionic libc: --help %d bytes, --install %d ARM64 instructions and persisted %d guest links",
		len(stdout), m.virtualProcesses[2].Steps, len(wantLinks))
}

// TestReflexionKotlinEncuentraAddSuppressed comprueba la ruta que Kotlin ExceptionsKt
// ejecuta en la inicialización del APK Watch: Class.getMethods localiza addSuppressed y
// Method.invoke lo aplica al Throwable real.
func TestReflexionKotlinEncuentraAddSuppressed(t *testing.T) {
	m := maquinaDeStubs()
	m.prog = &programaDalvik{clases: map[string]*claseDalvik{}}
	claseVersion := &objetoDalvik{clase: "Ljava/lang/Class;", campos: map[string]any{
		"Ljava/lang/Class;.$tipo": "Landroid/os/Build$VERSION;",
	}}
	campoVersion, ok, err := m.intentaStub([]string{"Ljava/lang/Class;"}, "getField",
		"(Ljava/lang/String;)Ljava/lang/reflect/Field;", []any{cadenaObjeto("SDK_INT")}, claseVersion)
	if err != nil || !ok {
		t.Fatalf("Build.VERSION.getField(SDK_INT): ok=%v err=%v", ok, err)
	}
	valorVersion, ok, err := m.intentaStub([]string{"Ljava/lang/reflect/Field;"}, "get",
		"(Ljava/lang/Object;)Ljava/lang/Object;", []any{int32(0)}, esperaObjetoDeStub(t, campoVersion, "Ljava/lang/reflect/Field;"))
	if err != nil || !ok {
		t.Fatalf("Field.get(SDK_INT): ok=%v err=%v", ok, err)
	}
	version := esperaObjetoDeStub(t, valorVersion, "Ljava/lang/Integer;")
	if _, ok := version.campos["Ljava/lang/Integer;.value"].(int32); !ok {
		t.Fatalf("SDK_INT no se devolvió como Integer boxeado: %#v", version.campos)
	}
	claseThrowable := &objetoDalvik{clase: "Ljava/lang/Class;", campos: map[string]any{
		"Ljava/lang/Class;.$tipo": "Ljava/lang/Throwable;",
	}}
	metodos, ok, err := m.intentaStub([]string{"Ljava/lang/Class;"}, "getMethods",
		"()[Ljava/lang/reflect/Method;", nil, claseThrowable)
	if err != nil || !ok {
		t.Fatalf("Class.getMethods: ok=%v err=%v", ok, err)
	}
	arr := esperaArregloDeStub(t, metodos, "[Ljava/lang/reflect/Method;")
	if len(arr.datos) != 1 {
		t.Fatalf("se esperó un Method soportado, se recibieron %d", len(arr.datos))
	}
	metodo := esperaObjetoDeStub(t, arr.datos[0], "Ljava/lang/reflect/Method;")
	nombre, ok, err := m.intentaStub([]string{"Ljava/lang/reflect/Method;"}, "getName",
		"()Ljava/lang/String;", nil, metodo)
	if err != nil || !ok || textoDe(nombre) != "addSuppressed" {
		t.Fatalf("Method.getName: nombre=%v ok=%v err=%v", nombre, ok, err)
	}
	parametros, ok, err := m.intentaStub([]string{"Ljava/lang/reflect/Method;"}, "getParameterTypes",
		"()[Ljava/lang/Class;", nil, metodo)
	if err != nil || !ok {
		t.Fatalf("Method.getParameterTypes: ok=%v err=%v", ok, err)
	}
	params := esperaArregloDeStub(t, parametros, "[Ljava/lang/Class;")
	if len(params.datos) != 1 || claseDeLiteral(esperaObjetoDeStub(t, params.datos[0], "Ljava/lang/Class;")) != "Ljava/lang/Throwable;" {
		t.Fatalf("parámetro de addSuppressed inesperado: %#v", params.datos)
	}
	principal := objDe("Ljava/lang/IllegalStateException;")
	secundaria := objDe("Ljava/lang/RuntimeException;")
	argumentos := &arregloDalvik{tipo: "[Ljava/lang/Object;", datos: []any{secundaria}}
	_, ok, err = m.intentaStub([]string{"Ljava/lang/reflect/Method;"}, "invoke",
		"(Ljava/lang/Object;[Ljava/lang/Object;)Ljava/lang/Object;", []any{principal, argumentos}, metodo)
	if err != nil || !ok {
		t.Fatalf("Method.invoke: ok=%v err=%v", ok, err)
	}
	suprimidas, ok, err := m.intentaStub([]string{"Ljava/lang/Throwable;"}, "getSuppressed",
		"()[Ljava/lang/Throwable;", nil, principal)
	if err != nil || !ok {
		t.Fatalf("Throwable.getSuppressed: ok=%v err=%v", ok, err)
	}
	resultado := esperaArregloDeStub(t, suprimidas, "[Ljava/lang/Throwable;")
	if len(resultado.datos) != 1 || resultado.datos[0] != secundaria {
		t.Fatalf("la excepción suprimida no se conservó: %#v", resultado.datos)
	}
}

func TestStringReplaceDeCharSequenceEsLiteral(t *testing.T) {
	m := maquinaDeStubs()
	v, ok, err := m.intentaStub([]string{"Ljava/lang/String;"}, "replace",
		"(Ljava/lang/CharSequence;Ljava/lang/CharSequence;)Ljava/lang/String;",
		[]any{cadenaObjeto("."), cadenaObjeto("$")}, cadenaObjeto("androidx.lifecycle.Fixture.Listener"))
	if err != nil || !ok {
		t.Fatalf("String.replace(CharSequence, CharSequence): ok=%v err=%v", ok, err)
	}
	expect := "androidx$lifecycle$Fixture$Listener"
	if got := textoDe(v); got != expect {
		t.Fatalf("replace devolvió %q; se esperaba %q", got, expect)
	}
	if len(m.diagnosticos) != 0 {
		t.Fatalf("replace generó diagnóstico: %#v", m.diagnosticos)
	}
	_, ok, err = m.intentaStub([]string{"Ljava/lang/String;"}, "replace",
		"(Ljava/lang/CharSequence;Ljava/lang/CharSequence;)Ljava/lang/String;",
		[]any{int32(0), cadenaObjeto("$")}, cadenaObjeto("fixture"))
	if ex := excepcionDe(err); !ok || ex == nil || ex.tipo != "Ljava/lang/NullPointerException;" {
		t.Fatalf("replace(null, replacement) debió lanzar NullPointerException: ok=%v err=%v", ok, err)
	}
}

func TestStringStartsWithComparaPrefijoUTF16YValidaNull(t *testing.T) {
	m := maquinaDeStubs()
	for _, caso := range []struct {
		texto, prefijo string
		quiere         bool
	}{
		{"Hola ñ", "Hola", true},
		{"Hola ñ", "ola", false},
		{"A😀", "A😀", true},
		{"A😀", "😀", false},
		{"A😀", "", true},
	} {
		valor, atendida, err := m.intentaStub([]string{"Ljava/lang/String;"}, "startsWith",
			"(Ljava/lang/String;)Z", []any{cadenaObjeto(caso.prefijo)}, cadenaObjeto(caso.texto))
		if err != nil || !atendida {
			t.Fatalf("String.startsWith(%q, %q): atendida=%v err=%v", caso.texto, caso.prefijo, atendida, err)
		}
		if got := valor != int32(0); got != caso.quiere {
			t.Errorf("String.startsWith(%q, %q)=%v, se esperaba %v", caso.texto, caso.prefijo, got, caso.quiere)
		}
	}
	for _, nulo := range []any{nil, int32(0)} {
		_, atendida, err := m.intentaStub([]string{"Ljava/lang/String;"}, "startsWith",
			"(Ljava/lang/String;)Z", []any{nulo}, cadenaObjeto("Hola"))
		if ex := excepcionDe(err); !atendida || ex == nil || ex.tipo != "Ljava/lang/NullPointerException;" {
			t.Errorf("String.startsWith(null) debe lanzar NullPointerException: atendida=%v err=%v", atendida, err)
		}
	}
}

func TestStringEndsWithComparaSufijoUTF16YValidaNull(t *testing.T) {
	m := maquinaDeStubs()
	for _, caso := range []struct {
		texto, sufijo string
		quiere        bool
	}{
		{"Hola ñ", "ñ", true},
		{"Hola ñ", "ola ñ", true},
		{"Hola ñ", "Hola", false},
		{"A😀", "😀", true},
		{"A😀", "😁", false},
		{"A😀", "A😀", true},
		{"A😀", "", true},
		{"A", "A😀", false},
	} {
		valor, atendida, err := m.intentaStub([]string{"Ljava/lang/String;"}, "endsWith",
			"(Ljava/lang/String;)Z", []any{cadenaObjeto(caso.sufijo)}, cadenaObjeto(caso.texto))
		if err != nil || !atendida {
			t.Fatalf("String.endsWith(%q, %q): atendida=%v err=%v", caso.texto, caso.sufijo, atendida, err)
		}
		if got := valor != int32(0); got != caso.quiere {
			t.Errorf("String.endsWith(%q, %q)=%v, se esperaba %v", caso.texto, caso.sufijo, got, caso.quiere)
		}
	}
	for _, nulo := range []any{nil, int32(0)} {
		_, atendida, err := m.intentaStub([]string{"Ljava/lang/String;"}, "endsWith",
			"(Ljava/lang/String;)Z", []any{nulo}, cadenaObjeto("texto"))
		if ex := excepcionDe(err); !atendida || ex == nil || ex.tipo != "Ljava/lang/NullPointerException;" {
			t.Errorf("String.endsWith(null) debe lanzar NullPointerException: atendida=%v err=%v", atendida, err)
		}
	}
}

func TestStringEqualsIgnoreCaseAplicaCaseFoldingJavaYValidaNull(t *testing.T) {
	m := maquinaDeStubs()
	for _, caso := range []struct {
		izquierda, derecha string
		quiere             bool
	}{
		{"MixedCase", "mIxEdCaSe", true},
		{"ß", "ẞ", true},
		{"Σ", "ς", true},
		{"I", "ı", true},
		{"K", "K", true},
		{string(rune(0x10400)), string(rune(0x10428)), true},
		{"", "", true},
		{"ß", "SS", false},
		{"Hello", "world", false},
	} {
		valor, atendida, err := m.intentaStub([]string{"Ljava/lang/String;"}, "equalsIgnoreCase",
			"(Ljava/lang/String;)Z", []any{cadenaObjeto(caso.derecha)}, cadenaObjeto(caso.izquierda))
		if err != nil || !atendida {
			t.Fatalf("String.equalsIgnoreCase(%q, %q): atendida=%v err=%v", caso.izquierda, caso.derecha, atendida, err)
		}
		if got := valor != int32(0); got != caso.quiere {
			t.Errorf("String.equalsIgnoreCase(%q, %q)=%v, se esperaba %v", caso.izquierda, caso.derecha, got, caso.quiere)
		}
	}
	for _, nulo := range []any{nil, int32(0)} {
		valor, atendida, err := m.intentaStub([]string{"Ljava/lang/String;"}, "equalsIgnoreCase",
			"(Ljava/lang/String;)Z", []any{nulo}, cadenaObjeto("texto"))
		if err != nil || !atendida || valor != int32(0) {
			t.Errorf("String.equalsIgnoreCase(null) debe ser false: valor=%#v atendida=%v err=%v", valor, atendida, err)
		}
	}
}

func TestStringRegionMatchesComparaRegionesUTF16YCaseFoldingJava(t *testing.T) {
	m := maquinaDeStubs()
	for _, caso := range []struct {
		texto, otro             string
		offset, otroOffset, len int32
		quiere                  bool
	}{
		{"A😀B", "😀B", 1, 0, 3, true},
		{"A😀B", "😀B", 2, 1, 2, true}, // empieza en la unidad baja del par sustituto
		{"alphabet", "xxpha", 2, 2, 3, true},
		{"alphabet", "xxpHa", 2, 2, 3, false},
		{"abc", "abc", -1, 0, 1, false},
		{"abc", "a", 0, 0, 2, false},
		{"abc", "x", 1, 1, 0, true},
		{"abc", "bc", 1, 0, -1, true}, // JDK 17: región negativa vacía si los offsets pasan
	} {
		valor, atendida, err := m.intentaStub([]string{"Ljava/lang/String;"}, "regionMatches",
			"(ILjava/lang/String;II)Z", []any{caso.offset, cadenaObjeto(caso.otro), caso.otroOffset, caso.len}, cadenaObjeto(caso.texto))
		if err != nil || !atendida {
			t.Fatalf("String.regionMatches(%q, %d, %q, %d, %d): atendida=%v err=%v", caso.texto, caso.offset, caso.otro, caso.otroOffset, caso.len, atendida, err)
		}
		if got := valor != int32(0); got != caso.quiere {
			t.Errorf("String.regionMatches(%q, %d, %q, %d, %d)=%v, se esperaba %v", caso.texto, caso.offset, caso.otro, caso.otroOffset, caso.len, got, caso.quiere)
		}
	}
	for _, caso := range []struct {
		texto, otro             string
		offset, otroOffset, len int32
		quiere                  bool
	}{
		{"IΣK", "ıςK", 0, 0, 3, true},
		{string(rune(0x10400)), string(rune(0x10428)), 0, 0, 2, true},
		{"Hello", "world", 0, 0, 5, false},
	} {
		valor, atendida, err := m.intentaStub([]string{"Ljava/lang/String;"}, "regionMatches",
			"(ZILjava/lang/String;II)Z", []any{int32(1), caso.offset, cadenaObjeto(caso.otro), caso.otroOffset, caso.len}, cadenaObjeto(caso.texto))
		if err != nil || !atendida {
			t.Fatalf("String.regionMatches(true, %q, %d, %q, %d, %d): atendida=%v err=%v", caso.texto, caso.offset, caso.otro, caso.otroOffset, caso.len, atendida, err)
		}
		if got := valor != int32(0); got != caso.quiere {
			t.Errorf("String.regionMatches(true, %q, %d, %q, %d, %d)=%v, se esperaba %v", caso.texto, caso.offset, caso.otro, caso.otroOffset, caso.len, got, caso.quiere)
		}
	}
	_, atendida, err := m.intentaStub([]string{"Ljava/lang/String;"}, "regionMatches",
		"(ILjava/lang/String;II)Z", []any{int32(0), nil, int32(0), int32(0)}, cadenaObjeto("texto"))
	if ex := excepcionDe(err); !atendida || ex == nil || ex.tipo != "Ljava/lang/NullPointerException;" {
		t.Fatalf("String.regionMatches(null) debe lanzar NullPointerException: atendida=%v err=%v", atendida, err)
	}
}

func TestStringContainsCharSequenceBuscaUnidadesUTF16YValidaNull(t *testing.T) {
	m := maquinaDeStubs()
	for _, caso := range []struct {
		texto, parte string
		quiere       bool
	}{
		{"A😀B", "😀", true},
		{"A😀B", "😁", false},
		{"A😀B", "😀B", true},
		{"A😀B", "", true},
		{"Hola ñ", "ñ", true},
	} {
		valor, atendida, err := m.intentaStub([]string{"Ljava/lang/String;"}, "contains",
			"(Ljava/lang/CharSequence;)Z", []any{cadenaObjeto(caso.parte)}, cadenaObjeto(caso.texto))
		if err != nil || !atendida {
			t.Fatalf("String.contains(%q, %q): atendida=%v err=%v", caso.texto, caso.parte, atendida, err)
		}
		if got := valor != int32(0); got != caso.quiere {
			t.Errorf("String.contains(%q, %q)=%v, se esperaba %v", caso.texto, caso.parte, got, caso.quiere)
		}
	}
	construido := &objetoDalvik{clase: "Ljava/lang/StringBuilder;", cadena: &strings.Builder{}}
	construido.cadena.WriteString("😀B")
	valor, atendida, err := m.intentaStub([]string{"Ljava/lang/String;"}, "contains",
		"(Ljava/lang/CharSequence;)Z", []any{construido}, cadenaObjeto("A😀B"))
	if err != nil || !atendida || valor != int32(1) {
		t.Errorf("String.contains(StringBuilder CharSequence)=%#v, atendida=%v err=%v", valor, atendida, err)
	}
	for _, nulo := range []any{nil, int32(0)} {
		_, atendida, err := m.intentaStub([]string{"Ljava/lang/String;"}, "contains",
			"(Ljava/lang/CharSequence;)Z", []any{nulo}, cadenaObjeto("texto"))
		if ex := excepcionDe(err); !atendida || ex == nil || ex.tipo != "Ljava/lang/NullPointerException;" {
			t.Errorf("String.contains(null) debe lanzar NullPointerException: atendida=%v err=%v", atendida, err)
		}
	}
}

func TestStringLastIndexOfStringCuentaUnidadesUTF16(t *testing.T) {
	m := maquinaDeStubs()
	receptor := cadenaObjeto("a😀b😀")
	for _, caso := range []struct {
		proto  string
		args   []any
		quiere int32
	}{
		{"(Ljava/lang/String;)I", []any{cadenaObjeto("😀")}, 4},
		{"(Ljava/lang/String;I)I", []any{cadenaObjeto("😀"), int32(2)}, 1},
		{"(Ljava/lang/String;I)I", []any{cadenaObjeto("😀"), int32(0)}, -1},
		{"(Ljava/lang/String;)I", []any{cadenaObjeto("x")}, -1},
		{"(Ljava/lang/String;)I", []any{cadenaObjeto("")}, 6},
		{"(Ljava/lang/String;I)I", []any{cadenaObjeto(""), int32(99)}, 6},
		{"(Ljava/lang/String;I)I", []any{cadenaObjeto(""), int32(-1)}, -1},
	} {
		valor, atendida, err := m.intentaStub([]string{"Ljava/lang/String;"}, "lastIndexOf", caso.proto,
			caso.args, receptor)
		if err != nil || !atendida {
			t.Fatalf("String.lastIndexOf%v(%v): atendida=%v err=%v", caso.proto, caso.args, atendida, err)
		}
		if got, ok := valor.(int32); !ok || got != caso.quiere {
			t.Errorf("String.lastIndexOf%v(%v)=%#v, se esperaba %d", caso.proto, caso.args, valor, caso.quiere)
		}
	}
	for _, nulo := range []any{nil, int32(0)} {
		_, atendida, err := m.intentaStub([]string{"Ljava/lang/String;"}, "lastIndexOf",
			"(Ljava/lang/String;)I", []any{nulo}, receptor)
		if ex := excepcionDe(err); !atendida || ex == nil || ex.tipo != "Ljava/lang/NullPointerException;" {
			t.Errorf("String.lastIndexOf(null) debe lanzar NullPointerException: atendida=%v err=%v", atendida, err)
		}
	}
	valor, atendida, err := m.intentaStub([]string{"Ljava/lang/String;"}, "lastIndexOf",
		"(I)I", []any{int32('.')}, cadenaObjeto("leeme.txt"))
	if err != nil || !atendida || valor != int32(5) {
		t.Errorf("String.lastIndexOf(int) de regresión=%#v, atendida=%v err=%v", valor, atendida, err)
	}
}

func TestStringIndexOfStringCuentaUnidadesUTF16(t *testing.T) {
	m := maquinaDeStubs()
	texto := cadenaObjeto("A😀B😀")
	for _, caso := range []struct {
		proto  string
		args   []any
		quiere int32
	}{
		{"(Ljava/lang/String;)I", []any{cadenaObjeto("😀")}, 1},
		{"(Ljava/lang/String;I)I", []any{cadenaObjeto("😀"), int32(2)}, 4},
		{"(Ljava/lang/String;)I", []any{cadenaObjeto("x")}, -1},
		{"(Ljava/lang/String;)I", []any{cadenaObjeto("")}, 0},
		{"(Ljava/lang/String;I)I", []any{cadenaObjeto(""), int32(99)}, 6},
	} {
		valor, atendida, err := m.intentaStub([]string{"Ljava/lang/String;"}, "indexOf", caso.proto,
			caso.args, texto)
		if err != nil || !atendida {
			t.Fatalf("String.indexOf%v(%v): atendida=%v err=%v", caso.proto, caso.args, atendida, err)
		}
		if got, ok := valor.(int32); !ok || got != caso.quiere {
			t.Errorf("String.indexOf%v(%v)=%#v, se esperaba %d", caso.proto, caso.args, valor, caso.quiere)
		}
	}
	for _, caso := range []struct {
		proto string
		args  []any
	}{
		{"(Ljava/lang/String;)I", []any{nil}},
		{"(Ljava/lang/String;I)I", []any{int32(0), int32(0)}},
	} {
		_, atendida, err := m.intentaStub([]string{"Ljava/lang/String;"}, "indexOf", caso.proto,
			caso.args, texto)
		if ex := excepcionDe(err); !atendida || ex == nil || ex.tipo != "Ljava/lang/NullPointerException;" {
			t.Errorf("String.indexOf(null) debe lanzar NullPointerException: atendida=%v err=%v", atendida, err)
		}
	}
}

func TestStringConcatUneContenidoYRechazaNull(t *testing.T) {
	m := maquinaDeStubs()
	for _, caso := range []struct {
		texto, sufijo, quiere string
	}{
		{"Hola ", "ñ", "Hola ñ"},
		{"A", "😀", "A😀"},
		{"", "fin", "fin"},
	} {
		valor, atendida, err := m.intentaStub([]string{"Ljava/lang/String;"}, "concat",
			"(Ljava/lang/String;)Ljava/lang/String;", []any{cadenaObjeto(caso.sufijo)}, cadenaObjeto(caso.texto))
		if err != nil || !atendida {
			t.Fatalf("String.concat(%q, %q): atendida=%v err=%v", caso.texto, caso.sufijo, atendida, err)
		}
		if got := textoDe(valor); got != caso.quiere {
			t.Errorf("String.concat(%q, %q)=%q, se esperaba %q", caso.texto, caso.sufijo, got, caso.quiere)
		}
	}
	for _, nulo := range []any{nil, int32(0)} {
		_, atendida, err := m.intentaStub([]string{"Ljava/lang/String;"}, "concat",
			"(Ljava/lang/String;)Ljava/lang/String;", []any{nulo}, cadenaObjeto("texto"))
		if ex := excepcionDe(err); !atendida || ex == nil || ex.tipo != "Ljava/lang/NullPointerException;" {
			t.Errorf("String.concat(null) debe lanzar NullPointerException: atendida=%v err=%v", atendida, err)
		}
	}
}

func TestStringCompareToComparaUnidadesUTF16(t *testing.T) {
	m := maquinaDeStubs()
	for _, caso := range []struct {
		izquierda, derecha string
		quiere             int32
	}{
		{"same", "same", 0},
		{"a", "b", -1},
		{"b", "a", 1},
		{"a", "aa", -1},
		{"aa", "a", 1},
		{"A😀", "A😁", -1},
	} {
		valor, atendida, err := m.intentaStub([]string{"Ljava/lang/String;"}, "compareTo",
			"(Ljava/lang/String;)I", []any{cadenaObjeto(caso.derecha)}, cadenaObjeto(caso.izquierda))
		if err != nil || !atendida {
			t.Fatalf("String.compareTo(%q, %q): atendida=%v err=%v", caso.izquierda, caso.derecha, atendida, err)
		}
		if got, ok := valor.(int32); !ok || got != caso.quiere {
			t.Errorf("String.compareTo(%q, %q)=%#v, se esperaba %d", caso.izquierda, caso.derecha, valor, caso.quiere)
		}
	}
	for _, nulo := range []any{nil, int32(0)} {
		_, atendida, err := m.intentaStub([]string{"Ljava/lang/String;"}, "compareTo",
			"(Ljava/lang/String;)I", []any{nulo}, cadenaObjeto("texto"))
		if ex := excepcionDe(err); !atendida || ex == nil || ex.tipo != "Ljava/lang/NullPointerException;" {
			t.Errorf("String.compareTo(null) debe lanzar NullPointerException: atendida=%v err=%v", atendida, err)
		}
	}
}

// TestStackTraceSetStackTraceGuardaLaTraza comprueba el camino de ida y vuelta: lo que la app pone
// con setStackTrace se conserva en copias defensivas, sin casillas inventadas.
func TestStackTraceSetStackTraceGuardaLaTraza(t *testing.T) {
	m := maquinaDeStubs()
	m.prog = &programaDalvik{clases: map[string]*claseDalvik{}}
	ex := objDe("Ljava/lang/IllegalStateException;")
	elemento := &objetoDalvik{clase: "Ljava/lang/StackTraceElement;", campos: map[string]any{
		"StackTraceElement.clase": "com.ejemplo.Main",
	}}
	traza := &arregloDalvik{tipo: "[Ljava/lang/StackTraceElement;", datos: []any{elemento}}
	candidatos := []string{"Ljava/lang/Throwable;"}

	v, ok, err := m.intentaStub(candidatos, "setStackTrace",
		"([Ljava/lang/StackTraceElement;)V", []any{traza}, ex)
	if err != nil || !ok || v != nil {
		t.Fatalf("setStackTrace: v=%v ok=%v err=%v", v, ok, err)
	}
	if guardada, ok := ex.campos["throwable.stackTrace"].(*arregloDalvik); !ok || guardada == traza || len(guardada.datos) != 1 || guardada.datos[0] != elemento {
		t.Fatalf("la traza guardada es %T y se esperaba la misma instancia", ex.campos["throwable.stackTrace"])
	}
	v, ok, err = m.intentaStub(candidatos, "getStackTrace",
		"()[Ljava/lang/StackTraceElement;", nil, ex)
	if err != nil || !ok {
		t.Fatalf("getStackTrace: v=%v ok=%v err=%v", v, ok, err)
	}
	if a, ok := v.(*arregloDalvik); !ok || a == traza || len(a.datos) != 1 || a.datos[0] != elemento {
		t.Errorf("getStackTrace no copió la traza guardada: %v", v)
	}
	if avisos := strings.Join(m.avisos, "\n"); avisos != "" {
		t.Errorf("el camino set/get registró avisos: %s", avisos)
	}
}

// --- familia 6: propiedades deterministas, sin ficheros ni sistema ------------------------------

// TestPropertiesTermuxDevuelveUnSetNoNulo falsifica el error que detenía a Termux: el cero de
// `stringPropertyNames` llegaba a `Set.iterator()` y el intérprete abortaba con «sobre un objeto
// nulo». El conjunto tiene que existir aunque la app no haya declarado ninguna clave ni llamado a
// `<init>`: la vista previa no lee ficheros y no tiene sistema de propiedades.
func TestPropertiesTermuxDevuelveUnSetNoNulo(t *testing.T) {
	m := maquinaDeStubs()
	props := objDe("Ljava/util/Properties;")

	conjunto, ok, err := m.intentaStub([]string{"Ljava/util/Properties;"},
		"stringPropertyNames", "()Ljava/util/Set;", nil, props)
	if err != nil || !ok || conjunto == nil {
		t.Fatalf("stringPropertyNames: v=%v ok=%v err=%v", conjunto, ok, err)
	}
	set := esperaObjetoDeStub(t, conjunto, "Ljava/util/Set;")
	if set.conjunto == nil {
		t.Fatal("stringPropertyNames devolvió un Set con el conjunto nulo")
	}
	if len(set.conjunto) != 0 {
		t.Errorf("el conjunto vacío tiene %d claves: %v", len(set.conjunto), set.conjunto)
	}

	it, ok, err := m.intentaStub([]string{"Ljava/util/Set;"}, "iterator", "()Ljava/util/Iterator;",
		nil, set)
	if err != nil || !ok || it == nil {
		t.Fatalf("iterator del Set: v=%v ok=%v err=%v", it, ok, err)
	}
	esperaObjetoDeStub(t, it, "Ljava/util/Iterator;")
	hasNext, ok, err := m.intentaStub([]string{"Ljava/util/Iterator;"}, "hasNext", "()Z", nil, it)
	if err != nil || !ok {
		t.Fatalf("hasNext del Set vacío: ok=%v err=%v", ok, err)
	}
	if hasNext != int32(0) {
		t.Errorf("hasNext devolvió %v y el conjunto está vacío", hasNext)
	}

	// la iteración directa sobre el Properties también entrega el conjunto de claves, sin receptor
	// nulo y sin depender de que la app haya ejecutado su constructor.
	it, ok, err = m.intentaStub([]string{"Ljava/util/Properties;"}, "iterator",
		"()Ljava/util/Iterator;", nil, props)
	if err != nil || !ok || it == nil {
		t.Fatalf("iterator del Properties: v=%v ok=%v err=%v", it, ok, err)
	}
	if avisos := strings.Join(m.avisos, "\n"); strings.Contains(avisos, "no está en el dex ni en los stubs") {
		t.Errorf("alguna llamada cayó en el aviso de stub ausente: %s", avisos)
	}
}

// TestPropertiesConClavesDeclaradasSonDeterministas comprueba que las claves que la app escribe con
// `setProperty` se recorren en orden alfabético, no en el orden azaroso del mapa de Go, y que las
// lecturas devuelven su valor. Dos ejecuciones del mismo guion tienen que dar el mismo modelo.
func TestPropertiesConClavesDeclaradasSonDeterministas(t *testing.T) {
	m := maquinaDeStubs()
	props := objDe("Ljava/util/Properties;")
	declaradas := []struct{ clave, valor string }{
		{"z", "ultima"}, {"a", "primera"}, {"m", "media"},
	}
	for _, d := range declaradas {
		v, ok, err := m.intentaStub([]string{"Ljava/util/Properties;"}, "setProperty",
			"(Ljava/lang/String;Ljava/lang/String;)Ljava/lang/Object;",
			[]any{cadenaObjeto(d.clave), cadenaObjeto(d.valor)}, props)
		if err != nil || !ok {
			t.Fatalf("setProperty(%q): ok=%v err=%v", d.clave, ok, err)
		}
		if v != props {
			t.Errorf("setProperty no devolvió el Properties: %v", v)
		}
	}

	conjunto, ok, err := m.intentaStub([]string{"Ljava/util/Properties;"}, "stringPropertyNames",
		"()Ljava/util/Set;", nil, props)
	if err != nil || !ok {
		t.Fatalf("stringPropertyNames: ok=%v err=%v", ok, err)
	}
	set := esperaObjetoDeStub(t, conjunto, "Ljava/util/Set;")
	esperadas := []string{"a", "m", "z"}
	if len(set.conjunto) != len(esperadas) {
		t.Fatalf("el conjunto tiene %d claves y se esperaban %d", len(set.conjunto), len(esperadas))
	}
	for i, esperada := range esperadas {
		clave, esCadena := cadenaDe(set.conjunto[i])
		if !esCadena || clave != esperada {
			t.Errorf("la clave %d es %v y se esperaba %q", i, set.conjunto[i], esperada)
		}
	}

	for _, d := range declaradas {
		v, ok, err := m.intentaStub([]string{"Ljava/util/Properties;"}, "getProperty",
			"(Ljava/lang/String;)Ljava/lang/String;", []any{cadenaObjeto(d.clave)}, props)
		if err != nil || !ok {
			t.Fatalf("getProperty(%q): ok=%v err=%v", d.clave, ok, err)
		}
		esperaCadenaDeStub(t, v, d.valor)
	}
	v, ok, err := m.intentaStub([]string{"Ljava/util/Properties;"}, "getProperty",
		"(Ljava/lang/String;Ljava/lang/String;)Ljava/lang/String;",
		[]any{cadenaObjeto("ausente"), cadenaObjeto("por defecto")}, props)
	if err != nil || !ok {
		t.Fatalf("getProperty con valor por defecto: ok=%v err=%v", ok, err)
	}
	esperaCadenaDeStub(t, v, "por defecto")

	// clear deja el mapa vacío, pero no nulo: el Set siguiente sigue siendo recorrible.
	if _, ok, err := m.intentaStub([]string{"Ljava/util/Properties;"}, "clear", "()V", nil, props); err != nil || !ok {
		t.Fatalf("clear: ok=%v err=%v", ok, err)
	}
	if _, ok, err := m.intentaStub([]string{"Ljava/util/Properties;"}, "stringPropertyNames",
		"()Ljava/util/Set;", nil, props); err != nil || !ok {
		t.Fatalf("stringPropertyNames tras clear: ok=%v err=%v", ok, err)
	}
	if props.propiedades == nil || len(props.propiedades) != 0 {
		t.Errorf("clear dejó el mapa en %v", props.propiedades)
	}
}

// TestSetEntrySetDePropertiesTermux falsifica la frontera de `TerminalColorScheme.updateWith`:
// Termux recorre `Properties.entrySet()` con `Set.iterator()`, y el cero del stub ausente llegaba
// como receptor nulo. El conjunto tiene que existir aunque no haya propiedades, y con claves
// declaradas debe entregar las entradas en el orden determinista de `clavesDelMapa`.
func TestSetEntrySetDePropertiesTermux(t *testing.T) {
	m := maquinaDeStubs()
	props := objDe("Ljava/util/Properties;")

	entradas, ok, err := m.intentaStub([]string{"Ljava/util/Properties;"},
		"entrySet", "()Ljava/util/Set;", nil, props)
	if err != nil || !ok || entradas == nil {
		t.Fatalf("entrySet del Properties vacío: v=%v ok=%v err=%v", entradas, ok, err)
	}
	conjunto := esperaObjetoDeStub(t, entradas, "Ljava/util/Set;")
	if conjunto.conjunto == nil || len(conjunto.conjunto) != 0 {
		t.Fatalf("el conjunto vacío es %v", conjunto.conjunto)
	}
	it, ok, err := m.intentaStub([]string{"Ljava/util/Set;"}, "iterator",
		"()Ljava/util/Iterator;", nil, conjunto)
	if err != nil || !ok || it == nil {
		t.Fatalf("iterator del conjunto vacío: v=%v ok=%v err=%v", it, ok, err)
	}
	hasNext, ok, err := m.intentaStub([]string{"Ljava/util/Iterator;"}, "hasNext", "()Z", nil, it)
	if err != nil || !ok || hasNext != int32(0) {
		t.Fatalf("hasNext del conjunto vacío: v=%v ok=%v err=%v", hasNext, ok, err)
	}
	if avisos := strings.Join(m.avisos, "\n"); strings.Contains(avisos, "no está en el dex ni en los stubs") {
		t.Fatalf("entrySet cayó en el aviso de stub ausente: %s", avisos)
	}

	// con propiedades declaradas, cada entrada lleva la clave y el valor que la app escribió, en
	// orden alfabético, y el cursor del Set recorre exactamente esas entradas.
	for _, d := range []struct{ clave, valor string }{
		{"cursor", "rojo"}, {"foreground", "blanco"}, {"background", "negro"},
	} {
		if _, ok, err := m.intentaStub([]string{"Ljava/util/Properties;"}, "setProperty",
			"(Ljava/lang/String;Ljava/lang/String;)Ljava/lang/Object;",
			[]any{cadenaObjeto(d.clave), cadenaObjeto(d.valor)}, props); err != nil || !ok {
			t.Fatalf("setProperty(%q): ok=%v err=%v", d.clave, ok, err)
		}
	}
	entradas, ok, err = m.intentaStub([]string{"Ljava/util/Properties;"},
		"entrySet", "()Ljava/util/Set;", nil, props)
	if err != nil || !ok || entradas == nil {
		t.Fatalf("entrySet con propiedades: v=%v ok=%v err=%v", entradas, ok, err)
	}
	conjunto = esperaObjetoDeStub(t, entradas, "Ljava/util/Set;")
	if len(conjunto.conjunto) != 3 {
		t.Fatalf("el conjunto tiene %d entradas y se esperaban 3", len(conjunto.conjunto))
	}
	it, ok, err = m.intentaStub([]string{"Ljava/util/Set;"}, "iterator",
		"()Ljava/util/Iterator;", nil, conjunto)
	if err != nil || !ok || it == nil {
		t.Fatalf("iterator con propiedades: v=%v ok=%v err=%v", it, ok, err)
	}
	esperadas := []struct{ clave, valor string }{
		{"background", "negro"}, {"cursor", "rojo"}, {"foreground", "blanco"},
	}
	for i, esperada := range esperadas {
		hasNext, ok, err = m.intentaStub([]string{"Ljava/util/Iterator;"}, "hasNext", "()Z", nil, it)
		if err != nil || !ok || hasNext != int32(1) {
			t.Fatalf("hasNext %d: v=%v ok=%v err=%v", i, hasNext, ok, err)
		}
		entrada, ok, err := m.intentaStub([]string{"Ljava/util/Iterator;"}, "next",
			"()Ljava/lang/Object;", nil, it)
		if err != nil || !ok {
			t.Fatalf("next %d: ok=%v err=%v", i, ok, err)
		}
		par := esperaObjetoDeStub(t, entrada, "Ljava/util/Map$Entry;")
		clave, ok, err := m.intentaStub([]string{"Ljava/util/Map$Entry;"}, "getKey",
			"()Ljava/lang/Object;", nil, par)
		if err != nil || !ok {
			t.Fatalf("getKey %d: ok=%v err=%v", i, ok, err)
		}
		esperaCadenaDeStub(t, clave, esperada.clave)
		valor, ok, err := m.intentaStub([]string{"Ljava/util/Map$Entry;"}, "getValue",
			"()Ljava/lang/Object;", nil, par)
		if err != nil || !ok {
			t.Fatalf("getValue %d: ok=%v err=%v", i, ok, err)
		}
		esperaCadenaDeStub(t, valor, esperada.valor)
	}
	hasNext, ok, err = m.intentaStub([]string{"Ljava/util/Iterator;"}, "hasNext", "()Z", nil, it)
	if err != nil || !ok || hasNext != int32(0) {
		t.Fatalf("hasNext al final: v=%v ok=%v err=%v", hasNext, ok, err)
	}
}

// TestTermuxArraysToStringEsDeterminista comprueba el quinto aviso de Termux: el texto de un
// arreglo de Object, con null en los huecos vacíos y sin depender de la dirección del arreglo.
func TestTermuxArraysToStringEsDeterminista(t *testing.T) {
	m := maquinaDeStubs()
	arreglo := &arregloDalvik{tipo: "[Ljava/lang/Object;",
		datos: []any{cadenaObjeto("uno"), nil, int32(7)}}
	v, ok, err := m.intentaStub([]string{"Ljava/util/Arrays;"}, "toString",
		"([Ljava/lang/Object;)Ljava/lang/String;", []any{arreglo}, nil)
	if err != nil || !ok {
		t.Fatalf("Arrays.toString: ok=%v err=%v", ok, err)
	}
	esperaCadenaDeStub(t, v, "[uno, null, 7]")
	if avisos := strings.Join(m.avisos, "\n"); strings.Contains(avisos, "no está en el dex ni en los stubs") {
		t.Errorf("Arrays.toString cayó en el aviso de stub ausente: %s", avisos)
	}
}

// tablaDeSondaParaRecursos es un resources.arsc escrito con el mismo escritor del fork y leído con
// leeTabla: tres tipos (color, dimen y string) con un valor cada uno. Es la tabla a la que se debe
// enlazar el Resources sintético; no se inventa ningún valor fuera de ella.
func tablaDeSondaParaRecursos(t *testing.T) *tablaRecursos {
	t.Helper()
	tb := tablaEscribir{
		idPaquete:     0x7f,
		nombrePaquete: "com.prueba.recursos",
		global:        []string{"Hola"},
		globalUTF8:    true,
		nombresTipo:   []string{"color", "dimen", "string"},
		claves:        []string{"fondo", "margen", "saludo"},
		clavesUTF8:    true,
		tipos: []tipoEscribir{
			{id: 1, specFlags: []uint32{0x00000001}, bloques: []bloqueEscribir{{entradas: []entradaEscribir{
				{clave: 0, valor: valorEscribir{tipo: tipoColorRGB8, datos: 0x00336699}},
			}}}},
			{id: 2, specFlags: []uint32{0x00000001}, bloques: []bloqueEscribir{{entradas: []entradaEscribir{
				{clave: 1, valor: valorEscribir{tipo: tipoDimension, datos: 0x00001001}}, // 16dp
			}}}},
			{id: 3, specFlags: []uint32{0x00000001}, bloques: []bloqueEscribir{{entradas: []entradaEscribir{
				{clave: 2, valor: valorEscribir{tipo: tipoCadena, datos: 0}},
			}}}},
		},
	}
	datos, err := escribeTablaRecursos(tb)
	if err != nil {
		t.Fatalf("la tabla de la sonda: %v", err)
	}
	tr, err := leeTabla(datos)
	if err != nil {
		t.Fatalf("la tabla escrita no se deja leer: %v", err)
	}
	return tr
}

// TestRecursosSinteticosDelContextDesbloqueaTermux falsifica la cadena que detenía a Termux: el cero
// de `Context.getResources` llegaba a `Resources.getDisplayMetrics` y el intérprete abortaba. El
// objeto entregado tiene que ser no nulo, estar enlazado a la tabla del APK y resolver solo lo que la
// tabla contiene.
func TestRecursosSinteticosDelContextDesbloqueaTermux(t *testing.T) {
	m := maquinaDeStubs()
	m.tabla = tablaDeSondaParaRecursos(t)
	actividad := objDe("Lcom/termux/app/TermuxActivity;")
	m.actividad = actividad
	contexto := []string{"Lcom/termux/app/TermuxActivity;", "Landroid/content/Context;"}

	v, ok, err := m.intentaStub(contexto, "getResources", "()Landroid/content/res/Resources;", nil, actividad)
	if err != nil || !ok || v == nil {
		t.Fatalf("getResources: v=%v ok=%v err=%v", v, ok, err)
	}
	recursos := esperaObjetoDeStub(t, v, "Landroid/content/res/Resources;")
	if !esRecursosSinteticos(recursos) || tablaDeRecursosSinteticos(recursos) != m.tabla {
		t.Fatal("el Resources no está enlazado a la tabla del APK")
	}
	if !strings.Contains(strings.Join(m.avisos, "\n"), "recursos-sinteticos:") {
		t.Errorf("getResources no dejó aviso de familia: %v", m.avisos)
	}

	metricas, ok, err := m.intentaStub([]string{"Landroid/content/res/Resources;"}, "getDisplayMetrics",
		"()Landroid/util/DisplayMetrics;", nil, recursos)
	if err != nil || !ok || metricas == nil {
		t.Fatalf("getDisplayMetrics: v=%v ok=%v err=%v", metricas, ok, err)
	}
	dm := esperaObjetoDeStub(t, metricas, "Landroid/util/DisplayMetrics;")
	if dm.campos["Landroid/util/DisplayMetrics;.widthPixels"] != int32(360) ||
		dm.campos["Landroid/util/DisplayMetrics;.heightPixels"] != int32(640) {
		t.Errorf("las métricas son %v", dm.campos)
	}

	casos := []struct {
		nombre string
		proto  string
		id     uint32
	}{
		{"getString", "(I)Ljava/lang/String;", 0x7f030000},
		{"getColor", "(I)I", 0x7f010000},
		{"getDimension", "(I)F", 0x7f020000},
	}
	esperados := []any{"Hola", int32(0x00336699), float32(16)}
	for i, c := range casos {
		valor, resuelto, err := m.intentaStub([]string{"Landroid/content/res/Resources;"}, c.nombre,
			c.proto, []any{int32(c.id)}, recursos)
		if err != nil || !resuelto {
			t.Fatalf("%s: v=%v ok=%v err=%v", c.nombre, valor, resuelto, err)
		}
		switch c.nombre {
		case "getString":
			esperaCadenaDeStub(t, valor, esperados[i].(string))
		case "getColor", "getDimension":
			if valor != esperados[i] {
				t.Errorf("%s devolvió %v y se esperaba %v", c.nombre, valor, esperados[i])
			}
		}
	}
}

func TestMathRoundRespetaLasReglasJavaFueraDeCompose(t *testing.T) {
	m := maquinaDeStubs()
	for _, caso := range []struct {
		name  string
		value float32
		want  int32
	}{{"positive half", 1.5, 2}, {"negative half", -1.5, -1}, {"NaN", float32(math.NaN()), 0},
		{"positive overflow", float32(math.Inf(1)), math.MaxInt32},
		{"negative overflow", float32(math.Inf(-1)), math.MinInt32}} {
		got, ok, err := m.intentaMatematica([]string{"Ljava/lang/Math;"}, "round", "(F)I", []any{caso.value})
		if err != nil || !ok || got != caso.want {
			t.Errorf("Math.round(%s) = %v, ok=%v err=%v; want %d", caso.name, got, ok, err, caso.want)
		}
	}
	for _, caso := range []struct {
		value float64
		want  int64
	}{{1.5, 2}, {-1.5, -1}, {math.NaN(), 0}, {math.Inf(1), math.MaxInt64}, {math.Inf(-1), math.MinInt64}} {
		got, ok, err := m.intentaMatematica([]string{"Ljava/lang/StrictMath;"}, "round", "(D)J", []any{caso.value})
		if err != nil || !ok || got != caso.want {
			t.Errorf("StrictMath.round(%v) = %v, ok=%v err=%v; want %d", caso.value, got, ok, err, caso.want)
		}
	}
}

func TestTypedValueApplyDimensionUsesDisplayMetrics(t *testing.T) {
	m := maquinaDeStubs()
	metricas := objDe("Landroid/util/DisplayMetrics;")
	metricas.campos["Landroid/util/DisplayMetrics;.density"] = float32(2)
	metricas.campos["Landroid/util/DisplayMetrics;.scaledDensity"] = float32(3)
	metricas.campos["Landroid/util/DisplayMetrics;.xdpi"] = float32(144)
	for _, caso := range []struct {
		unit int32
		want float32
	}{{0, 5}, {1, 10}, {2, 15}, {3, 10}, {4, 720}, {5, 28.346456}} {
		got, ok, err := m.intentaStub([]string{"Landroid/util/TypedValue;"}, "applyDimension",
			"(IFLandroid/util/DisplayMetrics;)F", []any{caso.unit, float32(5), metricas}, nil)
		valor, esFloat := got.(float32)
		if err != nil || !ok || !esFloat || math.Abs(float64(valor-caso.want)) > 0.001 {
			t.Errorf("TypedValue.applyDimension(unit=%d) = %v, ok=%v err=%v; want %g",
				caso.unit, got, ok, err, caso.want)
		}
	}
	mdpi := &objetoDalvik{clase: "Landroid/content/res/Resources;", campos: map[string]any{}}
	metricasMDPI, ok, err := m.intentaStub([]string{"Landroid/content/res/Resources;"}, "getDisplayMetrics",
		"()Landroid/util/DisplayMetrics;", nil, mdpi)
	if err != nil || !ok {
		t.Fatalf("Resources.getDisplayMetrics: ok=%v err=%v", ok, err)
	}
	got, ok, err := m.intentaStub([]string{"Landroid/util/TypedValue;"}, "applyDimension",
		"(IFLandroid/util/DisplayMetrics;)F", []any{int32(1), float32(12), metricasMDPI}, nil)
	if err != nil || !ok || got != float32(12) {
		t.Errorf("mdpi applyDimension(dp=12) = %v, ok=%v err=%v; want 12", got, ok, err)
	}
}

// TestRecursosSinteticosNoInventanRecursos cierra la otra mitad del contrato: un id ausente en la
// tabla devuelve el cero (null para texto) y deja el aviso de familia, nunca un valor inventado.
func TestRecursosSinteticosNoInventanRecursos(t *testing.T) {
	m := maquinaDeStubs()
	m.tabla = tablaDeSondaParaRecursos(t)
	recursos := m.recursosSinteticos()
	const ausente = int32(0x7f990099)

	texto, ok, err := m.intentaStub([]string{"Landroid/content/res/Resources;"}, "getString",
		"(I)Ljava/lang/String;", []any{ausente}, recursos)
	if err != nil || !ok || texto != nil {
		t.Errorf("getString de un id ausente: v=%v ok=%v err=%v", texto, ok, err)
	}
	color, ok, err := m.intentaStub([]string{"Landroid/content/res/Resources;"}, "getColor",
		"(I)I", []any{ausente}, recursos)
	// D16: Android throws Resources.NotFoundException for missing colors, rather than returning black.
	ex := excepcionDe(err)
	if !ok || color != nil || ex == nil || ex.objeto.clase != "Landroid/content/res/Resources$NotFoundException;" {
		t.Errorf("getColor de un id ausente debe lanzar NotFoundException: v=%v ok=%v err=%v", color, ok, err)
	}
	dimen, ok, err := m.intentaStub([]string{"Landroid/content/res/Resources;"}, "getDimension",
		"(I)F", []any{ausente}, recursos)
	if err != nil || !ok || dimen != float32(0) {
		t.Errorf("getDimension de un id ausente: v=%v ok=%v err=%v", dimen, ok, err)
	}
	avisos := strings.Join(m.avisos, "\n")
	if !strings.Contains(avisos, "recursos-sinteticos: getString(") ||
		!strings.Contains(avisos, "recursos-sinteticos: getColor(") ||
		!strings.Contains(avisos, "recursos-sinteticos: getDimension(") {
		t.Errorf("faltó el aviso de familia para algún id ausente: %v", m.avisos)
	}
}

// TestRecursosEstaticosDeTermuxNoNulos falsifica el `sget-object` que detenía a Termux en
// `getInternalTermuxPropertyValueFromValue`: sin `<clinit>`, los dos campos de
// TermuxPropertyConstants llegaban como null al `Set.contains` siguiente. El modelo entrega un Set
// vacío no nulo, avisa de la aproximación y no inventa ninguna clave de propiedad.
func TestRecursosEstaticosDeTermuxNoNulos(t *testing.T) {
	m := maquinaDeStubs()
	m.prog = &programaDalvik{dex: &dexFile{}, clases: map[string]*claseDalvik{}}
	const dueño = "Lcom/termux/shared/settings/properties/TermuxPropertyConstants;"
	m.prog.clases[dueño] = &claseDalvik{estaticos: map[string]any{}}
	campos := []string{
		"TERMUX_DEFAULT_FALSE_BOOLEAN_BEHAVIOUR_PROPERTIES_LIST",
		"TERMUX_DEFAULT_TRUE_BOOLEAN_BEHAVIOUR_PROPERTIES_LIST",
	}
	for _, campo := range campos {
		v, err := m.leeEstatico(dexField{owner: dueño, name: campo, typeOf: "Ljava/util/Set;"})
		if err != nil || v == nil {
			t.Fatalf("leeEstatico(%s): v=%v err=%v", campo, v, err)
		}
		conjunto := esperaObjetoDeStub(t, v, "Ljava/util/Set;")
		if conjunto.conjunto == nil || len(conjunto.conjunto) != 0 {
			t.Errorf("%s entregó las claves %v y se esperaba un conjunto vacío", campo, conjunto.conjunto)
		}
		// el `Set.contains` siguiente se resuelve y responde falso sin receptor nulo.
		valor, ok, err := m.intentaStub([]string{"Ljava/util/Set;"}, "contains",
			"(Ljava/lang/Object;)Z", []any{cadenaObjeto("extra-keys")}, conjunto)
		if err != nil || !ok || valor != int32(0) {
			t.Errorf("contains sobre %s: v=%v ok=%v err=%v", campo, valor, ok, err)
		}
		// la segunda lectura devuelve el mismo objeto: el estático quedó guardado en la clase.
		v2, err := m.leeEstatico(dexField{owner: dueño, name: campo, typeOf: "Ljava/util/Set;"})
		if err != nil || v2 != v {
			t.Errorf("la segunda lectura de %s devolvió %v (primera %v, err=%v)", campo, v2, v, err)
		}
	}
	// Falsificación del fallo encontrado en la APK: el `<clinit>` deja el campo guardado a nil y
	// esa entrada no debe ganarle al conjunto del modelo.
	guardado := dexField{owner: dueño, name: campos[0], typeOf: "Ljava/util/Set;"}
	m.prog.clases[dueño].estaticos[claveCampo(guardado)] = nil
	vGuardado, errGuardado := m.leeEstatico(guardado)
	if errGuardado != nil || vGuardado == nil {
		t.Errorf("lectura con el estático guardado a nil: v=%v err=%v", vGuardado, errGuardado)
	}

	avisos := strings.Join(m.avisos, "\n")
	for _, campo := range campos {
		if !strings.Contains(avisos, "aproximación-estática: com.termux.shared.settings.properties.TermuxPropertyConstants."+campo) {
			t.Errorf("falta el aviso de aproximación para %s: %s", campo, avisos)
		}
	}
}

// TestRecursosMapaInmutableDeTermux falsifica el `sget-object` que detenía a Termux en
// `setSessionShortcuts`: el campo MAP_SESSION_SHORTCUTS debe ser un ImmutableBiMap no nulo con
// entrySet/keySet/get sobre las claves literals del dex, sin inventar contenido.
func TestRecursosMapaInmutableDeTermux(t *testing.T) {
	m := maquinaDeStubs()
	const dueño = "Lcom/termux/shared/settings/properties/TermuxPropertyConstants;"
	m.prog = &programaDalvik{dex: &dexFile{strings: []string{
		"shortcut.create-session", "shortcut.next-session",
		"shortcut.previous-session", "shortcut.rename-session",
	}}, clases: map[string]*claseDalvik{}}
	m.prog.clases[dueño] = &claseDalvik{estaticos: map[string]any{}}
	campo := dexField{owner: dueño, name: "MAP_SESSION_SHORTCUTS",
		typeOf: "Lcom/google/common/collect/ImmutableBiMap;"}

	v, err := m.leeEstatico(campo)
	if err != nil || v == nil {
		t.Fatalf("leeEstatico(MAP_SESSION_SHORTCUTS): v=%v err=%v", v, err)
	}
	mapa := esperaObjetoDeStub(t, v, "Lcom/google/common/collect/ImmutableBiMap;")
	datos, _ := mapa.campos["mapa.datos"].(map[string]any)
	if len(datos) != 4 || datos["shortcut.next-session"] != int32(2) {
		t.Fatalf("el mapa del dex es %v", datos)
	}
	if !strings.Contains(strings.Join(m.avisos, "\n"), "aproximación-estática:") {
		t.Errorf("el mapa no dejó aviso de aproximación: %v", m.avisos)
	}

	entradas, ok, err := m.intentaStub([]string{"Lcom/google/common/collect/ImmutableBiMap;"},
		"entrySet", "()Lcom/google/common/collect/ImmutableSet;", nil, mapa)
	if err != nil || !ok || entradas == nil {
		t.Fatalf("entrySet: v=%v ok=%v err=%v", entradas, ok, err)
	}
	conjunto := esperaObjetoDeStub(t, entradas, "Ljava/util/Set;")
	if len(conjunto.conjunto) != 4 {
		t.Fatalf("entrySet entregó %d entradas y se esperaban 4", len(conjunto.conjunto))
	}
	// el dex de Guava llama a createEntrySet, que no tiene cuerpo: su puente debe entregar el
	// mismo conjunto para que el `ImmutableSet.iterator()` siguiente no reciba un receptor nulo.
	puente, err := m.stubSinCuerpo("Lcom/google/common/collect/ImmutableBiMap;",
		&metodoDalvik{nombre: "createEntrySet", retorno: "Lcom/google/common/collect/ImmutableSet;"},
		[]any{mapa})
	if err != nil || puente == nil {
		t.Fatalf("createEntrySet sin cuerpo: v=%v err=%v", puente, err)
	}
	if n := len(esperaObjetoDeStub(t, puente, "Ljava/util/Set;").conjunto); n != 4 {
		t.Errorf("createEntrySet entregó %d entradas y se esperaban 4", n)
	}
	primera := esperaObjetoDeStub(t, conjunto.conjunto[0], "Ljava/util/Map$Entry;")
	clave, ok, err := m.intentaStub([]string{"Ljava/util/Map$Entry;"}, "getKey",
		"()Ljava/lang/Object;", nil, primera)
	if err != nil || !ok {
		t.Fatalf("getKey: v=%v ok=%v err=%v", clave, ok, err)
	}
	esperaCadenaDeStub(t, clave, "shortcut.create-session")
	valor, ok, err := m.intentaStub([]string{"Ljava/util/Map$Entry;"}, "getValue",
		"()Ljava/lang/Object;", nil, primera)
	if err != nil || !ok || valor != int32(1) {
		t.Errorf("getValue: v=%v ok=%v err=%v", valor, ok, err)
	}
	claves, ok, err := m.intentaStub([]string{"Lcom/google/common/collect/ImmutableBiMap;"},
		"keySet", "()Ljava/util/Set;", nil, mapa)
	if err != nil || !ok || claves == nil {
		t.Fatalf("keySet: v=%v ok=%v err=%v", claves, ok, err)
	}
	if n := len(esperaObjetoDeStub(t, claves, "Ljava/util/Set;").conjunto); n != 4 {
		t.Errorf("keySet entregó %d claves y se esperaban 4", n)
	}
	leido, ok, err := m.intentaStub([]string{"Lcom/google/common/collect/ImmutableBiMap;"}, "get",
		"(Ljava/lang/Object;)Ljava/lang/Object;", []any{cadenaObjeto("shortcut.next-session")}, mapa)
	if err != nil || !ok || leido != int32(2) {
		t.Errorf("get: v=%v ok=%v err=%v", leido, ok, err)
	}

	// una clave que no esté en el dex no se modela: no se inventa contenido.
	filtrado := maquinaDeStubs()
	filtrado.prog = &programaDalvik{dex: &dexFile{strings: []string{"shortcut.create-session"}},
		clases: map[string]*claseDalvik{dueño: {estaticos: map[string]any{}}}}
	v, err = filtrado.leeEstatico(campo)
	if err != nil || v == nil {
		t.Fatalf("leeEstatico filtrado: v=%v err=%v", v, err)
	}
	datos, _ = esperaObjetoDeStub(t, v, "Lcom/google/common/collect/ImmutableBiMap;").campos["mapa.datos"].(map[string]any)
	if len(datos) != 1 || datos["shortcut.create-session"] != int32(1) {
		t.Errorf("el mapa filtrado es %v", datos)
	}
}

// TestLayoutParamsSinteticoDeTermux falsifica el `iget LayoutParams.height` de
// `setTerminalToolbarView`: sin stub, `getLayoutParams` devolvía el cero y la lectura abortaba la
// ejecución en 6599 pasos. La vista se especializa con `check-cast` a ViewPager, igual que en el dex.
func TestLayoutParamsSinteticoDeTermux(t *testing.T) {
	m := maquinaDeStubs()
	vista := objDe("Landroidx/viewpager/widget/ViewPager;")
	proto := "()Landroid/view/ViewGroup$LayoutParams;"

	// fusila los field_ids del dex de Termux para pasar por `leeCampo`/`escribeCampo`, que son los
	// que ejecutan el iget y el iput reales.
	d := &dexFile{fields: []dexField{
		{owner: "android/view/ViewGroup$LayoutParams", name: "height", typeOf: "I"},
		{owner: "android/view/ViewGroup$LayoutParams", name: "width", typeOf: "I"},
	}}
	if _, err := m.leeCampo(d, 0, nil, false); err == nil ||
		!strings.Contains(err.Error(), "de un objeto nulo") {
		t.Fatalf("la lectura sobre nulo debería fallar, dio %v", err)
	}

	primero, ok, err := m.intentaStub([]string{"Landroid/view/View;"}, "getLayoutParams", proto,
		nil, vista)
	if err != nil || !ok {
		t.Fatalf("getLayoutParams: v=%v ok=%v err=%v", primero, ok, err)
	}
	params := esperaObjetoDeStub(t, primero, "Landroid/view/ViewGroup$LayoutParams;")
	if alto, _ := m.leeCampo(d, 0, params, false); alto != int32(0) {
		t.Errorf("el alto sintético es %v y se esperaba 0", alto)
	}
	if ancho, _ := m.leeCampo(d, 1, params, false); ancho != int32(0) {
		t.Errorf("el ancho sintético es %v y se esperaba 0", ancho)
	}
	if !strings.Contains(strings.Join(m.avisos, " "), "LayoutParams sintético") {
		t.Errorf("falta el aviso de aproximación: %v", m.avisos)
	}

	// el objeto se conserva: la altura que la app calcula después se escribe sobre el mismo.
	segundo, ok, err := m.intentaStub([]string{"Landroid/view/View;"}, "getLayoutParams", proto,
		nil, vista)
	if err != nil || !ok || segundo != primero {
		t.Fatalf("la segunda lectura no devolvió el mismo objeto: %v %v %v", segundo, ok, err)
	}
	if err := m.escribeCampo(d, 0, params, int32(38), false); err != nil {
		t.Fatalf("escribir height: %v", err)
	}
	if alto, _ := m.leeCampo(d, 0, params, false); alto != int32(38) {
		t.Errorf("el alto escrito es %v y se esperaba 38", alto)
	}
}

// TestLayoutParamsPuestosPorLaApp comprueba que un `setLayoutParams` previo gana sobre el objeto
// sintético: los parámetros que la app creó se devuelven tal cual, sin aviso de aproximación.
func TestLayoutParamsPuestosPorLaApp(t *testing.T) {
	m := maquinaDeStubs()
	vista := objDe("Landroidx/viewpager/widget/ViewPager;")
	puestos := objDe("Landroid/widget/LinearLayout$LayoutParams;")
	protoPoner := "(Landroid/view/ViewGroup$LayoutParams;)V"
	if _, ok, err := m.intentaStub([]string{"Landroid/view/View;"}, "setLayoutParams", protoPoner,
		[]any{puestos}, vista); err != nil || !ok {
		t.Fatalf("setLayoutParams: ok=%v err=%v", ok, err)
	}
	leidos, ok, err := m.intentaStub([]string{"Landroid/view/View;"}, "getLayoutParams",
		"()Landroid/view/ViewGroup$LayoutParams;", nil, vista)
	if err != nil || !ok || leidos != puestos {
		t.Fatalf("getLayoutParams no devolvió los parámetros puestos: %v %v %v", leidos, ok, err)
	}
	if len(m.avisos) != 0 {
		t.Errorf("no debería haber aviso de aproximación: %v", m.avisos)
	}
}

// TestBindServiceRechazaIntentSinComponente evita declarar éxito cuando el Intent no nombra un
// Service explícito del APK.
func TestBindServiceRechazaIntentSinComponente(t *testing.T) {
	m := maquinaDeStubs()
	actividad := objDe("Lcom/termux/app/TermuxActivity;")
	m.actividad = actividad
	intento := objDe("Landroid/content/Intent;")
	conexion := actividad // Termux se entrega a sí mismo: implementa ServiceConnection.

	candidatos := []string{"Lcom/termux/app/TermuxActivity;", "Landroid/app/Activity;"}
	v, ok, err := m.intentaStub(candidatos, "bindService",
		"(Landroid/content/Intent;Landroid/content/ServiceConnection;I)Z",
		[]any{intento, conexion, int32(1)}, actividad)
	if err != nil || !ok {
		t.Fatalf("bindService: ok=%v err=%v", ok, err)
	}
	if v != int32(0) {
		t.Errorf("bindService devolvió %v y se esperaba falso para un Intent sin servicio", v)
	}
	if len(m.conexiones) != 0 {
		t.Fatalf("se registró una conexión sin servicio: %v", m.conexiones)
	}
	if _, ligada := conexion.campos[conexionLigada]; ligada {
		t.Error("la conexión sin servicio quedó marcada como ligada")
	}
	avisos := strings.Join(m.avisos, "\n")
	if !strings.Contains(avisos, "bindService-sin-componente") {
		t.Errorf("falta el diagnóstico del Intent no compatible: %v", m.avisos)
	}
	if strings.Contains(avisos, "no está en el dex ni en los stubs") {
		t.Errorf("bindService cayó en el aviso de stub ausente: %v", m.avisos)
	}

	// Desligar una conexión que nunca se ligó no cambia el estado.
	v, ok, err = m.intentaStub(candidatos, "unbindService",
		"(Landroid/content/ServiceConnection;)V", []any{conexion}, actividad)
	if err != nil || !ok || v != nil {
		t.Fatalf("unbindService: v=%v ok=%v err=%v", v, ok, err)
	}
	if len(m.conexiones) != 0 {
		t.Errorf("unbindService no olvidó la conexión: %v", m.conexiones)
	}
	if _, ligada := conexion.campos[conexionLigada]; ligada {
		t.Error("unbindService no quitó la marca de ligada")
	}
}

// TestCallbacksVaciosDeServiceConnection comprueba que los callbacks por defecto del framework son
// no-op; las implementaciones de la app se despachan desde DEX.
func TestCallbacksVaciosDeServiceConnection(t *testing.T) {
	m := maquinaDeStubs()
	conexion := objDe("Landroid/content/ServiceConnection;")
	componente := objDe("Landroid/content/ComponentName;")
	binder := objDe("Landroid/os/IBinder;")

	casos := []struct {
		nombre string
		proto  string
		vals   []any
	}{
		{"onServiceConnected", "(Landroid/content/ComponentName;Landroid/os/IBinder;)V",
			[]any{componente, binder}},
		{"onServiceDisconnected", "(Landroid/content/ComponentName;)V", []any{componente}},
	}
	for _, c := range casos {
		v, ok, err := m.intentaStub([]string{"Landroid/content/ServiceConnection;"}, c.nombre,
			c.proto, c.vals, conexion)
		if err != nil || !ok || v != nil {
			t.Errorf("%s: v=%v ok=%v err=%v", c.nombre, v, ok, err)
		}
	}
	// La conexión ligada por bindService se reconoce por la marca, no solo por su clase.
	m.registraConexion(conexion)
	if v, ok, err := m.intentaStub([]string{"Lcom/termux/app/TermuxActivity;"},
		"onServiceDisconnected", "(Landroid/content/ComponentName;)V", []any{componente}, conexion); err != nil || !ok || v != nil {
		t.Errorf("onServiceDisconnected sobre la conexión ligada: v=%v ok=%v err=%v", v, ok, err)
	}
	avisos := strings.Join(m.avisos, "\n")
	if strings.Contains(avisos, "no está en el dex ni en los stubs") {
		t.Errorf("un callback vacío cayó en stub ausente: %v", m.avisos)
	}
}

// TestLifecycleSubstringRotoSoloEnElDexDanado congela la discriminación que evita la regresión:
// el desvío al stub sólo se activa cuando el method_id de `String.substring(I)` trae el nombre
// corrupto. Con el nombre íntegro el cuerpo de Lifecycling se ejecuta como antes.
func TestLifecycleSubstringRotoSoloEnElDexDanado(t *testing.T) {
	m := &maquinaDalvik{}
	proto := dexProto{shorty: "(I)Ljava/lang/String;", returnType: "Ljava/lang/String;", params: []string{"I"}}
	bien := &dexFile{methods: []dexMethod{{owner: "Ljava/lang/String;", name: "substring", proto: proto}}}
	if m.substringRoto(bien) {
		t.Error("un method_id íntegro no debe activar el desvío al stub")
	}
	roto := &dexFile{methods: []dexMethod{{owner: "Ljava/lang/String;",
		name: ".initPrototypeId(int id) did not initialize id=", proto: proto}}}
	if !m.substringRoto(roto) {
		t.Error("el method_id corrupto de NewPipe debe activar el desvío al stub")
	}
	if m.substringRoto(nil) {
		t.Error("sin dex no hay method_id corrupto")
	}
}

// TestLifecycleObserverSinteticoDeLaLambdaNoEsNulo comprueba el extremo que destapó la frontera de NewPipe:
// la lambda sintética `ComponentActivity$$ExternalSyntheticLambda3` del propio dex entrega un
// `Class` no nulo, y su nombre canónico es el descriptor convertido a puntos, no una cadena vacía.
func TestLifecycleObserverSinteticoDeLaLambdaNoEsNulo(t *testing.T) {
	m := maquinaDeStubs()
	observador := objDe("Landroidx/activity/ComponentActivity$$ExternalSyntheticLambda3;")
	valor, ok, err := m.intentaStub([]string{"Ljava/lang/Object;"}, "getClass",
		"()Ljava/lang/Class;", nil, observador)
	if err != nil || !ok {
		t.Fatalf("getClass del observador sintético: ok=%v err=%v", ok, err)
	}
	clase := esperaObjetoDeStub(t, valor, "Ljava/lang/Class;")
	if clase.campos["Ljava/lang/Class;.$tipo"] != observador.clase {
		t.Errorf("el Class no guardó el descriptor del observador: %v", clase.campos)
	}
	nombre, ok, err := m.intentaStub([]string{"Ljava/lang/Class;"}, "getCanonicalName",
		"()Ljava/lang/String;", nil, clase)
	if err != nil || !ok {
		t.Fatalf("getCanonicalName del observador: ok=%v err=%v", ok, err)
	}
	esperaCadenaDeStub(t, nombre, "androidx.activity.ComponentActivity$$ExternalSyntheticLambda3")
}

// TestReceptorNuloSigueCortandoCongela el guardián de `invoca`: aunque el observador se sintetice,
// un `invoke-virtual` con el receptor nulo debe seguir devolviendo el error de siempre y no
// rellenarse con un objeto inventado.
func TestLifecycleReceptorNuloSigueCortando(t *testing.T) {
	d := &dexFile{methods: []dexMethod{{
		owner: "Ljava/lang/Object;",
		name:  "getClass",
		proto: dexProto{shorty: "()Ljava/lang/Class;", returnType: "Ljava/lang/Class;"},
	}}}
	m := &maquinaDalvik{vistos: map[string]bool{}}
	_, err := m.invoca(0x6e, d, 0, []int{0}, []any{nil}, "Landroidx/lifecycle/Lifecycling;")
	if err == nil || !strings.Contains(err.Error(), "java.lang.Object.getClass sobre un objeto nulo") {
		t.Errorf("el receptor nulo no cortó con el error esperado: %v", err)
	}
}

// TestGetObserverConstructorTypeConsistente comprueba que el entero que devuelve el dex depende
// sólo del tipo sintético del observador: una lambda sin adaptador generado da 1 (reflexión), un
// adaptador generado da 2, y la decisión se anota como aproximación en vez de fingir ejecución.
func TestLifecycleGetObserverConstructorTypeConsistente(t *testing.T) {
	m := maquinaDeStubs()
	lambda := objDe("Ljava/lang/Class;")
	lambda.campos["Ljava/lang/Class;.$tipo"] = "Landroidx/activity/ComponentActivity$$ExternalSyntheticLambda3;"
	adapter := objDe("Ljava/lang/Class;")
	adapter.campos["Ljava/lang/Class;.$tipo"] = "Landroidx/activity/ComponentActivity_LifecycleAdapter;"

	for _, caso := range []struct {
		clase  *objetoDalvik
		espera int32
		tipo   string
	}{
		{lambda, 1, "LifecycleObserver por reflexión"},
		{adapter, 2, "GeneratedAdapter"},
	} {
		for vez := 0; vez < 2; vez++ {
			v, ok, err := m.intentaStub([]string{"Landroidx/lifecycle/Lifecycling;"},
				"getObserverConstructorType", "(Ljava/lang/Class;)I", []any{caso.clase}, nil)
			if err != nil || !ok {
				t.Fatalf("getObserverConstructorType: ok=%v err=%v", ok, err)
			}
			if v != caso.espera {
				t.Errorf("devolvió %v y se esperaba %d para %s", v, caso.espera, caso.tipo)
			}
		}
	}
	avisos := strings.Join(m.avisos, "\n")
	if !strings.Contains(avisos, "sin ejecutar el cuerpo del dex (aproximación)") {
		t.Errorf("falta el aviso de aproximación: %s", avisos)
	}
	if !strings.Contains(avisos, "LifecycleObserver por reflexión") || !strings.Contains(avisos, "GeneratedAdapter") {
		t.Errorf("el aviso no distingue el tipo sintético: %s", avisos)
	}
}

// TestBroadcastReceiversListaVaciaNoNula comprueba que el PackageManager devuelve una lista
// no nula aunque no haya ningún receptor registrado, y lo hace con el aviso de aproximación.
func TestBroadcastReceiversListaVaciaNoNula(t *testing.T) {
	m := maquinaDeStubs()
	pm := objDe("Landroid/content/pm/PackageManager;")
	intento := objDe("Landroid/content/Intent;")
	lista, ok, err := m.intentaStub([]string{"Landroid/content/pm/PackageManager;"},
		"queryBroadcastReceivers", "(Landroid/content/Intent;I)Ljava/util/List;",
		[]any{intento, int32(0)}, pm)
	if err != nil || !ok || lista == nil {
		t.Fatalf("queryBroadcastReceivers: v=%v ok=%v err=%v", lista, ok, err)
	}
	l, ok := lista.(*objetoDalvik)
	if !ok || l.clase != "Ljava/util/ArrayList;" || l.lista == nil || len(l.lista) != 0 {
		t.Fatalf("la lista devuelta no es un ArrayList vacío: %#v", lista)
	}
	avisos := strings.Join(m.avisos, "\n")
	if !strings.Contains(avisos, "queryBroadcastReceivers-inerte") {
		t.Errorf("falta el aviso de aproximación: %v", m.avisos)
	}
}

// TestBroadcastReceiversIteradorVacioNoNula comprueba la cadena que usaba Termux: el
// `iterator()` de la lista devuelta existe y su `hasNext()` da cero, sin un receptor nulo.
func TestBroadcastReceiversIteradorVacioNoNula(t *testing.T) {
	m := maquinaDeStubs()
	pm := objDe("Landroid/content/pm/PackageManager;")
	lista, ok, err := m.intentaStub([]string{"Landroid/content/pm/PackageManager;"},
		"queryBroadcastReceivers", "(Landroid/content/Intent;I)Ljava/util/List;",
		[]any{objDe("Landroid/content/Intent;"), int32(0)}, pm)
	if err != nil || !ok || lista == nil {
		t.Fatalf("queryBroadcastReceivers: v=%v ok=%v err=%v", lista, ok, err)
	}
	it, ok, err := m.intentaStub([]string{"Ljava/util/List;"}, "iterator",
		"()Ljava/util/Iterator;", nil, lista)
	if err != nil || !ok || it == nil {
		t.Fatalf("iterator: v=%v ok=%v err=%v", it, ok, err)
	}
	v, ok, err := m.intentaStub([]string{"Ljava/util/Iterator;"}, "hasNext", "()Z", nil, it)
	if err != nil || !ok {
		t.Fatalf("hasNext: ok=%v err=%v", ok, err)
	}
	if v != int32(0) {
		t.Errorf("hasNext devolvió %v y la lista está vacía", v)
	}
}

// TestBroadcastFalsificacionReceptorNulo reproduce la frontera anterior con los
// stubs apagados: `queryBroadcastReceivers` no se resuelve, el cero del List es un receptor nulo y
// el `iterator()` siguiente tampoco casa con ningún stub. Es el estado que hacía cortar a
// `sendTermuxOpenedBroadcast` con «se llamó a java.util.List.iterator sobre un objeto nulo».
func TestBroadcastFalsificacionReceptorNulo(t *testing.T) {
	stubsFrameworkActivos = false
	defer func() { stubsFrameworkActivos = true }()

	m := maquinaDeStubs()
	pm := objDe("Landroid/content/pm/PackageManager;")
	v, ok, err := m.intentaStub([]string{"Landroid/content/pm/PackageManager;"},
		"queryBroadcastReceivers", "(Landroid/content/Intent;I)Ljava/util/List;",
		[]any{objDe("Landroid/content/Intent;"), int32(0)}, pm)
	if err != nil || ok || v != nil {
		t.Fatalf("con los stubs apagados queryBroadcastReceivers se resolvió: v=%v ok=%v err=%v",
			v, ok, err)
	}
	receptor := valorCero("Ljava/util/List;")
	if receptor != nil {
		t.Fatalf("el cero del tipo de retorno es %v y se esperaba el receptor nulo", receptor)
	}
	v, ok, err = m.intentaStub([]string{"Ljava/util/List;"}, "iterator", "()Ljava/util/Iterator;",
		nil, receptor)
	if err != nil || ok {
		t.Fatalf("iterator sobre el cero se resolvió: v=%v ok=%v err=%v", v, ok, err)
	}
}

// cadenaGetLifecycle ejecuta `getLifecycle` sobre el receptor y encadena `addObserver` sobre lo que
// devolvió, con un dex mínimo sin cuerpos para que la resolución pase por `intentaStub`. Es la
// misma cadena que cortaba en NewPipe, sin APK ni navegador.
func cadenaGetLifecycle(receptor any) (*maquinaDalvik, any, error) {
	d := &dexFile{methods: []dexMethod{
		{owner: "Landroidx/lifecycle/LifecycleOwner;", name: "getLifecycle",
			proto: dexProto{shorty: "LLifecycle;", returnType: "Landroidx/lifecycle/Lifecycle;"}},
		{owner: "Landroidx/lifecycle/Lifecycle;", name: "addObserver",
			proto: dexProto{shorty: "VL", returnType: "V", params: []string{"Ljava/lang/Object;"}}},
	}}
	m := nuevaMaquina(&programaDalvik{dex: d, clases: map[string]*claseDalvik{}}, nil)
	regs := []any{receptor, nil, objDe("Landroidx/lifecycle/DefaultLifecycleObserver;")}
	lifecycle, err := m.invoca(0x6e, d, 0, []int{0}, regs, "Lorg/schabi/newpipe/MainActivity;")
	if err != nil {
		return m, lifecycle, err
	}
	regs[1] = lifecycle
	_, err = m.invoca(0x6e, d, 1, []int{1, 2}, regs, "Lorg/schabi/newpipe/MainActivity;")
	return m, lifecycle, err
}

func TestInvocaPublicaElOwnerDeLaAPIEnElDiagnostico(t *testing.T) {
	actividad := objDe("Lorg/schabi/newpipe/MainActivity;")
	actividad.campos["Landroidx/core/app/ComponentActivity;.mLifecycleRegistry"] =
		objDe("Landroidx/lifecycle/LifecycleRegistry;")
	m, _, err := cadenaGetLifecycle(actividad)
	if err != nil {
		t.Fatalf("la cadena getLifecycle/addObserver falló: %v", err)
	}
	const esperado = "androidx.lifecycle.LifecycleOwner.getLifecycle()Landroidx/lifecycle/Lifecycle;"
	for _, diagnostico := range m.diagnosticos {
		if diagnostico.Codigo == "lifecycle-del-dex" {
			if diagnostico.Origen != esperado {
				t.Fatalf("el diagnóstico atribuye el stub a %q; el method_id declara %q",
					diagnostico.Origen, esperado)
			}
			return
		}
	}
	t.Fatalf("la llamada a getLifecycle no publicó diagnóstico: %+v", m.diagnosticos)
}

// TestGetLifecycleDevuelveElRegistryDelDex comprueba que el stub entrega la MISMA referencia que el
// dex guardó en el campo de la actividad: no se fabrica un LifecycleRegistry ni un observador.
func TestGetLifecycleDevuelveElRegistryDelDex(t *testing.T) {
	m := maquinaDeStubs()
	actividad := objDe("Lorg/schabi/newpipe/MainActivity;")
	m.actividad = actividad
	m.metodoActual = "org.schabi.newpipe.MainActivity.onCreate()V"
	registry := objDe("Landroidx/lifecycle/LifecycleRegistry;")
	actividad.campos["Landroidx/core/app/ComponentActivity;.lifecycleRegistry"] = registry

	for _, candidato := range []string{
		"Landroidx/lifecycle/LifecycleOwner;",
		"Landroidx/savedstate/SavedStateRegistryOwner;",
	} {
		v, ok, err := m.intentaStub([]string{candidato}, "getLifecycle",
			"()Landroidx/lifecycle/Lifecycle;", nil, actividad)
		if err != nil || !ok {
			t.Fatalf("getLifecycle con %s: ok=%v err=%v", candidato, ok, err)
		}
		if v != registry {
			t.Errorf("getLifecycle con %s devolvió %v y se esperaba el registry del dex", candidato, v)
		}
	}
	// es un getter sin argumentos: con uno no debe casar
	if v, ok, err := m.intentaStub([]string{"Landroidx/lifecycle/LifecycleOwner;"}, "getLifecycle",
		"()Landroidx/lifecycle/Lifecycle;", []any{objDe("Ljava/lang/Object;")}, actividad); err != nil || ok || v != nil {
		t.Errorf("getLifecycle con un argumento casó: v=%v ok=%v err=%v", v, ok, err)
	}
	if avisos := strings.Join(m.avisos, "\n"); !strings.Contains(avisos, "LifecycleRegistry que el dex construyó") {
		t.Errorf("falta el aviso de aproximación: %s", avisos)
	}
	if len(m.diagnosticos) != 2 {
		t.Fatalf("getLifecycle publicó %d diagnósticos para sus dos firmas: %+v", len(m.diagnosticos), m.diagnosticos)
	}
	for _, candidato := range []string{"Landroidx/lifecycle/LifecycleOwner;", "Landroidx/savedstate/SavedStateRegistryOwner;"} {
		origen := claseCorta(candidato) + ".getLifecycle()Landroidx/lifecycle/Lifecycle;"
		encontrado := false
		for _, d := range m.diagnosticos {
			if d.Categoria == "api-aproximada" && d.Codigo == "lifecycle-del-dex" &&
				d.Origen == origen && d.Actividad == "org.schabi.newpipe.MainActivity" &&
				d.Metodo == m.metodoActual {
				encontrado = true
			}
		}
		if !encontrado {
			t.Errorf("getLifecycle no registró %s: %+v", origen, m.diagnosticos)
		}
	}
}

func TestGetLifecycleRegistraElRespaldoDelReceptor(t *testing.T) {
	m := maquinaDeStubs()
	actividad := objDe("Lorg/schabi/newpipe/MainActivity;")
	m.actividad = actividad
	m.metodoActual = "org.schabi.newpipe.MainActivity.onCreate()V"
	registry := objDe("Landroidx/lifecycle/LifecycleRegistry;")
	actividad.campos["campo-version-androidx"] = registry

	v, ok, err := m.intentaStub([]string{"Landroidx/lifecycle/LifecycleOwner;"}, "getLifecycle",
		"()Landroidx/lifecycle/Lifecycle;", nil, actividad)
	if err != nil || !ok || v != registry {
		t.Fatalf("getLifecycle no devolvió el registry sembrado: v=%v ok=%v err=%v", v, ok, err)
	}
	if len(m.diagnosticos) != 1 || m.diagnosticos[0].Categoria != "api-aproximada" ||
		m.diagnosticos[0].Codigo != "lifecycle-del-receptor" ||
		m.diagnosticos[0].Origen != "androidx.lifecycle.LifecycleOwner.getLifecycle()Landroidx/lifecycle/Lifecycle;" ||
		m.diagnosticos[0].Actividad != "org.schabi.newpipe.MainActivity" ||
		m.diagnosticos[0].Metodo != m.metodoActual {
		t.Errorf("el respaldo no conservó destino y caller: %+v", m.diagnosticos)
	}
}

// TestGetLifecycleLeeLasClavesDelDexDeGodot comprueba las dos claves `mLifecycleRegistry` que
// `dexdump` muestra en el dex de Godot: la de androidx.core y la de androidx.activity. Con una
// sola de ellas presente, `getLifecycle` entrega ESA referencia y el `addObserver` encadenado no
// corta. Es la frontera de 7279 pasos: con solo la clave histórica el cero llegaba al observador.
func TestGetLifecycleLeeLasClavesDelDexDeGodot(t *testing.T) {
	for _, clave := range []string{
		"Landroidx/core/app/ComponentActivity;.mLifecycleRegistry",
		"Landroidx/activity/ComponentActivity;.mLifecycleRegistry",
	} {
		t.Run(clave, func(t *testing.T) {
			actividad := objDe("Lcom/godot/game/GodotApp;")
			registry := objDe("Landroidx/lifecycle/LifecycleRegistry;")
			actividad.campos[clave] = registry

			for _, candidato := range []string{
				"Landroidx/lifecycle/LifecycleOwner;",
				"Landroidx/savedstate/SavedStateRegistryOwner;",
			} {
				m := maquinaDeStubs()
				v, ok, err := m.intentaStub([]string{candidato}, "getLifecycle",
					"()Landroidx/lifecycle/Lifecycle;", nil, actividad)
				if err != nil || !ok {
					t.Fatalf("getLifecycle con %s y clave %s: ok=%v err=%v", candidato, clave, ok, err)
				}
				if v != registry {
					t.Errorf("getLifecycle con %s y clave %s devolvió %v y se esperaba el registry del dex",
						candidato, clave, v)
				}
				if avisos := strings.Join(m.avisos, "\n"); !strings.Contains(avisos, "LifecycleRegistry que el dex construyó") {
					t.Errorf("falta el aviso de aproximación con %s: %s", clave, avisos)
				}
			}

			_, lifecycle, err := cadenaGetLifecycle(actividad)
			if lifecycle != registry {
				t.Fatalf("cadena con clave %s devolvió %v y se esperaba el registry", clave, lifecycle)
			}
			if err != nil {
				t.Fatalf("addObserver con clave %s falló: %v", clave, err)
			}
		})
	}
}

// TestGetLifecycleConStubsApagadosReapareceElError falsifica la base con el interruptor de
// previewstubsframework_test.go:232. Sin el stub, el cero del tipo llega a `addObserver` y reaparece
// «se llamó a androidx.lifecycle.Lifecycle.addObserver sobre un objeto nulo».
func TestGetLifecycleConStubsApagadosReapareceElError(t *testing.T) {
	stubsFrameworkActivos = false
	defer func() { stubsFrameworkActivos = true }()

	actividad := objDe("Lorg/schabi/newpipe/MainActivity;")
	registry := objDe("Landroidx/lifecycle/LifecycleRegistry;")
	actividad.campos["Landroidx/core/app/ComponentActivity;.lifecycleRegistry"] = registry

	_, lifecycle, err := cadenaGetLifecycle(actividad)
	if lifecycle != nil {
		t.Fatalf("con los stubs apagados getLifecycle devolvió %v y se esperaba el cero", lifecycle)
	}
	if err == nil || !strings.Contains(err.Error(),
		"androidx.lifecycle.Lifecycle.addObserver sobre un objeto nulo") {
		t.Fatalf("no reapareció el error original: %v", err)
	}

	// con los stubs encendidos la misma cadena entrega el registry y no corta
	stubsFrameworkActivos = true
	_, lifecycle, err = cadenaGetLifecycle(actividad)
	if lifecycle != registry {
		t.Fatalf("con los stubs encendidos getLifecycle devolvió %v y se esperaba el registry", lifecycle)
	}
	if err != nil {
		t.Fatalf("addObserver sobre el registry falló: %v", err)
	}
}

// TestGetLifecycleReceptorSinCampoSigueCortando impide que el stub invente un lifecycle: sin el
// campo que el propio dex escribe no casa, se devuelve el cero y `addObserver` corta igual que antes.
func TestGetLifecycleReceptorSinCampoSigueCortando(t *testing.T) {
	m := maquinaDeStubs()
	actividad := objDe("Lorg/schabi/newpipe/MainActivity;")
	v, ok, err := m.intentaStub([]string{"Landroidx/lifecycle/LifecycleOwner;"}, "getLifecycle",
		"()Landroidx/lifecycle/Lifecycle;", nil, actividad)
	if err != nil || ok || v != nil {
		t.Fatalf("sin el campo getLifecycle se resolvió: v=%v ok=%v err=%v", v, ok, err)
	}

	m, lifecycle, err := cadenaGetLifecycle(actividad)
	if lifecycle != nil {
		t.Fatalf("sin el campo getLifecycle devolvió %v y se esperaba el cero", lifecycle)
	}
	if err == nil || !strings.Contains(err.Error(), "Lifecycle.addObserver sobre un objeto nulo") {
		t.Fatalf("sin el campo no reapareció el error original: %v", err)
	}
	if avisos := strings.Join(m.avisos, "\n"); !strings.Contains(avisos, "no está en el dex ni en los stubs") {
		t.Errorf("el cero no se anunció como aproximación: %s", avisos)
	}
}

// TestDatosDelMapaAceptaLinkedHashMap fija el respaldo del `keyToProviders` que el dex crea con
// `new-instance Ljava/util/LinkedHashMap;`: sin él, `entrySet` devolvía el cero de Ljava/util/Set;
// y el `Set.iterator` siguiente reventaba en F-Droid y NewPipe. El mapa nace vacío: no se inventa
// ninguna clave.
func TestDatosDelMapaAceptaLinkedHashMap(t *testing.T) {
	mapa := objDe("Ljava/util/LinkedHashMap;")
	// la clave se siembra antes de la primera lectura: datosDelMapa cachea el respaldo en
	// `mapa.datos` y una lectura posterior no recorre otra vez los campos `mapa.*`.
	mapa.campos["mapa.claveSembrada"] = cadenaObjeto("valorSembrado")
	datos := datosDelMapa(mapa)
	if datos == nil {
		t.Fatal("datosDelMapa no reconoció el LinkedHashMap del dex")
	}
	if textoDe(datos["claveSembrada"]) != "valorSembrado" {
		t.Errorf("la clave sembrada no se leyó: %v", datos)
	}
	// un mapa sin sembrar nace vacío y no inventa ninguna clave
	if datos := datosDelMapa(objDe("Ljava/util/LinkedHashMap;")); len(datos) != 0 {
		t.Errorf("el mapa nació con %d claves inventadas", len(datos))
	}
}

// TestGetSavedStateRegistryDevuelveElDelDex comprueba que el getter acotado entrega solo la
// referencia que el dex guardó en el controlador de la actividad, y que sin ese campo no casa.
func TestGetSavedStateRegistryDevuelveElDelDex(t *testing.T) {
	m := maquinaDeStubs()
	actividad := objDe("Lorg/schabi/newpipe/MainActivity;")
	m.actividad = actividad
	m.metodoActual = "org.schabi.newpipe.MainActivity.onCreate()V"
	registry := objDe("Landroidx/savedstate/SavedStateRegistry;")
	controlador := objDe("Landroidx/savedstate/SavedStateRegistryController;")
	controlador.campos["Landroidx/savedstate/SavedStateRegistryController;.savedStateRegistry"] = registry
	actividad.campos["Landroidx/activity/ComponentActivity;.mSavedStateRegistryController"] = controlador

	v, ok, err := m.intentaStub([]string{"Landroidx/savedstate/SavedStateRegistryOwner;"},
		"getSavedStateRegistry", "()Landroidx/savedstate/SavedStateRegistry;", nil, actividad)
	if err != nil || !ok || v != registry {
		t.Fatalf("getSavedStateRegistry: v=%v ok=%v err=%v", v, ok, err)
	}
	if avisos := strings.Join(m.avisos, "\n"); !strings.Contains(avisos, "SavedStateRegistry que el dex construyó") {
		t.Errorf("falta el aviso de aproximación: %s", avisos)
	}
	if len(m.diagnosticos) != 1 || m.diagnosticos[0].Categoria != "api-aproximada" ||
		m.diagnosticos[0].Codigo != "savedstate-registry-del-dex" ||
		m.diagnosticos[0].Origen != "androidx.savedstate.SavedStateRegistryOwner.getSavedStateRegistry()Landroidx/savedstate/SavedStateRegistry;" ||
		m.diagnosticos[0].Actividad != "org.schabi.newpipe.MainActivity" ||
		m.diagnosticos[0].Metodo != m.metodoActual ||
		m.diagnosticos[0].Mensaje != m.avisos[len(m.avisos)-1] {
		t.Errorf("getSavedStateRegistry perdió su contexto tipado: avisos=%v diagnósticos=%+v",
			m.avisos, m.diagnosticos)
	}

	// otra firma y otro receptor no deben casa: el stub no inventa un registry
	if v, ok, err := m.intentaStub([]string{"Landroidx/savedstate/SavedStateRegistryOwner;"},
		"getSavedStateRegistry", "()Landroidx/savedstate/SavedStateRegistry;", nil,
		objDe("Lorg/schabi/newpipe/MainActivity;")); err != nil || ok || v != nil {
		t.Errorf("sin el campo getSavedStateRegistry se resolvió: v=%v ok=%v err=%v", v, ok, err)
	}
}

// TestGetSavedStateRegistryConStubsApagados no entrega la referencia: el interruptor de
// previewstubsframework_test.go:232 debe devolverla al aviso de getter ausente de antes.
func TestGetSavedStateRegistryConStubsApagados(t *testing.T) {
	stubsFrameworkActivos = false
	defer func() { stubsFrameworkActivos = true }()
	m := maquinaDeStubs()
	actividad := objDe("Lorg/schabi/newpipe/MainActivity;")
	registry := objDe("Landroidx/savedstate/SavedStateRegistry;")
	controlador := objDe("Landroidx/savedstate/SavedStateRegistryController;")
	controlador.campos["Landroidx/savedstate/SavedStateRegistryController;.savedStateRegistry"] = registry
	actividad.campos["Landroidx/activity/ComponentActivity;.mSavedStateRegistryController"] = controlador

	v, ok, err := m.intentaStub([]string{"Landroidx/savedstate/SavedStateRegistryOwner;"},
		"getSavedStateRegistry", "()Landroidx/savedstate/SavedStateRegistry;", nil, actividad)
	if err != nil || ok || v != nil {
		t.Fatalf("con los stubs apagados getSavedStateRegistry se resolvió: v=%v ok=%v err=%v", v, ok, err)
	}
}

// cadenaFragmentSavedState ejecuta el par de llamadas que el `FragmentActivity.init` de Godot hace
// en el dex: el getter con `FragmentActivity` como dueño del ref y el
// `registerSavedStateProvider` sobre lo que devolvió. El dex es mínimo y no tiene cuerpos, así que
// la resolución pasa por `intentaStub`, igual que en la APK real.
func cadenaFragmentSavedState(receptor any) (*maquinaDalvik, any, error) {
	d := &dexFile{methods: []dexMethod{
		{owner: "Landroidx/fragment/app/FragmentActivity;", name: "getSavedStateRegistry",
			proto: dexProto{shorty: "LSavedStateRegistry;", returnType: "Landroidx/savedstate/SavedStateRegistry;"}},
		{owner: "Landroidx/savedstate/SavedStateRegistry;", name: "registerSavedStateProvider",
			proto: dexProto{shorty: "VLL", returnType: "V",
				params: []string{"Ljava/lang/String;", "Landroidx/savedstate/SavedStateRegistry$SavedStateProvider;"}}},
	}}
	m := nuevaMaquina(&programaDalvik{dex: d, clases: map[string]*claseDalvik{}}, nil)
	regs := []any{receptor, nil, cadenaObjeto("clave"),
		objDe("Landroidx/savedstate/SavedStateRegistry$SavedStateProvider;")}
	registry, err := m.invoca(0x6e, d, 0, []int{0}, regs, "Lorg/godotengine/godot/GodotActivity;")
	if err != nil {
		return m, registry, err
	}
	regs[1] = registry
	_, err = m.invoca(0x6e, d, 1, []int{1, 2, 3}, regs, "Lorg/godotengine/godot/GodotActivity;")
	return m, registry, err
}

// actividadConControladorDeSavedState monta la actividad con el controlador que el propio dex crea;
// es la única fuente del registry, sin objetos fabricados por el stub.
func actividadConControladorDeSavedState() (*objetoDalvik, *objetoDalvik) {
	actividad := objDe("Lorg/godotengine/godot/GodotActivity;")
	registry := objDe("Landroidx/savedstate/SavedStateRegistry;")
	controlador := objDe("Landroidx/savedstate/SavedStateRegistryController;")
	controlador.campos["Landroidx/savedstate/SavedStateRegistryController;.savedStateRegistry"] = registry
	actividad.campos["Landroidx/activity/ComponentActivity;.mSavedStateRegistryController"] = controlador
	return actividad, registry
}

// TestFragmentSavedStateDevuelveElRegistryDelControlador falsifica el caso de Godot: el getter
// declarado en FragmentActivity entrega la MISMA referencia que el controlador de la actividad
// guardó, avisa de la aproximación y el `registerSavedStateProvider` siguiente no corta.
func TestFragmentSavedStateDevuelveElRegistryDelControlador(t *testing.T) {
	actividad, registry := actividadConControladorDeSavedState()
	m := maquinaDeStubs()
	m.actividad = actividad
	m.metodoActual = "org.godotengine.godot.GodotActivity.onCreate()V"
	v, ok, err := m.intentaStub([]string{"Landroidx/fragment/app/FragmentActivity;"},
		"getSavedStateRegistry", "()Landroidx/savedstate/SavedStateRegistry;", nil, actividad)
	if err != nil || !ok || v != registry {
		t.Fatalf("FragmentActivity.getSavedStateRegistry: v=%v ok=%v err=%v", v, ok, err)
	}
	if avisos := strings.Join(m.avisos, "\n"); !strings.Contains(avisos, "FragmentActivity.getSavedStateRegistry") ||
		!strings.Contains(avisos, "aproximación") {
		t.Errorf("falta el aviso de aproximación de FragmentActivity: %s", avisos)
	}
	if len(m.diagnosticos) != 1 || m.diagnosticos[0].Categoria != "api-aproximada" ||
		m.diagnosticos[0].Codigo != "savedstate-registry-del-dex" ||
		m.diagnosticos[0].Origen != "androidx.fragment.app.FragmentActivity.getSavedStateRegistry()Landroidx/savedstate/SavedStateRegistry;" ||
		m.diagnosticos[0].Actividad != "org.godotengine.godot.GodotActivity" ||
		m.diagnosticos[0].Metodo != m.metodoActual {
		t.Errorf("FragmentActivity perdió su contexto tipado: avisos=%v diagnósticos=%+v",
			m.avisos, m.diagnosticos)
	}

	m, obtenido, err := cadenaFragmentSavedState(actividad)
	if err != nil {
		t.Fatalf("la cadena de Godot cortó con el registry del controlador: %v", err)
	}
	if obtenido != registry {
		t.Errorf("la cadena devolvió %v y se esperaba el registry del controlador", obtenido)
	}
	if avisos := strings.Join(m.avisos, "\n"); strings.Contains(avisos,
		"FragmentActivity.getSavedStateRegistry()Landroidx/savedstate/SavedStateRegistry; no está en el dex ni en los stubs") {
		t.Errorf("sigue el aviso del cero de antes: %s", avisos)
	}
}

// TestFragmentSavedStateSinControladorSigueCortando impide que el stub invente un registry: sin el
// controlador que escribe el dex, el cero llega al `registerSavedStateProvider` y corta igual.
func TestFragmentSavedStateSinControladorSigueCortando(t *testing.T) {
	actividad := objDe("Lorg/godotengine/godot/GodotActivity;")
	m, registry, err := cadenaFragmentSavedState(actividad)
	if registry != nil {
		t.Fatalf("sin controlador se devolvió %v y se esperaba el cero", registry)
	}
	if err == nil || !strings.Contains(err.Error(),
		"SavedStateRegistry.registerSavedStateProvider sobre un objeto nulo") {
		t.Fatalf("sin controlador no reapareció la frontera original: %v", err)
	}
	if avisos := strings.Join(m.avisos, "\n"); !strings.Contains(avisos,
		"FragmentActivity.getSavedStateRegistry()Landroidx/savedstate/SavedStateRegistry; no está en el dex ni en los stubs") {
		t.Errorf("el cero no se anunció como antes: %s", avisos)
	}
}

// TestFragmentSavedStateConStubsApagadosReapareceElError falsifica el caso A con el interruptor de
// previewstubsframework_test.go:232: sin el stub, aunque la actividad tenga controlador, reaparece
// la frontera de 8843 pasos; con él la misma cadena sigue.
func TestFragmentSavedStateConStubsApagadosReapareceElError(t *testing.T) {
	actividad, registry := actividadConControladorDeSavedState()
	stubsFrameworkActivos = false
	defer func() { stubsFrameworkActivos = true }()

	_, obtenido, err := cadenaFragmentSavedState(actividad)
	if obtenido != nil {
		t.Fatalf("con los stubs apagados se devolvió %v y se esperaba el cero", obtenido)
	}
	if err == nil || !strings.Contains(err.Error(),
		"SavedStateRegistry.registerSavedStateProvider sobre un objeto nulo") {
		t.Fatalf("con los stubs apagados no reapareció el error original: %v", err)
	}

	stubsFrameworkActivos = true
	_, obtenido, err = cadenaFragmentSavedState(actividad)
	if err != nil {
		t.Fatalf("con los stubs encendidos la cadena cortó: %v", err)
	}
	if obtenido != registry {
		t.Fatalf("con los stubs encendidos se devolvió %v y se esperaba el registry", obtenido)
	}
}

// aíslaServicios deja el registro de servicios vacío durante una prueba y lo restaura al salir. El
// interruptor `cargados` se pone a true para que la prueba no abra la APK del hospedador: todo lo que
// vea el iterador tiene que venir del zip que siembra la propia prueba.
func aíslaServicios(t *testing.T) {
	t.Helper()
	anterior := serviciosDelApk
	cargados := serviciosDelApkCargados
	t.Cleanup(func() {
		serviciosDelApk = anterior
		serviciosDelApkCargados = cargados
	})
	serviciosDelApk = map[string][]string{}
	serviciosDelApkCargados = true
}

// zipConServicio arma un APK mínimo en memoria con una sola entrada META-INF/services/<interfaz>.
func zipConServicio(t *testing.T, interfaz, contenido string) *zip.Reader {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, err := zw.Create("META-INF/services/" + interfaz)
	if err != nil {
		t.Fatalf("no se pudo crear la entrada de servicios: %v", err)
	}
	if _, err := w.Write([]byte(contenido)); err != nil {
		t.Fatalf("no se pudo escribir la entrada de servicios: %v", err)
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("no se pudo cerrar el zip de servicios: %v", err)
	}
	zr, err := zip.NewReader(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
	if err != nil {
		t.Fatalf("el zip de servicios no se pudo leer: %v", err)
	}
	return zr
}

// claseParaServicio es el `java.lang.Class` que el intérprete guarda para un literal `X.class`.
func claseParaServicio(descriptor string) *objetoDalvik {
	return &objetoDalvik{clase: "Ljava/lang/Class;", campos: map[string]any{
		"Ljava/lang/Class;.$tipo": descriptor,
	}}
}

// cargadorDeServicio pide el stub de ServiceLoader.load con la firma que F-Droid no encuentra en el
// dex y devuelve el objeto no nulo.
func cargadorDeServicio(t *testing.T, m *maquinaDalvik, descriptor string) *objetoDalvik {
	t.Helper()
	const proto = "(Ljava/lang/Class;Ljava/lang/ClassLoader;)Ljava/util/ServiceLoader;"
	v, ok, err := m.intentaStub([]string{"Ljava/util/ServiceLoader;"}, "load", proto,
		[]any{claseParaServicio(descriptor), nil}, nil)
	if err != nil || !ok {
		t.Fatalf("ServiceLoader.load(%s): ok=%v err=%v", descriptor, ok, err)
	}
	return esperaObjetoDeStub(t, v, "Ljava/util/ServiceLoader;")
}

func siguienteDeServicio(t *testing.T, m *maquinaDalvik, loader *objetoDalvik) (*objetoDalvik, any) {
	t.Helper()
	cursor := iteradorDeServicio(t, m, loader)
	siguiente, ok, err := m.intentaStub([]string{"Ljava/util/Iterator;"}, "next",
		"()Ljava/lang/Object;", nil, cursor)
	if err != nil || !ok {
		t.Fatalf("Iterator.next: ok=%v err=%v", ok, err)
	}
	return cursor, siguiente
}

func iteradorDeServicio(t *testing.T, m *maquinaDalvik, loader *objetoDalvik) *objetoDalvik {
	t.Helper()
	it, ok, err := m.intentaStub([]string{"Ljava/util/ServiceLoader;"}, "iterator",
		"()Ljava/util/Iterator;", nil, loader)
	if err != nil || !ok {
		t.Fatalf("ServiceLoader.iterator: ok=%v err=%v", ok, err)
	}
	return esperaObjetoDeStub(t, it, "Ljava/util/Iterator;")
}

func exigeDiagnosticoProveedorComoNombre(t *testing.T, m *maquinaDalvik, proveedor string) {
	t.Helper()
	for _, d := range m.diagnosticos {
		if d.Categoria == "api-aproximada" && d.Codigo == "service-loader-solo-nombre" &&
			d.Origen == proveedor+".<init>()V" && strings.Contains(d.Mensaje, "se conserva el nombre") {
			return
		}
	}
	t.Errorf("falta diagnóstico explícito para el proveedor %s: %+v", proveedor, m.diagnosticos)
}

// TestServiceLoaderLeeElServicioRealDelApk verifica el nombre declarado en el APK y que, al faltar
// esa clase en el dex de la prueba, el iterador conserva el nombre con un diagnóstico tipado.
func TestServiceLoaderLeeElServicioRealDelApk(t *testing.T) {
	aíslaServicios(t)
	registraServiciosDelApk(zipConServicio(t, "org.slf4j.spi.SLF4JServiceProvider",
		"# proveedor declarado en el APK\norg.slf4j.impl.LoggerServiceProvider\norg.slf4j.impl.LoggerServiceProvider\n\n"))
	m := maquinaDeStubs()
	loader := cargadorDeServicio(t, m, "Lorg/slf4j/spi/SLF4JServiceProvider;")
	if loader.campos[markerServicioCargador] != "org.slf4j.spi.SLF4JServiceProvider" {
		t.Errorf("el cargador no quedó ligado a la interfaz: %v", loader.campos)
	}
	it, ok, err := m.intentaStub([]string{"Ljava/util/ServiceLoader;"}, "iterator",
		"()Ljava/util/Iterator;", nil, loader)
	if err != nil || !ok {
		t.Fatalf("ServiceLoader.iterator: ok=%v err=%v", ok, err)
	}
	cursor := esperaObjetoDeStub(t, it, "Ljava/util/Iterator;")
	if len(cursor.iterando) != 1 {
		t.Fatalf("el iterador trae %d proveedores y el fichero declaraba uno: %v", len(cursor.iterando), cursor.iterando)
	}
	mas, ok, err := m.intentaStub([]string{"Ljava/util/Iterator;"}, "hasNext", "()Z", nil, cursor)
	if err != nil || !ok || mas != int32(1) {
		t.Fatalf("hasNext: v=%v ok=%v err=%v", mas, ok, err)
	}
	siguiente, ok, err := m.intentaStub([]string{"Ljava/util/Iterator;"}, "next",
		"()Ljava/lang/Object;", nil, cursor)
	if err != nil || !ok {
		t.Fatalf("next: ok=%v err=%v", ok, err)
	}
	esperaCadenaDeStub(t, siguiente, "org.slf4j.impl.LoggerServiceProvider")
	exigeDiagnosticoProveedorComoNombre(t, m, "org.slf4j.impl.LoggerServiceProvider")
	mas, _, _ = m.intentaStub([]string{"Ljava/util/Iterator;"}, "hasNext", "()Z", nil, cursor)
	if mas != int32(0) {
		t.Errorf("el iterador no se agotó tras next: %v", mas)
	}
	if avisos := strings.Join(m.avisos, "\n"); !strings.Contains(avisos, "aproximación") {
		t.Errorf("falta el aviso de aproximación: %s", avisos)
	}
}

// TestServiceLoaderInstanciaProveedorYEjecutaConstructor crea un proveedor que sí está en el dex.
// Su constructor escribe un campo observable: así se comprueba que Iterator.next ejecutó el cuerpo
// DEX y que no devolvió una cadena ni una instancia vacía.
func TestServiceLoaderInstanciaProveedorYEjecutaConstructor(t *testing.T) {
	aíslaServicios(t)
	const interfaz = "Ltest/Servicio;"
	const proveedor = "Ltest/Proveedor;"
	registraServiciosDelApk(zipConServicio(t, "test.Servicio", "test.Proveedor\ntest.Proveedor\n"))
	d := &dexFile{fields: []dexField{{owner: proveedor, typeOf: "I", name: "construido"}}}
	ctor := &metodoDalvik{nombre: "<init>", proto: "()V", retorno: "V", acceso: 0x0001, dex: d,
		item: &codeItem{registersSize: 2, insSize: 1, insnsSize: 4,
			insns: []uint16{0x7012, 0x1059, 0x0000, 0x000e}}}
	clase := &claseDalvik{nombre: proveedor, acceso: 0x0001, interfaces: []string{interfaz},
		metodos:   map[string]*metodoDalvik{"<init>()V": ctor},
		estaticos: map[string]any{}, estaticosIniciales: map[string]any{}}
	prog := &programaDalvik{dex: d, clases: map[string]*claseDalvik{proveedor: clase}}
	m := nuevaMaquina(prog, nil)
	loader := cargadorDeServicio(t, m, interfaz)
	cursor, siguiente := siguienteDeServicio(t, m, loader)
	if len(cursor.iterando) != 1 {
		t.Fatalf("ServiceLoader no eliminó el proveedor duplicado: %v", cursor.iterando)
	}
	instancia := esperaObjetoDeStub(t, siguiente, proveedor)
	if got := instancia.campos[claveCampo(d.fields[0])]; got != int32(7) {
		t.Fatalf("el constructor no escribió el campo: valor=%v campos=%v", got, instancia.campos)
	}
	_, repetida := siguienteDeServicio(t, m, loader)
	if repetida != instancia {
		t.Fatal("un segundo iterador no reutilizó la instancia en caché de ServiceLoader")
	}
	if _, ok, err := m.intentaStub([]string{"Ljava/util/ServiceLoader;"}, "reload", "()V", nil, loader); err != nil || !ok {
		t.Fatalf("ServiceLoader.reload: ok=%v err=%v", ok, err)
	}
	_, trasReload := siguienteDeServicio(t, m, loader)
	if trasReload == instancia {
		t.Fatal("ServiceLoader.reload conservó la instancia en caché")
	}
	if len(m.diagnosticos) != 0 {
		t.Errorf("el proveedor ejecutable dejó diagnósticos de fallback: %+v", m.diagnosticos)
	}
}

func TestServiceLoaderInicializaSuperclaseAntesDelProveedor(t *testing.T) {
	aíslaServicios(t)
	const servicio = "Ltest/Servicio;"
	const base = "Ltest/Base;"
	const proveedor = "Ltest/Proveedor;"
	datos := dexDeFuentes(t,
		fuenteJava{nombre: "Servicio.java", contenido: `package test; public interface Servicio {}`},
		fuenteJava{nombre: "Base.java", contenido: `package test; public class Base { public static int valor = 1; }`},
		fuenteJava{nombre: "Proveedor.java", contenido: `package test; public class Proveedor extends Base implements Servicio { public Proveedor() {} }`},
	)
	d, err := readDex(datos)
	if err != nil {
		t.Fatalf("no se pudo leer el DEX: %v", err)
	}
	prog, err := cargaPrograma(d)
	if err != nil {
		t.Fatalf("no se pudo cargar el DEX: %v", err)
	}
	registraServiciosDelApk(zipConServicio(t, "test.Servicio", "test.Proveedor\n"))
	m := nuevaMaquina(prog, nil)
	_, siguiente := siguienteDeServicio(t, m, cargadorDeServicio(t, m, servicio))
	esperaObjetoDeStub(t, siguiente, proveedor)
	if cl := prog.clases[base]; cl == nil || cl.clinitEstado != 2 {
		t.Fatalf("ServiceLoader no inicializó primero la superclase: %+v", cl)
	}
	if cl := prog.clases[proveedor]; cl == nil || cl.clinitEstado != 2 {
		t.Fatalf("ServiceLoader no inicializó al proveedor: %+v", cl)
	}
}

func TestServiceLoaderInicializaSuperinterfacesQueDeclaranDefault(t *testing.T) {
	aíslaServicios(t)
	const servicio = "Ltest/Servicio;"
	const padre = "Ltest/ServicioBase;"
	const proveedor = "Ltest/Proveedor;"
	d := &dexFile{}
	clinit := &metodoDalvik{nombre: "<clinit>", proto: "()V", retorno: "V", acceso: 0x0008, dex: d,
		item: &codeItem{registersSize: 0, insSize: 0, insnsSize: 1, insns: []uint16{0x000e}}}
	metodoDefault := &metodoDalvik{nombre: "nombre", proto: "()I", retorno: "I", acceso: 0x0001, dex: d,
		item: &codeItem{registersSize: 1, insSize: 1, insnsSize: 2, insns: []uint16{0x0012, 0x000f}}}
	ctor := &metodoDalvik{nombre: "<init>", proto: "()V", retorno: "V", acceso: 0x0001, dex: d,
		item: &codeItem{registersSize: 1, insSize: 1, insnsSize: 1, insns: []uint16{0x000e}}}
	prog := &programaDalvik{dex: d, clases: map[string]*claseDalvik{
		padre: {nombre: padre, acceso: 0x0201, metodos: map[string]*metodoDalvik{
			"<clinit>()V": clinit, "nombre()I": metodoDefault,
		}},
		servicio: {nombre: servicio, acceso: 0x0201, interfaces: []string{padre}, metodos: map[string]*metodoDalvik{}},
		proveedor: {nombre: proveedor, super: "Ljava/lang/Object;", acceso: 0x0001,
			interfaces: []string{servicio}, metodos: map[string]*metodoDalvik{"<init>()V": ctor}},
	}}
	registraServiciosDelApk(zipConServicio(t, "test.Servicio", "test.Proveedor\n"))
	m := nuevaMaquina(prog, nil)
	_, siguiente := siguienteDeServicio(t, m, cargadorDeServicio(t, m, servicio))
	esperaObjetoDeStub(t, siguiente, proveedor)
	if cl := prog.clases[padre]; cl.clinitEstado != 2 {
		t.Fatalf("ServiceLoader no inicializó la superinterfaz con método default: %+v", cl)
	}
}

// TestServiceLoaderSinConstructorConservaNombre cubre el fallback distinto de «clase ausente»:
// el proveedor existe en el DEX, pero no publica un constructor sin argumentos ejecutable.
func TestServiceLoaderSinConstructorConservaNombre(t *testing.T) {
	aíslaServicios(t)
	const interfaz = "Ltest/Servicio;"
	const proveedor = "Ltest/Proveedor;"
	registraServiciosDelApk(zipConServicio(t, "test.Servicio", "test.Proveedor\n"))
	prog := &programaDalvik{dex: &dexFile{}, clases: map[string]*claseDalvik{
		proveedor: {nombre: proveedor, acceso: 0x0001, interfaces: []string{interfaz},
			metodos: map[string]*metodoDalvik{}},
	}}
	m := nuevaMaquina(prog, nil)
	loader := cargadorDeServicio(t, m, interfaz)
	_, siguiente := siguienteDeServicio(t, m, loader)
	esperaCadenaDeStub(t, siguiente, "test.Proveedor")
	exigeDiagnosticoProveedorComoNombre(t, m, "test.Proveedor")
}

func TestServiceLoaderEnvuelaErroresDeCargaComoServiceConfigurationError(t *testing.T) {
	aíslaServicios(t)
	const interfaz = "Ltest/Servicio;"
	const proveedor = "Ltest/Proveedor;"
	registraServiciosDelApk(zipConServicio(t, "test.Servicio", "test.Proveedor\n"))
	for _, falloEnClinit := range []bool{true, false} {
		nombrePrueba := "constructor"
		if falloEnClinit {
			nombrePrueba = "inicializador"
		}
		t.Run(nombrePrueba, func(t *testing.T) {
			cuerpoFalla := &codeItem{registersSize: 3, insSize: 1, insnsSize: 5,
				insns: []uint16{0x1012, 0x0112, 0x0093, 0x0100, 0x000e}}
			ctorItem := &codeItem{registersSize: 1, insSize: 1, insnsSize: 1, insns: []uint16{0x000e}}
			if !falloEnClinit {
				ctorItem = cuerpoFalla
			}
			d := &dexFile{}
			metodos := map[string]*metodoDalvik{
				"<init>()V": {nombre: "<init>", proto: "()V", retorno: "V", acceso: 0x0001,
					item: ctorItem, dex: d},
			}
			if falloEnClinit {
				metodos["<clinit>()V"] = &metodoDalvik{nombre: "<clinit>", proto: "()V", retorno: "V",
					acceso: 0x0008, item: &codeItem{registersSize: 3, insnsSize: 5,
						insns: []uint16{0x1012, 0x0112, 0x0093, 0x0100, 0x000e}}, dex: d}
			}
			clase := &claseDalvik{nombre: proveedor, acceso: 0x0001, interfaces: []string{interfaz}, metodos: metodos,
				estaticos: map[string]any{}, estaticosIniciales: map[string]any{}}
			m := nuevaMaquina(&programaDalvik{dex: d, clases: map[string]*claseDalvik{proveedor: clase}}, nil)
			loader := cargadorDeServicio(t, m, interfaz)
			cursor := iteradorDeServicio(t, m, loader)
			_, ok, err := m.intentaStub([]string{"Ljava/util/Iterator;"}, "next",
				"()Ljava/lang/Object;", nil, cursor)
			if !ok || err == nil {
				t.Fatalf("next no propagó el fallo de %s: ok=%v err=%v", nombrePrueba, ok, err)
			}
			ex := excepcionDe(err)
			if ex == nil || ex.tipo != "Ljava/util/ServiceConfigurationError;" {
				t.Fatalf("next devolvió %T %v en vez de ServiceConfigurationError", err, err)
			}
			if !m.tipoAcepta("Ljava/lang/Error;", ex.tipo) || m.tipoAcepta("Ljava/lang/Exception;", ex.tipo) {
				t.Errorf("la jerarquía del ServiceConfigurationError no coincide con Error: %s", ex.tipo)
			}
			causa, ok, err := m.intentaStub([]string{"Ljava/lang/Throwable;"}, "getCause",
				"()Ljava/lang/Throwable;", nil, ex.objeto)
			if err != nil || !ok {
				t.Fatalf("Throwable.getCause no expuso la causa: ok=%v err=%v", ok, err)
			}
			objCausa, ok := causa.(*objetoDalvik)
			if !ok {
				t.Fatalf("getCause devolvió %T %v, se esperaba un objeto Dalvik", causa, causa)
			}
			if falloEnClinit {
				if objCausa.clase != "Ljava/lang/ExceptionInInitializerError;" {
					t.Fatalf("el fallo de <clinit> quedó como %s; se esperaba ExceptionInInitializerError", objCausa.clase)
				}
				causaInterna, ok, err := m.intentaStub([]string{"Ljava/lang/Throwable;"}, "getCause",
					"()Ljava/lang/Throwable;", nil, objCausa)
				objInterna, esObjeto := causaInterna.(*objetoDalvik)
				if err != nil || !ok || !esObjeto || objInterna == nil ||
					objInterna.clase != "Ljava/lang/ArithmeticException;" {
					t.Errorf("ExceptionInInitializerError perdió la causa aritmética: valor=%v ok=%v err=%v",
						causaInterna, ok, err)
				}
			} else if objCausa.clase != "Ljava/lang/ArithmeticException;" {
				t.Errorf("el fallo del constructor quedó como %s, se esperaba ArithmeticException", objCausa.clase)
			}
		})
	}
}

func TestServiceLoaderNoInstanciaProveedorDeOtraInterfaz(t *testing.T) {
	aíslaServicios(t)
	const interfaz = "Ltest/Servicio;"
	const proveedor = "Ltest/Proveedor;"
	registraServiciosDelApk(zipConServicio(t, "test.Servicio", "test.Proveedor\n"))
	d := &dexFile{}
	ctor := &metodoDalvik{nombre: "<init>", proto: "()V", retorno: "V", acceso: 0x0001,
		item: &codeItem{registersSize: 1, insSize: 1, insnsSize: 1, insns: []uint16{0x000e}}, dex: d}
	clase := &claseDalvik{nombre: proveedor, acceso: 0x0001,
		metodos: map[string]*metodoDalvik{"<init>()V": ctor}}
	m := nuevaMaquina(&programaDalvik{dex: d, clases: map[string]*claseDalvik{proveedor: clase}}, nil)
	loader := cargadorDeServicio(t, m, interfaz)
	_, siguiente := siguienteDeServicio(t, m, loader)
	esperaCadenaDeStub(t, siguiente, "test.Proveedor")
	exigeDiagnosticoProveedorComoNombre(t, m, "test.Proveedor")
}

func TestCargaProgramaConservaInterfacesYJerarquiaDEX(t *testing.T) {
	datos := dexDeFuentes(t,
		fuenteJava{nombre: "Servicio.java", contenido: `package test; public interface Servicio {}`},
		fuenteJava{nombre: "Base.java", contenido: `package test; public class Base implements Servicio {}`},
		fuenteJava{nombre: "Proveedor.java", contenido: `package test; public class Proveedor extends Base { public Proveedor() {} }`},
	)
	d, err := readDex(datos)
	if err != nil {
		t.Fatalf("no se pudo releer el DEX: %v", err)
	}
	prog, err := cargaPrograma(d)
	if err != nil {
		t.Fatalf("no se pudo cargar el programa: %v", err)
	}
	base := prog.clases["Ltest/Base;"]
	if base == nil || len(base.interfaces) != 1 || base.interfaces[0] != "Ltest/Servicio;" {
		t.Fatalf("la interfaz del type_list se perdió en cargaPrograma: %+v", base)
	}
	if !implementaInterfazDex(prog, "Ltest/Proveedor;", "Ltest/Servicio;") {
		t.Fatal("la búsqueda no siguió la interfaz que declara una superclase")
	}
	maquina := nuevaMaquina(prog, nil)
	if !maquina.esDe(&objetoDalvik{clase: "Ltest/Proveedor;"}, "Ltest/Servicio;") {
		t.Fatal("instance-of no reconoció la interfaz declarada por una superclase")
	}
	proveedor := prog.clases["Ltest/Proveedor;"]
	if proveedor == nil || proveedor.acceso&0x0001 == 0 {
		t.Fatalf("no se conservaron los flags públicos de la clase: %+v", proveedor)
	}
	estado := capturaEstado(nuevaMaquina(prog, nil))
	// Simula el JSON de una sesión anterior a los campos de clase nuevos: el DEX del estado basta
	// para reponer los flags e interfaces sin perder la capacidad de validar al proveedor.
	proveedorEstado := estado.Clases["Ltest/Proveedor;"]
	proveedorEstado.Acceso = 0
	proveedorEstado.Interfaces = nil
	estado.Clases["Ltest/Proveedor;"] = proveedorEstado
	restaurada, err := restauraEstado(estado)
	if err != nil {
		t.Fatalf("no se rehidrató el estado de clases: %v", err)
	}
	if !implementaInterfazDex(restaurada.prog, "Ltest/Proveedor;", "Ltest/Servicio;") ||
		restaurada.prog.clases["Ltest/Proveedor;"].acceso&0x0001 == 0 {
		t.Fatal("la instantánea perdió interfaces o flags de clase para el siguiente ServiceLoader")
	}
}

// TestServiceLoaderSinFicheroDaIteradorVacio cubre las dos llamadas de coil3: una interfaz sin
// entrada META-INF/services entrega un iterador no nulo y vacío, sin fabricar proveedores.
func TestServiceLoaderSinFicheroDaIteradorVacio(t *testing.T) {
	aíslaServicios(t)
	m := maquinaDeStubs()
	for _, descriptor := range []string{"Lcoil3/ImageLoader;", "Lcoil3/ImageLoaderFactory;"} {
		loader := cargadorDeServicio(t, m, descriptor)
		it, ok, err := m.intentaStub([]string{"Ljava/util/ServiceLoader;"}, "iterator",
			"()Ljava/util/Iterator;", nil, loader)
		if err != nil || !ok {
			t.Fatalf("iterator de %s: ok=%v err=%v", descriptor, ok, err)
		}
		cursor := esperaObjetoDeStub(t, it, "Ljava/util/Iterator;")
		if len(cursor.iterando) != 0 {
			t.Errorf("%s entregó %d proveedores sin fichero: %v", descriptor, len(cursor.iterando), cursor.iterando)
		}
	}
	if avisos := strings.Join(m.avisos, "\n"); !strings.Contains(avisos, "0 proveedor(es)") {
		t.Errorf("el aviso no dice que no hay proveedores: %s", avisos)
	}
}

// TestServiceLoaderReceptorNuloSigueCortando congela el guardián de `invoca`: aunque el stub devuelva
// un cargador, un iterator invocado sobre un receptor nulo debe seguir dando el error original.
func TestServiceLoaderReceptorNuloSigueCortando(t *testing.T) {
	d := &dexFile{methods: []dexMethod{{
		owner: "Ljava/util/ServiceLoader;",
		name:  "iterator",
		proto: dexProto{shorty: "()Ljava/util/Iterator;", returnType: "Ljava/util/Iterator;"},
	}}}
	m := &maquinaDalvik{vistos: map[string]bool{}}
	_, err := m.invoca(0x6e, d, 0, []int{0}, []any{nil}, "Ljava/util/ServiceLoader;")
	if err == nil || !strings.Contains(err.Error(), "java.util.ServiceLoader.iterator sobre un objeto nulo") {
		t.Errorf("el receptor nulo no cortó con el error esperado: %v", err)
	}
}

// TestServiceLoaderConStubsApagadosVuelveAlCero es la falsación A/B: con el interruptor apagado el
// cargador no se modela, el cero llega al iterador y reaparece la frontera de 7272 pasos.
func TestServiceLoaderConStubsApagadosVuelveAlCero(t *testing.T) {
	aíslaServicios(t)
	registraServiciosDelApk(zipConServicio(t, "org.slf4j.spi.SLF4JServiceProvider",
		"org.slf4j.impl.LoggerServiceProvider\n"))
	stubsFrameworkActivos = false
	defer func() { stubsFrameworkActivos = true }()
	m := maquinaDeStubs()
	const proto = "(Ljava/lang/Class;Ljava/lang/ClassLoader;)Ljava/util/ServiceLoader;"
	v, ok, err := m.intentaStub([]string{"Ljava/util/ServiceLoader;"}, "load", proto,
		[]any{claseParaServicio("Lorg/slf4j/spi/SLF4JServiceProvider;"), nil}, nil)
	if err != nil || ok || v != nil {
		t.Errorf("con los stubs apagados load se resolvió: v=%v ok=%v err=%v", v, ok, err)
	}
	d := &dexFile{methods: []dexMethod{{
		owner: "Ljava/util/ServiceLoader;",
		name:  "iterator",
		proto: dexProto{shorty: "()Ljava/util/Iterator;", returnType: "Ljava/util/Iterator;"},
	}}}
	_, err = m.invoca(0x6e, d, 0, []int{0}, []any{nil}, "Ljava/util/ServiceLoader;")
	if err == nil || !strings.Contains(err.Error(), "java.util.ServiceLoader.iterator sobre un objeto nulo") {
		t.Errorf("sin el stub no reapareció el error original: %v", err)
	}
}

// apkServiciosMontada permite correr la falsificación en el hospedador de Node con la APK real
// montada: el shim no propaga variables de entorno al binario de Go, pero sí sus argumentos.
var apkServiciosMontada = flag.String("apk-servicios", "", "APK montada en el hospedador para la prueba de servicios")

// aíslaLosServiciosDelPreview limpia el registro global y lo devuelve al salir. El indicador se pone
// a false a propósito: la llamada de preview.go tiene que ser la que lo active desde el zip.
func aíslaLosServiciosDelPreview(t *testing.T) {
	t.Helper()
	anterior := serviciosDelApk
	cargados := serviciosDelApkCargados
	t.Cleanup(func() {
		serviciosDelApk = anterior
		serviciosDelApkCargados = cargados
	})
	serviciosDelApk = map[string][]string{}
	serviciosDelApkCargados = false
}

// apkConServicioParaPreview arma el paquete mínimo que la vista previa necesita: manifiesto escrito
// por el fork y la entrada META-INF/services con el proveedor que se quiera medir.
func apkConServicioParaPreview(t *testing.T, proveedor string) []byte {
	t.Helper()
	manifiesto, err := escribeAXML(manifiestoDelStudio())
	if err != nil {
		t.Fatalf("el manifiesto de la prueba: %v", err)
	}
	return zipDeEntradas(t, map[string][]byte{
		"AndroidManifest.xml": manifiesto,
		"META-INF/services/org.slf4j.spi.SLF4JServiceProvider": []byte(
			"# proveedor declarado en el APK\n" + proveedor + "\n\n"),
	})
}

// TestServiciosDelApkDisponiblesEnLaPestana verifica el enganche de preview.go: con una APK señuelo
// en os.Args, el proveedor que entrega ServiceLoader viene del zip que recibió la vista previa y no
// del hospedador. Si se retira registraServiciosDeLaAPKEnPreview, el mapa queda vacío y falla.
func TestServiciosDelApkDisponiblesEnLaPestana(t *testing.T) {
	aíslaLosServiciosDelPreview(t)
	datos := apkConServicioParaPreview(t, "org.slf4j.impl.LoggerServiceProvider")
	if ruta := *apkServiciosMontada; ruta != "" {
		montada, err := os.ReadFile(ruta)
		if err != nil {
			t.Fatalf("la APK montada %q no se pudo leer: %v", ruta, err)
		}
		datos = montada
		t.Logf("APK montada: %s (%d bytes)", ruta, len(datos))
	}
	senuelo := filepath.Join(t.TempDir(), "senuelo.apk")
	if err := os.WriteFile(senuelo, apkConServicioParaPreview(t, "org.fdroid.ProveedorInventado"), 0o600); err != nil {
		t.Fatalf("el APK señuelo no se pudo escribir: %v", err)
	}
	argsPrevios := os.Args
	os.Args = []string{"apkc", "preview", senuelo}
	t.Cleanup(func() { os.Args = argsPrevios })

	modelo, err := modeloVistaDeAPKCon(datos, "", false)
	if err != nil || modelo == nil {
		t.Fatalf("la vista previa de la APK con servicios falló: modelo=%v err=%v", modelo, err)
	}
	proveedores := serviciosDelApk["org.slf4j.spi.SLF4JServiceProvider"]
	if len(proveedores) != 1 || proveedores[0] != "org.slf4j.impl.LoggerServiceProvider" {
		t.Fatalf("el zip no aportó el proveedor real (o se leyó el señuelo): %v", proveedores)
	}

	m := maquinaDeStubs()
	loader := cargadorDeServicio(t, m, "Lorg/slf4j/spi/SLF4JServiceProvider;")
	cursor, siguiente := siguienteDeServicio(t, m, loader)
	if len(cursor.iterando) != 1 {
		t.Fatalf("el iterador trae %d proveedores y el fichero declaraba uno: %v", len(cursor.iterando), cursor.iterando)
	}
	esperaCadenaDeStub(t, siguiente, "org.slf4j.impl.LoggerServiceProvider")
	exigeDiagnosticoProveedorComoNombre(t, m, "org.slf4j.impl.LoggerServiceProvider")
	if avisos := strings.Join(m.avisos, "\n"); !strings.Contains(avisos, "1 proveedor(es)") ||
		!strings.Contains(avisos, "aproximación") {
		t.Errorf("los avisos no cuentan proveedores ni explican el fallback: %s", avisos)
	}
}

// TestServiciosDelApkSinAPKEnArgs verifica que el proveedor llega solo del zip ya abierto: sin
// ninguna APK en los argumentos, la vista previa entrega el nombre escrito en META-INF/services.
func TestServiciosDelApkSinAPKEnArgs(t *testing.T) {
	aíslaLosServiciosDelPreview(t)
	datos := apkConServicioParaPreview(t, "org.slf4j.impl.LoggerServiceProvider")
	argsPrevios := os.Args
	os.Args = []string{"apkc", "preview"}
	t.Cleanup(func() { os.Args = argsPrevios })

	modelo, err := modeloVistaDeAPKCon(datos, "", false)
	if err != nil || modelo == nil {
		t.Fatalf("la vista previa sin APK en argumentos falló: modelo=%v err=%v", modelo, err)
	}
	proveedores := serviciosDelApk["org.slf4j.spi.SLF4JServiceProvider"]
	if len(proveedores) != 1 || proveedores[0] != "org.slf4j.impl.LoggerServiceProvider" {
		t.Fatalf("sin APK en os.Args el proveedor no vino del zip: %v", proveedores)
	}

	m := maquinaDeStubs()
	loader := cargadorDeServicio(t, m, "Lorg/slf4j/spi/SLF4JServiceProvider;")
	_, siguiente := siguienteDeServicio(t, m, loader)
	esperaCadenaDeStub(t, siguiente, "org.slf4j.impl.LoggerServiceProvider")
	exigeDiagnosticoProveedorComoNombre(t, m, "org.slf4j.impl.LoggerServiceProvider")
}

// TestPreviewSinFicheroDeServiciosDaIteradorVacio comprueba el otro lado del enganche: una APK sin
// entrada META-INF/services deja el mapa vacío y el iterador no inventa ningún proveedor.
func TestPreviewSinFicheroDeServiciosDaIteradorVacio(t *testing.T) {
	aíslaLosServiciosDelPreview(t)
	manifiesto, err := escribeAXML(manifiestoDelStudio())
	if err != nil {
		t.Fatalf("el manifiesto de la prueba: %v", err)
	}
	argsPrevios := os.Args
	os.Args = []string{"apkc", "preview"}
	t.Cleanup(func() { os.Args = argsPrevios })
	modelo, err := modeloVistaDeAPKCon(zipDeEntradas(t, map[string][]byte{
		"AndroidManifest.xml": manifiesto,
	}), "", false)
	if err != nil || modelo == nil {
		t.Fatalf("la vista previa sin servicios falló: modelo=%v err=%v", modelo, err)
	}
	if len(serviciosDelApk) != 0 {
		t.Fatalf("sin entrada de servicios el registro no está vacío: %v", serviciosDelApk)
	}
	m := maquinaDeStubs()
	loader := cargadorDeServicio(t, m, "Lcoil3/ImageLoader;")
	it, ok, err := m.intentaStub([]string{"Ljava/util/ServiceLoader;"}, "iterator",
		"()Ljava/util/Iterator;", nil, loader)
	if err != nil || !ok {
		t.Fatalf("iterator sin fichero: ok=%v err=%v", ok, err)
	}
	cursor := esperaObjetoDeStub(t, it, "Ljava/util/Iterator;")
	if len(cursor.iterando) != 0 {
		t.Errorf("el iterador inventó %d proveedores sin fichero: %v", len(cursor.iterando), cursor.iterando)
	}
	if avisos := strings.Join(m.avisos, "\n"); !strings.Contains(avisos, "0 proveedor(es)") {
		t.Errorf("el aviso no dice que no hay proveedores: %s", avisos)
	}
}

// tablaDeTemaSplash escribe un color y un estilo con dos atributos reales: uno apunta al color y el
// otro a un atributo del framework ausente de la tabla. No hay aquí ningún valor inventado.
func tablaDeTemaSplash(t *testing.T) *tablaRecursos {
	t.Helper()
	tb := tablaEscribir{
		idPaquete:     0x7f,
		nombrePaquete: "com.prueba.tema",
		global:        []string{"fondo", "tema"},
		globalUTF8:    true,
		nombresTipo:   []string{"color", "style"},
		claves:        []string{"fondo", "tema"},
		clavesUTF8:    true,
		tipos: []tipoEscribir{
			{id: 1, specFlags: []uint32{0x00000001}, bloques: []bloqueEscribir{{entradas: []entradaEscribir{
				{clave: 0, valor: valorEscribir{tipo: tipoColorRGB8, datos: 0xff336699}},
			}}}},
			{id: 2, specFlags: []uint32{0x00000001}, bloques: []bloqueEscribir{{entradas: []entradaEscribir{
				{clave: 1, flags: 0x0001, compleja: true, registros: []registroEscribir{
					{nombre: 0x7f030015, valor: valorEscribir{tipo: tipoReferencia, datos: 0x7f010000}},
					{nombre: 0x7f030013, valor: valorEscribir{tipo: tipoAtributo, datos: 0x01010031}},
				}},
			}}}},
		},
	}
	datos, err := escribeTablaRecursos(tb)
	if err != nil {
		t.Fatalf("la tabla del tema: %v", err)
	}
	tr, err := leeTabla(datos)
	if err != nil {
		t.Fatalf("la tabla del tema no se deja leer: %v", err)
	}
	return tr
}

// TestTemaSplash falsifica el primer paso de la frontera de 8980 pasos: `getTheme` tiene que
// entregar un Theme no nulo enlazado a la actividad ya a la tabla del APK.
func TestTemaSplash(t *testing.T) {
	m := maquinaDeStubs()
	m.tabla = tablaDeTemaSplash(t)
	actividad := objDe("Lcom/prueba/GodotApp;")
	m.actividad = actividad

	v, ok, err := m.intentaStub([]string{"Lcom/prueba/GodotApp;", "Landroid/app/Activity;"},
		"getTheme", "()Landroid/content/res/Resources$Theme;", nil, actividad)
	if err != nil || !ok || v == nil {
		t.Fatalf("getTheme: v=%v ok=%v err=%v", v, ok, err)
	}
	tema := esperaObjetoDeStub(t, v, "Landroid/content/res/Resources$Theme;")
	if !esTemaSintetico(tema) || tablaDeTemaSintetico(tema) != m.tabla {
		t.Fatal("el Theme no está enlazado a la tabla del APK")
	}
	if tema.campos["tema.actividad"] != actividad {
		t.Fatal("el Theme no está enlazado a la actividad")
	}
	if avisos := strings.Join(m.avisos, "\n"); !strings.Contains(avisos, "tema-sintetico: Activity.getTheme") {
		t.Errorf("getTheme no dejó el aviso del tema sintético: %v", m.avisos)
	}
}

func TestThemeSyntheticUsesManifestStyleFromResourceTable(t *testing.T) {
	m := maquinaDeStubs()
	m.tabla = tablaDeTemaSplash(t)
	m.tabla.temaManifiesto = 0x7f020001
	tema := m.temaSintetico(objDe("Lcom/prueba/GodotApp;"))
	if got, _ := aInt32(tema.campos["tema.id"]); got != 0x7f020001 {
		t.Fatalf("tema.id = %#x, want manifest style %#x", got, 0x7f020001)
	}
	if _, _, ok := valorDeAtributoTema(tema, 0x7f030015); !ok {
		t.Fatal("el tema sintético no leyó el atributo del estilo declarado por el manifiesto")
	}
}

// TestResolveAttribute comprueba las dos mitades del contrato: un id de la tabla se resuelve
// escribiendo el TypedValue, y un id del framework ausente de resources.arsc devuelve false sin
// escribir un color inventado.
func TestResolveAttribute(t *testing.T) {
	m := maquinaDeStubs()
	m.tabla = tablaDeTemaSplash(t)
	tema := m.temaSintetico(objDe("Lcom/prueba/GodotApp;"))
	destino := objDe("Landroid/util/TypedValue;")
	candidatos := []string{"Landroid/content/res/Resources$Theme;"}

	v, ok, err := m.intentaStub(candidatos, "resolveAttribute", "(ILandroid/util/TypedValue;Z)Z",
		[]any{int32(0x7f030015), destino, int32(1)}, tema)
	if err != nil || !ok || v != int32(1) {
		t.Fatalf("resolveAttribute: v=%v ok=%v err=%v", v, ok, err)
	}
	if destino.campos["Landroid/util/TypedValue;.resourceId"] != int32(0x7f010000) {
		t.Errorf("resourceId=%v y se esperaba 0x7f010000", destino.campos["Landroid/util/TypedValue;.resourceId"])
	}
	colorEsperado := uint32(0xff336699)
	if destino.campos["Landroid/util/TypedValue;.data"] != int32(colorEsperado) {
		t.Errorf("data=%v y se esperaba %#08x", destino.campos["Landroid/util/TypedValue;.data"], colorEsperado)
	}

	otro := objDe("Landroid/util/TypedValue;")
	v, ok, err = m.intentaStub(candidatos, "resolveAttribute", "(ILandroid/util/TypedValue;Z)Z",
		[]any{int32(0x7f030013), otro, int32(1)}, tema)
	if err != nil || !ok || v != int32(0) {
		t.Fatalf("un attr del framework debería devolver false: v=%v ok=%v err=%v", v, ok, err)
	}
	if len(otro.campos) != 0 {
		t.Errorf("un id ausente escribió el TypedValue: %v", otro.campos)
	}
	avisos := strings.Join(m.avisos, "\n")
	if !strings.Contains(avisos, "resuelto desde style") ||
		!strings.Contains(avisos, "apunta a un id ausente de resources.arsc") {
		t.Errorf("faltaron los avisos de la tabla: %v", m.avisos)
	}
}

func TestTypedArrayHasValueLeeAtributosDelEstiloReal(t *testing.T) {
	m := maquinaDeStubs()
	m.tabla = tablaDeTemaSplash(t)
	actividad := objDe("Lcom/prueba/AppCompatActivity;")
	m.actividad = actividad
	attrs := &arregloDalvik{tipo: "[I", datos: []any{int32(0x7f030015), int32(0x7f030099)}}

	v, ok, err := m.intentaStub([]string{actividad.clase}, "obtainStyledAttributes",
		"([I)Landroid/content/res/TypedArray;", []any{attrs}, actividad)
	if err != nil || !ok || v == nil {
		t.Fatalf("obtainStyledAttributes: v=%v ok=%v err=%v", v, ok, err)
	}
	typedArray := esperaObjetoDeStub(t, v, "Landroid/content/res/TypedArray;")
	for indice, want := range []int32{1, 0} {
		got, atendida, err := m.intentaStub([]string{typedArray.clase}, "hasValue", "(I)Z",
			[]any{int32(indice)}, typedArray)
		if err != nil || !atendida || got != want {
			t.Errorf("hasValue(%d) = %v atendida=%v err=%v; want %d", indice, got, atendida, err, want)
		}
	}
	if _, atendida, err := m.intentaStub([]string{typedArray.clase}, "recycle", "()V", nil, typedArray); err != nil || !atendida {
		t.Errorf("recycle: atendida=%v err=%v", atendida, err)
	}
}

func TestTypedArrayGetBooleanResuelveTemaYConservaElValorPorDefecto(t *testing.T) {
	registro := func(id, datos uint32) []byte {
		b := make([]byte, 12)
		binary.LittleEndian.PutUint32(b[0:4], id)
		binary.LittleEndian.PutUint16(b[4:6], 8)
		b[7] = tipoBooleano
		binary.LittleEndian.PutUint32(b[8:12], datos)
		return b
	}
	crudo := append(registro(0x01010054, 1), registro(0x01010055, 0)...)
	tabla := &tablaRecursos{idPaquete: 0x7c, temaManifiesto: 0x7f020000,
		bloques: []bloqueTipo{{id: 2, idPaquete: 0x7f, nombre: "style", entradas: []entradaRecurso{{
			compleja: true, crudo: crudo,
		}}}}}
	m := maquinaDeStubs()
	m.tabla = tabla
	actividad := objDe("Lcom/prueba/AppCompatActivity;")
	m.actividad = actividad
	attrs := &arregloDalvik{tipo: "[I", datos: []any{
		int32(0x01010054), int32(0x01010055), int32(0x01010056),
	}}
	v, ok, err := m.intentaStub([]string{actividad.clase}, "obtainStyledAttributes",
		"([I)Landroid/content/res/TypedArray;", []any{attrs}, actividad)
	if err != nil || !ok {
		t.Fatalf("obtainStyledAttributes: ok=%v err=%v", ok, err)
	}
	typedArray := esperaObjetoDeStub(t, v, "Landroid/content/res/TypedArray;")
	for _, tc := range []struct {
		indice     int32
		porDefecto int32
		want       int32
	}{{0, 0, 1}, {1, 1, 0}, {2, 1, 1}} {
		got, atendida, err := m.intentaStub([]string{typedArray.clase}, "getBoolean", "(IZ)Z",
			[]any{tc.indice, tc.porDefecto}, typedArray)
		if err != nil || !atendida || got != tc.want {
			t.Errorf("getBoolean(%d, %d) = %v atendida=%v err=%v; want %d",
				tc.indice, tc.porDefecto, got, atendida, err, tc.want)
		}
	}
}

func TestTypedArrayPriorizaEstiloExplicitoYEstilosPorDefecto(t *testing.T) {
	registro := func(id uint32, tipo byte, datos uint32) []byte {
		b := make([]byte, 12)
		binary.LittleEndian.PutUint32(b[0:4], id)
		binary.LittleEndian.PutUint16(b[4:6], 8)
		b[7] = tipo
		binary.LittleEndian.PutUint32(b[8:12], datos)
		return b
	}
	tabla := &tablaRecursos{temaManifiesto: 0x7f020000, bloques: []bloqueTipo{
		{id: 2, idPaquete: 0x7f, nombre: "style", entradas: []entradaRecurso{
			{compleja: true, crudo: registro(0x01010054, tipoBooleano, 1)},
			{compleja: true, crudo: registro(0x01010054, tipoBooleano, 0)},
			{compleja: true, crudo: registro(0x01010054, tipoBooleano, 1)},
		}},
	}}
	// El tema base contiene defStyleAttr -> estilo 1; defStyleRes apunta al estilo 2.
	base := tabla.bloques[0].entradas[0]
	base.crudo = append(base.crudo, registro(0x7f030000, tipoReferencia, 0x7f020001)...)
	tabla.bloques[0].entradas[0] = base
	m := maquinaDeStubs()
	m.tabla = tabla
	actividad := objDe("Landroid/app/Activity;")
	m.actividad = actividad
	attrs := &arregloDalvik{tipo: "[I", datos: []any{int32(0x01010054)}}

	obtener := func(proto string, args ...any) *objetoDalvik {
		t.Helper()
		v, atendida, err := m.intentaStub([]string{actividad.clase}, "obtainStyledAttributes", proto, args, actividad)
		if err != nil || !atendida {
			t.Fatalf("obtainStyledAttributes%s: atendida=%v err=%v", proto, atendida, err)
		}
		return esperaObjetoDeStub(t, v, "Landroid/content/res/TypedArray;")
	}
	leeBooleano := func(array *objetoDalvik, defecto int32) int32 {
		t.Helper()
		v, atendida, err := m.intentaStub([]string{array.clase}, "getBoolean", "(IZ)Z",
			[]any{int32(0), defecto}, array)
		if err != nil || !atendida {
			t.Fatalf("TypedArray.getBoolean: atendida=%v err=%v", atendida, err)
		}
		return v.(int32)
	}
	if got := leeBooleano(obtener("(I[I)Landroid/content/res/TypedArray;", int32(0x7f020001), attrs), 1); got != 0 {
		t.Errorf("el estilo explícito debe prevalecer sobre el tema base; got %d", got)
	}
	proto := "(Landroid/util/AttributeSet;[III)Landroid/content/res/TypedArray;"
	if got := leeBooleano(obtener(proto, nil, attrs, int32(0x7f030000), int32(0x7f020002)), 1); got != 0 {
		t.Errorf("defStyleAttr debe prevalecer sobre defStyleRes; got %d", got)
	}
	if got := leeBooleano(obtener(proto, nil, attrs, int32(0), int32(0x7f020002)), 0); got != 1 {
		t.Errorf("defStyleRes debe resolver el atributo cuando defStyleAttr no aplica; got %d", got)
	}
}

func TestTypedArrayUsaAtributosDirectosYStyleDelLayoutAXML(t *testing.T) {
	const (
		idFlag       = 0x7f030001
		idLabel      = 0x7f030002
		idCount      = 0x7f030003
		idCountTexto = 0x7f030004
		idFlagTexto  = 0x7f030005
		idFloat      = 0x7f030006
		idDimension  = 0x7f030007
		idFraction   = 0x7f030008
		idColor      = 0x7f030009
		idNull       = 0x7f03000a
		idUno        = 0x7f050001
		idDos        = 0x7f050002
	)
	registro := func(valor uint32) []byte {
		b := make([]byte, 12)
		binary.LittleEndian.PutUint32(b[0:4], idFlag)
		binary.LittleEndian.PutUint16(b[4:6], 8)
		b[7] = tipoBooleano
		binary.LittleEndian.PutUint32(b[8:12], valor)
		return b
	}
	tabla := &tablaRecursos{temaManifiesto: 0x7f020000, nombrePaquete: "com.prueba", bloques: []bloqueTipo{{
		id: 2, idPaquete: 0x7f, nombre: "style", entradas: []entradaRecurso{
			{compleja: true, crudo: registro(0)},
			{compleja: true, crudo: registro(1)},
		},
	}}}
	doc := documentoAXML{
		ns: []declaracionNS{
			{prefijo: "android", uri: "http://schemas.android.com/apk/res/android"},
			{prefijo: "app", uri: "http://schemas.android.com/apk/res-auto"},
		},
		raiz: &elementoEscribir{nombre: "LinearLayout", hijos: []*elementoEscribir{
			{nombre: "com.prueba.FlagView", attrs: []atributoEscribir{
				{ns: "android", nombre: "id", id: 0x010100d0, tipo: tipoReferencia, datos: idUno},
				{ns: "app", nombre: "flag", id: idFlag, tipo: tipoBooleano, datos: 1},
				{ns: "app", nombre: "count", id: idCount, tipo: tipoEnteroDec, datos: 7},
				{ns: "app", nombre: "countText", id: idCountTexto, tipo: tipoCadena, texto: "7"},
				{ns: "app", nombre: "flagText", id: idFlagTexto, tipo: tipoCadena, texto: "false"},
				{ns: "app", nombre: "float", id: idFloat, tipo: tipoFlotante, datos: math.Float32bits(1)},
				{ns: "app", nombre: "dimension", id: idDimension, tipo: tipoDimension, datos: 0x0000c012}, // 1.5sp
				{ns: "app", nombre: "fraction", id: idFraction, tipo: tipoFraccion, datos: 0x00004010},    // 50%
				{ns: "app", nombre: "color", id: idColor, tipo: 0x1c, datos: 0x00112233},
				{ns: "app", nombre: "nullValue", id: idNull, tipo: 0},
				{ns: "app", nombre: "label", id: idLabel, tipo: tipoCadena, texto: "texto directo"},
				{nombre: "style", tipo: tipoReferencia, datos: 0x7f020000},
			}},
			{nombre: "com.prueba.FlagView", attrs: []atributoEscribir{
				{ns: "android", nombre: "id", id: 0x010100d0, tipo: tipoReferencia, datos: idDos},
				{nombre: "style", tipo: tipoReferencia, datos: 0x7f020001},
			}},
		}},
	}
	layout, err := escribeAXML(doc)
	if err != nil {
		t.Fatalf("escribeAXML: %v", err)
	}
	datos := zipDeEntradas(t, map[string][]byte{"res/layout/main.xml": layout})
	zr, err := zip.NewReader(bytes.NewReader(datos), int64(len(datos)))
	if err != nil {
		t.Fatalf("zip de prueba: %v", err)
	}
	m := maquinaDeStubs()
	m.tabla = tabla
	m.vistas = map[uint32]*objetoDalvik{}
	m.tiposVista = map[uint32]string{}
	m.gruposRadio = map[uint32][]uint32{}
	m.grupoDe = map[uint32]uint32{}
	m.marcas = map[uint32]bool{}
	m.marcasConocidas = map[uint32]bool{}
	preparaVistasDelLayout(m, zr, tabla, "main", "")
	actividad := objDe("Landroid/app/Activity;")
	m.actividad = actividad
	attrs := &arregloDalvik{tipo: "[I", datos: []any{int32(idFlag)}}
	lee := func(id uint32) int32 {
		t.Helper()
		vista := m.vista(id)
		set, _ := vista.campos["vista.attributeSet"].(*objetoDalvik)
		if set == nil {
			t.Fatalf("la vista %#x perdió su AttributeSet", id)
		}
		taValue, atendida, err := m.intentaStub([]string{actividad.clase}, "obtainStyledAttributes",
			"(Landroid/util/AttributeSet;[I)Landroid/content/res/TypedArray;", []any{set, attrs}, actividad)
		if err != nil || !atendida {
			t.Fatalf("obtainStyledAttributes: atendida=%v err=%v", atendida, err)
		}
		array := esperaObjetoDeStub(t, taValue, "Landroid/content/res/TypedArray;")
		value, atendida, err := m.intentaStub([]string{array.clase}, "getBoolean", "(IZ)Z",
			[]any{int32(0), int32(0)}, array)
		if err != nil || !atendida {
			t.Fatalf("TypedArray.getBoolean: atendida=%v err=%v", atendida, err)
		}
		return value.(int32)
	}
	if got := lee(idUno); got != 1 {
		t.Errorf("el valor booleano directo del AXML debe prevalecer sobre style: got %d", got)
	}
	if got := lee(idDos); got != 1 {
		t.Errorf("el atributo style del AXML debe prevalecer sobre el tema base: got %d", got)
	}
	set := m.vista(idUno).campos["vista.attributeSet"].(*objetoDalvik)
	valorBool, atendida, err := m.intentaStub([]string{set.clase}, "getAttributeBooleanValue",
		"(Ljava/lang/String;Ljava/lang/String;Z)Z", []any{
			cadenaObjeto("http://schemas.android.com/apk/res-auto"), cadenaObjeto("flag"), int32(0),
		}, set)
	if err != nil || !atendida || valorBool != int32(1) {
		t.Errorf("AttributeSet.getAttributeBooleanValue = %v atendida=%v err=%v", valorBool, atendida, err)
	}
	valorBoolIndice, atendida, err := m.intentaStub([]string{set.clase}, "getAttributeBooleanValue",
		"(IZ)Z", []any{int32(1), int32(0)}, set)
	if err != nil || !atendida || valorBoolIndice != int32(1) {
		t.Errorf("AttributeSet.getAttributeBooleanValue(index) = %v atendida=%v err=%v", valorBoolIndice, atendida, err)
	}
	valorBoolTexto, atendida, err := m.intentaStub([]string{set.clase}, "getAttributeBooleanValue",
		"(IZ)Z", []any{int32(5), int32(1)}, set)
	if err != nil || !atendida || valorBoolTexto != int32(1) {
		t.Errorf("AttributeSet.getAttributeBooleanValue(TYPE_STRING, index) = %v atendida=%v err=%v", valorBoolTexto, atendida, err)
	}
	valorBoolTextoNombre, atendida, err := m.intentaStub([]string{set.clase}, "getAttributeBooleanValue",
		"(Ljava/lang/String;Ljava/lang/String;Z)Z", []any{
			cadenaObjeto("http://schemas.android.com/apk/res-auto"), cadenaObjeto("flagText"), int32(1),
		}, set)
	if err != nil || !atendida || valorBoolTextoNombre != int32(1) {
		t.Errorf("AttributeSet.getAttributeBooleanValue(TYPE_STRING, name) = %v atendida=%v err=%v", valorBoolTextoNombre, atendida, err)
	}
	valorInt, atendida, err := m.intentaStub([]string{set.clase}, "getAttributeIntValue",
		"(Ljava/lang/String;Ljava/lang/String;I)I", []any{
			cadenaObjeto("http://schemas.android.com/apk/res-auto"), cadenaObjeto("count"), int32(-1),
		}, set)
	if err != nil || !atendida || valorInt != int32(7) {
		t.Errorf("AttributeSet.getAttributeIntValue(nombre) = %v atendida=%v err=%v", valorInt, atendida, err)
	}
	valorIntIndice, atendida, err := m.intentaStub([]string{set.clase}, "getAttributeIntValue",
		"(II)I", []any{int32(3), int32(-1)}, set)
	if err != nil || !atendida || valorIntIndice != int32(7) {
		t.Errorf("AttributeSet.getAttributeIntValue(index) = %v atendida=%v err=%v", valorIntIndice, atendida, err)
	}
	valorIntTexto, atendida, err := m.intentaStub([]string{set.clase}, "getAttributeIntValue",
		"(II)I", []any{int32(4), int32(-1)}, set)
	if err != nil || !atendida || valorIntTexto != int32(-1) {
		t.Errorf("AttributeSet.getAttributeIntValue(TYPE_STRING, index) = %v atendida=%v err=%v", valorIntTexto, atendida, err)
	}
	valorIntTextoNombre, atendida, err := m.intentaStub([]string{set.clase}, "getAttributeIntValue",
		"(Ljava/lang/String;Ljava/lang/String;I)I", []any{
			cadenaObjeto("http://schemas.android.com/apk/res-auto"), cadenaObjeto("countText"), int32(-1),
		}, set)
	if err != nil || !atendida || valorIntTextoNombre != int32(-1) {
		t.Errorf("AttributeSet.getAttributeIntValue(TYPE_STRING, name) = %v atendida=%v err=%v", valorIntTextoNombre, atendida, err)
	}
	valorTexto, atendida, err := m.intentaStub([]string{set.clase}, "getAttributeValue",
		"(Ljava/lang/String;Ljava/lang/String;)Ljava/lang/String;", []any{
			cadenaObjeto("http://schemas.android.com/apk/res-auto"), cadenaObjeto("label"),
		}, set)
	if err != nil || !atendida || textoDe(valorTexto) != "texto directo" {
		t.Errorf("AttributeSet.getAttributeValue = %q atendida=%v err=%v", textoDe(valorTexto), atendida, err)
	}
	valorTextoIndice, atendida, err := m.intentaStub([]string{set.clase}, "getAttributeValue",
		"(I)Ljava/lang/String;", []any{int32(2)}, set)
	if err != nil || !atendida || textoDe(valorTextoIndice) != "texto directo" {
		t.Errorf("AttributeSet.getAttributeValue(index) = %q atendida=%v err=%v", textoDe(valorTextoIndice), atendida, err)
	}
	valorEnteroComoTexto, atendida, err := m.intentaStub([]string{set.clase}, "getAttributeValue",
		"(I)Ljava/lang/String;", []any{int32(3)}, set)
	if err != nil || !atendida || textoDe(valorEnteroComoTexto) != "7" {
		t.Errorf("AttributeSet.getAttributeValue(typed int) = %q atendida=%v err=%v", textoDe(valorEnteroComoTexto), atendida, err)
	}
	valorEnteroComoTextoNombre, atendida, err := m.intentaStub([]string{set.clase}, "getAttributeValue",
		"(Ljava/lang/String;Ljava/lang/String;)Ljava/lang/String;", []any{
			cadenaObjeto("http://schemas.android.com/apk/res-auto"), cadenaObjeto("count"),
		}, set)
	if err != nil || !atendida || textoDe(valorEnteroComoTextoNombre) != "7" {
		t.Errorf("AttributeSet.getAttributeValue(typed int, name) = %q atendida=%v err=%v", textoDe(valorEnteroComoTextoNombre), atendida, err)
	}
	valorBooleanoComoTexto, atendida, err := m.intentaStub([]string{set.clase}, "getAttributeValue",
		"(I)Ljava/lang/String;", []any{int32(1)}, set)
	if err != nil || !atendida || textoDe(valorBooleanoComoTexto) != "true" {
		t.Errorf("AttributeSet.getAttributeValue(typed boolean) = %q atendida=%v err=%v", textoDe(valorBooleanoComoTexto), atendida, err)
	}
	if _, atendida, err := m.intentaStub([]string{set.clase}, "getAttributeValue",
		"(I)Ljava/lang/String;", []any{int32(99)}, set); !atendida || excepcionDe(err) == nil ||
		excepcionDe(err).tipo != "Ljava/lang/IndexOutOfBoundsException;" {
		t.Errorf("AttributeSet.getAttributeValue(invalid index) = atendida=%v err=%v", atendida, err)
	}
	if _, atendida, err := m.intentaStub([]string{set.clase}, "getAttributeValue",
		"(I)Ljava/lang/String;", []any{int32(10)}, set); !atendida || excepcionDe(err) == nil ||
		excepcionDe(err).tipo != "Ljava/lang/IndexOutOfBoundsException;" {
		t.Errorf("AttributeSet.getAttributeValue(TYPE_NULL) = atendida=%v err=%v", atendida, err)
	}
	if _, atendida, err := m.intentaStub([]string{set.clase}, "getAttributeValue",
		"(Ljava/lang/String;Ljava/lang/String;)Ljava/lang/String;", []any{
			cadenaObjeto("http://schemas.android.com/apk/res-auto"), cadenaObjeto("nullValue"),
		}, set); !atendida || excepcionDe(err) == nil ||
		excepcionDe(err).tipo != "Ljava/lang/IndexOutOfBoundsException;" {
		t.Errorf("AttributeSet.getAttributeValue(TYPE_NULL, name) = atendida=%v err=%v", atendida, err)
	}
	segundoSet := m.vista(idDos).campos["vista.attributeSet"].(*objetoDalvik)
	valorRecurso, atendida, err := m.intentaStub([]string{segundoSet.clase}, "getAttributeResourceValue",
		"(Ljava/lang/String;Ljava/lang/String;I)I", []any{
			cadenaObjeto(""), cadenaObjeto("style"), int32(-1),
		}, segundoSet)
	if err != nil || !atendida || valorRecurso != int32(0x7f020001) {
		t.Errorf("AttributeSet.getAttributeResourceValue(style) = %v atendida=%v err=%v", valorRecurso, atendida, err)
	}
	valorRecursoIndice, atendida, err := m.intentaStub([]string{segundoSet.clase}, "getAttributeResourceValue",
		"(II)I", []any{int32(1), int32(-1)}, segundoSet)
	if err != nil || !atendida || valorRecursoIndice != int32(0x7f020001) {
		t.Errorf("AttributeSet.getAttributeResourceValue(index) = %v atendida=%v err=%v", valorRecursoIndice, atendida, err)
	}
	valorReferenciaComoTexto, atendida, err := m.intentaStub([]string{segundoSet.clase}, "getAttributeValue",
		"(I)Ljava/lang/String;", []any{int32(1)}, segundoSet)
	if err != nil || !atendida || textoDe(valorReferenciaComoTexto) != "@2130837505" {
		t.Errorf("AttributeSet.getAttributeValue(typed reference) = %q atendida=%v err=%v", textoDe(valorReferenciaComoTexto), atendida, err)
	}
	for _, caso := range []struct{ nombre, esperado string }{
		{"float", "1.0"},
		{"dimension", "1.5sp"},
		{"fraction", "50.0%"},
		{"color", "#112233"},
	} {
		valor, atendida, err := m.intentaStub([]string{set.clase}, "getAttributeValue",
			"(Ljava/lang/String;Ljava/lang/String;)Ljava/lang/String;", []any{
				cadenaObjeto("http://schemas.android.com/apk/res-auto"), cadenaObjeto(caso.nombre),
			}, set)
		if err != nil || !atendida || textoDe(valor) != caso.esperado {
			t.Errorf("AttributeSet.getAttributeValue(%s) = %q, want %q; atendida=%v err=%v",
				caso.nombre, textoDe(valor), caso.esperado, atendida, err)
		}
	}
	valorEstilo, atendida, err := m.intentaStub([]string{segundoSet.clase}, "getStyleAttribute", "()I", nil, segundoSet)
	if err != nil || !atendida || valorEstilo != int32(0x7f020001) {
		t.Errorf("AttributeSet.getStyleAttribute = %v atendida=%v err=%v", valorEstilo, atendida, err)
	}
}

func TestContentFrameLayoutObtieneRectDePaddingYRectConservaSusLimites(t *testing.T) {
	m := maquinaDeStubs()
	contenedor := objDe("Landroidx/appcompat/widget/ContentFrameLayout;")
	dex := &dexFile{fields: []dexField{{
		owner:  "Landroidx/appcompat/widget/ContentFrameLayout;",
		typeOf: "Landroid/graphics/Rect;",
		name:   "h",
	}}}
	v, err := m.leeCampo(dex, 0, contenedor, false)
	if err != nil || v == nil {
		t.Fatalf("lectura del decor padding: v=%v err=%v", v, err)
	}
	rect := esperaObjetoDeStub(t, v, "Landroid/graphics/Rect;")
	candidatos := []string{rect.clase}
	if _, ok, err := m.intentaStub(candidatos, "set", "(IIII)V",
		[]any{int32(2), int32(3), int32(12), int32(23)}, rect); err != nil || !ok {
		t.Fatalf("Rect.set: ok=%v err=%v", ok, err)
	}
	for _, tc := range []struct {
		metodo string
		proto  string
		want   int32
	}{{"getWidth", "()I", 10}, {"getHeight", "()I", 20}, {"isEmpty", "()Z", 0}, {"contains", "(II)Z", 1}} {
		args := []any(nil)
		if tc.metodo == "contains" {
			args = []any{int32(5), int32(8)}
		}
		got, ok, err := m.intentaStub(candidatos, tc.metodo, tc.proto, args, rect)
		if err != nil || !ok || got != tc.want {
			t.Errorf("Rect.%s = %v atendida=%v err=%v; want %d", tc.metodo, got, ok, err, tc.want)
		}
	}
	if avisos := strings.Join(m.avisos, "\n"); !strings.Contains(avisos, "Rect de padding vacío") {
		t.Errorf("la creación aproximada del padding no quedó avisada: %v", m.avisos)
	}
	if _, ok, err := m.intentaStub(candidatos, "set", "(Landroid/graphics/Rect;)V", []any{nil}, rect); err == nil || !ok {
		t.Fatalf("Rect.set(null): atendida=%v err=%v; want NullPointerException", ok, err)
	}
	if got, ok, err := m.intentaStub(candidatos, "getWidth", "()I", nil, rect); err != nil || !ok || got != int32(10) {
		t.Errorf("Rect.set(null) mutó el receptor antes de fallar: width=%v ok=%v err=%v", got, ok, err)
	}
}

func TestValoresDeEstiloSiguePadresEnPaqueteDeModuloAAB(t *testing.T) {
	registro := func(id uint32) []byte {
		b := make([]byte, 12)
		binary.LittleEndian.PutUint32(b[0:4], id)
		binary.LittleEndian.PutUint16(b[4:6], 8)
		return b
	}
	tabla := &tablaRecursos{
		// En el AAB de muestra, assets usa 0x7c y el paquete base de la app usa 0x7f.
		// La identidad del estilo, no el primer paquete, gobierna la herencia.
		idPaquete: 0x7c,
		bloques: []bloqueTipo{
			{id: 2, idPaquete: 0x7c, nombre: "style", entradas: []entradaRecurso{
				{compleja: true, recuentos: 1, crudo: registro(0x01010054)},
			}},
			{id: 2, idPaquete: 0x7f, nombre: "style", entradas: []entradaRecurso{
				{compleja: true, padre: 0x7c020000, recuentos: 1, crudo: registro(0x7f030015)},
			}},
		},
	}
	valores := (&contextoVista{tabla: tabla}).valoresDeEstilo(0x7f020000, 0)
	if _, ok := valores[0x01010054]; !ok {
		t.Fatalf("la herencia no incluyó android:windowActionBar del padre: %#v", valores)
	}
	if _, ok := valores[0x7f030015]; !ok {
		t.Fatalf("se perdió el atributo propio del hijo: %#v", valores)
	}
}

// TestViewTreeObserverNoNuloLigadoALaVista falsifica la frontera de los 7072 pasos: el dex de
// Termux llama a `getViewTreeObserver` sobre su `TermuxActivityRootView`, que hereda de
// LinearLayout, y el framework no trae cuerpo para ese método. El observador tiene que existir,
// pertenecer a esa vista y ser el mismo en la segunda llamada.
func TestViewTreeObserverNoNuloLigadoALaVista(t *testing.T) {
	m := maquinaDeStubs()
	raiz := "Lcom/termux/app/terminal/TermuxActivityRootView;"
	m.prog = &programaDalvik{clases: map[string]*claseDalvik{
		raiz: {nombre: raiz, super: "Landroid/widget/LinearLayout;"},
	}}
	vista := objDe(raiz)
	proto := "()Landroid/view/ViewTreeObserver;"
	obs, ok, err := m.intentaStub([]string{raiz}, "getViewTreeObserver", proto, nil, vista)
	if err != nil || !ok {
		t.Fatalf("getViewTreeObserver: v=%v ok=%v err=%v", obs, ok, err)
	}
	observer, esObjeto := obs.(*objetoDalvik)
	if !esObjeto || observer == nil {
		t.Fatalf("getViewTreeObserver devolvió %T y se esperaba un objeto no nulo", obs)
	}
	if observer.clase != "Landroid/view/ViewTreeObserver;" {
		t.Errorf("el observador es de %s y se esperaba ViewTreeObserver", observer.clase)
	}
	if ligado, _ := vista.campos["vista.viewTreeObserver"].(*objetoDalvik); ligado != observer {
		t.Error("el observador no quedó ligado a la vista que lo pidió")
	}
	otro, ok, err := m.intentaStub([]string{raiz}, "getViewTreeObserver", proto, nil, vista)
	if err != nil || !ok || otro != observer {
		t.Errorf("la segunda llamada devolvió %v, ok=%v, err=%v; se esperaba el mismo observador",
			otro, ok, err)
	}
	if _, hayAncho := observer.campos[campoLayoutParamsAncho]; hayAncho {
		t.Error("el observador inventó una medida de ancho")
	}
	if len(observer.lista) != 0 {
		t.Error("el observador nuevo no debe tener listeners")
	}
}

// D20 registra listeners sin ejecutarlos hasta que el layout haya medido la vista.
func TestViewTreeObserverRegistroYRetirada(t *testing.T) {
	m := maquinaDeStubs()
	observer := objDe("Landroid/view/ViewTreeObserver;")
	listener := objDe("Lcom/termux/app/terminal/TermuxActivityRootView;")
	proto := "(Landroid/view/ViewTreeObserver$OnGlobalLayoutListener;)V"
	for _, nombre := range []string{"addOnGlobalLayoutListener", "removeOnGlobalLayoutListener"} {
		v, ok, err := m.intentaStub([]string{"Landroid/view/ViewTreeObserver;"}, nombre, proto,
			[]any{listener}, observer)
		if err != nil || !ok || v != nil {
			t.Fatalf("%s: v=%v ok=%v err=%v", nombre, v, ok, err)
		}
		if nombre == "addOnGlobalLayoutListener" {
			if len(observer.lista) != 1 || observer.lista[0] != listener {
				t.Fatal("no se registró la instancia del listener")
			}
		} else if len(observer.lista) != 0 {
			t.Fatal("no se retiró el listener")
		}
	}
	if len(listener.campos) != 0 {
		t.Error("el registro o retirada ejecutó prematuramente el listener")
	}
	if strings.Contains(strings.Join(m.avisos, "\n"), "no está en el dex ni en los stubs") {
		t.Errorf("alguna llamada cayó en el aviso de stub ausente: %v", m.avisos)
	}
}

// TestViewTreeObserverReceptorNuloSigueCortando mantiene el guardián de `invoca`: aunque el stub
// del listener exista, un receptor nulo —el cero que causaba la frontera— sigue cortando con el
// error de siempre, antes de llegar al stub.
func TestViewTreeObserverReceptorNuloSigueCortando(t *testing.T) {
	m := maquinaDeStubs()
	m.prog = &programaDalvik{clases: map[string]*claseDalvik{}}
	d := &dexFile{methods: []dexMethod{{
		owner: "Landroid/view/ViewTreeObserver;", name: "addOnGlobalLayoutListener",
		proto: dexProto{params: []string{"Landroid/view/ViewTreeObserver$OnGlobalLayoutListener;"}},
	}}}
	listener := objDe("Lcom/termux/app/terminal/TermuxActivityRootView;")
	_, err := m.invoca(0x6e, d, 0, []int{0, 1}, []any{nil, listener},
		"Lcom/termux/app/TermuxActivity;")
	if err == nil {
		t.Fatal("addOnGlobalLayoutListener con receptor nulo no devolvió error")
	}
	esperado := "se llamó a android.view.ViewTreeObserver.addOnGlobalLayoutListener sobre un objeto nulo"
	if ex := excepcionDe(err); ex == nil || ex.tipo != "Ljava/lang/NullPointerException;" || err.Error() != "java.lang.NullPointerException: "+esperado {
		t.Errorf("el error fue %q; se esperaba NullPointerException con el mensaje exacto %q", err, esperado)
	}
}

// TestAudioAttributesBuilderNoNulo falsifica la frontera de los 7126 pasos de Termux. El dex de
// `getBellSoundPool` crea el builder con `new-instance` y llama a su `<init>`, que vive en el
// framework y no tiene cuerpo en el dex. El constructor tiene que entregar la referencia modelada
// del builder, marcada como inerte, sin inicializar ningún atributo ni crear sonido.
func TestAudioAttributesBuilderNoNulo(t *testing.T) {
	m := maquinaDeStubs()
	m.prog = &programaDalvik{clases: map[string]*claseDalvik{}}
	builder := objDe("Landroid/media/AudioAttributes$Builder;")
	v, ok, err := m.intentaStub([]string{"Landroid/media/AudioAttributes$Builder;"},
		"<init>", "()V", nil, builder)
	if err != nil || !ok {
		t.Fatalf("AudioAttributes.Builder.<init>: v=%v ok=%v err=%v", v, ok, err)
	}
	o, esObjeto := v.(*objetoDalvik)
	if !esObjeto || o == nil {
		t.Fatalf("<init> devolvió %T y se esperaba un objeto no nulo", v)
	}
	if o != builder {
		t.Error("el constructor no devolvió la referencia modelada del builder")
	}
	if o.clase != "Landroid/media/AudioAttributes$Builder;" {
		t.Errorf("el builder es de %s y se esperaba AudioAttributes$Builder", o.clase)
	}
	if o.campos[markerInerteAudio] == nil {
		t.Error("el builder no quedó marcado como inerte")
	}
	if avisos := strings.Join(m.avisos, "\n"); !strings.Contains(avisos,
		"constructor inerte, sin audio real (aproximación)") {
		t.Errorf("el constructor no avisó de la aproximación: %s", avisos)
	}
}

// TestAudioAttributesSetterInerteConAviso comprueba que los cuatro setters del builder devuelven
// el MISMO builder —no el cero que dejaba el registro nulo y cortaba en `setUsage`— y dejan un
// aviso explícito de aproximación. Ninguno toca el sonido ni guarda atributos reales.
func TestAudioAttributesSetterInerteConAviso(t *testing.T) {
	m := maquinaDeStubs()
	m.prog = &programaDalvik{clases: map[string]*claseDalvik{}}
	builder := objDe("Landroid/media/AudioAttributes$Builder;")
	builder.campos[markerInerteAudio] = builder.clase
	protos := map[string]string{
		"setUsage":            "(I)Landroid/media/AudioAttributes$Builder;",
		"setContentType":      "(I)Landroid/media/AudioAttributes$Builder;",
		"setFlags":            "(II)Landroid/media/AudioAttributes$Builder;",
		"setLegacyStreamType": "(I)Landroid/media/AudioAttributes$Builder;",
	}
	for nombre, proto := range protos {
		v, ok, err := m.intentaStub([]string{"Landroid/media/AudioAttributes$Builder;"},
			nombre, proto, []any{int32(4), int32(0)}, builder)
		if err != nil || !ok {
			t.Fatalf("%s: v=%v ok=%v err=%v", nombre, v, ok, err)
		}
		if v != builder {
			t.Errorf("%s devolvió %v y se esperaba el mismo builder para encadenar", nombre, v)
		}
	}
	if avisos := strings.Join(m.avisos, "\n"); !strings.Contains(avisos,
		"setter inerte, sin audio real (aproximación)") {
		t.Errorf("los setters no avisaron de la aproximación: %s", avisos)
	}
	if avisos := strings.Join(m.avisos, "\n"); strings.Contains(avisos,
		"no está en el dex ni en los stubs") {
		t.Errorf("algún setter cayó en el aviso de stub ausente: %s", avisos)
	}
}

// TestAudioAttributesReceptorNuloSigueCortando congela el guardián de `invoca`: el stub de los
// setters no lo relaja, así que el cero que causaba la frontera sigue cortando con el error de
// siempre antes de llegar al stub.
func TestAudioAttributesReceptorNuloSigueCortando(t *testing.T) {
	m := maquinaDeStubs()
	m.prog = &programaDalvik{clases: map[string]*claseDalvik{}}
	d := &dexFile{methods: []dexMethod{{
		owner: "Landroid/media/AudioAttributes$Builder;", name: "setUsage",
		proto: dexProto{params: []string{"I"}, returnType: "Landroid/media/AudioAttributes$Builder;"},
	}}}
	_, err := m.invoca(0x6e, d, 0, []int{0, 1}, []any{nil, int32(13)},
		"Lcom/termux/app/TermuxActivity;")
	if err == nil {
		t.Fatal("setUsage con receptor nulo no devolvió error")
	}
	esperado := "se llamó a android.media.AudioAttributes$Builder.setUsage sobre un objeto nulo"
	if ex := excepcionDe(err); ex == nil || ex.tipo != "Ljava/lang/NullPointerException;" || err.Error() != "java.lang.NullPointerException: "+esperado {
		t.Errorf("el error fue %q; se esperaba NullPointerException con el mensaje exacto %q", err, esperado)
	}
}

// TestAudioAttributesBuildNoNulo comprueba que `build()` entrega un AudioAttributes modelado no
// nulo, marcado como inerte, con su aviso de aproximación y sin sonido detrás.
func TestAudioAttributesBuildNoNulo(t *testing.T) {
	m := maquinaDeStubs()
	m.prog = &programaDalvik{clases: map[string]*claseDalvik{}}
	builder := objDe("Landroid/media/AudioAttributes$Builder;")
	builder.campos[markerInerteAudio] = builder.clase
	v, ok, err := m.intentaStub([]string{"Landroid/media/AudioAttributes$Builder;"},
		"build", "()Landroid/media/AudioAttributes;", nil, builder)
	if err != nil || !ok {
		t.Fatalf("build: v=%v ok=%v err=%v", v, ok, err)
	}
	attrs, esObjeto := v.(*objetoDalvik)
	if !esObjeto || attrs == nil {
		t.Fatalf("build devolvió %T y se esperaba un objeto no nulo", v)
	}
	if attrs.clase != "Landroid/media/AudioAttributes;" {
		t.Errorf("el resultado es de %s y se esperaba AudioAttributes", attrs.clase)
	}
	if attrs.campos[markerInerteAudio] == nil {
		t.Error("el AudioAttributes devuelto no quedó marcado como inerte")
	}
	if avisos := strings.Join(m.avisos, "\n"); !strings.Contains(avisos,
		"objeto inerte, sin audio real (aproximación)") {
		t.Errorf("build no avisó de la aproximación: %s", avisos)
	}
}

// TestSoundPoolBuilderNoNulo falsifica la frontera de los 7130 pasos de Termux. El dex de
// `getBellSoundPool` crea el builder con `new-instance` y llama a su `<init>`, que vive en el
// framework (dexdump confirma que no hay class_def ni cuerpo para SoundPool$Builder en el dex).
// El constructor tiene que entregar la referencia modelada del builder, marcada como inerte, sin
// inicializar ningún parámetro de sonido ni crear sonido.
func TestSoundPoolBuilderNoNulo(t *testing.T) {
	m := maquinaDeStubs()
	m.prog = &programaDalvik{clases: map[string]*claseDalvik{}}
	builder := objDe("Landroid/media/SoundPool$Builder;")
	v, ok, err := m.intentaStub([]string{"Landroid/media/SoundPool$Builder;"},
		"<init>", "()V", nil, builder)
	if err != nil || !ok {
		t.Fatalf("SoundPool.Builder.<init>: v=%v ok=%v err=%v", v, ok, err)
	}
	o, esObjeto := v.(*objetoDalvik)
	if !esObjeto || o == nil {
		t.Fatalf("<init> devolvió %T y se esperaba un objeto no nulo", v)
	}
	if o != builder {
		t.Error("el constructor no devolvió la referencia modelada del builder")
	}
	if o.clase != "Landroid/media/SoundPool$Builder;" {
		t.Errorf("el builder es de %s y se esperaba SoundPool$Builder", o.clase)
	}
	if o.campos[markerInerteAudio] == nil {
		t.Error("el builder no quedó marcado como inerte")
	}
	if avisos := strings.Join(m.avisos, "\n"); !strings.Contains(avisos,
		"constructor inerte, sin audio real (aproximación)") {
		t.Errorf("el constructor no avisó de la aproximación: %s", avisos)
	}
}

// TestSoundPoolSetterInerteConAviso comprueba que `setAudioAttributes` y `setMaxStreams` devuelven
// el MISMO builder —no el cero que dejaba el registro nulo y cortaba en `setAudioAttributes`— y
// dejan un aviso explícito de aproximación. Ninguno toca el sonido ni cuenta streams reales.
func TestSoundPoolSetterInerteConAviso(t *testing.T) {
	m := maquinaDeStubs()
	m.prog = &programaDalvik{clases: map[string]*claseDalvik{}}
	builder := objDe("Landroid/media/SoundPool$Builder;")
	builder.campos[markerInerteAudio] = builder.clase
	protos := map[string]string{
		"setAudioAttributes": "(Landroid/media/AudioAttributes;)Landroid/media/SoundPool$Builder;",
		"setMaxStreams":      "(I)Landroid/media/SoundPool$Builder;",
	}
	for nombre, proto := range protos {
		v, ok, err := m.intentaStub([]string{"Landroid/media/SoundPool$Builder;"},
			nombre, proto, []any{objetoInerte("Landroid/media/AudioAttributes;", markerInerteAudio), int32(1)}, builder)
		if err != nil || !ok {
			t.Fatalf("%s: v=%v ok=%v err=%v", nombre, v, ok, err)
		}
		if v != builder {
			t.Errorf("%s devolvió %v y se esperaba el mismo builder para encadenar", nombre, v)
		}
	}
	if avisos := strings.Join(m.avisos, "\n"); !strings.Contains(avisos,
		"setter inerte, sin audio real (aproximación)") {
		t.Errorf("los setters no avisaron de la aproximación: %s", avisos)
	}
	if avisos := strings.Join(m.avisos, "\n"); strings.Contains(avisos,
		"no está en el dex ni en los stubs") {
		t.Errorf("algún setter cayó en el aviso de stub ausente: %s", avisos)
	}
}

// TestSoundPoolReceptorNuloSigueCortando congela el guardián de `invoca`: el stub de los setters
// no lo relaja, así que el cero que causaba la frontera sigue cortando con el error de siempre
// antes de llegar al stub.
func TestSoundPoolReceptorNuloSigueCortando(t *testing.T) {
	m := maquinaDeStubs()
	m.prog = &programaDalvik{clases: map[string]*claseDalvik{}}
	d := &dexFile{methods: []dexMethod{{
		owner: "Landroid/media/SoundPool$Builder;", name: "setAudioAttributes",
		proto: dexProto{params: []string{"Landroid/media/AudioAttributes;"},
			returnType: "Landroid/media/SoundPool$Builder;"},
	}}}
	_, err := m.invoca(0x6e, d, 0, []int{0, 1},
		[]any{nil, objetoInerte("Landroid/media/AudioAttributes;", markerInerteAudio)},
		"Lcom/termux/app/TermuxActivity;")
	if err == nil {
		t.Fatal("setAudioAttributes con receptor nulo no devolvió error")
	}
	esperado := "se llamó a android.media.SoundPool$Builder.setAudioAttributes sobre un objeto nulo"
	if ex := excepcionDe(err); ex == nil || ex.tipo != "Ljava/lang/NullPointerException;" || err.Error() != "java.lang.NullPointerException: "+esperado {
		t.Errorf("el error fue %q; se esperaba NullPointerException con el mensaje exacto %q", err, esperado)
	}
}

// TestSoundPoolBuildNoNulo comprueba que `build()` entrega un SoundPool modelado no nulo, marcado
// como inerte, con su aviso de aproximación y sin sonido detrás.
func TestSoundPoolBuildNoNulo(t *testing.T) {
	m := maquinaDeStubs()
	m.prog = &programaDalvik{clases: map[string]*claseDalvik{}}
	builder := objDe("Landroid/media/SoundPool$Builder;")
	builder.campos[markerInerteAudio] = builder.clase
	v, ok, err := m.intentaStub([]string{"Landroid/media/SoundPool$Builder;"},
		"build", "()Landroid/media/SoundPool;", nil, builder)
	if err != nil || !ok {
		t.Fatalf("build: v=%v ok=%v err=%v", v, ok, err)
	}
	sonido, esObjeto := v.(*objetoDalvik)
	if !esObjeto || sonido == nil {
		t.Fatalf("build devolvió %T y se esperaba un objeto no nulo", v)
	}
	if sonido.clase != "Landroid/media/SoundPool;" {
		t.Errorf("el resultado es de %s y se esperaba SoundPool", sonido.clase)
	}
	if sonido.campos[markerInerteAudio] == nil {
		t.Error("el SoundPool devuelto no quedó marcado como inerte")
	}
	if avisos := strings.Join(m.avisos, "\n"); !strings.Contains(avisos,
		"objeto inerte, sin audio real (aproximación)") {
		t.Errorf("build no avisó de la aproximación: %s", avisos)
	}
}

// TestAccesibilidadServicioNoNulo falsifica la frontera del constructor de TerminalView
// (dexdump de classes14.dex, 013cf0-013d08): Termux pide `getSystemService("accessibility")`,
// hace `check-cast` a AccessibilityManager y acto seguido llama a `isEnabled`. En Android el
// servicio existe aunque no haya servicios de accesibilidad; el cero devolvía un receptor nulo
// y cortaba la construcción de la vista. Solo se atiende ese nombre y esa firma exacta.
func TestAccesibilidadServicioNoNulo(t *testing.T) {
	m := maquinaDeStubs()
	actividad := objDe("Lcom/termux/app/TermuxActivity;")
	m.actividad = actividad
	proto := "(Ljava/lang/String;)Ljava/lang/Object;"
	v, ok, err := m.intentaStub([]string{"Lcom/termux/app/TermuxActivity;"}, "getSystemService",
		proto, []any{"accessibility"}, actividad)
	if err != nil || !ok {
		t.Fatalf("getSystemService(accessibility): v=%v ok=%v err=%v", v, ok, err)
	}
	manager, esObjeto := v.(*objetoDalvik)
	if !esObjeto || manager == nil {
		t.Fatalf("getSystemService devolvió %T y se esperaba un objeto no nulo", v)
	}
	if manager.clase != "Landroid/view/accessibility/AccessibilityManager;" {
		t.Errorf("el servicio es de %s y se esperaba AccessibilityManager", manager.clase)
	}
	if manager.campos[markerInerteAccesibilidad] == nil {
		t.Error("el gestor no quedó marcado como inerte")
	}
	if avisos := strings.Join(m.avisos, "\n"); !strings.Contains(avisos,
		"sin servicios de accesibilidad reales (aproximación)") {
		t.Errorf("getSystemService no avisó de la aproximación: %s", avisos)
	}
}

func TestNotificationManagerServiceaTermuxEnMemoria(t *testing.T) {
	m := maquinaDeStubs()
	actividad := objDe("Landroid/content/Context;")
	valor, ok, err := m.intentaStub([]string{actividad.clase}, "getSystemService",
		"(Ljava/lang/String;)Ljava/lang/Object;", []any{cadenaObjeto("notification")}, actividad)
	if err != nil || !ok {
		t.Fatalf("getSystemService(notification): valor=%v ok=%v err=%v", valor, ok, err)
	}
	manager, ok := valor.(*objetoDalvik)
	if !ok || manager == nil || manager.clase != "Landroid/app/NotificationManager;" {
		t.Fatalf("notification service devolvió %T(%v)", valor, valor)
	}
	notificacion := objDe("Landroid/app/Notification;")
	if _, atendido, err := m.intentaStub([]string{manager.clase}, "notify",
		"(ILandroid/app/Notification;)V", []any{int32(1337), notificacion}, manager); err != nil || !atendido {
		t.Fatalf("NotificationManager.notify: atendido=%v err=%v", atendido, err)
	}
	entradas, ok := manager.campos["notification.manager.entries"].(map[int32]any)
	if !ok || entradas[1337] != notificacion {
		t.Fatalf("notify no guardó el objeto publicado: %#v", manager.campos)
	}
	if _, atendido, err := m.intentaStub([]string{manager.clase}, "cancel", "(I)V", []any{int32(1337)}, manager); err != nil || !atendido {
		t.Fatalf("NotificationManager.cancel: atendido=%v err=%v", atendido, err)
	}
	if len(entradas) != 0 {
		t.Fatalf("cancel dejó notificaciones activas: %#v", entradas)
	}
	if avisos := strings.Join(m.avisos, "\n"); !strings.Contains(avisos, "sin UI del sistema") {
		t.Errorf("se ocultó el alcance del servicio: %s", avisos)
	}
}

func TestPaintMetricasDeFuenteNoDanCero(t *testing.T) {
	m := maquinaDeStubs()
	paint := objDe("Landroid/graphics/Paint;")
	if _, atendido, err := m.intentaStub([]string{paint.clase}, "setTextSize", "(F)V", []any{float32(20)}, paint); err != nil || !atendido {
		t.Fatalf("Paint.setTextSize: atendido=%v err=%v", atendido, err)
	}
	for _, caso := range []struct {
		nombre string
		proto  string
		args   []any
	}{
		{"getFontSpacing", "()F", nil},
		{"ascent", "()F", nil},
		{"descent", "()F", nil},
		{"measureText(String)", "(Ljava/lang/String;)F", []any{"X"}},
		{"measureText(CharSequence)", "(Ljava/lang/CharSequence;II)F", []any{cadenaObjeto("termux"), int32(1), int32(4)}},
	} {
		nombre := caso.nombre
		if nombre == "measureText(String)" || nombre == "measureText(CharSequence)" {
			nombre = "measureText"
		}
		valor, atendido, err := m.intentaStub([]string{paint.clase}, nombre, caso.proto, caso.args, paint)
		if err != nil || !atendido {
			t.Fatalf("Paint.%s: valor=%v atendido=%v err=%v", caso.nombre, valor, atendido, err)
		}
		metric, ok := valor.(float32)
		if !ok {
			t.Fatalf("Paint.%s devolvió %T(%v), esperaba float32", caso.nombre, valor, valor)
		}
		if caso.nombre == "ascent" {
			if metric >= 0 {
				t.Errorf("Paint.ascent = %v, se esperaba negativo", metric)
			}
		} else if metric <= 0 {
			t.Errorf("Paint.%s = %v, se esperaba positivo", caso.nombre, metric)
		}
	}
}

// TestAccesibilidadIsEnabledCero comprueba que `isEnabled:()Z` sobre el gestor modelado
// devuelve `int32(0)`, que es el cero de `Z` que TerminalView guarda en `mAccessibilityEnabled`.
// No se inventa ningún servicio activo.
func TestAccesibilidadIsEnabledCero(t *testing.T) {
	m := maquinaDeStubs()
	manager := objetoInerte("Landroid/view/accessibility/AccessibilityManager;",
		markerInerteAccesibilidad)
	v, ok, err := m.intentaStub([]string{"Landroid/view/accessibility/AccessibilityManager;"},
		"isEnabled", "()Z", nil, manager)
	if err != nil || !ok {
		t.Fatalf("isEnabled: v=%v ok=%v err=%v", v, ok, err)
	}
	if v != int32(0) {
		t.Errorf("isEnabled devolvió %T(%v) y se esperaba int32(0)", v, v)
	}
	if avisos := strings.Join(m.avisos, "\n"); !strings.Contains(avisos,
		"sin servicios de accesibilidad reales (aproximación)") {
		t.Errorf("isEnabled no avisó de la aproximación: %s", avisos)
	}
}

// TestAccesibilidadOtroServicioCaeAlCero congela el alcance: `getSystemService` solo responde
// por "accessibility"; cualquier otro nombre sigue sin stub y `invoca` entrega el cero de
// `Ljava/lang/Object;` con el aviso de siempre.
func TestAccesibilidadOtroServicioCaeAlCero(t *testing.T) {
	m := maquinaDeStubs()
	m.prog = &programaDalvik{clases: map[string]*claseDalvik{}}
	actividad := objDe("Lcom/termux/app/TermuxActivity;")
	m.actividad = actividad
	_, ok, err := m.intentaStub([]string{"Lcom/termux/app/TermuxActivity;"}, "getSystemService",
		"(Ljava/lang/String;)Ljava/lang/Object;", []any{"wifi"}, actividad)
	if err != nil || ok {
		t.Fatalf("getSystemService(wifi) no debía atenderlo: ok=%v err=%v", ok, err)
	}
	d := &dexFile{methods: []dexMethod{{
		owner: "Landroid/content/Context;", name: "getSystemService",
		proto: dexProto{params: []string{"Ljava/lang/String;"},
			returnType: "Ljava/lang/Object;"},
	}}}
	v, err := m.invoca(0x6e, d, 0, []int{0, 1}, []any{actividad, "wifi"},
		"Lcom/termux/app/TermuxActivity;")
	if err != nil {
		t.Fatalf("getSystemService(wifi) devolvió error: %v", err)
	}
	if v != nil {
		t.Errorf("getSystemService(wifi) devolvió %v y se esperaba el cero (nil)", v)
	}
	if avisos := strings.Join(m.avisos, "\n"); !strings.Contains(avisos,
		"no está en el dex ni en los stubs") {
		t.Errorf("otro servicio no cayó en el aviso de stub ausente: %s", avisos)
	}
}

// TestAccesibilidadReceptorNuloSigueCortando mantiene el guardián de `invoca`: el stub no
// relaja el error de siempre cuando el receptor es el cero que causaba la frontera.
func TestAccesibilidadReceptorNuloSigueCortando(t *testing.T) {
	m := maquinaDeStubs()
	m.prog = &programaDalvik{clases: map[string]*claseDalvik{}}
	d := &dexFile{methods: []dexMethod{{
		owner: "Landroid/view/accessibility/AccessibilityManager;", name: "isEnabled",
		proto: dexProto{returnType: "Z"},
	}}}
	_, err := m.invoca(0x6e, d, 0, []int{0}, []any{nil}, "Lcom/termux/app/TermuxActivity;")
	if err == nil {
		t.Fatal("isEnabled con receptor nulo no devolvió error")
	}
	esperado := "se llamó a android.view.accessibility.AccessibilityManager.isEnabled " +
		"sobre un objeto nulo"
	if ex := excepcionDe(err); ex == nil || ex.tipo != "Ljava/lang/NullPointerException;" || err.Error() != "java.lang.NullPointerException: "+esperado {
		t.Errorf("el error fue %q; se esperaba NullPointerException con el mensaje exacto %q", err, esperado)
	}
}

// TestKeyguardDelPerfilDesbloqueado mide las dos consultas que WatchFaceService usa al crear
// su Engine en la APK real del AAB Watch. El perfil base no tiene pantalla de bloqueo; ambas
// respuestas son falsas y dejan explícita la ausencia del estado Keyguard real.
func TestKeyguardDelPerfilDesbloqueado(t *testing.T) {
	m := maquinaDeStubs()
	actividad := objDe("Lcom/watch/PreviewActivity;")
	m.actividad = actividad
	v, ok, err := m.intentaStub([]string{actividad.clase}, "getSystemService",
		"(Ljava/lang/String;)Ljava/lang/Object;", []any{"keyguard"}, actividad)
	if err != nil || !ok {
		t.Fatalf("getSystemService(keyguard): v=%v ok=%v err=%v", v, ok, err)
	}
	manager, ok := v.(*objetoDalvik)
	if !ok || manager == nil || manager.clase != "Landroid/app/KeyguardManager;" {
		t.Fatalf("keyguard devolvió %T (%v), se esperaba KeyguardManager", v, v)
	}
	for _, metodo := range []string{"isDeviceLocked", "isKeyguardLocked"} {
		v, ok, err := m.intentaStub([]string{manager.clase}, metodo, "()Z", nil, manager)
		if err != nil || !ok || v != int32(0) {
			t.Errorf("%s devolvió %T(%v), ok=%v err=%v; se esperaba falso", metodo, v, v, ok, err)
		}
	}
	if avisos := strings.Join(m.avisos, "\n"); !strings.Contains(avisos, "perfil desbloqueado") {
		t.Errorf("la aproximación de Keyguard no quedó avisada: %s", avisos)
	}
}

func TestVisibilidadDelWallpaperServiceVieneDelPerfil(t *testing.T) {
	m := maquinaDeStubs()
	engine := objDe("Landroid/service/wallpaper/WallpaperService$Engine;")
	for _, caso := range []struct {
		visible bool
		want    int32
	}{{false, 0}, {true, 1}} {
		m.wallpaperVisible = caso.visible
		v, ok, err := m.intentaStub([]string{engine.clase}, "isVisible", "()Z", nil, engine)
		if err != nil || !ok || v != caso.want {
			t.Errorf("isVisible con perfil visible=%t devolvió %T(%v), ok=%v err=%v",
				caso.visible, v, v, ok, err)
		}
	}
	if avisos := strings.Join(m.avisos, "\n"); !strings.Contains(avisos, "visibilidad del perfil") {
		t.Errorf("la ausencia de ventana real no quedó avisada: %s", avisos)
	}
}

func TestPowerManagerWakeLockDelEngineWallpaper(t *testing.T) {
	m := maquinaDeStubs()
	actividad := objDe("Lcom/watch/PreviewActivity;")
	m.actividad = actividad
	power, ok, err := m.intentaStub([]string{actividad.clase}, "getSystemService",
		"(Ljava/lang/String;)Ljava/lang/Object;", []any{"power"}, actividad)
	if err != nil || !ok {
		t.Fatalf("getSystemService(power): v=%v ok=%v err=%v", power, ok, err)
	}
	manager, ok := power.(*objetoDalvik)
	if !ok || manager == nil || manager.clase != "Landroid/os/PowerManager;" {
		t.Fatalf("power devolvió %T (%v), se esperaba PowerManager", power, power)
	}
	wake, ok, err := m.intentaStub([]string{manager.clase}, "newWakeLock",
		"(ILjava/lang/String;)Landroid/os/PowerManager$WakeLock;",
		[]any{int32(1), cadenaObjeto("wallpaper-test")}, manager)
	if err != nil || !ok {
		t.Fatalf("newWakeLock: v=%v ok=%v err=%v", wake, ok, err)
	}
	lock, ok := wake.(*objetoDalvik)
	if !ok || lock == nil || lock.clase != "Landroid/os/PowerManager$WakeLock;" {
		t.Fatalf("newWakeLock devolvió %T (%v)", wake, wake)
	}
	if _, ok, err := m.intentaStub([]string{lock.clase}, "setReferenceCounted", "(Z)V",
		[]any{int32(0)}, lock); err != nil || !ok {
		t.Fatalf("setReferenceCounted: ok=%v err=%v", ok, err)
	}
	if _, ok, err := m.intentaStub([]string{lock.clase}, "acquire", "()V", nil, lock); err != nil || !ok {
		t.Fatalf("acquire: ok=%v err=%v", ok, err)
	}
	if held, ok, err := m.intentaStub([]string{lock.clase}, "isHeld", "()Z", nil, lock); err != nil || !ok || held != int32(1) {
		t.Fatalf("isHeld tras acquire: %T(%v), ok=%v err=%v", held, held, ok, err)
	}
	if _, ok, err := m.intentaStub([]string{lock.clase}, "release", "()V", nil, lock); err != nil || !ok {
		t.Fatalf("release: ok=%v err=%v", ok, err)
	}
	if held, ok, err := m.intentaStub([]string{lock.clase}, "isHeld", "()Z", nil, lock); err != nil || !ok || held != int32(0) {
		t.Fatalf("isHeld tras release: %T(%v), ok=%v err=%v", held, held, ok, err)
	}
}

func TestContextoDeviceProtectedYArchivoPrivadoAusente(t *testing.T) {
	m := maquinaDeStubs()
	ctx := &objetoDalvik{clase: "Lcom/watch/PreviewService;", campos: map[string]any{"esContexto": true}}
	protegido, ok, err := m.intentaStub([]string{ctx.clase}, "createDeviceProtectedStorageContext",
		"()Landroid/content/Context;", nil, ctx)
	if err != nil || !ok || protegido != ctx {
		t.Fatalf("createDeviceProtectedStorageContext devolvió %T(%v), ok=%v err=%v; se esperaba el mismo Context lógico",
			protegido, protegido, ok, err)
	}
	_, ok, err = m.intentaStub([]string{ctx.clase}, "openFileInput",
		"(Ljava/lang/String;)Ljava/io/FileInputStream;", []any{cadenaObjeto("directboot.prefs")}, protegido)
	if !ok || excepcionDe(err) == nil || excepcionDe(err).tipo != "Ljava/io/FileNotFoundException;" {
		t.Fatalf("openFileInput para un archivo privado ausente = ok=%v err=%v; se esperaba FileNotFoundException",
			ok, err)
	}
}

func TestActivityManagerMemoryInfoLeePerfilDeMaquina(t *testing.T) {
	m := maquinaDeStubs()
	m.memoriaTotalBytes = 1 << 30
	m.memoriaDisponibleBytes = 96 << 20
	m.memoriaUmbralBytes = 64 << 20
	ctx := &objetoDalvik{clase: "Lcom/watch/PreviewService;", campos: map[string]any{"esContexto": true}}
	managerValue, ok, err := m.intentaStub([]string{ctx.clase}, "getSystemService",
		"(Ljava/lang/String;)Ljava/lang/Object;", []any{cadenaObjeto("activity")}, ctx)
	manager, esObjeto := managerValue.(*objetoDalvik)
	if err != nil || !ok || !esObjeto || manager.clase != "Landroid/app/ActivityManager;" {
		t.Fatalf("getSystemService(activity) = %T(%v), ok=%v err=%v", managerValue, managerValue, ok, err)
	}
	info := &objetoDalvik{clase: "Landroid/app/ActivityManager$MemoryInfo;", campos: map[string]any{}}
	if _, ok, err := m.intentaStub([]string{manager.clase}, "getMemoryInfo",
		"(Landroid/app/ActivityManager$MemoryInfo;)V", []any{info}, manager); err != nil || !ok {
		t.Fatalf("getMemoryInfo: ok=%v err=%v", ok, err)
	}
	if info.campos["Landroid/app/ActivityManager$MemoryInfo;.totalMem"] != int64(1<<30) ||
		info.campos["Landroid/app/ActivityManager$MemoryInfo;.availMem"] != int64(96<<20) ||
		info.campos["Landroid/app/ActivityManager$MemoryInfo;.threshold"] != int64(64<<20) ||
		info.campos["Landroid/app/ActivityManager$MemoryInfo;.lowMemory"] != int32(0) {
		t.Fatalf("ActivityManager.MemoryInfo no refleja el perfil: %#v", info.campos)
	}
	if avisos := strings.Join(m.avisos, "\n"); !strings.Contains(avisos, "memoria configurada en el perfil") {
		t.Fatalf("la fuente sintética de memoria no quedó avisada: %s", avisos)
	}
}

func TestPathsGetConstruyeRutaAndroidSinFSDelHost(t *testing.T) {
	m := maquinaDeStubs()
	partes := &arregloDalvik{tipo: "[Ljava/lang/String;", datos: []any{cadenaObjeto("watchface.xml")}}
	value, ok, err := m.intentaStub([]string{"Ljava/nio/file/Paths;"}, "get",
		"(Ljava/lang/String;[Ljava/lang/String;)Ljava/nio/file/Path;",
		[]any{cadenaObjeto("res"), partes}, nil)
	if err != nil || !ok {
		t.Fatalf("Paths.get: value=%v ok=%v err=%v", value, ok, err)
	}
	ruta, ok := value.(*objetoDalvik)
	if !ok || ruta == nil || ruta.clase != "Ljava/nio/file/Path;" || ruta.campos["nio.path"] != "res/watchface.xml" {
		t.Fatalf("Paths.get construyó %T(%v); se esperaba res/watchface.xml", value, value)
	}
	str, ok, err := m.intentaStub([]string{ruta.clase}, "toString", "()Ljava/lang/String;", nil, ruta)
	if err != nil || !ok || textoDe(str) != "res/watchface.xml" {
		t.Fatalf("Path.toString = %T(%v), ok=%v err=%v", str, str, ok, err)
	}
}

// --- WISP, fase II: la red se registra, no se abre --------------------------------------------

// redWispMaquinaConUrl arma la máquina, siembra la URL en `new URL(String)` y entrega la conexión
// inerte que `openConnection` crea, con la URL ya propagada. Devuelve los dos objetos para que cada
// prueba elija el método de la familia 5 que necesita falsar.
func redWispMaquinaConUrl(t *testing.T, direccion string) (*maquinaDalvik, *objetoDalvik, *objetoDalvik) {
	t.Helper()
	m := maquinaDeStubs()
	// `intentaStub` consulta la jerarquía del dex al reconocer un objeto: sin este programa vacío
	// `esThrowableDe` desreferencia un prog nulo antes de llegar al constructor de la URL.
	m.prog = &programaDalvik{clases: map[string]*claseDalvik{}}
	url := objDe("Ljava/net/URL;")
	if _, ok, err := m.intentaStub([]string{"Ljava/net/URL;"}, "<init>", "(Ljava/lang/String;)V",
		[]any{cadenaObjeto(direccion)}, url); err != nil || !ok {
		t.Fatalf("URL(String) no se registró: ok=%v err=%v", ok, err)
	}
	conn, ok, err := m.intentaStub([]string{"Ljava/net/URL;"}, "openConnection", "()Ljava/net/URLConnection;",
		nil, url)
	if err != nil || !ok {
		t.Fatalf("openConnection no entregó conexión: ok=%v err=%v", ok, err)
	}
	return m, url, conn.(*objetoDalvik)
}

// TestRedWispIntencionSinConsentimiento entrega un entorno con una respuesta para OTRA url. La
// intención se registra con su URL, el aviso original sigue ahí, aparece el de sin respuesta y el
// código es cero: el 200 viejo era un éxito inventado.
func TestRedWispIntencionSinConsentimiento(t *testing.T) {
	const direccion = "https://ejemplo.invalid/datos"
	t.Setenv("APKC_RED_RESPUESTAS", `[{"url":"https://otra.invalid/x","estado":"entregada",`+
		`"codigo":204,"cabeceras":{},"cuerpo":"otro"}]`)

	usado := false
	anterior := http.DefaultTransport
	http.DefaultTransport = transportProhibido{usado: &usado}
	defer func() { http.DefaultTransport = anterior }()

	m, url, conn := redWispMaquinaConUrl(t, direccion)
	if url.campos["red.url"] != direccion {
		t.Fatalf("la URL capturada es %v y se esperaba %q", url.campos["red.url"], direccion)
	}
	v, ok, err := m.intentaStub([]string{"Ljava/net/HttpURLConnection;"}, "getResponseCode", "()I",
		nil, conn)
	if err != nil || !ok {
		t.Fatalf("getResponseCode: ok=%v err=%v", ok, err)
	}
	if v != int32(0) {
		t.Errorf("getResponseCode devolvió %v sin respuesta para esa URL; se esperaba 0", v)
	}

	espera := intencionRedWisp{Metodo: "getResponseCode", URL: direccion, Clase: "Ljava/net/URLConnection;"}
	if len(m.peticionesRed) != 1 || m.peticionesRed[0] != espera {
		t.Errorf("intenciones=%v; se esperaba solo %v", m.peticionesRed, espera)
	}
	if !contieneTexto(m.avisos, "red-sin-peticion: getResponseCode") {
		t.Errorf("desapareció el aviso original; avisos=%v", m.avisos)
	}
	if !contieneTexto(m.avisos, "red-sin-respuesta: getResponseCode "+direccion) {
		t.Errorf("no se avisó de la respuesta ausente; avisos=%v", m.avisos)
	}
	if usado {
		t.Error("se intentó una petición de red: el transporte prohibido fue invocado")
	}
}

// TestRedWispEntregaCuerpoReal entrega una respuesta por go.env y comprueba que el intérprete
// devuelve su código, su cabecera y sus bytes, sin fabricar ninguno.
func TestRedWispEntregaCuerpoReal(t *testing.T) {
	const direccion = "https://ejemplo.invalid/datos"
	const cuerpo = "cuerpo real entregado por la página"
	t.Setenv("APKC_RED_RESPUESTAS", fmt.Sprintf(`[{"url":%q,"estado":"entregada","codigo":201,`+
		`"cabeceras":{"Content-Type":"text/plain"},"cuerpo":%q}]`, direccion, cuerpo))

	usado := false
	anterior := http.DefaultTransport
	http.DefaultTransport = transportProhibido{usado: &usado}
	defer func() { http.DefaultTransport = anterior }()

	m, _, conn := redWispMaquinaConUrl(t, direccion)
	codigo, ok, err := m.intentaStub([]string{"Ljava/net/HttpURLConnection;"}, "getResponseCode", "()I",
		nil, conn)
	if err != nil || !ok || codigo != int32(201) {
		t.Fatalf("getResponseCode: v=%v ok=%v err=%v; se esperaba 201", codigo, ok, err)
	}
	cabecera, ok, err := m.intentaStub([]string{"Ljava/net/URLConnection;"}, "getHeaderField",
		"(Ljava/lang/String;)Ljava/lang/String;", []any{cadenaObjeto("Content-Type")}, conn)
	if err != nil || !ok {
		t.Fatalf("getHeaderField: ok=%v err=%v", ok, err)
	}
	esperaCadenaDeStub(t, cabecera, "text/plain")

	cuerpoObj, ok, err := m.intentaStub([]string{"Ljava/net/HttpURLConnection;"}, "getInputStream",
		"()Ljava/io/InputStream;", nil, conn)
	if err != nil || !ok {
		t.Fatalf("getInputStream: ok=%v err=%v", ok, err)
	}
	flujo := cuerpoObj.(*objetoDalvik)
	if flujo.campos["red.cuerpo"] != cuerpo {
		t.Errorf("el cuerpo entregado es %v y se esperaba %q", flujo.campos["red.cuerpo"], cuerpo)
	}
	bytes := make([]byte, 0, len(flujo.lista))
	for _, b := range flujo.lista {
		bytes = append(bytes, b.(byte))
	}
	if string(bytes) != cuerpo {
		t.Errorf("los bytes del flujo son %q y se esperaban %q", string(bytes), cuerpo)
	}

	// La otra familia de la API (okhttp3) lee el mismo cuerpo desde la respuesta.
	cuerpoOk := objDe("Lokhttp3/ResponseBody;")
	cuerpoOk.campos["red.url"] = direccion
	texto, ok, err := m.intentaStub([]string{"Lokhttp3/ResponseBody;"}, "string", "()Ljava/lang/String;",
		nil, cuerpoOk)
	if err != nil || !ok {
		t.Fatalf("okhttp string: ok=%v err=%v", ok, err)
	}
	esperaCadenaDeStub(t, texto, cuerpo)

	for _, p := range m.peticionesRed {
		if p.URL != direccion {
			t.Errorf("la intención %v no lleva la URL capturada %q", p, direccion)
		}
	}
	if len(m.peticionesRed) != 4 {
		t.Errorf("se registraron %d intenciones y se esperaban 4: %v", len(m.peticionesRed), m.peticionesRed)
	}
	for _, aviso := range m.avisos {
		if strings.HasPrefix(aviso, "red-sin-respuesta:") {
			t.Errorf("hubo aviso de respuesta ausente con respuesta entregada: %s", aviso)
		}
	}
	if usado {
		t.Error("se intentó una petición de red: el transporte prohibido fue invocado")
	}
}

// TestRedSinVariableRegistraFaltaDeRespuesta falsifica la rama en que el hospedador no entregó
// APKC_RED_RESPUESTAS: se registra la intención, la ausencia de respuesta y el código 0.
// Deja la variable ausente a propósito y restaura cualquier valor previo al terminar.
func TestRedSinVariableRegistraFaltaDeRespuesta(t *testing.T) {
	const direccion = "https://ejemplo.invalid/legado"
	anterior, habia := os.LookupEnv("APKC_RED_RESPUESTAS")
	if err := os.Unsetenv("APKC_RED_RESPUESTAS"); err != nil {
		t.Fatalf("no se pudo dejar la variable ausente: %v", err)
	}
	defer func() {
		if habia {
			_ = os.Setenv("APKC_RED_RESPUESTAS", anterior)
		} else {
			_ = os.Unsetenv("APKC_RED_RESPUESTAS")
		}
	}()

	m, _, conn := redWispMaquinaConUrl(t, direccion)
	v, ok, err := m.intentaStub([]string{"Ljava/net/HttpURLConnection;"}, "getResponseCode", "()I",
		nil, conn)
	if err != nil || !ok {
		t.Fatalf("getResponseCode: ok=%v err=%v", ok, err)
	}
	if v != int32(0) {
		t.Errorf("getResponseCode devolvió %v sin variable de entorno; se esperaba 0", v)
	}
	if !contieneTexto(m.avisos, "red-sin-peticion: getResponseCode") {
		t.Errorf("desapareció el aviso de siempre; avisos=%v", m.avisos)
	}
	if !contieneTexto(m.avisos, "red-sin-respuesta: getResponseCode "+direccion) {
		t.Errorf("no se avisó de la respuesta ausente sin entorno entregado: %v", m.avisos)
	}
	espera := intencionRedWisp{Metodo: "getResponseCode", URL: direccion, Clase: "Ljava/net/URLConnection;"}
	if len(m.peticionesRed) != 1 || m.peticionesRed[0] != espera {
		t.Errorf("intenciones=%v; se esperaba solo %v", m.peticionesRed, espera)
	}
}

// TestRedWispSinRespuestaNoFabrica200 falsifica el resultado de una conexión real declarada
// por el invitado cuando el anfitrión no ha entregado una respuesta para esa URL.
func TestRedWispSinRespuestaNoFabrica200(t *testing.T) {
	const direccion = "https://ejemplo.invalid/datos"
	casos := []struct {
		nombre   string
		entrada  string
		presente bool
	}{
		{"sin_entorno", "", false},
		{"entorno_vacio", "", true},
		{"lista_vacia", "[]", true},
		{"mapa_vacio", "{}", true},
		{"json_invalido", "{", true},
		{"otra_url", `[{"url":"https://otra.invalid/","codigo":200,"cuerpo":"ajeno"}]`, true},
	}
	for _, caso := range casos {
		t.Run(caso.nombre, func(t *testing.T) {
			m, _, conn := redWispMaquinaConUrl(t, direccion)
			m.leeRed = func(clave string) (string, bool, error) {
				if clave != "APKC_RED_RESPUESTAS" {
					t.Fatalf("clave inesperada %q", clave)
				}
				return caso.entrada, caso.presente, nil
			}
			v, ok, err := m.intentaStub([]string{"Ljava/net/HttpURLConnection;"}, "getResponseCode", "()I", nil, conn)
			if err != nil || !ok || v != int32(0) {
				t.Fatalf("código sin respuesta: %v; ok=%v err=%v; se esperaba 0", v, ok, err)
			}
			if !contieneTexto(m.avisos, "red-sin-respuesta: getResponseCode "+direccion) {
				t.Fatalf("falta aviso de respuesta ausente: %v", m.avisos)
			}
			if len(m.peticionesRed) != 1 || m.peticionesRed[0].URL != direccion {
				t.Fatalf("intenciones incorrectas: %v", m.peticionesRed)
			}
			v, ok, err = m.intentaStub([]string{"Ljava/net/HttpURLConnection;"}, "getInputStream", "()Ljava/io/InputStream;", nil, conn)
			stream, esStream := v.(*objetoDalvik)
			if err != nil || !ok || !esStream || len(stream.lista) != 0 {
				t.Fatalf("cuerpo ajeno o fabricado: %v; ok=%v err=%v", v, ok, err)
			}
		})
	}
}

// TestRedWispFalloDeLecturaNoInventaRespuesta inyecta un error en la capa de lectura del entorno
// (`leeRed`, en preview.go) sin importar paquetes de red en el intérprete. La lectura fallida deja
// constancia, avisa de la respuesta ausente y devuelve cero: es la falsación de la rama que el guard
// de `http.DefaultTransport` no puede alcanzar, porque el intérprete nunca llama a ese transporte.
func TestRedWispFalloDeLecturaNoInventaRespuesta(t *testing.T) {
	const direccion = "https://ejemplo.invalid/lectura-rota"
	m, _, conn := redWispMaquinaConUrl(t, direccion)
	m.leeRed = func(clave string) (string, bool, error) {
		if clave != "APKC_RED_RESPUESTAS" {
			t.Errorf("se pidió la clave %q y se esperaba APKC_RED_RESPUESTAS", clave)
		}
		return "", false, errors.New("el hospedador no pudo entregar el entorno")
	}

	v, ok, err := m.intentaStub([]string{"Ljava/net/HttpURLConnection;"}, "getResponseCode", "()I",
		nil, conn)
	if err != nil || !ok {
		t.Fatalf("getResponseCode: ok=%v err=%v", ok, err)
	}
	if v != int32(0) {
		t.Errorf("getResponseCode devolvió %v tras un fallo de lectura; se esperaba 0", v)
	}
	for _, aviso := range []string{"red-sin-peticion: getResponseCode",
		"red-sin-respuesta: getResponseCode " + direccion,
		"red-respuestas-no-legibles: el hospedador no pudo entregar el entorno"} {
		if !contieneTexto(m.avisos, aviso) {
			t.Errorf("falta el aviso %q; avisos=%v", aviso, m.avisos)
		}
	}
	if len(m.peticionesRed) != 1 || m.peticionesRed[0].URL != direccion {
		t.Errorf("la intención no se registró tras el fallo de lectura: %v", m.peticionesRed)
	}
}

// TestComposeSetContentPublicaTexto es el criterio falsable de la Fase F sobre la APK medida: el
// `setContent` del dex debe arrancar la composición y `Text` debe publicar un texto que ya venía en
// `resources.arsc`, sin caer en la pantalla falsa `res/A1.xml`. Sin APK no hay medición: falla.
// TestComposeBarraDelCellEsPulsable cierra el criterio funcional de la Fase H: los tres destinos
// de la barra medidos en el cell publican un idRef, registran los `Function0` que el dex entregó a
// `SelectableKt.selectable` y `--pulsar` invoca ese lambda sin cortar la ejecución.
func TestComposeBarraDelCellEsPulsable(t *testing.T) {
	aíslaLosServiciosDelPreview(t)
	apk := apkRealDeFidelidad(t, "F-Droid.apk")
	guion := []eventoUsuario{
		{Tipo: ordenPulsarTipo, Dato: "0xfd000001"},
		{Tipo: ordenPulsarTipo, Dato: "0xfd000002"},
		{Tipo: ordenPulsarTipo, Dato: "0xfd000003"},
	}
	m, err := modeloVistaDeAPKConOpciones(apk, opcionesPreview{guion: guion})
	if err != nil {
		t.Fatalf("el preview de F-Droid con clics falló: %v", err)
	}
	if m.Ejecucion == nil || m.Ejecucion.Error != "" {
		t.Fatalf("ejecucion.error=%v; se esperaba una portada pulsable sin cortes", m.Ejecucion)
	}
	if len(m.Ejecucion.Oyentes) != 3 || len(m.Ejecucion.Pulsaciones) != 3 {
		t.Errorf("oyentes=%v pulsaciones=%v; se esperaban tres de cada uno",
			m.Ejecucion.Oyentes, m.Ejecucion.Pulsaciones)
	}
	if !strings.HasPrefix(m.Layout, "compose:") {
		t.Errorf("layout=%q; se esperaba la portada de Compose", m.Layout)
	}
}

func TestComposeSetContentPublicaTexto(t *testing.T) {
	// Otras pruebas dejan el registro global de servicios marcado como cargado con un zip sintético.
	// Sin este aislamiento la vista previa no relee META-INF/services de esta APK y la cadena de
	// logging de Compose corta con un Enumeration nulo; el texto no llega a publicarse.
	aíslaLosServiciosDelPreview(t)
	ruta := os.Getenv("APK_FDROID")
	if ruta == "" {
		t.Skip("falta APK_FDROID: la prueba de Compose exige la APK medida")
	}
	datos, err := os.ReadFile(ruta)
	if err != nil {
		t.Fatalf("no se pudo leer la APK %s: %v", ruta, err)
	}
	modelo, err := modeloVistaDeAPKCon(datos, "", true)
	if err != nil {
		t.Fatalf("el preview de la APK de Compose falló: %v", err)
	}
	if modelo.Ejecucion != nil {
		t.Logf("sonda: pasos=%d error=%q avisos=%v", modelo.Ejecucion.Pasos,
			modelo.Ejecucion.Error, modelo.Ejecucion.Avisos)
	}
	if !strings.HasPrefix(modelo.Layout, "compose:") || modelo.Layout == "res/A1.xml" {
		t.Fatalf("layout=%q; se esperaba compose: y NO res/A1.xml", modelo.Layout)
	}
	if modelo.Ejecucion == nil {
		t.Fatal("el modelo no trae ejecución: no se puede comprobar el error")
	}
	if modelo.Ejecucion.Error != "" {
		t.Fatalf("ejecucion.error=%q; se esperaba vacío", modelo.Ejecucion.Error)
	}
	var texto string
	for _, aviso := range modelo.Ejecucion.Avisos {
		if strings.HasPrefix(aviso, "compose:Text:") {
			valor := strings.TrimPrefix(aviso, "compose:Text:")
			if valor != "" {
				texto = valor
				break
			}
		}
	}
	if texto == "" {
		t.Fatalf("sin aviso compose:Text:<texto>; avisos=%v", modelo.Ejecucion.Avisos)
	}
	zr, err := zip.NewReader(bytes.NewReader(datos), int64(len(datos)))
	if err != nil {
		t.Fatalf("la APK no es un zip: %v", err)
	}
	arsc, err := entradaDeZip(zr, "resources.arsc")
	if err != nil {
		t.Fatalf("la APK no trae resources.arsc: %v", err)
	}
	enTabla := bytes.Contains(arsc, []byte(texto))
	if !enTabla {
		// aapt2 también guarda el pool de cadenas en UTF-16: comprobar las dos codificaciones
		utf16 := make([]byte, 0, len(texto)*2)
		for _, r := range texto {
			utf16 = append(utf16, byte(r), byte(r>>8))
		}
		enTabla = bytes.Contains(arsc, utf16)
	}
	if !enTabla {
		t.Fatalf("el texto publicado %q no aparece en resources.arsc", texto)
	}
	encontrado := false
	var recorre func(*nodoVista)
	recorre = func(n *nodoVista) {
		if n == nil {
			return
		}
		if n.Texto == texto {
			encontrado = true
		}
		for _, h := range n.Hijos {
			recorre(h)
		}
	}
	recorre(modelo.Raiz)
	if !encontrado {
		t.Fatalf("ningún nodo lleva el texto publicado %q; nodos=%d", texto, modelo.Nodos)
	}
	t.Logf("compose: layout=%q error=%q aviso=%q nodos=%d", modelo.Layout,
		modelo.Ejecucion.Error, "compose:Text:"+texto, modelo.Nodos)
}

// TestAtomicUpdaterSinGuard comprueba que un campo referencia sin escribir conserva null y que
// compareAndSet con `act.clase != f.owner` escribe en la clave del field_id del dex, de modo que un
// `iget-object` posterior lea el mismo objeto.
func TestAtomicUpdaterSinGuard(t *testing.T) {
	m := maquinaDeStubs()
	f := dexField{owner: "Lframework/Base;", name: "estado", typeOf: "Ljava/lang/Object;"}
	m.prog = &programaDalvik{
		dex:    &dexFile{fields: []dexField{f}},
		clases: map[string]*claseDalvik{},
	}
	objetivo := objDe("Lapp/Hijo;")
	act := &actualizadorAtomico{clase: "Lapp/Hijo;", tipo: f.typeOf, campo: f.name}
	updater := &objetoDalvik{
		clase:        "Ljava/util/concurrent/atomic/AtomicReferenceFieldUpdater;",
		campos:       map[string]any{},
		actualizador: act,
	}
	candidatos := []string{"Ljava/util/concurrent/atomic/AtomicReferenceFieldUpdater;"}

	if v := m.valorAtomico(objetivo, act); v != nil {
		t.Fatalf("valorAtomico sobre campo nunca escrito = %v (%T); se esperaba nil", v, v)
	}
	if v, ok, err := m.intentaAtomico(candidatos, "get", "(Ljava/lang/Object;)Ljava/lang/Object;",
		[]any{objetivo}, updater); err != nil || !ok || v != nil {
		t.Fatalf("get sobre campo nunca escrito: v=%v (%T) ok=%v err=%v; se esperaba nil", v, v, ok, err)
	}

	// `act.clase` (Lapp/Hijo;) no es `f.owner` (Lframework/Base;): la clave del dex manda.
	valor := objDe("Ljava/lang/Object;")
	if v, ok, err := m.intentaAtomico(candidatos, "compareAndSet",
		"(Ljava/lang/Object;Ljava/lang/Object;Ljava/lang/Object;)Z",
		[]any{objetivo, nil, valor}, updater); err != nil || !ok || v != true {
		t.Fatalf("compareAndSet: v=%v ok=%v err=%v; se esperaba true", v, ok, err)
	}
	if v, err := m.leeCampo(m.prog.dex, 0, objetivo, false); err != nil || v != valor {
		t.Fatalf("iget-object tras compareAndSet: v=%v (%T) err=%v; se esperaba %v", v, v, err, valor)
	}
}

func TestAtomicFieldUpdatersUsanTipoRealDelCampo(t *testing.T) {
	const owner = "Lfixture/BaseJob;"
	const child = "Lfixture/ChildJob;"
	dex := &dexFile{fields: []dexField{
		{owner: owner, name: "_parent", typeOf: "Ljava/lang/Object;"},
		{owner: owner, name: "_handled", typeOf: "I"},
		{owner: owner, name: "_sequence", typeOf: "J"},
	}}
	base := &claseDalvik{nombre: owner, super: "Ljava/lang/Object;"}
	hijo := &claseDalvik{nombre: child, super: owner}
	m := maquinaDeStubs()
	m.prog = &programaDalvik{dex: dex, clases: map[string]*claseDalvik{owner: base, child: hijo}}
	classLiteral := func(descriptor string) *objetoDalvik {
		return &objetoDalvik{clase: "Ljava/lang/Class;", campos: map[string]any{
			"Ljava/lang/Class;.$tipo": descriptor,
		}}
	}
	objetivo := objDe(child)

	referencia, ok, err := m.intentaAtomico(
		[]string{"Ljava/util/concurrent/atomic/AtomicReferenceFieldUpdater;"}, "newUpdater",
		"(Ljava/lang/Class;Ljava/lang/Class;Ljava/lang/String;)Ljava/util/concurrent/atomic/AtomicReferenceFieldUpdater;",
		[]any{classLiteral(owner), classLiteral("Ljava/lang/Object;"), cadenaObjeto("_parent")}, nil)
	if err != nil || !ok {
		t.Fatalf("ReferenceFieldUpdater.newUpdater: ok=%v err=%v", ok, err)
	}
	refUpdater := esperaObjetoDeStub(t, referencia, "Ljava/util/concurrent/atomic/AtomicReferenceFieldUpdater;")
	if refUpdater.actualizador.tipo != "Ljava/lang/Object;" || refUpdater.actualizador.clase != owner {
		t.Fatalf("newUpdater confundió dueña y tipo de campo: %#v", refUpdater.actualizador)
	}
	padre := objDe("Ljava/lang/Object;")
	if valor, ok, err := m.intentaAtomico([]string{refUpdater.clase}, "compareAndSet",
		"(Ljava/lang/Object;Ljava/lang/Object;Ljava/lang/Object;)Z", []any{objetivo, nil, padre}, refUpdater); err != nil || !ok || valor != true {
		t.Fatalf("CAS heredado de referencia: valor=%v ok=%v err=%v", valor, ok, err)
	}
	if valor, err := m.leeCampo(dex, 0, objetivo, false); err != nil || valor != padre {
		t.Fatalf("el CAS no escribió el field_id heredado: valor=%v err=%v", valor, err)
	}

	entero, ok, err := m.intentaAtomico(
		[]string{"Ljava/util/concurrent/atomic/AtomicIntegerFieldUpdater;"}, "newUpdater",
		"(Ljava/lang/Class;Ljava/lang/String;)Ljava/util/concurrent/atomic/AtomicIntegerFieldUpdater;",
		[]any{classLiteral(owner), cadenaObjeto("_handled")}, nil)
	if err != nil || !ok {
		t.Fatalf("AtomicIntegerFieldUpdater.newUpdater: ok=%v err=%v", ok, err)
	}
	intUpdater := esperaObjetoDeStub(t, entero, "Ljava/util/concurrent/atomic/AtomicIntegerFieldUpdater;")
	if intUpdater.actualizador.tipo != "I" {
		t.Fatalf("AtomicIntegerFieldUpdater guardó el tipo %q, se esperaba I", intUpdater.actualizador.tipo)
	}
	valor, ok, err := m.intentaAtomico([]string{intUpdater.clase}, "get", "(Ljava/lang/Object;)I", []any{objetivo}, intUpdater)
	if err != nil || !ok || valor != int32(0) {
		t.Fatalf("AtomicIntegerFieldUpdater.get inicial: valor=%v ok=%v err=%v", valor, ok, err)
	}
	valor, ok, err = m.intentaAtomico([]string{intUpdater.clase}, "getAndIncrement",
		"(Ljava/lang/Object;)I", []any{objetivo}, intUpdater)
	if err != nil || !ok || valor != int32(0) {
		t.Fatalf("getAndIncrement: valor=%v ok=%v err=%v", valor, ok, err)
	}
	if valor, err := m.leeCampo(dex, 1, objetivo, false); err != nil || valor != int32(1) {
		t.Fatalf("AtomicIntegerFieldUpdater no escribió un int: valor=%v err=%v", valor, err)
	}

	largo, ok, err := m.intentaAtomico(
		[]string{"Ljava/util/concurrent/atomic/AtomicLongFieldUpdater;"}, "newUpdater",
		"(Ljava/lang/Class;Ljava/lang/String;)Ljava/util/concurrent/atomic/AtomicLongFieldUpdater;",
		[]any{classLiteral(owner), cadenaObjeto("_sequence")}, nil)
	if err != nil || !ok {
		t.Fatalf("AtomicLongFieldUpdater.newUpdater: ok=%v err=%v", ok, err)
	}
	longUpdater := esperaObjetoDeStub(t, largo, "Ljava/util/concurrent/atomic/AtomicLongFieldUpdater;")
	if longUpdater.actualizador.tipo != "J" {
		t.Fatalf("AtomicLongFieldUpdater guardó el tipo %q, se esperaba J", longUpdater.actualizador.tipo)
	}
	valor, ok, err = m.intentaAtomico([]string{longUpdater.clase}, "addAndGet",
		"(Ljava/lang/Object;J)J", []any{objetivo, int64(3)}, longUpdater)
	if err != nil || !ok || valor != int64(3) {
		t.Fatalf("AtomicLongFieldUpdater.addAndGet: valor=%v ok=%v err=%v", valor, ok, err)
	}
	if valor, err := m.leeCampo(dex, 2, objetivo, false); err != nil || valor != int64(3) {
		t.Fatalf("AtomicLongFieldUpdater no escribió un long: valor=%v err=%v", valor, err)
	}
}

// TestAppsSembradasDelPackageManager comprueba las seis filas sembradas y las llamadas que ApkShare
// hace sobre cada `PackageInfo`: `getApplicationLabel`, `loadIcon`, `getPackageArchiveInfo` y
// `setImageDrawable`, todas resueltas por stubs y ninguna con el aviso de stub ausente. Los nombres
// y etiquetas son contenido literal del oráculo del cell, no se traducen ni se acentúan.
func TestAppsSembradasDelPackageManager(t *testing.T) {
	m := maquinaDeStubs()
	pm := objDe("Landroid/content/pm/PackageManager;")
	v, ok, err := m.intentaStub([]string{"Landroid/content/pm/PackageManager;"},
		"getInstalledPackages", "(I)Ljava/util/List;", []any{int32(0)}, pm)
	if err != nil || !ok || v == nil {
		t.Fatalf("getInstalledPackages: v=%v ok=%v err=%v", v, ok, err)
	}
	lista, esLista := v.(*objetoDalvik)
	if !esLista || len(lista.lista) != 6 {
		t.Fatalf("la ROM sembró %d apps y se esperaban seis", len(lista.lista))
	}
	esperadas := []string{
		"com.android.cts.priv.ctsshim", "System UWB Resources", "Corner cutout",
		"Ad Privacy", "Double cutout", "Phone and Messaging Storage",
	}
	for i, etiqueta := range esperadas {
		paquete, bien := lista.lista[i].(*objetoDalvik)
		if !bien {
			t.Fatalf("la fila %d no es un PackageInfo: %v", i, lista.lista[i])
		}
		nombre, _ := paquete.campos["Landroid/content/pm/PackageInfo;.packageName"].(*objetoDalvik)
		if nombre == nil || nombre.texto != appsSembradas[i].paquete {
			t.Errorf("la fila %d trae el paquete %v y se esperaba %q", i, nombre,
				appsSembradas[i].paquete)
		}
		info, _ := paquete.campos["Landroid/content/pm/PackageInfo;.applicationInfo"].(*objetoDalvik)
		if info == nil {
			t.Fatalf("la fila %d no trae ApplicationInfo", i)
		}
		rotulo, ok, err := m.intentaStub([]string{"Landroid/content/pm/PackageManager;"},
			"getApplicationLabel", "(Landroid/content/pm/ApplicationInfo;)Ljava/lang/CharSequence;",
			[]any{info}, pm)
		if err != nil || !ok || textoDe(rotulo) != etiqueta {
			t.Errorf("la etiqueta de la fila %d es %v (ok=%v, err=%v) y se esperaba %q",
				i, rotulo, ok, err, etiqueta)
		}
		icono, ok, err := m.intentaStub([]string{"Landroid/content/pm/ApplicationInfo;"},
			"loadIcon", "(Landroid/content/pm/PackageManager;)Landroid/graphics/drawable/Drawable;",
			[]any{pm}, info)
		if err != nil || !ok || icono == nil {
			t.Errorf("loadIcon de la fila %d: v=%v ok=%v err=%v", i, icono, ok, err)
		}
	}
	archivo, ok, err := m.intentaStub([]string{"Landroid/content/pm/PackageManager;"},
		"getPackageArchiveInfo", "(Ljava/lang/String;I)Landroid/content/pm/PackageInfo;",
		[]any{cadenaObjeto("/data/app/com.android.cts.priv.ctsshim/base.apk"), int32(0)}, pm)
	if err != nil || !ok || archivo == nil {
		t.Errorf("getPackageArchiveInfo: v=%v ok=%v err=%v", archivo, ok, err)
	} else if info, es := archivo.(*objetoDalvik); !es ||
		info.campos["Landroid/content/pm/PackageInfo;.applicationInfo"] == nil {
		t.Errorf("getPackageArchiveInfo no trae ApplicationInfo: %v", archivo)
	}
	v, ok, err = m.intentaStub([]string{"Landroid/widget/ImageView;"}, "setImageDrawable",
		"(Landroid/graphics/drawable/Drawable;)V", []any{nil},
		objDe("Landroid/widget/ImageView;"))
	if err != nil || !ok || v != nil {
		t.Errorf("setImageDrawable: v=%v ok=%v err=%v", v, ok, err)
	}
	if avisos := strings.Join(m.avisos, "\n"); strings.Contains(avisos, "no está en el dex ni en los stubs") {
		t.Errorf("alguna API de apps cayó en el aviso de stub ausente: %s", avisos)
	}
}

// TestGetParentFileDevuelveElPadreSembrado comprueba el stub genérico sin rutas ni paquetes de
// una app concreta: el padre es el de la ruta sembrada en el constructor del File. Se exige que
// getParent y getAbsolutePath sigan devolviendo cadenas, como antes de este stub.
func TestGetParentFileDevuelveElPadreSembrado(t *testing.T) {
	m := maquinaDeStubs()
	casos := []struct {
		ruta     string
		esperado string
	}{
		{"/a/b", "/a"},
		{"/a", "/"},
		{"/", ""},
		{"directorio/nombre", ""},
	}
	for _, c := range casos {
		v, ok, err := m.intentaStub([]string{"Ljava/io/File;"}, "getParentFile",
			"()Ljava/io/File;", nil, objetoDeRuta(c.ruta))
		if err != nil || !ok {
			t.Fatalf("getParentFile sobre %q: v=%v ok=%v err=%v", c.ruta, v, ok, err)
		}
		if c.esperado == "" {
			if v != nil {
				t.Errorf("getParentFile sobre %q dio %v y se esperaba el nulo", c.ruta, v)
			}
			continue
		}
		papa := esperaObjetoDeStub(t, v, "Ljava/io/File;")
		if papa.campos["file.ruta"] != c.esperado {
			t.Errorf("getParentFile sobre %q dio %v y se esperaba %q", c.ruta, papa.campos, c.esperado)
		}
	}
	padre, ok, err := m.intentaStub([]string{"Ljava/io/File;"}, "getParent",
		"()Ljava/lang/String;", nil, objetoDeRuta("/a/b"))
	if err != nil || !ok {
		t.Fatalf("getParent: v=%v ok=%v err=%v", padre, ok, err)
	}
	esperaCadenaDeStub(t, padre, "/a")
	absoluto, ok, err := m.intentaStub([]string{"Ljava/io/File;"}, "getAbsolutePath",
		"()Ljava/lang/String;", nil, objetoDeRuta("/a/b"))
	if err != nil || !ok {
		t.Fatalf("getAbsolutePath: v=%v ok=%v err=%v", absoluto, ok, err)
	}
	esperaCadenaDeStub(t, absoluto, "/a/b")
}

// TestInventarioNativoInspeccionaCabecerasSinLeerCuerpo distingue un header ELF coincidente,
// mismatch, entrada malformada y ABI desconocida. La primera entrada tiene el CRC roto solo después
// de los 64 bytes ELF: el inventario debe publicar el header sin leer el cuerpo hasta EOF.
func TestInventarioNativoInspeccionaCabecerasSinLeerCuerpo(t *testing.T) {
	const (
		arm64           = "lib/arm64-v8a/libarm64.so"
		armeabiLegacy   = "lib/armeabi/liblegacy.so"
		x86             = "lib/x86/libx86.so"
		classMismatch   = "lib/arm64-v8a/libclase.so"
		endianMismatch  = "lib/arm64-v8a/libendian.so"
		machineMismatch = "lib/arm64-v8a/libmaquina.so"
		tipoMismatch    = "lib/arm64-v8a/libtipo.so"
		malformada      = "lib/x86_64/libmalformada.so"
		truncada        = "lib/x86_64/libtruncada.so"
		abiDesconocida  = "lib/mips/libdesconocida.so"
		cola            = "CUERPO-QUE-NO-SE-DEBE-LEER-EN-SU-TOTALIDAD"
	)
	cabecera := func(clase, orden byte, tipo, maquina uint16) []byte {
		tamano := 52
		if clase == 2 {
			tamano = 64
		}
		b := make([]byte, tamano)
		copy(b[:4], []byte{0x7f, 'E', 'L', 'F'})
		b[4], b[5], b[6] = clase, orden, 1
		var byteOrder binary.ByteOrder = binary.LittleEndian
		if orden == 2 {
			byteOrder = binary.BigEndian
		}
		byteOrder.PutUint16(b[16:18], tipo)
		byteOrder.PutUint16(b[18:20], maquina)
		byteOrder.PutUint32(b[20:24], 1)
		if clase == 1 {
			byteOrder.PutUint16(b[40:42], uint16(tamano))
		} else {
			byteOrder.PutUint16(b[52:54], uint16(tamano))
		}
		return b
	}
	arm64Valido := append(cabecera(2, 1, 3, 183), []byte(cola)...)
	armeabiValido := cabecera(1, 1, 3, 40)
	x86Valido := cabecera(1, 1, 3, 3)
	elfClase32 := cabecera(1, 1, 3, 183)
	elfBigEndian := cabecera(2, 2, 3, 183)
	elfMaquinaDistinta := cabecera(2, 1, 3, 62)
	elfTipoDistinto := cabecera(2, 1, 2, 183)
	elfRoto := cabecera(2, 1, 3, 62)
	elfRoto[0] = 0
	elfTruncado := []byte{0x7f, 'E', 'L', 'F', 2, 1, 1, 0}

	buf := new(bytes.Buffer)
	zw := zip.NewWriter(buf)
	entradas := []struct {
		nombre    string
		contenido []byte
	}{
		{arm64, arm64Valido},
		{armeabiLegacy, armeabiValido},
		{x86, x86Valido},
		{classMismatch, elfClase32},
		{endianMismatch, elfBigEndian},
		{machineMismatch, elfMaquinaDistinta},
		{tipoMismatch, elfTipoDistinto},
		{malformada, elfRoto},
		{truncada, elfTruncado},
		{abiDesconocida, cabecera(2, 1, 3, 183)},
		{"lib/arm64-v8a/nota.txt", []byte("texto")},
		{"lib/arm64-v8a/sub/libprofundo.so", []byte("profundo")},
		{"lib/sinabi.so", []byte("sinabi")},
	}
	for _, e := range entradas {
		w, err := zw.CreateHeader(&zip.FileHeader{Name: e.nombre, Method: zip.Store})
		if err != nil {
			t.Fatalf("crear %q: %v", e.nombre, err)
		}
		if _, err := w.Write(e.contenido); err != nil {
			t.Fatalf("escribir %q: %v", e.nombre, err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("cerrar el zip: %v", err)
	}
	// Romper el cuerpo tras el header ELF sin tocar el directorio central. Abrir el archivo y leerlo
	// hasta EOF detecta el CRC; inspeccionar solo su cabecera debe continuar funcionando.
	datos := append([]byte(nil), buf.Bytes()...)
	i := bytes.Index(datos, []byte(cola))
	if i < 0 {
		t.Fatal("no se encontró la cola del .so dentro del zip sintético")
	}
	datos[i] ^= 0xff

	zr, err := zip.NewReader(bytes.NewReader(datos), int64(len(datos)))
	if err != nil {
		t.Fatalf("el zip sintético no es un zip: %v", err)
	}
	var roto *zip.File
	for _, f := range zr.File {
		if f.Name == arm64 {
			roto = f
		}
	}
	if roto == nil {
		t.Fatal("falta la entrada ELF en el directorio central")
	}
	rc, err := roto.Open()
	if err != nil {
		t.Fatalf("abrir el .so adversarial: %v", err)
	}
	if _, err := io.ReadAll(rc); err == nil {
		t.Fatal("el cuerpo corrupto del .so se leyó sin error: la prueba no falsifica nada")
	}
	rc.Close()

	inventario := inventarioNativoDeLaAPK(zr)
	esperado := []struct {
		ruta      string
		abi       string
		tamano    uint64
		estadoELF string
	}{
		{arm64, "arm64-v8a", uint64(len(arm64Valido)), "compatible"},
		{armeabiLegacy, "armeabi", uint64(len(armeabiValido)), "compatible"},
		{x86, "x86", uint64(len(x86Valido)), "compatible"},
		{classMismatch, "arm64-v8a", uint64(len(elfClase32)), "mismatch"},
		{endianMismatch, "arm64-v8a", uint64(len(elfBigEndian)), "mismatch"},
		{machineMismatch, "arm64-v8a", uint64(len(elfMaquinaDistinta)), "mismatch"},
		{tipoMismatch, "arm64-v8a", uint64(len(elfTipoDistinto)), "mismatch"},
		{malformada, "x86_64", uint64(len(elfRoto)), "malformada"},
		{truncada, "x86_64", uint64(len(elfTruncado)), "malformada"},
		{abiDesconocida, "mips", 64, "no_inspeccionada"},
	}
	if len(inventario) != len(esperado) {
		t.Fatalf("el inventario tiene %d entradas, se esperaban %d: %+v", len(inventario), len(esperado), inventario)
	}
	for k, qui := range esperado {
		tenido := inventario[k]
		if tenido.Ruta != qui.ruta || tenido.Abi != qui.abi || tenido.Tamano != qui.tamano ||
			tenido.Inspeccion.Estado != qui.estadoELF {
			t.Errorf("entrada %d: se esperaba %s/%s/%d ELF=%s y se obtuvo %s/%s/%d ELF=%s (%+v)",
				k, qui.ruta, qui.abi, qui.tamano, qui.estadoELF, tenido.Ruta, tenido.Abi,
				tenido.Tamano, tenido.Inspeccion.Estado, tenido.Inspeccion)
		}
	}
	if inventario[0].Inspeccion.Formato != "ELF64" || inventario[0].Inspeccion.Orden != "little" ||
		inventario[0].Inspeccion.Maquina != 183 || inventario[0].Inspeccion.Tipo != 3 {
		t.Errorf("la cabecera ELF64 arm64 se publicó incorrectamente: %+v", inventario[0].Inspeccion)
	}
	if inventario[1].Inspeccion.Formato != "ELF32" || inventario[1].Inspeccion.Maquina != 40 ||
		inventario[2].Inspeccion.Formato != "ELF32" || inventario[2].Inspeccion.Maquina != 3 ||
		inventario[3].Inspeccion.Formato != "ELF32" || inventario[3].Inspeccion.Maquina != 183 ||
		!strings.Contains(inventario[3].Inspeccion.Motivo, "espera ELF64 little e_machine=183") ||
		inventario[4].Inspeccion.Orden != "big" ||
		inventario[5].Inspeccion.Maquina != 62 || inventario[6].Inspeccion.Tipo != 2 {
		t.Errorf("un mismatch no publica la clase, endian, máquina y tipo medidos: %+v", inventario[3:7])
	}
	publicado, err := json.Marshal(modeloVista{Nativos: inventario})
	if err != nil || !strings.Contains(string(publicado), `"elf":{"estado":"compatible"`) ||
		!strings.Contains(string(publicado), `"maquina":183`) {
		t.Errorf("el modelo no publica los datos acotados de ELF: %s (err=%v)", publicado, err)
	}

	// Sin entradas lib/ el campo no se publica: el modelo no añade un array vacío al JSON.
	soloManifiesto := new(bytes.Buffer)
	zm := zip.NewWriter(soloManifiesto)
	if _, err := zm.Create("AndroidManifest.xml"); err != nil {
		t.Fatalf("crear el manifiesto del zip sin lib/: %v", err)
	}
	if err := zm.Close(); err != nil {
		t.Fatalf("cerrar el zip sin lib/: %v", err)
	}
	zrSinLib, err := zip.NewReader(bytes.NewReader(soloManifiesto.Bytes()), int64(soloManifiesto.Len()))
	if err != nil {
		t.Fatalf("el zip sin lib/ no es un zip: %v", err)
	}
	modelo := modeloVista{Nativos: inventarioNativoDeLaAPK(zrSinLib)}
	if modelo.Nativos != nil {
		t.Errorf("sin lib/ el modelo trae %+v y debería traer nil", modelo.Nativos)
	}
	jsonSinNativos, err := json.Marshal(modelo)
	if err != nil {
		t.Fatalf("marshalar el modelo sin lib/: %v", err)
	}
	if strings.Contains(string(jsonSinNativos), "nativos") {
		t.Errorf("sin lib/ el JSON publica el campo nativos: %s", jsonSinNativos)
	}
}

// TestInspeccionMetadatosELFContraBibliotecaReal compara el parser con una .so C pequeña ya
// compilada y revisada con readelf/nm. Es optativa para no exigir un compilador ni guardar un ELF
// del host en el repositorio; el comando reproducible y el hash están en la evidencia §493.
func TestInspeccionMetadatosELFContraBibliotecaReal(t *testing.T) {
	ruta := os.Getenv("APKC_ELF_FIXTURE")
	if ruta == "" {
		t.Skip("define APKC_ELF_FIXTURE con la biblioteca compilada para comparar readelf/nm")
	}
	contenido, err := os.ReadFile(ruta)
	if err != nil {
		t.Fatal(err)
	}
	const shaEsperado = "a40522ea447a6675d6f3b49d786e83a393bc53f02b71a7ec2bbb35705f0cc3fc"
	if got := fmt.Sprintf("%x", sha256.Sum256(contenido)); got != shaEsperado {
		t.Fatalf("la fixture cambió: SHA-256=%s; se esperaba %s", got, shaEsperado)
	}
	var comprimido bytes.Buffer
	zw := zip.NewWriter(&comprimido)
	w, err := zw.Create("lib/x86_64/libfixture.so")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write(contenido); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	zr, err := zip.NewReader(bytes.NewReader(comprimido.Bytes()), int64(comprimido.Len()))
	if err != nil {
		t.Fatal(err)
	}
	got := inventarioNativoDeLaAPK(zr)[0].Inspeccion
	if got.Estado != "compatible" || got.Analisis != "completo" ||
		len(got.Dependencias) != 1 || got.Dependencias[0] != "libc.so.6" || !got.JNIOnLoad ||
		len(got.SimbolosJava) != 1 || got.SimbolosJava[0] != "Java_org_example_Native_ping" {
		t.Fatalf("el parser difiere de readelf/nm: %+v", got)
	}
}

func TestInspeccionELFRespetaPresupuestoPorAPK(t *testing.T) {
	const cantidad = 5
	const tamano = 900 << 10
	contenido := make([]byte, tamano)
	copy(contenido[:4], []byte{0x7f, 'E', 'L', 'F'})
	contenido[4], contenido[5], contenido[6] = 2, 1, 1
	binary.LittleEndian.PutUint16(contenido[16:18], 3)
	binary.LittleEndian.PutUint16(contenido[18:20], 183)
	binary.LittleEndian.PutUint32(contenido[20:24], 1)
	binary.LittleEndian.PutUint16(contenido[52:54], 64)
	var b bytes.Buffer
	zw := zip.NewWriter(&b)
	for i := 0; i < cantidad; i++ {
		w, err := zw.Create(fmt.Sprintf("lib/arm64-v8a/lib%d.so", i))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write(contenido); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	zr, err := zip.NewReader(bytes.NewReader(b.Bytes()), int64(b.Len()))
	if err != nil {
		t.Fatal(err)
	}
	got := inventarioNativoDeLaAPK(zr)
	if len(got) != cantidad || got[0].Inspeccion.Estado != "compatible" ||
		got[cantidad-1].Inspeccion.Estado != "compatible" ||
		got[cantidad-1].Inspeccion.Analisis != "omitido_presupuesto" {
		t.Fatalf("el límite acumulado por APK no se aplicó tras %d bibliotecas: %+v", cantidad, got)
	}
}

func BenchmarkInspeccionMetadatosELFContraBibliotecaReal(b *testing.B) {
	ruta := os.Getenv("APKC_ELF_FIXTURE")
	if ruta == "" {
		b.Skip("define APKC_ELF_FIXTURE con la biblioteca compilada")
	}
	contenido, err := os.ReadFile(ruta)
	if err != nil {
		b.Fatal(err)
	}
	var comprimido bytes.Buffer
	zw := zip.NewWriter(&comprimido)
	w, err := zw.Create("lib/x86_64/libfixture.so")
	if err != nil {
		b.Fatal(err)
	}
	if _, err := w.Write(contenido); err != nil {
		b.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		b.Fatal(err)
	}
	zr, err := zip.NewReader(bytes.NewReader(comprimido.Bytes()), int64(comprimido.Len()))
	if err != nil {
		b.Fatal(err)
	}
	base := inspeccionaCabeceraELF(zr.File[0], "x86_64")
	b.SetBytes(int64(len(contenido)))
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		analisis, _ := inspeccionaDetallesELF(zr.File[0], limiteELFPorAPK, base)
		if analisis.Analisis != "completo" {
			b.Fatalf("falló el análisis de la biblioteca real: %+v", analisis)
		}
	}
}

// TestAvisoNativosNoEjecutados comprueba que el inventario de .so publica la frontera de ejecución
// de esta corrida sin tocar ningún otro campo de la ejecución.
func TestAvisoNativosNoEjecutados(t *testing.T) {
	const esperado = "nativos-no-ejecutados: el apk declara 4 librerías nativas (.so) en lib/<abi>/; " +
		"el emulador publica nombre, ABI, tamaño ZIP, cabecera ELF de hasta 64 bytes y análisis dinámico " +
		"acotado para bibliotecas pequeñas, pero no ejecutó código nativo en esta corrida"
	cuatro := []libreriaNativaVista{
		{Ruta: "lib/arm64-v8a/libgodot.so", Abi: "arm64-v8a", Tamano: 1024},
		{Ruta: "lib/armeabi-v7a/libgodot.so", Abi: "armeabi-v7a", Tamano: 512},
		{Ruta: "lib/x86/libgodot.so", Abi: "x86", Tamano: 256},
		{Ruta: "lib/x86_64/libgodot.so", Abi: "x86_64", Tamano: 128},
	}
	// sin librerías la lista vuelve intacta: no se inventa ningún aviso
	sin := []string{"aviso-previo"}
	if got := avisoNativosDevuelve(sin, nil); len(got) != 1 || got[0] != "aviso-previo" {
		t.Errorf("sin nativos se devolvió %v, se esperaba solo el aviso previo", got)
	}
	avisos := avisoNativosDevuelve(nil, cuatro)
	if len(avisos) != 1 || !strings.Contains(avisos[0], ".so") {
		t.Fatalf("con cuatro nativos se devolvieron %v, se esperaba una sola cadena con .so", avisos)
	}
	if avisos[0] != esperado {
		t.Errorf("el aviso es %q, se esperaba %q", avisos[0], esperado)
	}
	if strings.Contains(strings.ToLower(avisos[0]), "cargado") ||
		strings.Contains(strings.ToLower(avisos[0]), "éxito") {
		t.Errorf("el aviso afirma carga o éxito: %q", avisos[0])
	}
	// idempotente: una segunda pasada no duplica la cadena
	if got := avisoNativosDevuelve(avisos, cuatro); len(got) != 1 || got[0] != esperado {
		t.Errorf("la segunda pasada devolvió %v", got)
	}
	parcial := avisoNativosDevuelve(nil, cuatro, []intentoCargaNativa{{
		Biblioteca: "libgodot.so", Estado: "cargada",
	}})
	if len(parcial) != 1 || !strings.Contains(parcial[0], "nativos-ejecucion-parcial:") ||
		!strings.Contains(parcial[0], "guest Go ARM64 cargó 1 biblioteca(s)") {
		t.Errorf("la ejecución parcial no se declaró con precisión: %v", parcial)
	}
	// el singular se conjuga y los demás campos del modelo quedan como estaban
	uno := avisoNativosDevuelve(nil, cuatro[:1])
	if len(uno) != 1 || !strings.Contains(uno[0], "1 librería nativa (.so)") {
		t.Errorf("el singular devolvió %v", uno)
	}
	ej := &resultadoEjecucion{Error: "un error medido", Avisos: []string{"previo"}}
	modelo := &modeloVista{Aproximado: true, Nativos: cuatro, Ejecucion: ej,
		Raiz: &nodoVista{Tipo: "FrameLayout"}, Nodos: 7}
	publicaAvisoNativos(modelo)
	if modelo.Ejecucion != ej || ej.Error != "un error medido" || !modelo.Aproximado ||
		modelo.Nodos != 7 || modelo.Raiz == nil || modelo.Raiz.Tipo != "FrameLayout" {
		t.Errorf("publicaAvisoNativos tocó otros campos: %+v / %+v", modelo, ej)
	}
	if len(ej.Avisos) != 2 || ej.Avisos[0] != "previo" || ej.Avisos[1] != esperado {
		t.Errorf("los avisos son %v, se esperaba el previo y uno nuevo", ej.Avisos)
	}
}

func TestAvisoTipadoConservaTextoYPublicaOrigen(t *testing.T) {
	m := maquinaDeStubs()
	m.actividad = objDe("Lcom/hola/contador/MainActivity;")
	m.metodoActual = "com.hola.contador.MainActivity.onCreate()V"
	const mensaje = "android.widget.Toast.show()V no está en el dex ni en los stubs: se devuelve el cero de V"
	m.avisaConCategoria("api-no-soportada", "stub-no-encontrado", "android.widget.Toast.show()V", "%s", mensaje)
	m.avisaConCategoria("api-no-soportada", "stub-no-encontrado", "android.widget.Toast.show()V", "%s", mensaje)
	m.metodoActual = "com.hola.contador.MainActivity.onClick(Landroid/view/View;)V"
	m.avisaConCategoria("api-no-soportada", "stub-no-encontrado", "android.widget.Toast.show()V", "%s", mensaje)
	if len(m.avisos) != 1 || m.avisos[0] != mensaje {
		t.Fatalf("el aviso legible cambió o se duplicó: %v", m.avisos)
	}
	if len(m.diagnosticos) != 2 {
		t.Fatalf("se conservaron %d contextos para dos callers: %+v", len(m.diagnosticos), m.diagnosticos)
	}
	d := m.diagnosticos[0]
	if d.Categoria != "api-no-soportada" || d.Codigo != "stub-no-encontrado" ||
		d.Origen != "android.widget.Toast.show()V" || d.Actividad != "com.hola.contador.MainActivity" ||
		d.Metodo != "com.hola.contador.MainActivity.onCreate()V" || d.Mensaje != mensaje {
		t.Errorf("el diagnóstico perdió su contexto: %+v", d)
	}
	publicado, err := json.Marshal(resultadoEjecucion{Avisos: m.avisos, Diagnosticos: m.diagnosticos})
	if err != nil {
		t.Fatalf("marshalar el resultado tipado: %v", err)
	}
	for _, campo := range []string{`"avisos":[`, `"diagnosticos":[`, `"origen":"android.widget.Toast.show()V"`,
		`"actividad":"com.hola.contador.MainActivity"`, `"metodo":"com.hola.contador.MainActivity.onCreate()V"`,
		`"metodo":"com.hola.contador.MainActivity.onClick(Landroid/view/View;)V"`} {
		if !strings.Contains(string(publicado), campo) {
			t.Errorf("el JSON no contiene %s: %s", campo, publicado)
		}
	}
}

func TestAvisoComposeRetiraDiagnosticoDeLaPlazaQueReemplaza(t *testing.T) {
	m := maquinaDeStubs()
	for i := 0; i < avisosMaximos-1; i++ {
		m.avisa("aviso heredado %d", i)
	}
	m.avisaConCategoria("api-no-soportada", "stub-no-encontrado", "android.widget.Toast.show()V",
		"API sin stub: android.widget.Toast.show()V")
	if len(m.diagnosticos) != 1 || len(m.avisos) != avisosMaximos {
		t.Fatalf("precondición inesperada: avisos=%d diagnósticos=%+v", len(m.avisos), m.diagnosticos)
	}
	m.avisaCompose("compose: Text(texto) (aproximación)")
	if len(m.diagnosticos) != 0 || m.avisos[len(m.avisos)-1] != "compose: Text(texto) (aproximación)" {
		t.Errorf("el diagnóstico apunta a una plaza ya reemplazada: avisos=%v diagnósticos=%+v",
			m.avisos, m.diagnosticos)
	}
}

func TestUnsafeHiddenApiMetadataUsesOnlyVirtualGoRecords(t *testing.T) {
	m := maquinaDeStubs()
	claseUnsafe := &objetoDalvik{clase: "Ljava/lang/Class;", campos: map[string]any{
		"Ljava/lang/Class;.$tipo": "Lsun/misc/Unsafe;",
	}}
	metodoValor, ok, err := m.intentaStub([]string{"Ljava/lang/Class;"}, "getDeclaredMethod",
		"(Ljava/lang/String;[Ljava/lang/Class;)Ljava/lang/reflect/Method;",
		[]any{cadenaObjeto("getUnsafe"), &arregloDalvik{tipo: "[Ljava/lang/Class;", datos: []any{}}}, claseUnsafe)
	if err != nil || !ok {
		t.Fatalf("Unsafe.getUnsafe reflection: ok=%v err=%v", ok, err)
	}
	metodo := esperaObjetoDeStub(t, metodoValor, "Ljava/lang/reflect/Method;")
	if _, ok, err = m.intentaStub([]string{"Ljava/lang/reflect/Method;"}, "setAccessible", "(Z)V",
		[]any{int32(1)}, metodo); err != nil || !ok {
		t.Fatalf("Method.setAccessible: ok=%v err=%v", ok, err)
	}
	unsafeValor, ok, err := m.intentaStub([]string{"Ljava/lang/reflect/Method;"}, "invoke",
		"(Ljava/lang/Object;[Ljava/lang/Object;)Ljava/lang/Object;",
		[]any{nil, &arregloDalvik{tipo: "[Ljava/lang/Object;", datos: []any{}}}, metodo)
	if err != nil || !ok {
		t.Fatalf("Method.invoke(Unsafe.getUnsafe): ok=%v err=%v", ok, err)
	}
	unsafe := esperaObjetoDeStub(t, unsafeValor, "Lsun/misc/Unsafe;")

	campo := func(owner, name string) *objetoDalvik {
		t.Helper()
		class := &objetoDalvik{clase: "Ljava/lang/Class;", campos: map[string]any{
			"Ljava/lang/Class;.$tipo": owner,
		}}
		valor, handled, e := m.intentaStub([]string{"Ljava/lang/Class;"}, "getDeclaredField",
			"(Ljava/lang/String;)Ljava/lang/reflect/Field;", []any{cadenaObjeto(name)}, class)
		if e != nil || !handled {
			t.Fatalf("%s.getDeclaredField(%s): ok=%v err=%v", owner, name, handled, e)
		}
		return esperaObjetoDeStub(t, valor, "Ljava/lang/reflect/Field;")
	}
	offset := func(field *objetoDalvik) int64 {
		t.Helper()
		valor, handled, e := m.intentaStub([]string{"Lsun/misc/Unsafe;"}, "objectFieldOffset",
			"(Ljava/lang/reflect/Field;)J", []any{field}, unsafe)
		if e != nil || !handled {
			t.Fatalf("Unsafe.objectFieldOffset: ok=%v err=%v", handled, e)
		}
		got, ok := valor.(int64)
		if !ok {
			t.Fatalf("objectFieldOffset returned %T (%v), want symbolic int64", valor, valor)
		}
		return got
	}
	artHandleOffset := offset(campo("Ljava/lang/invoke/MethodHandle;", "artFieldOrMethod"))
	if artHandleOffset != unsafeCampoArtFieldOrMethod {
		t.Fatalf("MethodHandle slot token = %#x, want %#x", artHandleOffset, unsafeCampoArtFieldOrMethod)
	}
	if _, handled, e := m.intentaStub([]string{"Ljava/lang/Class;"}, "getDeclaredField",
		"(Ljava/lang/String;)Ljava/lang/reflect/Field;", []any{cadenaObjeto("fields")},
		&objetoDalvik{clase: "Ljava/lang/Class;", campos: map[string]any{
			"Ljava/lang/Class;.$tipo": "Ljava/lang/Class;",
		}}); !handled || e == nil || !strings.Contains(e.Error(), "NoSuchFieldException") {
		t.Fatalf("Class.fields must be absent in this Android runtime model: handled=%v err=%v", handled, e)
	}

	lookupValor, handled, e := m.intentaStub([]string{"Ljava/lang/invoke/MethodHandles;"}, "lookup",
		"()Ljava/lang/invoke/MethodHandles$Lookup;", nil, nil)
	if e != nil || !handled {
		t.Fatalf("MethodHandles.lookup: ok=%v err=%v", handled, e)
	}
	lookup := esperaObjetoDeStub(t, lookupValor, "Ljava/lang/invoke/MethodHandles$Lookup;")
	methodHandle := func(name string) *objetoDalvik {
		t.Helper()
		method := &objetoDalvik{clase: "Ljava/lang/reflect/Method;", campos: map[string]any{
			"reflection.method.owner": claseHiddenApiNeverCall,
			"reflection.method.name":  name,
		}}
		value, yes, callErr := m.intentaStub([]string{"Ljava/lang/invoke/MethodHandles$Lookup;"}, "unreflect",
			"(Ljava/lang/reflect/Method;)Ljava/lang/invoke/MethodHandle;", []any{method}, lookup)
		if callErr != nil || !yes {
			t.Fatalf("Lookup.unreflect(%s): ok=%v err=%v", name, yes, callErr)
		}
		return esperaObjetoDeStub(t, value, "Ljava/lang/invoke/MethodHandle;")
	}
	fieldHandle := func(name string) *objetoDalvik {
		t.Helper()
		field := &objetoDalvik{clase: "Ljava/lang/reflect/Field;", campos: map[string]any{
			"reflection.field.owner": claseHiddenApiNeverCall,
			"reflection.field.name":  name,
		}}
		value, yes, callErr := m.intentaStub([]string{"Ljava/lang/invoke/MethodHandles$Lookup;"}, "unreflectGetter",
			"(Ljava/lang/reflect/Field;)Ljava/lang/invoke/MethodHandle;", []any{field}, lookup)
		if callErr != nil || !yes {
			t.Fatalf("Lookup.unreflectGetter(%s): ok=%v err=%v", name, yes, callErr)
		}
		return esperaObjetoDeStub(t, value, "Ljava/lang/invoke/MethodHandle;")
	}
	getLong := func(target any, token int64) int64 {
		t.Helper()
		value, yes, callErr := m.intentaStub([]string{"Lsun/misc/Unsafe;"}, "getLong",
			"(Ljava/lang/Object;J)J", []any{target, token}, unsafe)
		if callErr != nil || !yes {
			t.Fatalf("Unsafe.getLong(%#x): ok=%v err=%v", token, yes, callErr)
		}
		got, ok := value.(int64)
		if !ok {
			t.Fatalf("getLong returned %T (%v), want symbolic int64", value, value)
		}
		return got
	}
	metodoA, metodoB := getLong(methodHandle("a"), artHandleOffset), getLong(methodHandle("b"), artHandleOffset)
	metodosBase := getLong(&objetoDalvik{clase: "Ljava/lang/Class;", campos: map[string]any{
		"Ljava/lang/Class;.$tipo": claseHiddenApiNeverCall,
	}}, offset(campo("Ljava/lang/Class;", "methods")))
	if size, bias := metodoB-metodoA, metodoA-metodosBase-(metodoB-metodoA); size != 16 || bias != 0x20 {
		t.Fatalf("virtual method table arithmetic = size %#x, bias %#x; want 0x10, 0x20", size, bias)
	}
	campoI, campoJ := getLong(fieldHandle("i"), artHandleOffset), getLong(fieldHandle("j"), artHandleOffset)
	camposBase := getLong(&objetoDalvik{clase: "Ljava/lang/Class;", campos: map[string]any{
		"Ljava/lang/Class;.$tipo": claseHiddenApiNeverCall,
	}}, offset(campo("Ljava/lang/Class;", "iFields")))
	if size, bias := campoJ-campoI, campoI-camposBase; size != 16 || bias != 0x30 {
		t.Fatalf("virtual field table arithmetic = size %#x, bias %#x; want 0x10, 0x30", size, bias)
	}
	vmRuntimeMethods, handled, err := m.intentaStub([]string{"Lsun/misc/Unsafe;"}, "getLong",
		"(Ljava/lang/Object;J)J", []any{&objetoDalvik{clase: "Ljava/lang/Class;", campos: map[string]any{
			"Ljava/lang/Class;.$tipo": "Ldalvik/system/VMRuntime;",
		}}, unsafeCampoClassMethods}, unsafe)
	if err != nil || !handled || vmRuntimeMethods != int64(0) {
		t.Fatalf("guest VMRuntime method table = %v, handled=%v err=%v; want empty virtual table", vmRuntimeMethods, handled, err)
	}
	_, handled, err = m.intentaStub([]string{"Lsun/misc/Unsafe;"}, "getLong", "(Ljava/lang/Object;J)J",
		[]any{&objetoDalvik{clase: "Ljava/lang/Object;", campos: map[string]any{}}, artHandleOffset}, unsafe)
	if !handled || err == nil || !strings.Contains(err.Error(), "outside the virtual ART metadata model") {
		t.Fatalf("Unsafe must reject objects outside the virtual metadata store: handled=%v err=%v", handled, err)
	}
}

func TestObjectOutputStreamSerializationIsReportedWithoutFakeBytes(t *testing.T) {
	m := maquinaDeStubs()
	_, ok, err := m.intentaStub([]string{"Ljava/io/ObjectOutputStream;"}, "writeObject",
		"(Ljava/lang/Object;)V", []any{&objetoDalvik{clase: "Ljava/io/Serializable;", campos: map[string]any{}}},
		&objetoDalvik{clase: "Ljava/io/ObjectOutputStream;", campos: map[string]any{}})
	ex := excepcionDe(err)
	if !ok || ex == nil || ex.tipo != "Ljava/io/IOException;" ||
		!strings.Contains(ex.Error(), "Java Object Serialization is outside") {
		t.Fatalf("writeObject should fail as a catchable, explicit IOException: ok=%v err=%v", ok, err)
	}
	found := false
	for _, aviso := range m.avisos {
		if strings.Contains(aviso, "sin fabricar bytes") {
			found = true
		}
	}
	if !found {
		t.Fatalf("unsupported serialization should publish its limitation: %v", m.avisos)
	}
}

func TestCanExecutePrivadoModelaRecorridoDeDirectoriosSinInventarModoDeArchivo(t *testing.T) {
	m := nuevaMaquina(&programaDalvik{clases: map[string]*claseDalvik{}}, nil)
	m.apkPackage = "com.termux"
	for _, caso := range []struct {
		ruta string
		want int32
	}{{"/data/data/com.termux/files", 1}, {"/data/data/com.termux/files/usr/bin/bash", 0}} {
		valor, ok, err := m.intentaStub([]string{"Ljava/io/File;"}, "canExecute", "()Z", nil,
			objetoDeRuta(caso.ruta))
		if err != nil || !ok || valor != caso.want {
			t.Errorf("File.canExecute(%s) = %v, ok=%v err=%v; want %d",
				caso.ruta, valor, ok, err, caso.want)
		}
	}
}

func TestFileEscribeEnDatosPrivadosSinPermisoDeAlmacenamientoExterno(t *testing.T) {
	m := maquinaDeStubs()
	m.apkPackage = "com.termux"
	const privado = "/data/data/com.termux/files/usr/etc/profile.d"
	valor, ok, err := m.intentaStub([]string{"Ljava/io/File;"}, "mkdirs", "()Z", nil,
		objetoDeRuta(privado))
	if err != nil || !ok || valor != int32(1) {
		t.Fatalf("mkdirs(%s) = %v, atendido=%v err=%v; debe escribir en su sandbox privado", privado, valor, ok, err)
	}
	for _, ruta := range []string{"/data/data/com.termux/files/usr", "/data/data/com.termux/files/usr/etc", privado} {
		valor, ok, err = m.intentaStub([]string{"Ljava/io/File;"}, "isDirectory", "()Z", nil,
			objetoDeRuta(ruta))
		if err != nil || !ok || valor != int32(1) {
			t.Errorf("isDirectory(%s) = %v, atendido=%v err=%v", ruta, valor, ok, err)
		}
	}
	valor, ok, err = m.intentaStub([]string{"Ljava/io/File;"}, "createNewFile", "()Z", nil,
		objetoDeRuta(privado+"/termux.properties"))
	if err != nil || !ok || valor != int32(1) {
		t.Fatalf("createNewFile en sandbox privado = %v, atendido=%v err=%v", valor, ok, err)
	}
	valor, ok, err = m.intentaStub([]string{"Ljava/io/File;"}, "isFile", "()Z", nil,
		objetoDeRuta(privado+"/termux.properties"))
	if err != nil || !ok || valor != int32(1) {
		t.Errorf("el archivo privado nuevo no aparece como fichero: valor=%v atendido=%v err=%v", valor, ok, err)
	}
	valor, ok, err = m.intentaStub([]string{"Ljava/io/File;"}, "mkdirs", "()Z", nil,
		objetoDeRuta("/sdcard/Android/data/com.termux/files/usr"))
	if err != nil || !ok || valor != int32(0) {
		t.Errorf("mkdirs en almacenamiento externo sin permiso = %v, atendido=%v err=%v", valor, ok, err)
	}
	if m.esRutaPrivadaPropia("/data/data/com.termux/../../other/files") {
		t.Error("la normalización de rutas dejó escapar el sandbox privado de la app")
	}
}

func TestFileRenameToMueveSubarbolPrivadoConMetadatos(t *testing.T) {
	m := maquinaDeStubs()
	m.apkPackage = "com.termux"
	rom := m.romActiva()
	const staging = "/data/data/com.termux/files/usr-staging"
	const destino = "/data/data/com.termux/files/usr"
	if !m.aseguraDirectoriosPadrePrivados(staging + "/bin/bash") {
		t.Fatal("no se pudieron sembrar los directorios privados del fixture")
	}
	rom.pone(staging, true, "")
	rom.pone(staging+"/bin", true, "")
	rom.poneBinario(staging+"/bin/bash", []byte{0x7f, 'E', 'L', 'F'})
	rom.arbol[staging+"/bin/bash"].modo = 0755
	rom.pone(staging+"/SYMLINKS.txt", false, "bin/sh -> bash\n")
	rom.arbol[staging+"/SYMLINKS.txt"].modo = 0640
	valor, ok, err := m.intentaStub([]string{"Ljava/io/File;"}, "renameTo", "(Ljava/io/File;)Z",
		[]any{objetoDeRuta(destino)}, objetoDeRuta(staging))
	if err != nil || !ok || valor != int32(1) {
		t.Fatalf("renameTo del árbol privado = %v, atendido=%v err=%v", valor, ok, err)
	}
	if rom.arbol[staging] != nil || rom.arbol[staging+"/bin/bash"] != nil {
		t.Fatal("renameTo conservó nodos bajo la ruta de origen")
	}
	bash := rom.arbol[destino+"/bin/bash"]
	if bash == nil || !bash.binario || bash.modo != 0755 || len(bash.bytes) != 4 || bash.bytes[0] != 0x7f {
		t.Fatalf("renameTo no conservó el binario/modo: %+v", bash)
	}
	if symlinks := rom.arbol[destino+"/SYMLINKS.txt"]; symlinks == nil || symlinks.contenido != "bin/sh -> bash\n" || symlinks.modo != 0640 {
		t.Fatalf("renameTo perdió contenido/modo de archivo: %+v", symlinks)
	}
	if dir := rom.arbol[destino+"/bin"]; dir == nil || dir.padre != destino || len(dir.hijos) != 1 || dir.hijos[0] != destino+"/bin/bash" {
		t.Fatalf("renameTo dejó referencias inconsistentes en el subárbol: %+v", dir)
	}
	valor, ok, err = m.intentaStub([]string{"Ljava/io/File;"}, "renameTo", "(Ljava/io/File;)Z",
		[]any{objetoDeRuta("/data/data/otro.paquete/usr")}, objetoDeRuta(destino))
	if err != nil || !ok || valor != int32(0) {
		t.Errorf("renameTo salió del sandbox privado = %v, atendido=%v err=%v", valor, ok, err)
	}
}

func TestAndroidPairCreateConservaSusDosValores(t *testing.T) {
	m := maquinaDeStubs()
	primero, segundo := cadenaObjeto("target"), cadenaObjeto("link")
	valor, ok, err := m.intentaStub([]string{"Landroid/util/Pair;"}, "create",
		"(Ljava/lang/Object;Ljava/lang/Object;)Landroid/util/Pair;", []any{primero, segundo}, nil)
	if err != nil || !ok {
		t.Fatalf("Pair.create: atendido=%v err=%v", ok, err)
	}
	par := esperaObjetoDeStub(t, valor, "Landroid/util/Pair;")
	if par.campos["Landroid/util/Pair;.first"] != primero || par.campos["Landroid/util/Pair;.second"] != segundo {
		t.Fatalf("Pair.create perdió valores: first=%v second=%v", par.campos["Landroid/util/Pair;.first"], par.campos["Landroid/util/Pair;.second"])
	}
}

func TestNormalizaNullTipadoDelFrameworkAReferenciaDalvikNula(t *testing.T) {
	var objeto *objetoDalvik
	var arreglo *arregloDalvik
	if normalizaNuloDalvik(objeto) != nil || normalizaNuloDalvik(arreglo) != nil {
		t.Fatal("un puntero Dalvik nulo no se normalizó al null de Java")
	}
	valor := &objetoDalvik{clase: "Ljava/lang/Object;", campos: map[string]any{}}
	if normalizaNuloDalvik(valor) != valor {
		t.Fatal("un objeto Dalvik válido cambió al normalizarse")
	}
}

func TestAndroidUserManagerUsesSinglePrimaryGuest(t *testing.T) {
	m := nuevaMaquina(&programaDalvik{clases: map[string]*claseDalvik{}}, nil)
	context := &objetoDalvik{clase: "Landroid/content/Context;", campos: map[string]any{}}
	managerValue, ok, err := m.intentaStub([]string{"Landroid/content/Context;"}, "getSystemService",
		"(Ljava/lang/String;)Ljava/lang/Object;", []any{cadenaObjeto("user")}, context)
	if err != nil || !ok {
		t.Fatalf("Context.getSystemService(user): ok=%v err=%v", ok, err)
	}
	manager := esperaObjetoDeStub(t, managerValue, "Landroid/os/UserManager;")
	handleValue, ok, err := m.intentaStub([]string{"Landroid/os/Process;"}, "myUserHandle",
		"()Landroid/os/UserHandle;", nil, nil)
	if err != nil || !ok {
		t.Fatalf("Process.myUserHandle: ok=%v err=%v", ok, err)
	}
	handle := esperaObjetoDeStub(t, handleValue, "Landroid/os/UserHandle;")
	serial, ok, err := m.intentaStub([]string{"Landroid/os/UserManager;"}, "getSerialNumberForUser",
		"(Landroid/os/UserHandle;)J", []any{handle}, manager)
	if err != nil || !ok || serial != int64(0) {
		t.Fatalf("UserManager.getSerialNumberForUser(primary) = %v, ok=%v err=%v; want 0", serial, ok, err)
	}
}

func TestThreadStartEncolaRunDelDexEnElRelojVirtual(t *testing.T) {
	const worker = "Lcom/example/Worker;"
	dex := &dexFile{fields: []dexField{{owner: worker, name: "ran", typeOf: "I"}}}
	metodo := &metodoDalvik{nombre: "run", proto: "()V", retorno: "V", acceso: 0x0001,
		item: &codeItem{registersSize: 1, insSize: 1, insnsSize: 4,
			insns: []uint16{0x7012, 0x0067, 0, 0x000e}}, dex: dex}
	clase := &claseDalvik{nombre: worker, super: "Ljava/lang/Thread;",
		metodos:   map[string]*metodoDalvik{"run()V": metodo},
		estaticos: map[string]any{worker + ".ran": int32(0)}}
	m := nuevaMaquina(&programaDalvik{dex: dex, clases: map[string]*claseDalvik{worker: clase}}, nil)
	thread := &objetoDalvik{clase: worker, campos: map[string]any{}}
	_, atendido, err := m.intentaStub([]string{"Ljava/lang/Thread;"}, "start", "()V", nil, thread)
	if err != nil || !atendido {
		t.Fatalf("Thread.start(): atendido=%v err=%v", atendido, err)
	}
	if len(m.cola) != 1 || clase.estaticos[worker+".ran"] != int32(0) {
		t.Fatalf("Thread.start debe encolar sin ejecutar run inline: queue=%d ran=%v",
			len(m.cola), clase.estaticos[worker+".ran"])
	}
	if !m.vence(m.ahora()) || clase.estaticos[worker+".ran"] != int32(7) {
		t.Fatalf("run()V no escribió su estado al drenar el reloj: queue=%d ran=%v",
			len(m.cola), clase.estaticos[worker+".ran"])
	}
	_, atendido, err = m.intentaStub([]string{"Ljava/lang/Thread;"}, "start", "()V", nil, thread)
	fallo := excepcionDe(err)
	if !atendido || fallo == nil || fallo.tipo != "Ljava/lang/IllegalThreadStateException;" {
		t.Fatalf("segundo Thread.start = atendido:%v error:%v; se esperaba IllegalThreadStateException", atendido, err)
	}
}

func TestIntentExtrasTiposValoresYCopia(t *testing.T) {
	m := maquinaDeStubs()
	i := objDe("Landroid/content/Intent;")
	stub := func(n, p string, v ...any) any {
		t.Helper()
		x, ok, err := m.intentaStub([]string{"Landroid/content/Intent;"}, n, p, v, i)
		if !ok || err != nil {
			t.Fatalf("%s %s: %v %v %v", n, p, x, ok, err)
		}
		return x
	}
	key := cadenaObjeto("dato")
	const put = "(Ljava/lang/String;"
	const ret = ")Landroid/content/Intent;"
	if x := stub("getExtras", "()Landroid/os/Bundle;"); x != nil {
		t.Fatal("extras vacíos", x)
	}
	if x := stub("putExtra", put+"Ljava/lang/String;"+ret, key, cadenaObjeto("ñ")); x != i {
		t.Fatal("identidad fluent")
	}
	esperaCadenaDeStub(t, stub("getStringExtra", put+")Ljava/lang/String;", key), "ñ")
	if x := stub("getIntExtra", put+"I)I", key, int32(42)); x != int32(42) {
		t.Fatal("tipo incorrecto no usa default", x)
	}
	stub("putExtra", put+"I"+ret, key, int32(-7))
	if x := stub("getIntExtra", put+"I)I", key, int32(42)); x != int32(-7) {
		t.Fatal(x)
	}
	if x := stub("getLongExtra", put+"J)J", key, int64(9)); x != int64(9) {
		t.Fatal(x)
	}
	stub("putExtra", put+"J"+ret, key, int64(1<<40))
	if x := stub("getLongExtra", put+"J)J", key, int64(0)); x != int64(1<<40) {
		t.Fatal(x)
	}
	stub("putExtra", put+"Z"+ret, key, int32(0))
	if x := stub("getBooleanExtra", put+"Z)Z", key, int32(1)); x != int32(0) {
		t.Fatal(x)
	}
	stub("putExtra", put+"Ljava/lang/String;"+ret, key, nil)
	if x := stub("hasExtra", put+")Z", key); x != int32(1) {
		t.Fatal(x)
	}
	if x := stub("getStringExtra", put+")Ljava/lang/String;", key); x != nil {
		t.Fatal(x)
	}
	copia := stub("getExtras", "()Landroid/os/Bundle;").(*objetoDalvik)
	copia.bundle["dato"] = "copia"
	if x := stub("getStringExtra", put+")Ljava/lang/String;", key); x != nil {
		t.Fatal("alias", x)
	}
	if x := stub("putExtras", "(Landroid/os/Bundle;)Landroid/content/Intent;", copia); x != i {
		t.Fatal(x)
	}
	esperaCadenaDeStub(t, stub("getStringExtra", put+")Ljava/lang/String;", key), "copia")
	stub("removeExtra", put+")V", key)
	if x := stub("hasExtra", put+")Z", key); x != int32(0) {
		t.Fatal(x)
	}
	if x := stub("getExtras", "()Landroid/os/Bundle;"); x != nil {
		t.Fatal(x)
	}
}
func TestIntentLanzadorConservaIdentidad(t *testing.T) {
	m := maquinaDeStubs()
	m.actividad = objDe("Lcom/apkc/MainActivity;")
	r, ok, err := m.intentaStub([]string{"Landroid/app/Activity;"}, "getIntent", "()Landroid/content/Intent;", nil, m.actividad)
	if !ok || err != nil || r == nil {
		t.Fatal(r, ok, err)
	}
	s, ok, err := m.intentaStub([]string{"Landroid/app/Activity;"}, "getIntent", "()Landroid/content/Intent;", nil, m.actividad)
	if !ok || err != nil || r != s {
		t.Fatal("Intent cambió", r, s, err)
	}
}

func TestD4ViewRecursosSinCompose(t *testing.T) {
	m := maquinaDeStubs()
	m.tabla = tablaDeSondaParaRecursos(t)
	v, ok, err := m.intentaStub([]string{"Landroid/view/View;"}, "getResources", "()Landroid/content/res/Resources;", nil, objDe("Landroid/view/View;"))
	o, _ := v.(*objetoDalvik)
	if !ok || err != nil || tablaDeRecursosSinteticos(o) != m.tabla {
		t.Fatalf("View.getResources: %v %v %v", v, ok, err)
	}
}

func TestD4IndexOfCodigoUTF16(t *testing.T) {
	m := maquinaDeStubs()
	for _, c := range []struct{ codigo, inicio, esperado int32 }{{46, 5, 6}, {46, 7, -1}, {0x1f600, 0, 2}, {0x1f600, 3, -1}, {-1, 0, -1}, {46, -1, 1}} {
		v, ok, err := m.intentaStub([]string{"Ljava/lang/String;"}, "indexOf", "(II)I", []any{c.codigo, c.inicio}, "a.😀bc.d")
		if err != nil || !ok || v != c.esperado {
			t.Fatalf("indexOf %+v: %v %v %v", c, v, ok, err)
		}
	}
}
func TestD4InsetsMascaraEIdentidad(t *testing.T) {
	m := maquinaDeStubs()
	w := objDe("Landroid/view/Window;")
	c, ok, err := m.intentaStub([]string{w.clase}, "getInsetsController", "()Landroid/view/WindowInsetsController;", nil, w)
	if err != nil || !ok || c == nil {
		t.Fatal(c, ok, err)
	}
	c2, _, _ := m.intentaStub([]string{w.clase}, "getInsetsController", "()Landroid/view/WindowInsetsController;", nil, w)
	if c2 != c {
		t.Fatal("controlador no estable")
	}
	cand := []string{"Landroid/view/WindowInsetsController;"}
	for _, args := range [][]any{{int32(24), int32(24)}, {int32(0), int32(8)}} {
		if _, ok, err := m.intentaStub(cand, "setSystemBarsAppearance", "(II)V", args, c); !ok || err != nil {
			t.Fatal(ok, err)
		}
	}
	v, ok, err := m.intentaStub(cand, "getSystemBarsAppearance", "()I", nil, c)
	if v != int32(16) || !ok || err != nil {
		t.Fatal(v, ok, err)
	}
}

func TestD5NormalizacionROMConPermisos(t *testing.T) {
	const leer = "android.permission.READ_EXTERNAL_STORAGE"
	const escribir = "android.permission.WRITE_EXTERNAL_STORAGE"
	r, err := cargaRom("", []string{leer}, "")
	if err != nil {
		t.Fatal(err)
	}
	if r.canonica("/storage/emulated/0/") != "/storage/emulated/0" {
		t.Fatal("barra final")
	}
	if r.canonica("/sdcard/Download/../Documents") != "/storage/emulated/0/Documents" {
		t.Fatal("alias")
	}
	if !r.accesoPermitido("/storage/emulated/0/", leer) || r.accesoPermitido("/storage/emulated/0/", escribir) {
		t.Fatal("permiso lectura/escritura")
	}
	if r.accesoPermitido("/sdcard/../../etc", leer) || r.accesoPermitido("/storage/emulated/0/\x00", leer) {
		t.Fatal("ruta fuera de ROM")
	}
}

// El AssetManager solo lee entradas assets/ del ZIP invitado, nunca rutas del host.
func TestD6AssetManagerLeeBytesOriginales(t *testing.T) {
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	f, e := z.Create("assets/proyecto.bin")
	if e != nil {
		t.Fatal(e)
	}
	if _, e = f.Write([]byte{0, 255, 42}); e != nil {
		t.Fatal(e)
	}
	if e = z.Close(); e != nil {
		t.Fatal(e)
	}
	m := maquinaDeStubs()
	m.apk, e = zip.NewReader(bytes.NewReader(b.Bytes()), int64(b.Len()))
	if e != nil {
		t.Fatal(e)
	}
	c := &objetoDalvik{clase: "Landroid/content/Context;", campos: map[string]any{}}
	a, ok, e := m.intentaStub([]string{c.clase}, "getAssets", "()Landroid/content/res/AssetManager;", nil, c)
	if !ok || e != nil {
		t.Fatalf("manager %v %v", ok, e)
	}
	for _, n := range []string{"proyecto.bin", "../classes.dex", "missing"} {
		v, ok, e := m.intentaStub([]string{"Landroid/content/res/AssetManager;"}, "open", "(Ljava/lang/String;)Ljava/io/InputStream;", []any{cadenaObjeto(n)}, a)
		if n != "proyecto.bin" {
			if !ok || e == nil {
				t.Fatalf("aceptó %s", n)
			}
			continue
		}
		if !ok || e != nil {
			t.Fatalf("open %v %v", ok, e)
		}
		if got := bytesDeStreamVirtual(v.(*objetoDalvik)); !bytes.Equal(got, []byte{0, 255, 42}) {
			t.Fatalf("bytes: %v", got)
		}
	}
}
func TestD8ConversionFlotanteSaturada(t *testing.T) {
	for _, c := range []struct {
		v float64
		i int32
		l int64
	}{
		{math.NaN(), 0, 0}, {math.Inf(1), math.MaxInt32, math.MaxInt64}, {math.Inf(-1), math.MinInt32, math.MinInt64},
		{0x1p31, math.MaxInt32, 2147483648}, {-0x1p31, math.MinInt32, -2147483648}, {0x1p63, math.MaxInt32, math.MaxInt64}, {-0x1p63, math.MinInt32, math.MinInt64},
		{-1.99, -1, -1}, {1.99, 1, 1}, {math.SmallestNonzeroFloat64, 0, 0}, {math.Copysign(0, -1), 0, 0},
	} {
		for _, raw := range []any{c.v, int64(math.Float64bits(c.v))} {
			a, w, e := unaria(0x8a, raw)
			if e != nil || w != 1 || a != c.i {
				t.Errorf("d2i %v: %v %d %v want %v", raw, a, w, e, c.i)
			}
			a, w, e = unaria(0x8b, raw)
			if e != nil || w != 2 || a != c.l {
				t.Errorf("d2l %v: %v %d %v want %v", raw, a, w, e, c.l)
			}
		}
		for _, raw := range []any{float32(c.v), int32(math.Float32bits(float32(c.v)))} {
			a, w, e := unaria(0x87, raw)
			if e != nil || w != 1 || a != c.i {
				t.Errorf("f2i %v: %v %d %v want %v", raw, a, w, e, c.i)
			}
			a, w, e = unaria(0x88, raw)
			if e != nil || w != 2 || a != c.l {
				t.Errorf("f2l %v: %v %d %v want %v", raw, a, w, e, c.l)
			}
		}
	}
}
func TestD8MathBitsYLimites(t *testing.T) {
	m := maquinaDeStubs()
	mathClass := []string{"Ljava/lang/Math;"}
	for _, c := range []struct {
		n, p string
		args []any
		want any
	}{
		{"sqrt", "(D)D", []any{int64(math.Float64bits(9))}, float64(3)},
		{"abs", "(F)F", []any{int32(math.Float32bits(-12.5))}, float32(12.5)},
		{"pow", "(DD)D", []any{int64(math.Float64bits(2)), float64(4)}, float64(16)},
		{"scalb", "(DI)D", []any{int64(math.Float64bits(1.5)), int32(3)}, float64(12)},
		{"round", "(F)I", []any{math.Nextafter32(.5, 0)}, int32(0)},
		{"round", "(F)I", []any{float32(8388609)}, int32(8388609)},
		{"round", "(D)J", []any{math.Nextafter(.5, 0)}, int64(0)},
		{"round", "(D)J", []any{float64(4503599627370497)}, int64(4503599627370497)},
		{"round", "(D)J", []any{math.Nextafter(-.5, math.Inf(-1))}, int64(-1)},
		{"round", "(D)J", []any{float64(-.5)}, int64(0)},
	} {
		a, ok, e := m.intentaMatematica(mathClass, c.n, c.p, c.args)
		if !ok || e != nil || a != c.want {
			t.Errorf("%s %s %v: %v %v %v; want %v", c.n, c.p, c.args, a, ok, e, c.want)
		}
	}
	for _, n := range []string{"min", "max"} {
		for _, inf := range []float64{math.Inf(1), math.Inf(-1)} {
			for _, a := range [][]any{{math.NaN(), inf}, {inf, math.NaN()}} {
				v, ok, e := m.intentaMatematica(mathClass, n, "(DD)D", a)
				if !ok || e != nil || !math.IsNaN(v.(float64)) {
					t.Errorf("%s %v: %v %v", n, a, v, e)
				}
			}
		}
	}
	for _, n := range []string{"floorDiv", "floorMod"} {
		_, ok, e := m.intentaMatematica(mathClass, n, "(II)I", []any{int32(1), int32(0)})
		if !ok || e == nil {
			t.Errorf("%s: no exception", n)
		}
	}
}

func TestD17ElevationAnimationLogicalClock(t *testing.T) {
	clock := int64(0)
	m := &maquinaDalvik{reloj: &clock}
	v := &objetoDalvik{clase: "Landroid/view/View;", campos: map[string]any{}}
	a := &floatAnimatorD17{target: v, property: "elevation", values: []float32{0, 10}, duration: 100}
	if err := a.start(m); err != nil {
		t.Fatal(err)
	}
	if !a.running || len(m.cola) != 1 || elevationD17(v, 0) != 0 {
		t.Fatal("invalid start")
	}
	clock = 50
	if math.Abs(float64(elevationD17(v, clock)-5)) > 1e-5 {
		t.Fatal("midpoint differs from accelerate-decelerate interpolation")
	}
	a.finish(m, false)
	clock = 100
	if a.running || elevationD17(v, clock) != 5 {
		t.Fatal("cancel failed to retain sampled value")
	}
	b := &floatAnimatorD17{target: v, property: "elevation", values: []float32{20}, duration: 0}
	if e := b.start(m); e != nil || b.running || elevationD17(v, clock) != 20 {
		t.Fatalf("zero duration: %v", e)
	}
}

func TestD17StateMatch(t *testing.T) {
	for _, c := range []struct {
		spec, actual []int32
		want         bool
	}{
		{[]int32{1, -2}, []int32{1, 3}, true},
		{[]int32{1, -2}, []int32{1, 2}, false},
		{[]int32{1}, nil, false},
		{[]int32{-2}, nil, true},
		{[]int32{0, 3}, nil, true},
	} {
		if got := stateMatchesD17(c.spec, c.actual); got != c.want {
			t.Errorf("spec %v actual %v: %v != %v", c.spec, c.actual, got, c.want)
		}
	}
}

func TestD18AbsoluteGravity(t *testing.T) {
	for _, c := range []struct{ g, d, w int32 }{{0x800003, 0, 3}, {0x800003, 1, 5}, {0x800005 | 80, 0, 5 | 80}, {0x800005 | 80, 1, 3 | 80}, {3 | 48, 1, 3 | 48}} {
		if g := absoluteGravityD18(c.g, c.d); g != c.w {
			t.Fatalf("%x %d = %x, want %x", c.g, c.d, g, c.w)
		}
	}
}
func TestD18KClassKey(t *testing.T) {
	c := &objetoDalvik{clase: "Ljava/lang/Class;", campos: map[string]any{"Ljava/lang/Class;.$tipo": "Ldemo/Route;"}}
	mk := func() *objetoDalvik {
		return &objetoDalvik{clase: "Lkotlin/reflect/jvm/internal/KClassImpl;", campos: map[string]any{"Lkotlin/reflect/jvm/internal/KClassImpl;.jClass": c}}
	}
	a, b := mk(), mk()
	if a == b || claveDeMapa(a) != claveDeMapa(b) || claveDeMapa(a) != "Ldemo/Route;" {
		t.Fatal("KClass equality key differs")
	}
}
func TestD18VectorPaths(t *testing.T) {
	p, ok := vectorContoursD18("M0,0 H10 V10 H0 Z M2,2 L8,2 8,8 2,8 Z")
	if !ok || !vectorInsideD18(p, 1, 1, true) || vectorInsideD18(p, 5, 5, true) || !vectorInsideD18(p, 5, 5, false) || vectorInsideD18(p, 11, 5, false) {
		t.Fatal("winding or evenOdd mismatch")
	}
	p, ok = vectorContoursD18("M0 5 Q5 -5 10 5 T20 5 L20 10 H0 Z")
	if !ok || !vectorInsideD18(p, 5, 5, false) {
		t.Fatal("quadratic path")
	}
	p, ok = vectorContoursD18("M0 5 A5 5 0 1 1 10 5 A5 5 0 1 1 0 5 Z")
	if !ok || !vectorInsideD18(p, 5, 5, false) || vectorInsideD18(p, 11, 5, false) || vectorInsideD18(p, 0, 0, false) {
		t.Fatal("arc circle geometry")
	}
	if _, ok = vectorContoursD18("M0 0 A5 5 0 2 1 10 10 Z"); ok {
		t.Fatal("invalid arc flag accepted")
	}
}

func TestD19ManagedBitmap(t *testing.T) {
	m := &maquinaDalvik{}
	cfg := m.graphicsEnumD19("Landroid/graphics/Bitmap$Config;", "ARGB_8888")
	if cfg != m.graphicsEnumD19(cfg.clase, "ARGB_8888") {
		t.Fatal("enum identity")
	}
	call := func(b, c, paint bool, o *objetoDalvik, n, p string, a ...any) any {
		t.Helper()
		v, ok, e := m.graphicsD19(b, c, paint, o, n, p, a)
		if e != nil || !ok {
			t.Fatalf("%s: %v %v", n, ok, e)
		}
		return v
	}
	orig := call(true, false, false, nil, "createBitmap", "(IILandroid/graphics/Bitmap$Config;)Landroid/graphics/Bitmap;", int32(8), int32(8), cfg).(*objetoDalvik)
	call(true, false, false, orig, "eraseColor", "(I)V", int32(-16776961))
	cp := call(true, false, false, orig, "copy", "(Landroid/graphics/Bitmap$Config;Z)Landroid/graphics/Bitmap;", cfg, int32(1)).(*objetoDalvik)
	call(true, false, false, cp, "setPixel", "(III)V", int32(0), int32(0), int32(-65536))
	if bitmapRasterD18(orig).NRGBAAt(0, 0).B != 255 || bitmapRasterD18(cp).NRGBAAt(0, 0).R != 255 {
		t.Fatal("copy aliases original")
	}
	pen := &objetoDalvik{campos: map[string]any{}, paintColor: 0x80ff0000, paintPuesto: true}
	cv := &objetoDalvik{campos: map[string]any{}}
	call(false, true, false, cv, "<init>", "(Landroid/graphics/Bitmap;)V", cp)
	call(false, true, false, cv, "drawRect", "(FFFFLandroid/graphics/Paint;)V", float32(2), float32(2), float32(5), float32(5), pen)
	got := bitmapRasterD18(cp).NRGBAAt(3, 3)
	if got.R < 127 || got.R > 129 || got.B < 126 || got.B > 128 || got.A != 255 {
		t.Fatalf("alpha: %v", got)
	}
	if bitmapRasterD18(cp).NRGBAAt(7, 7).B != 255 {
		t.Fatal("outside rect changed")
	}
	immutable := call(true, false, false, cp, "copy", "(Landroid/graphics/Bitmap$Config;Z)Landroid/graphics/Bitmap;", cfg, int32(0)).(*objetoDalvik)
	if _, _, e := m.graphicsD19(true, false, false, immutable, "setPixel", "(III)V", []any{int32(0), int32(0), int32(0)}); e == nil {
		t.Fatal("immutable mutation")
	}
	call(true, false, false, cp, "recycle", "()V")
	if _, _, e := m.graphicsD19(true, false, false, cp, "getPixel", "(II)I", []any{int32(0), int32(0)}); e == nil {
		t.Fatal("recycled access")
	}
}

func TestD21ReflectArray(t *testing.T) {
	c := objDe("Ljava/lang/Class;")
	c.campos["Ljava/lang/Class;.$tipo"] = "J"
	dims := &arregloDalvik{tipo: "[I", datos: []any{int32(2), int32(3)}}
	v, ok, e := newReflectArrayD21(c, dims, "(Ljava/lang/Class;[I)Ljava/lang/Object;")
	if !ok || e != nil {
		t.Fatalf("%v %v", ok, e)
	}
	a := v.(*arregloDalvik)
	x := a.datos[0].(*arregloDalvik)
	y := a.datos[1].(*arregloDalvik)
	if a.tipo != "[[J" || x.tipo != "[J" || len(x.datos) != 3 || x == y {
		t.Fatal("incorrect rectangular array")
	}
	x.datos[0] = int64(9)
	if y.datos[0] != int64(0) {
		t.Fatal("rows share storage or wrong primitive default")
	}
	for _, d := range [][]any{{int32(-1)}, {}, {int32(1 << 20), int32(0)}} {
		_, _, e := newReflectArrayD21(c, &arregloDalvik{tipo: "[I", datos: d}, "(Ljava/lang/Class;[I)Ljava/lang/Object;")
		if e == nil {
			t.Fatalf("invalid dimensions accepted %v", d)
		}
	}
}
func TestD21EmptyHandlerMessages(t *testing.T) {
	m := maquinaDeStubs()
	h := objDe("Landroid/os/Handler;")
	v, ok, e := m.intentaStub([]string{h.clase}, "sendEmptyMessageDelayed", "(IJ)Z", []any{int32(42), int64(200)}, h)
	if e != nil || !ok || v != int32(1) || len(m.cola) != 1 {
		t.Fatalf("%v %v %v", v, ok, e)
	}
	q := m.cola[0]
	if q.instante != 200 || q.handler != h || q.message.campos["Landroid/os/Message;.what"] != int32(42) {
		t.Fatal("incorrect message payload or time")
	}
	if m.vence(199) {
		t.Fatal("delivered too soon")
	}
	if !m.vence(200) {
		t.Fatal("message not delivered")
	}
}
func TestD21MarginAndPointF(t *testing.T) {
	m := maquinaDeStubs()
	p := objDe("Landroid/widget/RelativeLayout$LayoutParams;")
	_, ok, e := m.intentaStub([]string{p.clase}, "setMargins", "(IIII)V", []any{int32(1), int32(2), int32(3), int32(4)}, p)
	if e != nil || !ok || p.campos["Landroid/view/ViewGroup$MarginLayoutParams;.topMargin"] != int32(2) {
		t.Fatalf("margin %v %v", ok, e)
	}
	q := objDe("Landroid/graphics/PointF;")
	_, ok, e = m.intentaStub([]string{q.clase}, "<init>", "(FF)V", []any{float32(2.5), float32(-3)}, q)
	if e != nil || !ok || q.campos[q.clase+".x"] != float32(2.5) || q.campos[q.clase+".y"] != float32(-3) {
		t.Fatalf("point %v %v", ok, e)
	}
}

func TestD21FloatParsing(t *testing.T) {
	m := maquinaDeStubs()
	for _, tc := range []struct {
		s    string
		want float32
	}{{"1.5", 1.5}, {" 0x1.8p1f ", 3}, {"-2.5e-1", -.25}} {
		v, ok, e := m.intentaStub([]string{"Ljava/lang/Float;"}, "parseFloat", "(Ljava/lang/String;)F", []any{cadenaObjeto(tc.s)}, nil)
		if e != nil || !ok || v != tc.want {
			t.Fatalf("%q -> %v %v %v", tc.s, v, ok, e)
		}
	}
	for _, s := range []string{"abc", "1_0", "Inf"} {
		_, _, e := m.intentaStub([]string{"Ljava/lang/Float;"}, "parseFloat", "(Ljava/lang/String;)F", []any{cadenaObjeto(s)}, nil)
		if e == nil {
			t.Fatalf("invalid %q accepted", s)
		}
	}
}
func TestD21TranslationClock(t *testing.T) {
	m := maquinaDeStubs()
	a := objDe("Landroid/view/animation/TranslateAnimation;")
	v := objDe("Landroid/view/View;")
	for _, c := range []struct {
		n, p string
		args []any
	}{{"<init>", "(FFFF)V", []any{float32(0), float32(20), float32(0), float32(10)}}, {"setDuration", "(J)V", []any{int64(200)}}} {
		_, ok, e := m.intentaStub([]string{a.clase}, c.n, c.p, c.args, a)
		if e != nil || !ok {
			t.Fatalf("%s: %v %v", c.n, ok, e)
		}
	}
	_, ok, e := m.intentaStub([]string{v.clase}, "startAnimation", "(Landroid/view/animation/Animation;)V", []any{a}, v)
	if e != nil || !ok || len(m.cola) != 2 {
		t.Fatalf("start %v %v", ok, e)
	}
	x, y := translateOffsetD21(v, 100)
	if x != 10 || y != 5 {
		t.Fatalf("midpoint %v %v", x, y)
	}
	for m.vence(200) {
	}
	x, y = translateOffsetD21(v, 200)
	if x != 0 || y != 0 {
		t.Fatal("animation was not removed")
	}
}

func TestD211JavaFormatter(t *testing.T) {
	m := maquinaDeStubs()
	intBox := func(n int32) any {
		return &objetoDalvik{clase: "Ljava/lang/Integer;", campos: map[string]any{"Ljava/lang/Integer;.value": n}}
	}
	longBox := func(n int64) any {
		return &objetoDalvik{clase: "Ljava/lang/Long;", campos: map[string]any{"Ljava/lang/Long;.value": n}}
	}
	cases := []struct {
		pattern string
		args    []any
		want    string
	}{
		{"%d", []any{intBox(0)}, "0"},
		{"%s: %02d:%02d:%02d", []any{cadenaObjeto("Time"), longBox(0), longBox(1), longBox(9)}, "Time: 00:01:09"},
		{"%s: %s %s", []any{"Score", longBox(42), "pts"}, "Score: 42 pts"},
		{"%s %%", []any{intBox(78)}, "78 %"},
		{"%04d", []any{intBox(-7)}, "-007"},
		{"%d", []any{longBox(-9223372036854775808)}, "-9223372036854775808"},
		{"%2$s %1$03d %<d %s", []any{intBox(7), "x"}, "x 007 7 7"},
		{"%5s|%-4s|%n", []any{"á😀", "X"}, "  á😀|X   |\n"},
		{"%06d|%s", []any{nil, nil}, "  null|null"},
		{"%%", nil, "%"},
	}
	for _, c := range cases {
		t.Run(c.pattern, func(t *testing.T) {
			for _, locale := range []bool{false, true} {
				proto := "(Ljava/lang/String;[Ljava/lang/Object;)Ljava/lang/String;"
				a := []any{cadenaObjeto(c.pattern), &arregloDalvik{tipo: "[Ljava/lang/Object;", datos: c.args}}
				if locale {
					proto = "(Ljava/util/Locale;Ljava/lang/String;[Ljava/lang/Object;)Ljava/lang/String;"
					a = append([]any{nil}, a...)
				}
				v, ok, e := m.intentaStub([]string{"Ljava/lang/String;"}, "format", proto, a, nil)
				if e != nil || !ok || textoDe(v) != c.want {
					t.Fatalf("locale=%v result=%v want=%q ok=%v err=%v", locale, v, c.want, ok, e)
				}
			}
		})
	}
	for _, c := range []struct {
		p    string
		args []any
		typ  string
	}{
		{"%d", []any{"text"}, "Ljava/util/IllegalFormatConversionException;"},
		{"%d", nil, "Ljava/util/MissingFormatArgumentException;"},
		{"%", nil, "Ljava/util/UnknownFormatConversionException;"},
	} {
		_, ok, e := formatoJavaD211(c.p, c.args, false)
		if !ok || excepcionDe(e) == nil || excepcionDe(e).tipo != c.typ {
			t.Fatalf("%q got %v", c.p, e)
		}
	}
	v, ok, e := formatoJavaD211("%s %d", nil, true)
	if !ok || e != nil || v != "null null" {
		t.Fatalf("null array: %q %v %v", v, ok, e)
	}
	for _, p := range []string{"%f", "%10000000d", "%+d"} {
		_, ok, e := formatoJavaD211(p, []any{intBox(1)}, false)
		if ok || e != nil {
			t.Fatalf("unsupported %q: %v %v", p, ok, e)
		}
	}
}

func TestD211VirtualWallClock(t *testing.T) {
	m := maquinaDeStubs()
	var clock int64 = 1200
	m.reloj = &clock
	for _, want := range []int64{1200, 4200} {
		v, ok, err := m.intentaStub([]string{"Ljava/lang/System;"}, "currentTimeMillis", "()J", nil, nil)
		if err != nil || !ok || v != int64(1577836800000)+want {
			t.Fatalf("wall clock=%v ok=%v err=%v", v, ok, err)
		}
		v, ok, err = m.intentaStub([]string{"Landroid/os/SystemClock;"}, "elapsedRealtime", "()J", nil, nil)
		if err != nil || !ok || v != want {
			t.Fatalf("monotonic clock=%v ok=%v err=%v", v, ok, err)
		}
		if err := m.avanza(3000); err != nil {
			t.Fatal(err)
		}
	}
}

func TestArrayListAddAllPreservesReferencesD212(t *testing.T) {
	m := maquinaDeStubs()
	c := []string{"Ljava/util/ArrayList;"}
	a, b, cobj := objDe("Ljava/lang/Object;"), objDe("Ljava/lang/Object;"), objDe("Ljava/lang/Object;")
	dst := objDe(c[0])
	dst.lista = []any{a}
	src := objDe(c[0])
	src.lista = []any{b, cobj}
	invoke := func(p string, v []any, w int32) {
		t.Helper()
		got, ok, e := m.intentaStub(c, "addAll", p, v, dst)
		if e != nil || !ok || got != w {
			t.Fatalf("addAll %v %v %v", got, ok, e)
		}
	}
	invoke("(Ljava/util/Collection;)Z", []any{src}, 1)
	if len(dst.lista) != 3 || dst.lista[0] != a || dst.lista[1] != b || dst.lista[2] != cobj {
		t.Fatal("append did not preserve identity/order")
	}
	src.lista[0] = a
	if dst.lista[1] != b {
		t.Fatal("source alias")
	}
	invoke("(ILjava/util/Collection;)Z", []any{int32(1), dst}, 1)
	want := []any{a, a, b, cobj, b, cobj}
	for i, v := range want {
		if dst.lista[i] != v {
			t.Fatalf("self insertion index %d", i)
		}
	}
	src.lista = []any{}
	invoke("(Ljava/util/Collection;)Z", []any{src}, 0)
	for _, tc := range []struct {
		p    string
		args []any
		ex   string
	}{{"(Ljava/util/Collection;)Z", []any{nil}, "Ljava/lang/NullPointerException;"}, {"(ILjava/util/Collection;)Z", []any{int32(99), src}, "Ljava/lang/IndexOutOfBoundsException;"}} {
		_, ok, e := m.intentaStub(c, "addAll", tc.p, tc.args, dst)
		var x *excepcionDalvik
		if !ok || !errors.As(e, &x) || x.tipo != tc.ex {
			t.Fatalf("%v: %v %v", tc, ok, e)
		}
	}
}

func TestArrayListRemoveD212(t *testing.T) {
	m := maquinaDeStubs()
	c := []string{"Ljava/util/ArrayList;"}
	a, b := objDe("Ljava/lang/Object;"), objDe("Ljava/lang/Object;")
	dst := objDe(c[0])
	dst.lista = []any{a, b, a, nil}
	call := func(p string, arg, want any) {
		t.Helper()
		v, ok, e := m.intentaStub(c, "remove", p, []any{arg}, dst)
		if e != nil || !ok || v != want {
			t.Fatalf("remove %s: %v %v %v", p, v, ok, e)
		}
	}
	call("(Ljava/lang/Object;)Z", a, int32(1))
	if len(dst.lista) != 3 || dst.lista[0] != b || dst.lista[1] != a {
		t.Fatal("first equal element not removed")
	}
	call("(I)Ljava/lang/Object;", int32(1), a)
	call("(Ljava/lang/Object;)Z", a, int32(0))
	call("(Ljava/lang/Object;)Z", nil, int32(1))
	if len(dst.lista) != 1 || dst.lista[0] != b {
		t.Fatal("remaining list corrupt")
	}
	_, ok, e := m.intentaStub(c, "remove", "(I)Ljava/lang/Object;", []any{int32(-1)}, dst)
	var x *excepcionDalvik
	if !ok || !errors.As(e, &x) || x.tipo != "Ljava/lang/IndexOutOfBoundsException;" {
		t.Fatalf("bounds: %v %v", ok, e)
	}
}

// API 26+ modern View/ViewGroup measurement: fixed, MATCH_PARENT, WRAP_CONTENT,
// all three parent modes, consumed padding and packed measured-state bits.
func TestD214MeasureContracts(t *testing.T) {
	m := maquinaDeStubs()
	call := func(c, n, p string, o *objetoDalvik, a ...any) any {
		t.Helper()
		var recv any
		if o != nil {
			recv = o
		}
		v, ok, e := m.intentaStub([]string{c}, n, p, a, recv)
		if e != nil || !ok {
			t.Fatalf("%s%s: %v %v", n, p, ok, e)
		}
		return v
	}
	spec := func(mode uint32, n int32) int32 { return int32(mode | uint32(n)) }
	const V = "Landroid/view/View;"
	const G = "Landroid/view/ViewGroup;"
	for _, p := range []struct {
		mode        uint32
		match, wrap uint32
	}{{0, 0, 0}, {measureExactD214, measureExactD214, measureAtMostD214}, {measureAtMostD214, measureAtMostD214, measureAtMostD214}} {
		for _, c := range []struct {
			dim, size int32
			mode      uint32
		}{{25, 25, measureExactD214}, {-1, 80, p.match}, {-2, 80, p.wrap}} {
			got := call(G, "getChildMeasureSpec", "(III)I", nil, spec(p.mode, 100), int32(20), c.dim)
			if got != spec(c.mode, c.size) {
				t.Fatalf("mode %x dim %d got %08x expected %08x", p.mode, c.dim, got, spec(c.mode, c.size))
			}
		}
	}
	if got := call(G, "getChildMeasureSpec", "(III)I", nil, spec(measureExactD214, 10), int32(20), int32(-2)); got != spec(measureAtMostD214, 0) {
		t.Fatal(got)
	}
	for _, c := range []struct {
		mode uint32
		want int32
	}{{0, 120}, {measureExactD214, 100}, {measureAtMostD214, 0x01000064}} {
		got := call(V, "resolveSizeAndState", "(III)I", nil, int32(120), spec(c.mode, 100), int32(0x02000000))
		if got != c.want|0x02000000 {
			t.Fatalf("resolve %08x want %08x", got, c.want|0x02000000)
		}
	}
	if got := call(V, "resolveSize", "(II)I", nil, int32(120), spec(measureAtMostD214, 100)); got != int32(100) {
		t.Fatal(got)
	}
	parent := objDe(G)
	child := objDe(V)
	child.campos[clavePadreVista] = parent
	params := objDe("Landroid/view/ViewGroup$MarginLayoutParams;")
	params.campos[campoLayoutParamsAncho] = int32(-1)
	params.campos[campoLayoutParamsAlto] = int32(-2)
	for k, v := range map[string]int32{"leftMargin": 3, "rightMargin": 7, "topMargin": 4, "bottomMargin": 6} {
		params.campos["Landroid/view/ViewGroup$MarginLayoutParams;."+k] = v
	}
	call(V, "setLayoutParams", "(Landroid/view/ViewGroup$LayoutParams;)V", child, params)
	call(V, "setPadding", "(IIII)V", parent, int32(10), int32(5), int32(20), int32(15))
	call(G, "measureChildWithMargins", "(Landroid/view/View;IIII)V", parent, child, spec(measureExactD214, 200), int32(10), spec(measureAtMostD214, 100), int32(5))
	if w, h := call(V, "getMeasuredWidth", "()I", child), call(V, "getMeasuredHeight", "()I", child); w != int32(150) || h != int32(65) {
		t.Fatalf("child %v x %v", w, h)
	}
	call(V, "setMeasuredDimension", "(II)V", child, int32(0x01000033), int32(0x02000044))
	if got := call(V, "getMeasuredState", "()I", child); got != int32(0x01000200) {
		t.Fatalf("state=%08x", got)
	}
	call(V, "layout", "(IIII)V", parent, int32(0), int32(0), int32(200), int32(100))
	call(V, "layout", "(IIII)V", child, int32(0), int32(0), int32(51), int32(68))
	if call(V, "isLayoutRequested", "()Z", child) != int32(0) || call(V, "isLaidOut", "()Z", child) != int32(1) {
		t.Fatal("layout flags")
	}
	call(V, "forceLayout", "()V", child)
	if call(V, "isLayoutRequested", "()Z", parent) != int32(0) {
		t.Fatal("forceLayout propagated")
	}
	call(V, "requestLayout", "()V", child)
	if call(V, "isLayoutRequested", "()Z", parent) != int32(1) {
		t.Fatal("requestLayout not propagated")
	}
	call(V, "setMinimumWidth", "(I)V", child, int32(15))
	call(V, "setMinimumHeight", "(I)V", child, int32(20))
	call(V, "measure", "(II)V", child, int32(0), int32(0))
	if call(V, "getMeasuredWidth", "()I", child) != int32(15) || call(V, "getMeasuredHeight", "()I", child) != int32(20) {
		t.Fatal("minimum measurement")
	}
}

func TestD214RasterExact(t *testing.T) {
	for _, sz := range [][2]int{{3, 5}, {117, 181}, {1, 5000}} {
		b := image.NewNRGBA(image.Rect(0, 0, sz[0], sz[1]))
		for y := 0; y < sz[1]; y++ {
			for x := 0; x < sz[0]; x++ {
				b.SetNRGBA(x, y, color.NRGBA{uint8(x * 71), uint8(y * 39), uint8(x + y), uint8(x * y)})
			}
		}
		v := imageRasterD18(b)
		sw, sh := dimensionesMuestreoImagen(sz[0], sz[1])
		if len(v.Pixeles) != sw*sh {
			t.Fatal("sample dimensions")
		}
		for y := 0; y < sh; y++ {
			for x := 0; x < sw; x++ {
				c := b.NRGBAAt((2*x+1)*sz[0]/(2*sw), (2*y+1)*sz[1]/(2*sh))
				want := fmt.Sprintf("#%02x%02x%02x%02x", c.R, c.G, c.B, c.A)
				if v.Pixeles[y*sw+x] != want {
					t.Fatal("RGBA changed")
				}
			}
		}
	}
}
func BenchmarkD214Raster(b *testing.B) {
	img := image.NewNRGBA(image.Rect(0, 0, 117, 181))
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = imageRasterD18(img)
	}
}

// Execute the original AndroidX bytecode in the unmodified Termux APK, not a
// replacement implementation of RecyclerView.LayoutManager in the host.
func TestD214RecyclerViewOriginalMeasure(t *testing.T) {
	apk := os.Getenv("APKC_RECYCLERVIEW_APK")
	if apk == "" {
		t.Skip("APKC_RECYCLERVIEW_APK not supplied")
	}
	z, err := zip.OpenReader(apk)
	if err != nil {
		t.Fatal(err)
	}
	defer z.Close()
	d, err := entradaDeZip(&z.Reader, "classes.dex")
	if err != nil {
		t.Fatal(err)
	}
	dx, err := readDex(d)
	if err != nil {
		t.Fatal(err)
	}
	p, err := cargaPrograma(dx)
	if err != nil {
		t.Fatal(err)
	}
	m := nuevaMaquina(p, nil)
	const owner = "Landroidx/recyclerview/widget/RecyclerView$LayoutManager;"
	method := m.buscaMetodo(owner, "getChildMeasureSpec", "(IIIIZ)I")
	if method == nil {
		t.Fatal("original AndroidX method missing")
	}
	const exact int32 = 0x40000000
	const atMost int32 = -0x80000000
	count := 0
	for _, mode := range []int32{0, exact, atMost} {
		for _, dim := range []int32{37, -1, -2} {
			for _, scroll := range []bool{false, true} {
				var want int32
				switch {
				case dim >= 0:
					want = dim | exact
				case dim == -1 && (!scroll || mode != 0):
					want = 80 | mode
				case dim == -2 && !scroll && mode != 0:
					want = 80 | atMost
				case dim == -2 && !scroll:
					want = 80
				}
				v, e := m.ejecutaCuerpo(owner, method, []any{int32(100), mode, int32(20), dim, boolAInt(scroll)}, []string{"I", "I", "I", "I", "Z"})
				got, conv := aInt32(v)
				if e != nil || conv != nil || got != want {
					t.Fatalf("mode=%08x dim=%d scroll=%v got=%08x want=%08x execution=%v conversion=%v", mode, dim, scroll, got, want, e, conv)
				}
				count++
			}
		}
	}
	t.Logf("%d original AndroidX measurement combinations executed; %d DEX steps", count, m.pasos)
}

// Los bytes y la cola de mensajes son operaciones independientes del proyecto
// que las usa. Probar copia, signo, UTF-8, límites y recepción por identidad.
func TestByteArrayOutputYHandlerObtain(t *testing.T) {
	m := maquinaDeStubs()
	baos := objDe("Ljava/io/ByteArrayOutputStream;")
	call := func(o *objetoDalvik, name, sig string, args ...any) any {
		t.Helper()
		v, ok, e := m.intentaStub([]string{o.clase}, name, sig, args, o)
		if !ok || e != nil {
			t.Fatalf("%s %s: %v %v", name, sig, ok, e)
		}
		return v
	}
	call(baos, "<init>", "(I)V", int32(1))
	call(baos, "write", "(I)V", int32(-1))
	str := cadenaObjeto("Aé🌱")
	x := call(str, "getBytes", "()[B").(*arregloDalvik)
	want := []byte{65, 195, 169, 240, 159, 140, 177}
	b, e := bytesDeArregloDalvik(x)
	if e != nil || !bytes.Equal(b, want) {
		t.Fatalf("UTF-8 %v %v", b, e)
	}
	call(baos, "write", "([BII)V", x, int32(1), int32(2))
	call(baos, "close", "()V")
	call(baos, "write", "([B)V", &arregloDalvik{tipo: "[B", bytes: []byte{0, 128}})
	got := call(baos, "toByteArray", "()[B").(*arregloDalvik)
	if !bytes.Equal(got.bytes, []byte{255, 195, 169, 0, 128}) {
		t.Fatalf("payload %v", got.bytes)
	}
	got.bytes[0] = 0
	again := call(baos, "toByteArray", "()[B").(*arregloDalvik)
	if again.bytes[0] != 255 || call(baos, "size", "()I") != int32(5) {
		t.Fatal("copy or size")
	}
	for _, tc := range []struct {
		sig  string
		args []any
		typ  string
	}{
		{"([B)V", []any{nil}, "Ljava/lang/NullPointerException;"},
		{"([BII)V", []any{x, int32(-1), int32(1)}, "Ljava/lang/IndexOutOfBoundsException;"},
		{"([BII)V", []any{x, int32(1), int32(2147483647)}, "Ljava/lang/IndexOutOfBoundsException;"},
	} {
		_, ok, e := m.intentaStub([]string{baos.clase}, "write", tc.sig, tc.args, baos)
		if ex := excepcionDe(e); !ok || ex == nil || ex.tipo != tc.typ {
			t.Fatalf("%s %v %v", tc.sig, ok, e)
		}
	}
	if call(baos, "size", "()I") != int32(5) {
		t.Fatal("failed write mutated buffer")
	}
	call(baos, "reset", "()V")
	if call(baos, "size", "()I") != int32(0) || len(again.bytes) != 5 {
		t.Fatal("reset corrupted snapshot")
	}
	h := objDe("Landroid/os/Handler;")
	msg := call(h, "obtainMessage", "(IIILjava/lang/Object;)Landroid/os/Message;", int32(17), int32(3), int32(-1), x).(*objetoDalvik)
	if msg.campos["message.target"] != h || msg.campos["Landroid/os/Message;.what"] != int32(17) || msg.campos["Landroid/os/Message;.arg1"] != int32(3) || msg.campos["Landroid/os/Message;.arg2"] != int32(-1) || msg.campos["Landroid/os/Message;.obj"] != x {
		t.Fatal("message fields")
	}
	call(msg, "sendToTarget", "()V")
	if len(m.cola) != 1 || m.cola[0].handler != h || m.cola[0].message != msg {
		t.Fatal("message target queue")
	}
	if _, _, e := m.intentaStub([]string{msg.clase}, "sendToTarget", "()V", nil, msg); e == nil {
		t.Fatal("duplicate queue accepted")
	}
	for _, tc := range []struct {
		name string
		in   int32
		want string
	}{{"toBinaryString", -1, "11111111111111111111111111111111"}, {"toBinaryString", 65, "1000001"}, {"toHexString", -1, "ffffffff"}, {"toOctalString", -1, "37777777777"}, {"toBinaryString", 0, "0"}} {
		v, ok, e := m.intentaStub([]string{"Ljava/lang/Integer;"}, tc.name, "(I)Ljava/lang/String;", []any{tc.in}, nil)
		if !ok || e != nil || textoDe(v) != tc.want {
			t.Fatalf("%s(%d) = %v %v %v", tc.name, tc.in, v, ok, e)
		}
	}
}
