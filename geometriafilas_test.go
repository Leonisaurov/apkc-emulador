package main

// La distorsión visible de ApkShare: el root del layout de fila declara match_parent, y el modelo
// medía cada fila con el alto entero del ListView (336 dp) en vez del alto de su contenido. Las seis
// filas quedaban en y=64, 400, 736… y el texto salía de pantalla. ART mide las filas de un AdapterView
// con UNSPECIFIED en la altura cuando LayoutParams.height es match_parent, así que la fila toma el
// alto de su contenido y se apila contigua. Esta prueba falsa esa geometría desde el APK, sin tocar
// el pintor ni inventar filas.

import "testing"

// layoutDeLaListaGeometria es la pantalla de ApkShare en miniatura: un ListView de 336 dp.
func layoutDeLaListaGeometria() documentoAXML {
	m := layoutDeLaLista()
	lista := m.raiz.hijos[0]
	for i, a := range lista.attrs {
		if a.nombre == "layout_height" {
			lista.attrs[i].datos = 336
		}
	}
	return m
}

// layoutDeLaFilaGeometria replica el root match_parent de ApkShare: un icono de 40 dp y un texto
// a su lado, los dos centrados verticalmente dentro de la fila.
func layoutDeLaFilaGeometria() documentoAXML {
	return documentoAXML{
		ns:   []declaracionNS{{prefijo: "android", uri: uriAndroid, linea: 2}},
		utf8: true,
		raiz: &elementoEscribir{
			nombre: "LinearLayout",
			linea:  2,
			attrs: []atributoEscribir{
				{ns: "android", nombre: "orientation", id: 0x010100c4, tipo: tipoEnteroDec, datos: 0},
				{ns: "android", nombre: "layout_width", id: 0x010100f4, tipo: tipoEnteroDec, datos: 0xffffffff},
				{ns: "android", nombre: "layout_height", id: 0x010100f5, tipo: tipoEnteroDec, datos: 0xffffffff},
			},
			hijos: []*elementoEscribir{
				{
					nombre: "View",
					linea:  4,
					attrs: []atributoEscribir{
						{ns: "android", nombre: "layout_width", id: 0x010100f4, tipo: tipoEnteroDec, datos: 40},
						{ns: "android", nombre: "layout_height", id: 0x010100f5, tipo: tipoEnteroDec, datos: 40},
						{ns: "android", nombre: "layout_gravity", id: idAttrLayoutGravity,
							tipo: tipoEnteroHex, datos: 0x10},
					},
				},
				{
					nombre: "TextView",
					linea:  6,
					attrs: []atributoEscribir{
						{ns: "android", nombre: "id", id: 0x010100d0, tipo: tipoReferencia, datos: 0x7f010001},
						{ns: "android", nombre: "layout_width", id: 0x010100f4, tipo: tipoEnteroDec, datos: 0xfffffffe},
						{ns: "android", nombre: "layout_height", id: 0x010100f5, tipo: tipoEnteroDec, datos: 0xfffffffe},
						{ns: "android", nombre: "layout_gravity", id: idAttrLayoutGravity,
							tipo: tipoEnteroHex, datos: 0x10},
						{ns: "android", nombre: "text", id: 0x0101014f, tipo: tipoCadena, texto: "fila"},
					},
				},
			},
		},
	}
}

// fuenteAdaptadorSeisFilas devuelve seis filas reales del adaptador, con el mismo getView que el
// adaptador de la prueba de aceptación E2. Sustituye el texto para que cada fila sea distinta.
const fuenteAdaptadorSeisFilas = `package com.hola.listas;

import android.app.*;
import android.view.*;
import android.widget.*;

public class Adaptador extends BaseAdapter {
    private Activity duenio;

    public Adaptador(Activity contexto) {
        duenio = contexto;
    }

    public int getCount() {
        return 6;
    }

    public Object getItem(int posicion) {
        return "Paquete " + posicion;
    }

    public long getItemId(int posicion) {
        return posicion;
    }

    public View getView(int posicion, View convertida, ViewGroup padre) {
        View fila = duenio.getLayoutInflater().inflate(R.layout.fila, padre, false);
        TextView nombre = (TextView) fila.findViewById(R.id.nombre);
        nombre.setText("Fila " + posicion + ": " + getItem(posicion));
        return fila;
    }
}
`

func apkDeListaConFilasMatchParent(t *testing.T) []byte {
	t.Helper()
	manifiesto, err := escribeAXML(manifiestoDeListas())
	if err != nil {
		t.Fatalf("el manifiesto: %v", err)
	}
	main, err := escribeAXML(layoutDeLaListaGeometria())
	if err != nil {
		t.Fatalf("el layout main: %v", err)
	}
	fila, err := escribeAXML(layoutDeLaFilaGeometria())
	if err != nil {
		t.Fatalf("el layout fila: %v", err)
	}
	tabla := tablaDeListas()
	arsc, err := escribeTablaRecursos(tabla)
	if err != nil {
		t.Fatalf("la tabla: %v", err)
	}
	r, err := rDeTabla(tabla)
	if err != nil {
		t.Fatalf("el R.java: %v", err)
	}
	return zipDeEntradas(t, map[string][]byte{
		"AndroidManifest.xml": manifiesto,
		"resources.arsc":      arsc,
		"res/layout/main.xml": main,
		"res/layout/fila.xml": fila,
		"classes.dex": dexDeFuentes(t,
			fuenteJava{nombre: "R.java", contenido: r},
			fuenteJava{nombre: "MainActivity.java", contenido: fuenteMainListas},
			fuenteJava{nombre: "Adaptador.java", contenido: fuenteAdaptadorSeisFilas}),
	})
}

// TestLasFilasDelAdaptadorSeApilanDentroDeLaPantalla falsa la geometría visible: seis filas de un
// root match_parent no pueden medir 336 dp cada una; tienen que medir su contenido, apilarse sin
// huecos y dejar el texto de todas dentro de la pantalla.
func TestLasFilasDelAdaptadorSeApilanDentroDeLaPantalla(t *testing.T) {
	modelo, err := modeloVistaDeAPKConPulsos(apkDeListaConFilasMatchParent(t), "", true, nil)
	if err != nil {
		t.Fatalf("el apk con filas match_parent no se lee: %v", err)
	}
	if modelo.Raiz == nil || len(modelo.Raiz.Hijos) == 0 {
		t.Fatal("el modelo no trae la lista")
	}
	lista := modelo.Raiz.Hijos[0]
	if lista.Tipo != "ListView" || len(lista.Hijos) != 6 {
		t.Fatalf("la lista no trae seis filas: %s, %d", lista.Tipo, len(lista.Hijos))
	}
	rects := make([]rectVista, 0, len(lista.Hijos))
	for _, fila := range lista.Hijos {
		rects = append(rects, fila.Rect)
	}
	t.Logf("lista=%+v; rects de las seis filas=%v", lista.Rect, rects)
	alto := lista.Hijos[0].Rect.Alto
	if alto <= 0 || alto >= lista.Rect.Alto {
		t.Fatalf("la primera fila mide %d y la lista %d: se midió el contenedor, no el contenido",
			alto, lista.Rect.Alto)
	}
	for i, fila := range lista.Hijos {
		esperadoY := lista.Rect.Y + i*alto
		if fila.Rect.Y != esperadoY {
			t.Errorf("la fila %d está en y=%d y debería estar en y=%d (alto %d)",
				i, fila.Rect.Y, esperadoY, alto)
		}
		if fila.Rect.Alto != alto {
			t.Errorf("la fila %d mide %d y las demás %d", i, fila.Rect.Alto, alto)
		}
		if len(fila.Hijos) != 2 {
			t.Fatalf("la fila %d no trae icono y texto: %+v", i, fila.Hijos)
		}
		icono, texto := fila.Hijos[0], fila.Hijos[1]
		if icono.Rect.Y != fila.Rect.Y+(alto-icono.Rect.Alto)/2 {
			t.Errorf("el icono de la fila %d está en y=%d, no centrado en %d+%d",
				i, icono.Rect.Y, fila.Rect.Y, alto)
		}
		if texto.Rect.Y != fila.Rect.Y+(alto-texto.Rect.Alto)/2 {
			t.Errorf("el texto de la fila %d está en y=%d, no centrado en %d+%d",
				i, texto.Rect.Y, fila.Rect.Y, alto)
		}
		if fondo := texto.Rect.Y + texto.Rect.Alto; fondo > dpPantallaAlto {
			t.Errorf("el texto de la fila %d acaba en y=%d, fuera de la pantalla de %d dp",
				i, fondo, dpPantallaAlto)
		}
		if texto.TextoDinamico == "" {
			t.Errorf("la fila %d no trae el texto que escribió el getView", i)
		}
	}
}
