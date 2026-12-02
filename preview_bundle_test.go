package main

import "testing"

func TestBundleConstructorInitializesAndCopiesValues(t *testing.T) {
	m := nuevaMaquina(&programaDalvik{dex: &dexFile{}, clases: map[string]*claseDalvik{}}, nil)
	candidatos := []string{"Landroid/os/Bundle;"}
	original := &objetoDalvik{clase: "Landroid/os/Bundle;", campos: map[string]any{}}
	if _, ok, err := m.intentaStub(candidatos, "<init>", "()V", nil, original); !ok || err != nil {
		t.Fatalf("Bundle() no se atendió: ok=%v err=%v", ok, err)
	}
	if original.bundle == nil {
		t.Fatal("Bundle() dejó nulo su almacenamiento")
	}
	if _, ok, err := m.intentaStub(candidatos, "putInt", "(Ljava/lang/String;I)V",
		[]any{cadenaObjeto("itemId"), int32(7)}, original); !ok || err != nil {
		t.Fatalf("Bundle.putInt no se atendió: ok=%v err=%v", ok, err)
	}
	if got, ok, err := m.intentaStub(candidatos, "getInt", "(Ljava/lang/String;)I",
		[]any{cadenaObjeto("itemId")}, original); !ok || err != nil || got != int32(7) {
		t.Fatalf("Bundle.getInt(itemId)=%v, ok=%v err=%v; esperado 7", got, ok, err)
	}
	boxed, ok, err := m.intentaStub(candidatos, "get", "(Ljava/lang/String;)Ljava/lang/Object;",
		[]any{cadenaObjeto("itemId")}, original)
	if !ok || err != nil {
		t.Fatalf("Bundle.get(itemId) no se atendió: ok=%v err=%v", ok, err)
	}
	if integer, ok := boxed.(*objetoDalvik); !ok || integer.clase != "Ljava/lang/Integer;" ||
		integer.campos["Ljava/lang/Integer;.value"] != int32(7) {
		t.Fatalf("Bundle.get no devolvió Integer(7): %#v", boxed)
	}
	for _, tc := range []struct {
		key  string
		want int32
	}{{"itemId", 1}, {"missing", 0}} {
		got, ok, err := m.intentaStub(candidatos, "containsKey", "(Ljava/lang/String;)Z",
			[]any{cadenaObjeto(tc.key)}, original)
		if !ok || err != nil || got != tc.want {
			t.Errorf("Bundle.containsKey(%q)=%v, ok=%v err=%v; esperado %d", tc.key, got, ok, err, tc.want)
		}
	}

	copia := &objetoDalvik{clase: "Landroid/os/Bundle;", campos: map[string]any{}}
	if _, ok, err := m.intentaStub(candidatos, "<init>", "(Landroid/os/Bundle;)V",
		[]any{original}, copia); !ok || err != nil {
		t.Fatalf("Bundle(Bundle) no se atendió: ok=%v err=%v", ok, err)
	}
	if got := copia.bundle["itemId"]; got != int32(7) {
		t.Fatalf("Bundle(Bundle) copió itemId=%#v; se esperaba 7", got)
	}
	copia.bundle["itemId"] = int32(8)
	if got := original.bundle["itemId"]; got != int32(7) {
		t.Fatalf("la copia comparte el almacenamiento del origen: itemId=%#v", got)
	}
	mezcla := &objetoDalvik{clase: "Landroid/os/Bundle;", campos: map[string]any{}}
	if _, ok, err := m.intentaStub(candidatos, "<init>", "()V", nil, mezcla); !ok || err != nil {
		t.Fatalf("Bundle() para putAll no se atendió: ok=%v err=%v", ok, err)
	}
	if _, ok, err := m.intentaStub(candidatos, "putAll", "(Landroid/os/Bundle;)V",
		[]any{original}, mezcla); !ok || err != nil {
		t.Fatalf("Bundle.putAll no se atendió: ok=%v err=%v", ok, err)
	}
	if got := mezcla.bundle["itemId"]; got != int32(7) {
		t.Fatalf("Bundle.putAll copió itemId=%#v; se esperaba 7", got)
	}
}
