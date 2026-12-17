package main

// Test-only APK-shaped inputs, deliberately unsigned. They exercise preview,
// not install/signature validation. All bytes come from these authored sources
// and the pinned engine's own manifest/resource writers.
import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestEmitStandaloneMenuFixtures(t *testing.T) {
	out := os.Getenv("APKC_MENU_FIXTURES")
	if out == "" {
		t.Fatal("private destination missing")
	}
	if jarDelSDK(t) != os.Getenv("APKC_ANDROID_JAR") {
		t.Fatal("unexpected ABI classpath")
	}
	plain := fuenteContadorStudio
	end := strings.LastIndex(plain, "}")
	if end < 0 || strings.Count(plain, `"Pulsos: "`) != 1 {
		t.Fatal("pinned counter source changed")
	}
	menu := strings.Replace(plain[:end], `"Pulsos: "`, `"Count "`, 1) + `
    public boolean onCreateOptionsMenu(Menu menu) {
        menu.add(0, 5, 0, "Hidden guest item").setVisible(false);
        menu.add(0, 7, 0, "Guest action " + pulsos);
        menu.add(0, 9, 0, "Disabled guest item").setEnabled(false);
        return true;
    }

    public boolean onOptionsItemSelected(MenuItem item) {
        if (item.getItemId() == 7) {
            total.setText("MENU_OK " + pulsos);
            return true;
        }
        total.setText("ANDROID_MENU_UNEXPECTED");
        return false;
    }
}
`
	for name, source := range map[string]string{"menu.apk": menu, "plain.apk": plain} {
		dex := dexDeFuentes(t, fuenteJava{nombre: "R.java", contenido: rContador(t)},
			fuenteJava{nombre: "MainActivity.java", contenido: source})
		manifest, err := escribeAXML(manifiestoDelContador())
		if err != nil {
			t.Fatal(err)
		}
		layout, err := escribeAXML(layoutDelContador())
		if err != nil {
			t.Fatal(err)
		}
		arsc, err := escribeTablaRecursos(tablaDelContador())
		if err != nil {
			t.Fatal(err)
		}
		apk := zipDeEntradas(t, map[string][]byte{
			"AndroidManifest.xml": manifest, "res/layout/main.xml": layout,
			"resources.arsc": arsc, "classes.dex": dex,
		})
		if err := os.WriteFile(filepath.Join(out, name), apk, 0600); err != nil {
			t.Fatal(err)
		}
	}
}
