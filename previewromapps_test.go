package main

// Las Apps instaladas reales de la página llegan en el campo `apps` del JSON de `--rom`. Estas
// pruebas falsifican las tres caras del contrato: se leen las filas del JSON con su actividad, el
// PackageManager publica exactamente esas filas y ese orden (nunca las seis del oráculo), y un `apps`
// vacío se respeta como respuesta legítima. Sin el campo se mantiene la lista sembrada antigua.

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// ficheroRomDePrueba escribe una ROM pequeña en disco, nunca en /tmp: el escritorio tiene una
// tmpfs con cuota y un cat de un kilobyte puede fallar con `disk quota exceeded`.
func ficheroRomDePrueba(t *testing.T, contenido string) string {
	t.Helper()
	cache, err := os.UserCacheDir()
	if err != nil {
		t.Fatalf("localizar el directorio de caché: %v", err)
	}
	base := filepath.Join(cache, "apkc-web", "apps-instaladas-rom", "romtests")
	if err := os.MkdirAll(base, 0o755); err != nil {
		t.Fatalf("crear el directorio de ROMs de prueba: %v", err)
	}
	f, err := os.CreateTemp(base, "rom-*.json")
	if err != nil {
		t.Fatalf("crear el fichero de ROM: %v", err)
	}
	if _, err := f.WriteString(contenido); err != nil {
		f.Close()
		t.Fatalf("escribir la ROM: %v", err)
	}
	if err := f.Close(); err != nil {
		t.Fatalf("cerrar la ROM: %v", err)
	}
	t.Cleanup(func() { os.Remove(f.Name()) })
	return f.Name()
}

// romJSONConApps toma la ROM sembrada y le añade (o no) el campo `apps`, sin depender del orden de
// las claves del JSON: `cargaRom` solo lee campos por nombre.
func romJSONConApps(t *testing.T, apps []appRomJSON, conCampo bool) string {
	t.Helper()
	var j map[string]any
	if err := json.Unmarshal([]byte(romPorDefectoJSON), &j); err != nil {
		t.Fatalf("leer la ROM sembrada: %v", err)
	}
	if conCampo {
		j["apps"] = apps
	}
	datos, err := json.Marshal(j)
	if err != nil {
		t.Fatalf("serializar la ROM de prueba: %v", err)
	}
	return string(datos)
}

// paquetesDelPackageManager llama al stub tal como lo hace ApkShare y devuelve los `PackageInfo`.
func paquetesDelPackageManager(t *testing.T, m *maquinaDalvik) []*objetoDalvik {
	t.Helper()
	pm := objDe("Landroid/content/pm/PackageManager;")
	v, ok, err := m.intentaStub([]string{"Landroid/content/pm/PackageManager;"},
		"getInstalledPackages", "(I)Ljava/util/List;", []any{int32(0)}, pm)
	if err != nil || !ok || v == nil {
		t.Fatalf("getInstalledPackages: v=%v ok=%v err=%v", v, ok, err)
	}
	lista, esLista := v.(*objetoDalvik)
	if !esLista {
		t.Fatalf("getInstalledPackages devolvió %T y se esperaba una lista", v)
	}
	filas := make([]*objetoDalvik, 0, len(lista.lista))
	for _, fila := range lista.lista {
		info, bien := fila.(*objetoDalvik)
		if !bien {
			t.Fatalf("una fila no es PackageInfo: %v", fila)
		}
		filas = append(filas, info)
	}
	return filas
}

func TestAppsDelJsonAlimentanAlPackageManager(t *testing.T) {
	apps := []appRomJSON{
		{Paquete: "org.ejemplo.notas", Etiqueta: "Notas reales", Actividad: ".NotasActivity"},
		{Paquete: "org.ejemplo.galeria", Etiqueta: "Galería real", Actividad: ".GaleriaActivity"},
	}
	rom, err := cargaRom(ficheroRomDePrueba(t, romJSONConApps(t, apps, true)), nil, "")
	if err != nil {
		t.Fatalf("cargaRom con apps: %v", err)
	}
	if len(rom.apps) != len(apps) || !rom.appsDefinidas {
		t.Fatalf("la ROM trae %+v (definidas=%v) y se esperaban %d apps del JSON",
			rom.apps, rom.appsDefinidas, len(apps))
	}
	if rom.apps[1].actividad != apps[1].Actividad {
		t.Errorf("la actividad de la segunda app es %q y se esperaba %q",
			rom.apps[1].actividad, apps[1].Actividad)
	}

	m := maquinaDeStubs()
	m.rom = rom
	filas := paquetesDelPackageManager(t, m)
	if len(filas) != len(apps) {
		t.Fatalf("el PackageManager publicó %d filas y se esperaban %d", len(filas), len(apps))
	}
	pm := objDe("Landroid/content/pm/PackageManager;")
	for i, fila := range filas {
		nombre, _ := fila.campos["Landroid/content/pm/PackageInfo;.packageName"].(*objetoDalvik)
		if nombre == nil || nombre.texto != apps[i].Paquete {
			t.Errorf("la fila %d trae el paquete %v y se esperaba %q", i, nombre, apps[i].Paquete)
		}
		if actividad, _ := fila.campos["app.actividad"].(*objetoDalvik); actividad == nil ||
			actividad.texto != apps[i].Actividad {
			t.Errorf("la fila %d trae la actividad %v y se esperaba %q", i, actividad, apps[i].Actividad)
		}
		info, _ := fila.campos["Landroid/content/pm/PackageInfo;.applicationInfo"].(*objetoDalvik)
		if info == nil {
			t.Fatalf("la fila %d no trae ApplicationInfo", i)
		}
		rotulo, ok, err := m.intentaStub([]string{"Landroid/content/pm/PackageManager;"},
			"getApplicationLabel", "(Landroid/content/pm/ApplicationInfo;)Ljava/lang/CharSequence;",
			[]any{info}, pm)
		if err != nil || !ok || textoDe(rotulo) != apps[i].Etiqueta {
			t.Errorf("la etiqueta de la fila %d es %v (ok=%v, err=%v) y se esperaba %q",
				i, rotulo, ok, err, apps[i].Etiqueta)
		}
		infoDirecta, ok, err := m.intentaStub([]string{"Landroid/content/pm/PackageManager;"},
			"getApplicationInfo", "(Ljava/lang/String;I)Landroid/content/pm/ApplicationInfo;",
			[]any{cadenaObjeto(apps[i].Paquete), int32(0)}, pm)
		infoAplicacion, esInfo := infoDirecta.(*objetoDalvik)
		if err != nil || !ok || !esInfo || textoDe(infoAplicacion.campos["Landroid/content/pm/ApplicationInfo;.packageName"]) != apps[i].Paquete {
			t.Errorf("getApplicationInfo(%q) no devolvió la fila registrada: info=%v ok=%v err=%v",
				apps[i].Paquete, infoDirecta, ok, err)
		}
	}
	instaladas, ok, err := m.intentaStub([]string{"Landroid/content/pm/PackageManager;"},
		"getInstalledApplications", "(I)Ljava/util/List;", []any{int32(0)}, pm)
	listaInstaladas, esLista := instaladas.(*objetoDalvik)
	if err != nil || !ok || !esLista || len(listaInstaladas.lista) != len(apps) {
		t.Fatalf("getInstalledApplications: filas=%v ok=%v err=%v", instaladas, ok, err)
	}
	for i, valor := range listaInstaladas.lista {
		info, esInfo := valor.(*objetoDalvik)
		if !esInfo || textoDe(info.campos["Landroid/content/pm/ApplicationInfo;.packageName"]) != apps[i].Paquete ||
			textoDe(info.campos["Landroid/content/pm/ApplicationInfo;.sourceDir"]) !=
				"/data/app/"+apps[i].Paquete+"/base.apk" {
			t.Errorf("getInstalledApplications fila %d no conserva paquete/ruta: %v", i, valor)
		}
	}
	if _, ok, err := m.intentaStub([]string{"Landroid/content/pm/PackageManager;"},
		"getApplicationInfo", "(Ljava/lang/String;I)Landroid/content/pm/ApplicationInfo;",
		[]any{cadenaObjeto("org.inexistente.app"), int32(0)}, pm); !ok || err == nil {
		t.Errorf("getApplicationInfo de un paquete ausente debía devolver NameNotFoundException: ok=%v err=%v",
			ok, err)
	}

	// Falsación: ninguna de las seis apps inventadas puede colarse en la lista de la página.
	for _, fila := range filas {
		nombre, _ := fila.campos["Landroid/content/pm/PackageInfo;.packageName"].(*objetoDalvik)
		for _, sembrada := range appsSembradas {
			if nombre != nil && nombre.texto == sembrada.paquete {
				t.Errorf("la app sembrada %q apareció en una ROM con apps reales", sembrada.paquete)
			}
		}
	}

	// `getPackageArchiveInfo` resuelve la ruta con la misma lista, no con la sembrada.
	archivo, ok, err := m.intentaStub([]string{"Landroid/content/pm/PackageManager;"},
		"getPackageArchiveInfo",
		"(Ljava/lang/String;I)Landroid/content/pm/PackageInfo;",
		[]any{cadenaObjeto("/data/app/org.ejemplo.galeria/base.apk"), int32(0)}, pm)
	if err != nil || !ok || archivo == nil {
		t.Fatalf("getPackageArchiveInfo: v=%v ok=%v err=%v", archivo, ok, err)
	}
	info, _ := archivo.(*objetoDalvik)
	rotulo, _, _ := m.intentaStub([]string{"Landroid/content/pm/PackageManager;"},
		"getApplicationLabel", "(Landroid/content/pm/ApplicationInfo;)Ljava/lang/CharSequence;",
		[]any{info.campos["Landroid/content/pm/PackageInfo;.applicationInfo"]}, pm)
	if textoDe(rotulo) != apps[1].Etiqueta {
		t.Errorf("getPackageArchiveInfo devolvió %v y se esperaba %q", rotulo, apps[1].Etiqueta)
	}
}

func TestRomSinAppsConservaLaListaSembrada(t *testing.T) {
	casos := []struct {
		nombre   string
		conCampo bool
		apps     []appRomJSON
		esperado int
	}{
		{"sin campo", false, nil, len(appsSembradas)},
		{"campo vacío", true, []appRomJSON{}, 0},
	}
	for _, caso := range casos {
		t.Run(caso.nombre, func(t *testing.T) {
			rom, err := cargaRom(ficheroRomDePrueba(t,
				romJSONConApps(t, caso.apps, caso.conCampo)), nil, "")
			if err != nil {
				t.Fatalf("cargaRom: %v", err)
			}
			m := maquinaDeStubs()
			m.rom = rom
			filas := paquetesDelPackageManager(t, m)
			if len(filas) != caso.esperado {
				t.Fatalf("el PackageManager publicó %d filas y se esperaban %d",
					len(filas), caso.esperado)
			}
			if !caso.conCampo {
				for i, fila := range filas {
					nombre, _ := fila.campos["Landroid/content/pm/PackageInfo;.packageName"].(*objetoDalvik)
					if nombre == nil || nombre.texto != appsSembradas[i].paquete {
						t.Errorf("la fila %d trae %v y se esperaba %q", i, nombre,
							appsSembradas[i].paquete)
					}
				}
			}
		})
	}
}

// TestAvisosDelGestorRegistranUnSoloHelper fija el contrato del helper del ESTUDIO: el Gestor real
// no llama a requestPermissions, pero dos `canRead` denegados deben dejar UNA sola petición sintética,
// marcada como helper y sin entregar, con el aviso intacto. No es un diálogo de Android: es una
// ayuda del emulador de desarrollo que se ofrece en cada corrida.
func TestAvisosDelGestorRegistranUnSoloHelper(t *testing.T) {
	m := maquinaDeStubs()
	m.avisoDenegado("canRead", "android.permission.READ_EXTERNAL_STORAGE", "/sdcard/Download")
	m.avisoDenegado("canRead", "android.permission.READ_EXTERNAL_STORAGE", "/sdcard/Documents")
	if len(m.peticionesPermisos) != 1 {
		t.Fatalf("dos canRead denegados registraron %d peticiones: %+v",
			len(m.peticionesPermisos), m.peticionesPermisos)
	}
	p := m.peticionesPermisos[0]
	if !p.helper || p.entregada || !reflect.DeepEqual(p.permisos,
		[]string{"android.permission.READ_EXTERNAL_STORAGE"}) ||
		!reflect.DeepEqual(p.resultados, []int32{-1}) {
		t.Errorf("la petición helper es %+v y se esperaba una sin entregar con READ_EXTERNAL_STORAGE", p)
	}

	publicadas := solicitudesPermisosPublicadas(m)
	quiere := solicitudPermisoVista{
		Paquete:    "app",
		Permisos:   []string{"android.permission.READ_EXTERNAL_STORAGE"},
		Resultados: []int32{-1},
		Entregada:  false,
		Helper:     true,
	}
	if len(publicadas) != 1 || !reflect.DeepEqual(publicadas[0], quiere) {
		t.Fatalf("se publicó %+v y se esperaba [%+v]", publicadas, quiere)
	}
	bytes, err := json.Marshal(struct {
		Solicitudes []solicitudPermisoVista `json:"solicitudesPermisos"`
	}{publicadas})
	if err != nil {
		t.Fatalf("serializar las solicitudes: %v", err)
	}
	if !strings.Contains(string(bytes), `"helper":true`) ||
		!strings.Contains(string(bytes), `"entregada":false`) {
		t.Errorf("el JSON no rotula el helper sin entregar: %s", bytes)
	}
	if avisos := strings.Join(m.avisos, "\n"); !strings.Contains(avisos,
		"java.io.File.canRead: la ROM deniega el acceso sin android.permission.READ_EXTERNAL_STORAGE") {
		t.Errorf("el aviso de canRead desapareció: %s", avisos)
	}
}
