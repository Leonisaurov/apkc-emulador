package main

import (
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"os"
	"strings"
	"testing"
)

// El XML se reutiliza literalmente en Chromium.
const fixtureFilaRTLXML = `<LinearLayout xmlns:android="http://schemas.android.com/apk/res/android" xmlns:tools="http://schemas.android.com/tools" android:layout_width="match_parent" android:layout_height="match_parent" android:orientation="vertical" android:background="#ffffff" android:layoutDirection="rtl">
<LinearLayout android:layout_width="300dp" android:layout_height="48dp" android:orientation="horizontal" android:paddingLeft="10dp" android:paddingRight="6dp" >
<TextView android:layout_width="30dp" android:layout_height="44dp" android:textSize="16sp" android:textColor="#000000" android:text="A0" android:gravity="left" android:layout_marginLeft="2dp" android:layout_marginRight="4dp" />
<TextView android:layout_width="60dp" android:layout_height="44dp" android:textSize="16sp" android:textColor="#000000" android:text="B0" android:gravity="left" android:layout_marginLeft="5dp" android:layout_marginRight="7dp" />
<TextView android:layout_width="40dp" android:layout_height="44dp" android:textSize="16sp" android:textColor="#000000" android:text="C0" android:gravity="left" android:layout_marginStart="3dp" android:layout_marginEnd="9dp" />
</LinearLayout>
<LinearLayout android:layout_width="300dp" android:layout_height="48dp" android:orientation="horizontal" android:paddingLeft="10dp" android:paddingRight="6dp" android:gravity="start|top">
<TextView android:layout_width="30dp" android:layout_height="44dp" android:textSize="16sp" android:textColor="#000000" android:text="A1" android:gravity="left" android:layout_marginLeft="2dp" android:layout_marginRight="4dp" />
<TextView android:layout_width="60dp" android:layout_height="44dp" android:textSize="16sp" android:textColor="#000000" android:text="B1" android:gravity="left" android:layout_marginLeft="5dp" android:layout_marginRight="7dp" />
<TextView android:layout_width="40dp" android:layout_height="44dp" android:textSize="16sp" android:textColor="#000000" android:text="C1" android:gravity="left" android:layout_marginStart="3dp" android:layout_marginEnd="9dp" />
</LinearLayout>
<LinearLayout android:layout_width="300dp" android:layout_height="48dp" android:orientation="horizontal" android:paddingLeft="10dp" android:paddingRight="6dp" android:gravity="end|top">
<TextView android:layout_width="30dp" android:layout_height="44dp" android:textSize="16sp" android:textColor="#000000" android:text="A2" android:gravity="left" android:layout_marginLeft="2dp" android:layout_marginRight="4dp" />
<TextView android:layout_width="60dp" android:layout_height="44dp" android:textSize="16sp" android:textColor="#000000" android:text="B2" android:gravity="left" android:layout_marginLeft="5dp" android:layout_marginRight="7dp" />
<TextView android:layout_width="40dp" android:layout_height="44dp" android:textSize="16sp" android:textColor="#000000" android:text="C2" android:gravity="left" android:layout_marginStart="3dp" android:layout_marginEnd="9dp" />
</LinearLayout>
<LinearLayout android:layout_width="300dp" android:layout_height="48dp" android:orientation="horizontal" android:paddingLeft="10dp" android:paddingRight="6dp" android:gravity="left|top">
<TextView android:layout_width="30dp" android:layout_height="44dp" android:textSize="16sp" android:textColor="#000000" android:text="A3" android:gravity="left" android:layout_marginLeft="2dp" android:layout_marginRight="4dp" />
<TextView android:layout_width="60dp" android:layout_height="44dp" android:textSize="16sp" android:textColor="#000000" android:text="B3" android:gravity="left" android:layout_marginLeft="5dp" android:layout_marginRight="7dp" />
<TextView android:layout_width="40dp" android:layout_height="44dp" android:textSize="16sp" android:textColor="#000000" android:text="C3" android:gravity="left" android:layout_marginStart="3dp" android:layout_marginEnd="9dp" />
</LinearLayout>
<LinearLayout android:layout_width="300dp" android:layout_height="48dp" android:orientation="horizontal" android:paddingLeft="10dp" android:paddingRight="6dp" android:gravity="right|top">
<TextView android:layout_width="30dp" android:layout_height="44dp" android:textSize="16sp" android:textColor="#000000" android:text="A4" android:gravity="left" android:layout_marginLeft="2dp" android:layout_marginRight="4dp" />
<TextView android:layout_width="60dp" android:layout_height="44dp" android:textSize="16sp" android:textColor="#000000" android:text="B4" android:gravity="left" android:layout_marginLeft="5dp" android:layout_marginRight="7dp" />
<TextView android:layout_width="40dp" android:layout_height="44dp" android:textSize="16sp" android:textColor="#000000" android:text="C4" android:gravity="left" android:layout_marginStart="3dp" android:layout_marginEnd="9dp" />
</LinearLayout>
<LinearLayout android:layout_width="300dp" android:layout_height="48dp" android:orientation="horizontal" android:paddingLeft="10dp" android:paddingRight="6dp" android:gravity="center_horizontal|top">
<TextView android:layout_width="30dp" android:layout_height="44dp" android:textSize="16sp" android:textColor="#000000" android:text="A5" android:gravity="left" android:layout_marginLeft="2dp" android:layout_marginRight="4dp" />
<TextView android:layout_width="60dp" android:layout_height="44dp" android:textSize="16sp" android:textColor="#000000" android:text="B5" android:gravity="left" android:layout_marginLeft="5dp" android:layout_marginRight="7dp" />
<TextView android:layout_width="40dp" android:layout_height="44dp" android:textSize="16sp" android:textColor="#000000" android:text="C5" android:gravity="left" android:layout_marginStart="3dp" android:layout_marginEnd="9dp" />
</LinearLayout>
<LinearLayout android:layout_width="300dp" android:layout_height="48dp" android:orientation="horizontal" android:paddingLeft="10dp" android:paddingRight="6dp" android:layoutDirection="ltr">
<TextView android:layout_width="30dp" android:layout_height="44dp" android:textSize="16sp" android:textColor="#000000" android:text="A6" android:gravity="left" android:layout_marginLeft="2dp" android:layout_marginRight="4dp" />
<TextView android:layout_width="60dp" android:layout_height="44dp" android:textSize="16sp" android:textColor="#000000" android:text="B6" android:gravity="left" android:layout_marginLeft="5dp" android:layout_marginRight="7dp" />
<TextView android:layout_width="40dp" android:layout_height="44dp" android:textSize="16sp" android:textColor="#000000" android:text="C6" android:gravity="left" android:layout_marginStart="3dp" android:layout_marginEnd="9dp" />
</LinearLayout>
<LinearLayout android:layout_width="300dp" android:layout_height="48dp" android:orientation="horizontal" android:paddingLeft="10dp" android:paddingRight="6dp" android:layoutDirection="locale">
<TextView android:layout_width="30dp" android:layout_height="44dp" android:textSize="16sp" android:textColor="#000000" android:text="A7" android:gravity="left" android:layout_marginLeft="2dp" android:layout_marginRight="4dp" />
<TextView android:layout_width="60dp" android:layout_height="44dp" android:textSize="16sp" android:textColor="#000000" android:text="B7" android:gravity="left" android:layout_marginLeft="5dp" android:layout_marginRight="7dp" />
<TextView android:layout_width="40dp" android:layout_height="44dp" android:textSize="16sp" android:textColor="#000000" android:text="C7" android:gravity="left" android:layout_marginStart="3dp" android:layout_marginEnd="9dp" />
</LinearLayout>
<LinearLayout android:layout_width="300dp" android:layout_height="48dp" android:orientation="horizontal" android:paddingLeft="10dp" android:paddingRight="6dp" >
<TextView android:layout_width="30dp" android:layout_height="44dp" android:textSize="16sp" android:textColor="#000000" android:text="A8" android:gravity="left" android:layout_marginLeft="2dp" android:layout_marginRight="4dp" />
<TextView android:layout_width="60dp" android:layout_height="44dp" android:textSize="16sp" android:textColor="#000000" android:text="B8" android:gravity="left" android:layout_marginLeft="5dp" android:layout_marginRight="7dp" android:visibility="invisible"/>
<TextView android:layout_width="40dp" android:layout_height="44dp" android:textSize="16sp" android:textColor="#000000" android:text="C8" android:gravity="left" android:layout_marginStart="3dp" android:layout_marginEnd="9dp" />
</LinearLayout>
<LinearLayout android:layout_width="300dp" android:layout_height="48dp" android:orientation="horizontal" android:paddingLeft="10dp" android:paddingRight="6dp" >
<TextView android:layout_width="30dp" android:layout_height="44dp" android:textSize="16sp" android:textColor="#000000" android:text="A9" android:gravity="left" android:layout_marginLeft="2dp" android:layout_marginRight="4dp" />
<TextView android:layout_width="60dp" android:layout_height="44dp" android:textSize="16sp" android:textColor="#000000" android:text="B9" android:gravity="left" android:layout_marginLeft="5dp" android:layout_marginRight="7dp" android:visibility="gone"/>
<TextView android:layout_width="40dp" android:layout_height="44dp" android:textSize="16sp" android:textColor="#000000" android:text="C9" android:gravity="left" android:layout_marginStart="3dp" android:layout_marginEnd="9dp" />
</LinearLayout>
<LinearLayout android:layout_width="300dp" android:layout_height="48dp" android:orientation="horizontal" android:paddingLeft="10dp" android:paddingRight="6dp">
<TextView android:layout_width="30dp" android:layout_height="44dp" android:textSize="16sp" android:textColor="#000000" android:text="A10" android:gravity="left" android:layout_marginLeft="2dp" android:layout_marginRight="4dp"/>
<TextView android:layout_width="0dp" android:layout_weight="1" android:layout_height="44dp" android:textSize="16sp" android:textColor="#000000" android:text="B10" android:gravity="left" android:layout_marginLeft="5dp" android:layout_marginRight="7dp"/>
<TextView android:layout_width="0dp" android:layout_weight="2" android:layout_height="44dp" android:textSize="16sp" android:textColor="#000000" android:text="C10" android:gravity="left" android:layout_marginStart="3dp" android:layout_marginEnd="9dp"/>
</LinearLayout>
</LinearLayout>`

func TestFilaRTLModelo(t *testing.T) {
	d := xml.NewDecoder(strings.NewReader(fixtureFilaRTLXML))
	ids := map[string]uint32{"layout_width": idAttrLayoutWidth, "layout_height": idAttrLayoutHeight, "orientation": idAttrOrientation, "text": idAttrText, "gravity": idVistaGravity, "textSize": idVistaTextSize, "textColor": idVistaTextColor, "background": idVistaBackground,
		"paddingLeft": idVistaPaddingL, "paddingRight": idVistaPaddingR, "visibility": idVistaVisibility, "layout_weight": 16843137, "layout_margin": 16842998, "layout_marginLeft": 16842999, "layout_marginTop": 16843000, "layout_marginRight": 16843001, "layout_marginBottom": 16843002, "layout_marginStart": 16843701, "layout_marginEnd": 16843702, "layout_marginHorizontal": 16844091, "layout_marginVertical": 16844092}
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
					} else if a.Value == "horizontal" {
						at.tipo = tipoEnteroDec
						at.datos = 0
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
	if out := os.Getenv("APKC_FILA_RTL_MODELO_LEGACY"); out != "" {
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

	if out := os.Getenv("APKC_FILA_RTL_MODELO"); out != "" {
		b, e := json.Marshal(m)
		if e != nil {
			t.Fatal(e)
		}
		if e = os.WriteFile(out, b, 0600); e != nil {
			t.Fatal(e)
		}
	}
	if len(m.Raiz.Hijos) != 11 || len(legacy.Raiz.Hijos) != 11 {
		t.Fatal("filas perdidas")
	}
	want := [][3]int{{260, 191, 143}, {260, 191, 143}, {136, 67, 19}, {136, 67, 19}, {260, 191, 143}, {198, 129, 81}, {12, 51, 121}, {12, 51, 121}, {260, 191, 143}, {260, -1, 215}, {260, 177, 19}}
	compat := [][3]int{{12, 51, 121}, {12, 51, 121}, {136, 175, 245}, {12, 51, 121}, {136, 175, 245}, {74, 113, 183}, {12, 51, 121}, {12, 51, 121}, {12, 51, 121}, {12, -1, 49}, {12, 51, 135}}
	for _, esc := range []struct {
		m    *modeloVista
		want [][3]int
	}{{m, want}, {legacy, compat}} {
		for i, row := range esc.m.Raiz.Hijos {
			if row.Rect != (rectVista{X: 0, Y: i * 48, Ancho: 300, Alto: 48}) {
				t.Fatalf("fila %d: rect %+v", i, row.Rect)
			}
			if len(row.Hijos) != 3 {
				t.Fatalf("hijos perdidos en %d", i)
			}
			for j, n := range row.Hijos {
				if n.Texto != fmt.Sprintf("%c%d", 'A'+j, i) {
					t.Fatalf("identidad %d/%d: %s", i, j, n.Texto)
				}
				x := esc.want[i][j]
				if x < 0 {
					if n.Rect != (rectVista{}) {
						t.Fatalf("GONE %v", n.Rect)
					}
					continue
				}
				ancho := []int{30, 60, 40}[j]
				if i == 10 {
					ancho = []int{30, 74, 150}[j]
				}
				if n.Rect != (rectVista{X: x, Y: i * 48, Ancho: ancho, Alto: 44}) {
					t.Fatalf("fila %d/%d rect %+v, x=%d", i, j, n.Rect, x)
				}
			}
		}
	}
}
