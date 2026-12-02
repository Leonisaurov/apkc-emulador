package main

import "testing"

func TestListContainsBuscaElementosModelados(t *testing.T) {
	m := nuevaMaquina(&programaDalvik{dex: &dexFile{}, clases: map[string]*claseDalvik{}}, nil)
	lista := &objetoDalvik{clase: "Ljava/util/ArrayList;", campos: map[string]any{}, lista: []any{
		cadenaObjeto("itemId"), cadenaObjeto("other"),
	}}
	candidatos := []string{"Ljava/util/List;", "Ljava/util/ArrayList;"}

	for _, tc := range []struct {
		valor string
		want  int32
	}{{"itemId", 1}, {"missing", 0}} {
		got, ok, err := m.intentaStub(candidatos, "contains", "(Ljava/lang/Object;)Z",
			[]any{cadenaObjeto(tc.valor)}, lista)
		if err != nil || !ok || got != tc.want {
			t.Errorf("List.contains(%q) = %v, ok=%v err=%v; want %d", tc.valor, got, ok, err, tc.want)
		}
	}
}
