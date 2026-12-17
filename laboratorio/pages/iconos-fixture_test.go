package main

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

func TestEmitBrowserIconFixtures(t *testing.T) {
	target := os.Getenv("ICON_FIXTURE_DIR")
	if target == "" {
		t.Skip()
	}
	ax := func(doc documentoAXML) []byte {
		p, e := escribeAXML(doc)
		if e != nil {
			t.Fatal(e)
		}
		return p
	}
	ar := func(tabla tablaEscribir) []byte {
		p, e := escribeTablaRecursos(tabla)
		if e != nil {
			t.Fatal(e)
		}
		return p
	}
	for j, p := range []string{"org.fixture.a", "org.fixture.b", "org.fixture.c"} {
		m := manifiestoDeListas()
		m.raiz.attrs[0].texto = p
		m.raiz.hijos[0].attrs = append(m.raiz.hijos[0].attrs, atributoEscribir{ns: "android", nombre: "icon", id: 0x01010002, tipo: tipoReferencia, datos: 0x7f030000})
		tabla := tablaDeListas()
		tabla.nombrePaquete = p
		tabla.nombresTipo = append(tabla.nombresTipo, "mipmap")
		tabla.global = append(tabla.global, "res/mipmap/icon.png")
		tabla.claves = append(tabla.claves, "icon")
		tabla.tipos = append(tabla.tipos, tipoEscribir{id: 3, specFlags: []uint32{0}, bloques: []bloqueEscribir{{entradas: []entradaEscribir{
			{clave: 5, valor: valorEscribir{tipo: tipoCadena, datos: 2}},
		}}}})
		g := bytes.NewBuffer(nil)
		if j < 2 {
			im := image.NewNRGBA(image.Rect(0, 0, 32, 32))
			pixel := []color.NRGBA{{R: 222, G: 17, B: 74, A: 255}, {R: 21, G: 91, B: 237, A: 255}}[j]
			for y := 0; y < 32; y++ {
				for x := 0; x < 32; x++ {
					im.SetNRGBA(x, y, pixel)
				}
			}
			if e := png.Encode(g, im); e != nil {
				t.Fatal(e)
			}
		} else {
			g.WriteString("malformed icon")
		}
		d := zipDeEntradas(t, map[string][]byte{"AndroidManifest.xml": ax(m), "resources.arsc": ar(tabla), "res/layout/main.xml": ax(layoutDeLaLista()), "res/layout/fila.xml": ax(layoutDeLaFila()), "res/mipmap/icon.png": g.Bytes(), "classes.dex": dexDeFuentes(t, fuenteJava{nombre: "MainActivity.java", contenido: "package " + p + "; import android.app.Activity; import android.os.Bundle; public class MainActivity extends Activity { public void onCreate(Bundle b){ super.onCreate(b); setContentView(0x7f020001); } }"})})
		if e := os.WriteFile(filepath.Join(target, p+".apk"), d, 0600); e != nil {
			t.Fatal(e)
		}
	}
	m := manifiestoDeListas()
	tabla := tablaDeListas()
	tabla.claves = append(tabla.claves, "app_icon")
	bi := &tabla.tipos[0]
	bi.specFlags = append(bi.specFlags, 0)
	bi.bloques[0].entradas = append([]entradaEscribir{{clave: 5, flags: 4, valor: valorEscribir{tipo: 0x12}}}, bi.bloques[0].entradas...)
	main := layoutDeLaLista()
	main.raiz.hijos[0].attrs[0].datos = 0x7f010001
	main.raiz.hijos[1].attrs[0].datos = 0x7f010003
	fila := layoutDeLaFila()
	fila.raiz.nombre = "LinearLayout"
	fila.raiz.attrs = []atributoEscribir{{ns: "android", nombre: "orientation", id: 0x010100c4, tipo: tipoEnteroDec, datos: 0}, {ns: "android", nombre: "layout_width", id: 0x010100f4, tipo: tipoEnteroDec, datos: 0xffffffff}, {ns: "android", nombre: "layout_height", id: 0x010100f5, tipo: tipoEnteroDec, datos: 0xfffffffe}}
	tx := &elementoEscribir{nombre: "TextView", linea: 4, attrs: []atributoEscribir{{ns: "android", nombre: "id", id: 0x010100d0, tipo: tipoReferencia, datos: 0x7f010002}, {ns: "android", nombre: "layout_width", id: 0x010100f4, tipo: tipoEnteroDec, datos: 0xfffffffe}, {ns: "android", nombre: "layout_height", id: 0x010100f5, tipo: tipoEnteroDec, datos: 40}}}
	im := &elementoEscribir{nombre: "ImageView", linea: 3, attrs: []atributoEscribir{{ns: "android", nombre: "id", id: 0x010100d0, tipo: tipoReferencia, datos: 0x7f010000}, {ns: "android", nombre: "layout_width", id: 0x010100f4, tipo: tipoEnteroDec, datos: 40}, {ns: "android", nombre: "layout_height", id: 0x010100f5, tipo: tipoEnteroDec, datos: 40}}}
	fila.raiz.hijos = []*elementoEscribir{im, tx}
	r, err := rDeTabla(tabla)
	if err != nil {
		t.Fatal(err)
	}
	src := `package com.hola.listas;
import android.app.*;import android.content.pm.*;import android.os.*;import android.view.*;import android.widget.*;import java.util.List;
public class MainActivity extends Activity {
public void onCreate(Bundle s) { super.onCreate(s); setContentView(R.layout.main);
ListView l=(ListView)findViewById(R.id.lista); l.setAdapter(new Adaptador(this)); }
}
class Adaptador extends BaseAdapter {
Activity a; PackageManager pm; List lista;
Adaptador(Activity a){this.a=a; pm=a.getPackageManager(); lista=pm.getInstalledPackages(0);}
public int getCount(){return lista.size();} public Object getItem(int p){return lista.get(p);}
public long getItemId(int i){return i;}
public View getView(int i, View c, ViewGroup p){ View v=a.getLayoutInflater().inflate(R.layout.fila,p,false);
PackageInfo pi=(PackageInfo)getItem(i); ApplicationInfo info=pi.applicationInfo; TextView n=(TextView)v.findViewById(R.id.nombre);
n.setText(info.packageName);ImageView im=(ImageView)v.findViewById(R.id.app_icon);
im.setImageDrawable(info.loadIcon(pm));return v;}
}`
	d := zipDeEntradas(t, map[string][]byte{"AndroidManifest.xml": ax(m), "resources.arsc": ar(tabla), "res/layout/main.xml": ax(main), "res/layout/fila.xml": ax(fila), "classes.dex": dexDeFuentes(t, fuenteJava{nombre: "R.java", contenido: r}, fuenteJava{nombre: "MainActivity.java", contenido: src})})
	if e := os.WriteFile(filepath.Join(target, "viewer.apk"), d, 0600); e != nil {
		t.Fatal(e)
	}
}
