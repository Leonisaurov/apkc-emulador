package main

import (
	"encoding/json"
	"encoding/xml"
	"io"
	"os"
	"strings"
	"testing"
)

// A fixture shared verbatim with the Chromium XML designer test. Explicit
// paragraph and view directions deliberately disagree in some rows.
const fixtureDireccionXML = `<LinearLayout xmlns:android="http://schemas.android.com/apk/res/android" xmlns:tools="http://schemas.android.com/tools" android:layout_width="match_parent" android:layout_height="match_parent" android:orientation="vertical" android:background="#ffffff" android:layoutDirection="rtl">
<TextView android:layout_width="240dp" android:layout_height="64dp" android:paddingLeft="12dp" android:paddingRight="28dp" android:textSize="16sp" android:textColor="#000000" android:text="Label" android:textAlignment="viewStart"/>
<TextView android:layout_width="240dp" android:layout_height="64dp" android:paddingLeft="12dp" android:paddingRight="28dp" android:textSize="16sp" android:textColor="#000000" android:text="Label" android:textAlignment="viewEnd"/>
<TextView android:layout_width="240dp" android:layout_height="64dp" android:paddingLeft="12dp" android:paddingRight="28dp" android:textSize="16sp" android:textColor="#000000" android:text="Label" android:textAlignment="viewStart" android:layoutDirection="ltr"/>
<TextView android:layout_width="240dp" android:layout_height="64dp" android:paddingLeft="12dp" android:paddingRight="28dp" android:textSize="16sp" android:textColor="#000000" android:text="Label" android:gravity="start" android:textDirection="ltr"/>
<TextView android:layout_width="240dp" android:layout_height="64dp" android:paddingLeft="12dp" android:paddingRight="28dp" android:textSize="16sp" android:textColor="#000000" android:text="Label" android:gravity="start" android:textDirection="rtl" android:layoutDirection="ltr"/>
<TextView android:layout_width="240dp" android:layout_height="64dp" android:paddingLeft="12dp" android:paddingRight="28dp" android:textSize="16sp" android:textColor="#000000" android:text="Label" android:gravity="end" android:textDirection="firstStrong"/>
<TextView android:layout_width="240dp" android:layout_height="64dp" android:paddingLeft="12dp" android:paddingRight="28dp" android:textSize="16sp" android:textColor="#000000" android:text="Label" android:textAlignment="viewStart" android:layoutDirection="locale"/>
<TextView android:layout_width="240dp" android:layout_height="64dp" android:paddingLeft="12dp" android:paddingRight="28dp" android:textSize="16sp" android:textColor="#000000" android:text="Label" android:gravity="left" android:textAlignment="textEnd" android:textDirection="ltr"/>
<TextView android:layout_width="240dp" android:layout_height="64dp" android:paddingLeft="12dp" android:paddingRight="28dp" android:textSize="16sp" android:textColor="#000000" android:text="Label" tools:textAlignment="viewStart"/>
</LinearLayout>`

func TestDireccionTextoModelo(t *testing.T) {
	d := xml.NewDecoder(strings.NewReader(fixtureDireccionXML))
	ids := map[string]uint32{"layout_width": idAttrLayoutWidth, "layout_height": idAttrLayoutHeight, "orientation": idAttrOrientation, "text": idAttrText, "gravity": idVistaGravity, "textSize": idVistaTextSize, "textColor": idVistaTextColor, "background": idVistaBackground, "paddingLeft": idVistaPaddingL, "paddingRight": idVistaPaddingR}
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
	if out := os.Getenv("APKC_DIRECCION_MODELO_LEGACY"); out != "" {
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
	if m.Raiz.LayoutDirection != "rtl" || len(m.Raiz.Hijos) != 9 {
		t.Fatalf("raíz dirección: %+v", m.Raiz)
	}
	want := [][3]string{{"", "", "viewStart"}, {"", "", "viewEnd"}, {"ltr", "", "viewStart"}, {"", "ltr", ""}, {"ltr", "rtl", ""}, {"", "firstStrong", ""}, {"locale", "", "viewStart"}, {"", "ltr", "textEnd"}, {"", "", ""}}
	for i, v := range m.Raiz.Hijos {
		got := [3]string{v.LayoutDirection, v.TextDirection, v.TextAlignment}
		if got != want[i] {
			t.Fatalf("fila %d: %v != %v", i, got, want[i])
		}
		if v.Rect.Ancho != 240 || v.Rect.Alto != 64 {
			t.Fatalf("rect fila %d: %+v", i, v.Rect)
		}
	}
	if out := os.Getenv("APKC_DIRECCION_MODELO"); out != "" {
		b, e := json.Marshal(m)
		if e != nil {
			t.Fatal(e)
		}
		if e = os.WriteFile(out, b, 0600); e != nil {
			t.Fatal(e)
		}
	}
}
func TestDireccionTextoRuntimeDeclaraciones(t *testing.T) {
	n := &nodoVista{LayoutDirection: "rtl", TextDirection: "firstStrong", TextAlignment: "viewStart"}
	o := &objetoDalvik{campos: map[string]any{"vista.layoutDirectionD18": int32(2), "vista.textDirectionD18": int32(3), "vista.textAlignmentD18": int32(6), "vista.setGravity": int32(0x00800005)}}
	aplicaDireccionVistaD18(n, o)
	if n.LayoutDirection != "inherit" || n.TextDirection != "ltr" || n.TextAlignment != "viewEnd" || n.Gravity != "end" {
		t.Fatalf("declaraciones dinámicas: %+v", n)
	}
	// Unknown enums do not replace a verified declaration or guess from locale.
	o.campos["vista.layoutDirectionD18"] = int32(42)
	delete(o.campos, "vista.textDirectionD18")
	aplicaDireccionVistaD18(n, o)
	if n.LayoutDirection != "inherit" || n.TextDirection != "ltr" {
		t.Fatal("declaración inválida reemplazó dato")
	}
}
