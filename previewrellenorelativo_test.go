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
const fixtureRellenoRelativoXML = `<LinearLayout xmlns:android="http://schemas.android.com/apk/res/android" xmlns:tools="http://schemas.android.com/tools" android:layout_width="match_parent" android:layout_height="match_parent" android:orientation="vertical" android:background="#ffffff" android:layoutDirection="rtl" android:paddingStart="30dp" android:paddingEnd="10dp" android:paddingLeft="7dp" android:paddingRight="9dp" android:paddingTop="2dp">
<TextView android:layout_width="240dp" android:layout_height="64dp" android:textSize="16sp" android:textColor="#000000" android:text="Label" android:gravity="left" android:paddingStart="20dp" android:paddingEnd="6dp" android:paddingLeft="4dp" android:paddingRight="8dp"/>
<TextView android:layout_width="240dp" android:layout_height="64dp" android:textSize="16sp" android:textColor="#000000" android:text="Label" android:gravity="left" android:layoutDirection="ltr" android:paddingStart="20dp" android:paddingEnd="6dp" android:paddingLeft="4dp" android:paddingRight="8dp"/>
<TextView android:layout_width="240dp" android:layout_height="64dp" android:textSize="16sp" android:textColor="#000000" android:text="Label" android:gravity="left" android:paddingStart="0dp" android:paddingLeft="5dp" android:paddingRight="9dp"/>
<TextView android:layout_width="240dp" android:layout_height="64dp" android:textSize="16sp" android:textColor="#000000" android:text="Label" android:gravity="left" android:paddingEnd="15dp" android:paddingRight="8dp"/>
<TextView android:layout_width="240dp" android:layout_height="64dp" android:textSize="16sp" android:textColor="#000000" android:text="Label" android:gravity="left" android:padding="12dp" android:paddingHorizontal="16dp" android:paddingVertical="18dp" android:paddingLeft="1dp" android:paddingRight="2dp" android:paddingTop="3dp" android:paddingBottom="4dp" android:paddingStart="25dp" android:paddingEnd="6dp"/>
<TextView android:layout_width="240dp" android:layout_height="64dp" android:textSize="16sp" android:textColor="#000000" android:text="Label" android:gravity="left" android:paddingHorizontal="14dp" android:paddingLeft="2dp" android:paddingRight="3dp" android:paddingVertical="9dp" android:paddingTop="1dp" android:paddingBottom="2dp" android:paddingStart="21dp" android:paddingEnd="0dp"/>
<TextView android:layout_width="240dp" android:layout_height="64dp" android:textSize="16sp" android:textColor="#000000" android:text="Label" android:gravity="left" android:layoutDirection="locale" android:paddingStart="20dp" android:paddingEnd="6dp" android:paddingLeft="4dp" android:paddingRight="8dp"/>
<TextView android:layout_width="240dp" android:layout_height="64dp" android:textSize="16sp" android:textColor="#000000" android:text="Label" android:gravity="left" android:paddingLeft="4dp" android:paddingRight="8dp" tools:paddingStart="90dp"/>
<TextView android:layout_width="240dp" android:layout_height="64dp" android:textSize="16sp" android:textColor="#000000" android:text="Label" android:gravity="left" android:layoutDirection="inherit" android:paddingStart="11dp" android:paddingEnd="3dp" android:paddingTop="7dp" android:paddingBottom="9dp"/>
</LinearLayout>`

func TestRellenoRelativoModelo(t *testing.T) {
	d := xml.NewDecoder(strings.NewReader(fixtureRellenoRelativoXML))
	ids := map[string]uint32{"layout_width": idAttrLayoutWidth, "layout_height": idAttrLayoutHeight, "orientation": idAttrOrientation, "text": idAttrText, "gravity": idVistaGravity, "textSize": idVistaTextSize, "textColor": idVistaTextColor, "background": idVistaBackground, "paddingLeft": idVistaPaddingL, "paddingRight": idVistaPaddingR, "padding": idVistaPadding, "paddingHorizontal": idVistaPaddingH, "paddingVertical": idVistaPaddingV, "paddingStart": idVistaPaddingS, "paddingEnd": idVistaPaddingE, "paddingTop": idVistaPaddingT, "paddingBottom": idVistaPaddingB}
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
	if out := os.Getenv("APKC_RELLENO_MODELO_LEGACY"); out != "" {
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

	if len(m.Raiz.Hijos) != 9 || len(legacy.Raiz.Hijos) != 9 {
		t.Fatal("nodos perdidos")
	}
	want := []ladosVista{{Izq: 6, Der: 20}, {Izq: 20, Der: 6}, {Izq: 5, Der: 0}, {Izq: 15, Der: 8}, {Izq: 6, Der: 25, Arr: 12, Aba: 12}, {Izq: 0, Der: 21, Arr: 9, Aba: 9}, {Izq: 4, Der: 8}, {Izq: 4, Der: 8}, {Izq: 3, Der: 11, Arr: 7, Aba: 9}}
	compat := []ladosVista{{Izq: 4, Der: 8}, {Izq: 4, Der: 8}, {Izq: 5, Der: 9}, {Izq: 0, Der: 8}, {Izq: 12, Der: 12, Arr: 12, Aba: 12}, {Izq: 14, Der: 14, Arr: 9, Aba: 9}, {Izq: 4, Der: 8}, {Izq: 4, Der: 8}, {Izq: 11, Der: 3, Arr: 7, Aba: 9}}
	for _, esc := range []struct {
		m    *modeloVista
		want []ladosVista
		pad  ladosVista
		x    int
	}{{m, want, ladosVista{Izq: 10, Der: 30, Arr: 2}, 10}, {legacy, compat, ladosVista{Izq: 7, Der: 9, Arr: 2}, 7}} {
		if esc.m.Raiz.Padding == nil || *esc.m.Raiz.Padding != esc.pad {
			t.Fatalf("padding raíz %+v != %+v", esc.m.Raiz.Padding, esc.pad)
		}
		for i, n := range esc.m.Raiz.Hijos {
			if n.Padding == nil || *n.Padding != esc.want[i] {
				t.Fatalf("fila %d: padding %+v != %+v", i, n.Padding, esc.want[i])
			}
			if n.Rect != (rectVista{X: esc.x, Y: 2 + i*64, Ancho: 240, Alto: 64}) {
				t.Fatalf("fila %d: rect %+v", i, n.Rect)
			}
		}
	}
	if out := os.Getenv("APKC_RELLENO_MODELO"); out != "" {
		b, e := json.Marshal(m)
		if e != nil {
			t.Fatal(e)
		}
		if e = os.WriteFile(out, b, 0600); e != nil {
			t.Fatal(e)
		}
	}
}
func TestRellenoRelativoEstiloIDs(t *testing.T) {
	// IDs reales android.R.attr comprobados con SDK34: estilo también tiene
	// paddingStart/End aunque el elemento no los declare directamente.
	estilo := map[uint32]valor{
		0x010103b3: {tipo: tipoDimension, datos: 0x00001401},
		0x010103b4: {tipo: tipoDimension, datos: 0x00000701},
		0x0101053d: {tipo: tipoDimension, datos: 0x00000c01},
	}
	c := &contextoVista{}
	r := c.rellenoRelativoDe(&elementoLeido{}, estilo, ladosVista{})
	if r == nil || r.inicio == nil || *r.inicio != 20 || r.fin == nil || *r.fin != 7 || r.fisico.Izq != 12 {
		t.Fatalf("estilo relativo %+v", r)
	}
	n := &nodoVista{LayoutDirection: "rtl", padRelativo: r}
	soporte := true
	resuelveRellenosRelativos(n, &soporte, "")
	if n.pad.Izq != 7 || n.pad.Der != 20 {
		t.Fatalf("estilo resuelto %+v", n.pad)
	}
}
