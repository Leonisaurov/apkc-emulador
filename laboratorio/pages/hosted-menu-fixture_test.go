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
		if name == "plain.apk" {
			m := manifiestoDelContador()
			m.raiz.attrs[0].texto = "com.hola.etiqueta"
			app := m.raiz.hijos[0]
			app.attrs[0].tipo, app.attrs[0].datos = tipoReferencia, 0x7f030000
			actividad := app.hijos[0]
			actividad.attrs[0].texto = "com.hola.contador.MainActivity"
			actividad.attrs = append(actividad.attrs, atributoEscribir{
				ns: "android", nombre: "label", id: 0x01010001, tipo: tipoCadena, texto: "Otra etiqueta de actividad",
			})
			manifestEtiqueta, err := escribeAXML(m)
			if err != nil {
				t.Fatal(err)
			}
			res := tablaDelContador()
			res.nombrePaquete = "com.hola.etiqueta"
			res.global[1] = "Recursos <b>Ω</b>"
			arscEtiqueta, err := escribeTablaRecursos(res)
			if err != nil {
				t.Fatal(err)
			}
			apkEtiqueta := zipDeEntradas(t, map[string][]byte{
				"AndroidManifest.xml": manifestEtiqueta, "res/layout/main.xml": layout,
				"resources.arsc": arscEtiqueta, "classes.dex": dex,
			})
			if err := os.WriteFile(filepath.Join(out, "etiquetas.apk"), apkEtiqueta, 0600); err != nil {
				t.Fatal(err)
			}
		}

	}

	reload := filepath.Join(out, "reload")
	if err := os.Mkdir(reload, 0700); err != nil {
		t.Fatal(err)
	}
	counter := strings.Replace(plain, `"Pulsos: " + pulsos`, `"" + pulsos`, 1)
	if counter == plain {
		t.Fatal("counter label fixture changed")
	}
	for _, name := range []string{"original", "recursos", "codigo", "manifiesto", "paquete"} {
		source := counter
		manifest := manifiestoDelContador()
		layout := layoutDelContador()
		for i := range layout.raiz.hijos[0].attrs {
			a := &layout.raiz.hijos[0].attrs[i]
			if a.nombre == "text" {
				a.texto = "0"
			}
		}
		for i := range layout.raiz.hijos[1].attrs {
			a := &layout.raiz.hijos[1].attrs[i]
			if a.nombre == "text" {
				a.texto = "SUMAR"
				if name == "recursos" {
					a.texto = "CONTAR AHORA"
				}
			}
		}
		switch name {
		case "codigo":
			source = strings.Replace(source, "pulsos = pulsos + 1", "pulsos = pulsos + 7", 1)
			if source == counter {
				t.Fatal("counter mutation did not change source")
			}
		case "manifiesto":
			manifest = manifiestoConActividad(".OtherActivity")
		case "paquete":
			found := false
			for i := range manifest.raiz.attrs {
				attr := &manifest.raiz.attrs[i]
				if attr.nombre == "package" {
					attr.texto = "com.hola.otro"
					found = true
				}
			}
			if !found {
				t.Fatal("package mutation did not change manifest")
			}
		}
		dex := dexDeFuentes(t, fuenteJava{nombre: "R.java", contenido: rContador(t)},
			fuenteJava{nombre: "MainActivity.java", contenido: source})
		man, err := escribeAXML(manifest)
		if err != nil {
			t.Fatal(err)
		}
		body, err := escribeAXML(layout)
		if err != nil {
			t.Fatal(err)
		}
		res, err := escribeTablaRecursos(tablaDelContador())
		if err != nil {
			t.Fatal(err)
		}
		apk := zipDeEntradas(t, map[string][]byte{
			"AndroidManifest.xml": man, "res/layout/main.xml": body, "resources.arsc": res, "classes.dex": dex,
		})
		if err := os.WriteFile(filepath.Join(reload, name+".apk"), apk, 0600); err != nil {
			t.Fatal(err)
		}
	}
}

// Link only this authored layout against the built-in Android attribute IDs.
func TestEmitStandalonePaintFixture(t *testing.T) {
	out := os.Getenv("APKC_MENU_FIXTURES")
	if out == "" {
		t.Fatal("private destination missing")
	}
	match := valorEscribir{tipo: tipoEnteroDec, datos: 0xffffffff}
	marco := &marcoRecursos{
		ids: map[string]uint32{
			"attr/name": 0x01010003, "attr/id": 0x010100d0,
			"attr/layout_width": 0x010100f4, "attr/layout_height": 0x010100f5,
			"attr/compileSdkVersion": 0x01010572, "attr/compileSdkVersionCodename": 0x01010573,
		},
		valores: map[string]map[string]valorEscribir{
			"layout_width": {"match_parent": match}, "layout_height": {"match_parent": match},
		},
	}
	apk := apkConFuenteDibujoYMarco(t, fuenteLienzoPaintEstilo, marco)
	if err := os.WriteFile(filepath.Join(out, "paint.apk"), apk, 0600); err != nil {
		t.Fatal(err)
	}
}

func TestEmitStandaloneEditTextFixture(t *testing.T) {
	out := os.Getenv("APKC_MENU_FIXTURES")
	if out == "" {
		t.Fatal("private destination missing")
	}
	const source = `package com.hola.contador;
import android.app.*;
import android.content.DialogInterface;
import android.os.*;
import android.view.*;
import android.widget.*;

public class MainActivity extends Activity {
    TextView field;
    boolean searched;
    int openings;
    int cancellations;
    int dismissals;
    @Override public void onCreate(Bundle state) {
        super.onCreate(state);
        setContentView(R.layout.main);
        field = (TextView) findViewById(R.id.total);
        findViewById(R.id.pulsar).setOnClickListener(new View.OnClickListener() {
            public void onClick(View v) {
                final TextView result = (TextView) v;
                if (!searched) {
                    searched = true;
                    result.setText("RECEIVED " + field.getText());
                    return;
                }
                if (dismissals > 0) {
                    MainActivity.this.getSystemService("power");
                    result.setText("MODELED SERVICE");
                    return;
                }
                openings++;
                final Dialog d = new Dialog(MainActivity.this);
                d.requestWindowFeature(1);
                d.setContentView(R.layout.main);
                TextView detail = (TextView)d.findViewById(R.id.pulsar);
                detail.setText("GUEST DETAILS " + openings);
                d.setCanceledOnTouchOutside(true);
                d.setOnCancelListener(new DialogInterface.OnCancelListener() {
                    public void onCancel(DialogInterface dialog) { cancellations++; }
                });
                d.setOnDismissListener(new DialogInterface.OnDismissListener() {
                    public void onDismiss(DialogInterface dialog) {
                        dismissals++;
                        result.setText("OPEN " + openings + " CANCEL " + cancellations + " DISMISS " + dismissals);
                    }
                });
                d.show();
            }
        });
    }
}
`
	dex := dexDeFuentes(t, fuenteJava{nombre: "R.java", contenido: rContador(t)},
		fuenteJava{nombre: "MainActivity.java", contenido: source})
	layout := layoutDelContador()
	field, button := layout.raiz.hijos[0], layout.raiz.hijos[1]
	field.nombre = "EditText"
	for _, attr := range []*atributoEscribir{&field.attrs[4], &button.attrs[3]} {
		if attr.nombre != "text" {
			t.Fatal("pinned layout fixture changed")
		}
	}
	field.attrs[2].datos = 0xffffffff
	field.attrs[4].texto = "Edit here"
	button.attrs[3].texto = "SEARCH"
	manifest, err := escribeAXML(manifiestoDelContador())
	if err != nil {
		t.Fatal(err)
	}
	xml, err := escribeAXML(layout)
	if err != nil {
		t.Fatal(err)
	}
	arsc, err := escribeTablaRecursos(tablaDelContador())
	if err != nil {
		t.Fatal(err)
	}
	apk := zipDeEntradas(t, map[string][]byte{
		"AndroidManifest.xml": manifest, "res/layout/main.xml": xml,
		"resources.arsc": arsc, "classes.dex": dex,
	})
	if err := os.WriteFile(filepath.Join(out, "edittext.apk"), apk, 0600); err != nil {
		t.Fatal(err)
	}
}
