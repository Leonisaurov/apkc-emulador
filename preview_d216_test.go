package main

import "testing"

func TestD216AppendChar(t *testing.T) {
	m := maquinaConTiposDeForName()
	b := &objetoDalvik{clase: "Ljava/lang/StringBuilder;", campos: map[string]any{}}
	for _, step := range []struct {
		p string
		v any
	}{{"(Ljava/lang/String;)Ljava/lang/StringBuilder;", "androidx.work.impl"}, {"(C)Ljava/lang/StringBuilder;", int32(46)}, {"(Ljava/lang/String;)Ljava/lang/StringBuilder;", "WorkDatabase_Impl"}, {"(C)Ljava/lang/StringBuilder;", int32(0x00e9)}, {"(I)Ljava/lang/StringBuilder;", int32(46)}} {
		got, ok, err := m.intentaStub([]string{"Ljava/lang/StringBuilder;"}, "append", step.p, []any{step.v}, b)
		if err != nil || !ok || got != b {
			t.Fatalf("append %s got %v %v %v", step.p, got, ok, err)
		}
	}
	if got := b.cadena.String(); got != "androidx.work.impl.WorkDatabase_Implé46" {
		t.Fatal(got)
	}
}
func TestD216ForNameLoader(t *testing.T) {
	m := maquinaConTiposDeForName()
	const proto = "(Ljava/lang/String;ZLjava/lang/ClassLoader;)Ljava/lang/Class;"
	const name = "com.godot.game.GodotApp"
	desc := "Lcom/godot/game/GodotApp;"
	call := func(n string, init int32, loader any) (any, error) {
		t.Helper()
		v, ok, err := m.intentaStub([]string{"Ljava/lang/Class;"}, "forName", proto, []any{n, init, loader}, nil)
		if !ok {
			t.Fatal("not handled")
		}
		return v, err
	}
	loader := m.classLoaderSintetico()
	v, e := call(name, 0, loader)
	if e != nil || v != m.clasePrimitiva(desc) || m.prog.clases[desc].clinitEstado != 0 {
		t.Fatalf("load only: %v %v", v, e)
	}
	v, e = call(name, 1, loader)
	if e != nil || v != m.clasePrimitiva(desc) || m.prog.clases[desc].clinitEstado != 2 {
		t.Fatalf("initialize: %v %v", v, e)
	}
	for _, tc := range []struct {
		name   string
		loader any
	}{{name, nil}, {name, &objetoDalvik{clase: "Ljava/lang/ClassLoader;"}}, {"not.present.Missing", loader}} {
		if v, e := call(tc.name, 0, tc.loader); v != nil || e == nil {
			t.Fatalf("accepted unresolved class: %v %v", v, e)
		}
	}
	if v, e := call("java.lang.String", 0, nil); e != nil || v != m.clasePrimitiva("Ljava/lang/String;") {
		t.Fatalf("bootstrap: %v %v", v, e)
	}
}
