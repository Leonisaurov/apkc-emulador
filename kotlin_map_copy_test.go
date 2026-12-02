package main

import "testing"

func TestKotlinToMapCopiaEntradasSinPerderIdentidades(t *testing.T) {
	entry := &objetoDalvik{clase: "Lfixture/Navigator;", campos: map[string]any{}}
	origen := &objetoDalvik{clase: "Ljava/util/LinkedHashMap;", campos: map[string]any{
		"mapa.datos": map[string]any{"composable": entry},
	}}
	m := nuevaMaquina(&programaDalvik{dex: &dexFile{}, clases: map[string]*claseDalvik{}}, nil)
	ref := &dexMethod{owner: "Lkotlin/collections/MapsKt;", name: "toMap",
		proto: dexProto{params: []string{"Ljava/util/Map;"}, returnType: "Ljava/util/Map;"}}

	value, ok, err := m.atiendeCopiaMapaKotlin(ref, []any{origen})
	if err != nil || !ok {
		t.Fatalf("MapsKt.toMap: ok=%v err=%v", ok, err)
	}
	copia, ok := value.(*objetoDalvik)
	if !ok || copia == nil || copia == origen {
		t.Fatalf("toMap returned %#v; want an independent map", value)
	}
	datos := datosDelMapa(copia)
	if len(datos) != 1 || datos["composable"] != entry {
		t.Fatalf("copied entries = %#v; want the original navigator identity", datos)
	}
}
