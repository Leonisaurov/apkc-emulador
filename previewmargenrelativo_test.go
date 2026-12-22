package main

import (
	"encoding/json"
	"encoding/xml"
	"io"
	"os"
	"strings"
	"testing"
)

// El XML se reutiliza literalmente en Chromium.
const fixtureMargenRelativoXML = `<LinearLayout xmlns:android="http://schemas.android.com/apk/res/android" xmlns:tools="http://schemas.android.com/tools" android:layout_width="match_parent" android:layout_height="match_parent" android:orientation="vertical" android:background="#ffffff" android:layoutDirection="rtl">
<TextView android:layout_width="240dp" android:layout_height="44dp" android:textSize="16sp" android:textColor="#000000" android:text="Label" android:gravity="left" android:layout_marginStart="20dp" android:layout_marginEnd="6dp" android:layout_marginLeft="4dp" android:layout_marginRight="8dp"/>
<TextView android:layout_width="240dp" android:layout_height="44dp" android:textSize="16sp" android:textColor="#000000" android:text="Label" android:gravity="left" android:layoutDirection="ltr" android:layout_marginStart="20dp" android:layout_marginEnd="6dp" android:layout_marginLeft="4dp" android:layout_marginRight="8dp"/>
<TextView android:layout_width="240dp" android:layout_height="44dp" android:textSize="16sp" android:textColor="#000000" android:text="Label" android:gravity="left" android:layout_marginStart="0dp" android:layout_marginLeft="5dp" android:layout_marginRight="9dp"/>
<TextView android:layout_width="240dp" android:layout_height="44dp" android:textSize="16sp" android:textColor="#000000" android:text="Label" android:gravity="left" android:layout_marginEnd="15dp" android:layout_marginRight="8dp"/>
<TextView android:layout_width="240dp" android:layout_height="44dp" android:textSize="16sp" android:textColor="#000000" android:text="Label" android:gravity="left" android:layout_margin="12dp" android:layout_marginHorizontal="16dp" android:layout_marginVertical="18dp" android:layout_marginLeft="1dp" android:layout_marginRight="2dp" android:layout_marginTop="3dp" android:layout_marginBottom="4dp" android:layout_marginStart="25dp" android:layout_marginEnd="6dp"/>
<TextView android:layout_width="240dp" android:layout_height="44dp" android:textSize="16sp" android:textColor="#000000" android:text="Label" android:gravity="left" android:layout_marginHorizontal="14dp" android:layout_marginLeft="2dp" android:layout_marginRight="3dp" android:layout_marginVertical="9dp" android:layout_marginTop="1dp" android:layout_marginBottom="2dp" android:layout_marginStart="21dp" android:layout_marginEnd="0dp"/>
<TextView android:layout_width="240dp" android:layout_height="44dp" android:textSize="16sp" android:textColor="#000000" android:text="Label" android:gravity="left" android:layoutDirection="locale" android:layout_marginStart="20dp" android:layout_marginEnd="6dp" android:layout_marginLeft="4dp" android:layout_marginRight="8dp"/>
<TextView android:layout_width="240dp" android:layout_height="44dp" android:textSize="16sp" android:textColor="#000000" android:text="Label" android:gravity="left" android:layout_marginLeft="4dp" android:layout_marginRight="8dp" tools:layout_marginStart="90dp"/>
<TextView android:layout_width="240dp" android:layout_height="44dp" android:textSize="16sp" android:textColor="#000000" android:text="Label" android:gravity="left" android:layoutDirection="inherit" android:layout_marginStart="11dp" android:layout_marginEnd="3dp" android:layout_marginTop="7dp" android:layout_marginBottom="9dp"/>
<TextView android:layout_height="44dp" android:textSize="16sp" android:textColor="#000000" android:text="Label" android:gravity="left" android:layout_marginStart="9dp" android:layout_marginEnd="3dp" android:layout_width="match_parent"/>
<TextView android:layout_width="match_parent" android:layout_height="44dp" android:textSize="16sp" android:textColor="#000000" android:text="Label" android:gravity="left" android:layout_margin="-5dp" android:layout_marginHorizontal="-4dp" android:layout_marginVertical="-2dp" android:layout_marginLeft="2dp" android:layout_marginStart="-3dp" android:layout_marginEnd="5dp"/>
</LinearLayout>`

func TestMargenRelativoModelo(t *testing.T) {
	d := xml.NewDecoder(strings.NewReader(fixtureMargenRelativoXML))
	ids := map[string]uint32{"layout_width": idAttrLayoutWidth, "layout_height": idAttrLayoutHeight, "orientation": idAttrOrientation, "text": idAttrText, "gravity": idVistaGravity, "textSize": idVistaTextSize, "textColor": idVistaTextColor, "background": idVistaBackground,
		"layout_margin": 16842998, "layout_marginLeft": 16842999, "layout_marginTop": 16843000, "layout_marginRight": 16843001, "layout_marginBottom": 16843002, "layout_marginStart": 16843701, "layout_marginEnd": 16843702, "layout_marginHorizontal": 16844091, "layout_marginVertical": 16844092}
	for _, a := range atributosDireccionVista {
		ids[a.nombre] = a.id
	}
	var root *elementoEscribir
	var stack []*elementoEscribir
	for {
		tok, e := d.Token()
		if e == io.EOF {
			break
		}
		if e != nil {
			t.Fatal(e)
		}
		switch n := tok.(type) {
		case xml.StartElement:
			nodo := &elementoEscribir{nombre: n.Name.Local, linea: 1}
			for _, a := range n.Attr {
				if a.Name.Space != uriAndroid {
					continue
				}
				id, ok := ids[a.Name.Local]
				if !ok {
					t.Fatalf("atributo inesperado %s", a.Name.Local)
				}
				at := atributoEscribir{ns: "android", nombre: a.Name.Local, id: id, tipo: tipoCadena, texto: a.Value}
				switch a.Name.Local {
				case "layout_width", "layout_height":
					if a.Value == "match_parent" {
						at.tipo = tipoEnteroDec
						at.datos = 0xffffffff
					}
				case "orientation":
					if a.Value == "vertical" {
						at.tipo = tipoEnteroDec
						at.datos = 1
					}
				case "gravity":
					if bits, ok := bitsDeGravityDeTexto(a.Value); ok {
						at.tipo = tipoEnteroHex
						at.datos = uint32(bits)
					}
				default:
					for _, desc := range atributosDireccionVista {
						if a.Name.Local == desc.nombre {
							for i, name := range desc.nombres {
								if a.Value == name {
									at.tipo = tipoEnteroDec
									at.datos = uint32(i)
									break
								}
							}
						}
					}
				}
				nodo.attrs = append(nodo.attrs, at)
			}
			if len(stack) == 0 {
				root = nodo
			} else {
				p := stack[len(stack)-1]
				p.hijos = append(p.hijos, nodo)
			}
			stack = append(stack, nodo)
		case xml.EndElement:
			stack = stack[:len(stack)-1]
		}
	}
	layout := documentoAXML{ns: []declaracionNS{{prefijo: "android", uri: uriAndroid, linea: 1}}, utf8: true, raiz: root}
	legacy, e := modeloVistaDeAPK(apkConLayout(t, layout), "")
	if e != nil {
		t.Fatal(e)
	}
	if legacy.SoporteRTL == nil || *legacy.SoporteRTL {
		t.Fatal("sin soporte declarado la app no admite RTL")
	}
	if out := os.Getenv("APKC_MARGEN_MODELO_LEGACY"); out != "" {
		b, e := json.Marshal(legacy)
		if e != nil {
			t.Fatal(e)
		}
		if e = os.WriteFile(out, b, 0600); e != nil {
			t.Fatal(e)
		}
	}
	manifest := manifiestoDelStudio()
	for _, h := range manifest.raiz.hijos {
		if h.nombre == "application" {
			h.attrs = append(h.attrs, atributoEscribir{ns: "android", nombre: "supportsRtl", id: 0x010103af, tipo: tipoBooleano, datos: 0xffffffff})
		}
	}
	man, e := escribeAXML(manifest)
	if e != nil {
		t.Fatal(e)
	}
	axml, e := escribeAXML(layout)
	if e != nil {
		t.Fatal(e)
	}
	arsc, e := escribeTablaRecursos(tablaDelStudio())
	if e != nil {
		t.Fatal(e)
	}
	apk := zipDeEntradas(t, map[string][]byte{"AndroidManifest.xml": man, "res/layout/main.xml": axml, "resources.arsc": arsc})
	m, e := modeloVistaDeAPK(apk, "")
	if e != nil {
		t.Fatal(e)
	}
	if m.SoporteRTL == nil || !*m.SoporteRTL {
		t.Fatal("app compatible no publica soporte RTL")
	}

	if out := os.Getenv("APKC_MARGEN_MODELO"); out != "" {
		b, e := json.Marshal(m)
		if e != nil {
			t.Fatal(e)
		}
		if e = os.WriteFile(out, b, 0600); e != nil {
			t.Fatal(e)
		}
	}
	if len(m.Raiz.Hijos) != 11 || len(legacy.Raiz.Hijos) != 11 {
		t.Fatal("nodos perdidos")
	}
	want := []ladosVista{{Izq: 6, Der: 20}, {Izq: 20, Der: 6}, {}, {Izq: 15}, {Izq: 12, Der: 12, Arr: 12, Aba: 12}, {Der: 21, Arr: 9, Aba: 9}, {Izq: 4, Der: 8}, {Izq: 4, Der: 8}, {Izq: 3, Der: 11, Arr: 7, Aba: 9}, {Izq: 3, Der: 9}, {Izq: 5, Der: -3}}
	compat := []ladosVista{{Izq: 4, Der: 8}, {Izq: 4, Der: 8}, {Izq: 5, Der: 9}, {Der: 8}, {Izq: 12, Der: 12, Arr: 12, Aba: 12}, {Izq: 14, Der: 14, Arr: 9, Aba: 9}, {Izq: 4, Der: 8}, {Izq: 4, Der: 8}, {Izq: 11, Der: 3, Arr: 7, Aba: 9}, {Izq: 9, Der: 3}, {Izq: 2, Der: 5}}
	for _, esc := range []struct {
		m    *modeloVista
		want []ladosVista
	}{{m, want}, {legacy, compat}} {
		y := 0
		for i, n := range esc.m.Raiz.Hijos {
			m := esc.want[i]
			if n.Margen == nil || *n.Margen != m {
				t.Fatalf("fila %d: margen %+v != %+v", i, n.Margen, m)
			}
			y += m.Arr
			ancho := 240
			if i >= 9 {
				ancho = 360 - m.Izq - m.Der
			}
			if n.Rect != (rectVista{X: m.Izq, Y: y, Ancho: ancho, Alto: 44}) {
				t.Fatalf("fila %d rect %+v != (%d,%d,%d,44)", i, n.Rect, m.Izq, y, ancho)
			}
			y += 44 + m.Aba
		}
	}
}
