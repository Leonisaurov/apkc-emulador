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

func TestD217IdentityMapSet(t *testing.T) {
	m := maquinaConTiposDeForName()
	call := func(r any, c, n, p string, args ...any) any {
		t.Helper()
		v, ok, e := m.intentaStub([]string{c}, n, p, args, r)
		if !ok || e != nil {
			t.Fatalf("%s%s: handled=%v err=%v", n, p, ok, e)
		}
		return v
	}
	bad := func(r any, c, n, p string, args ...any) {
		t.Helper()
		_, ok, e := m.intentaStub([]string{c}, n, p, args, r)
		if !ok || e == nil {
			t.Fatalf("%s%s accepted", n, p)
		}
	}
	const mapC = "Ljava/util/Map;"
	const idC = "Ljava/util/IdentityHashMap;"
	const setC = "Ljava/util/Set;"
	const coll = "Ljava/util/Collections;"
	const iter = "Ljava/util/Iterator;"
	mapObj := &objetoDalvik{clase: idC, campos: map[string]any{}}
	call(mapObj, idC, "<init>", "()V")
	mk := func() any { return call(nil, coll, "newSetFromMap", "(Ljava/util/Map;)Ljava/util/Set;", mapObj) }
	s := mk()
	a, b := cadenaObjeto("same"), cadenaObjeto("same")
	if a == b {
		t.Fatal("test references alias")
	}
	add := func(v any) any { return call(s, setC, "add", "(Ljava/lang/Object;)Z", v) }
	if add(a) != int32(1) || add(a) != int32(0) || add(b) != int32(1) || add(nil) != int32(1) || add(int32(0)) != int32(0) {
		t.Fatal("set identity or null")
	}
	if call(mapObj, mapC, "size", "()I") != int32(3) || call(s, setC, "size", "()I") != int32(3) {
		t.Fatal("backing map not live")
	}
	if call(s, setC, "contains", "(Ljava/lang/Object;)Z", cadenaObjeto("same")) != int32(0) {
		t.Fatal("compared string contents")
	}
	bad(nil, coll, "newSetFromMap", "(Ljava/util/Map;)Ljava/util/Set;", mapObj)
	v := call(mapObj, mapC, "get", "(Ljava/lang/Object;)Ljava/lang/Object;", a)
	if v == nil {
		t.Fatal("missing Boolean.TRUE")
	}
	if o, ok := v.(*objetoDalvik); !ok || o.clase != "Ljava/lang/Boolean;" {
		t.Fatalf("unexpected value %T %v", v, v)
	}
	wrapper := call(nil, coll, "synchronizedSet", "(Ljava/util/Set;)Ljava/util/Set;", s)
	if wrapper == s {
		t.Fatal("synchronized wrapper aliases set")
	}
	if call(wrapper, setC, "remove", "(Ljava/lang/Object;)Z", b) != int32(1) || call(s, setC, "size", "()I") != int32(2) {
		t.Fatal("wrapper detached")
	}
	keys := call(mapObj, mapC, "keySet", "()Ljava/util/Set;")
	it := call(keys, setC, "iterator", "()Ljava/util/Iterator;")
	bad(it, iter, "remove", "()V")
	first := call(it, iter, "next", "()Ljava/lang/Object;")
	call(it, iter, "remove", "()V")
	bad(it, iter, "remove", "()V")
	if call(mapObj, mapC, "containsKey", "(Ljava/lang/Object;)Z", first) != int32(0) {
		t.Fatal("iterator removal not reflected")
	}
	last := call(it, iter, "next", "()Ljava/lang/Object;")
	if identityEqualD217(first, last) {
		t.Fatal("iterator repeated removed key")
	}
	if call(it, iter, "hasNext", "()Z") != int32(0) {
		t.Fatal("unexpected next")
	}
	bad(it, iter, "next", "()Ljava/lang/Object;")
	it = call(s, setC, "iterator", "()Ljava/util/Iterator;")
	add(b)
	bad(it, iter, "next", "()Ljava/lang/Object;")
	call(keys, setC, "clear", "()V")
	if call(s, setC, "isEmpty", "()Z") != int32(1) {
		t.Fatal("clear not reflected")
	}
	// The backing map can also be inspected and mutated directly.
	call(mapObj, mapC, "put", "(Ljava/lang/Object;Ljava/lang/Object;)Ljava/lang/Object;", a, v)
	if call(s, setC, "contains", "(Ljava/lang/Object;)Z", a) != int32(1) {
		t.Fatal("view not live")
	}
	bad(keys, setC, "add", "(Ljava/lang/Object;)Z", b)
	call(s, setC, "clear", "()V")
	bad(nil, coll, "newSetFromMap", "(Ljava/util/Map;)Ljava/util/Set;", nil)
}

func TestD217ReadOnlyListAndDetachedChild(t *testing.T) {
	m := maquinaConTiposDeForName()
	call := func(r any, c, n, p string, args ...any) any {
		t.Helper()
		v, ok, e := m.intentaStub([]string{c}, n, p, args, r)
		if !ok || e != nil {
			t.Fatalf("%s: %v %v", n, ok, e)
		}
		return v
	}
	const coll = "Ljava/util/Collections;"
	const list = "Ljava/util/List;"
	const group = "Landroid/view/ViewGroup;"
	l := &objetoDalvik{clase: "Ljava/util/ArrayList;", campos: map[string]any{}}
	w := call(nil, coll, "unmodifiableList", "(Ljava/util/List;)Ljava/util/List;", l)
	call(l, list, "add", "(Ljava/lang/Object;)Z", "payload")
	if call(w, list, "size", "()I") != int32(1) || call(w, list, "get", "(I)Ljava/lang/Object;", int32(0)) != "payload" {
		t.Fatal("wrapper lost backing")
	}
	if _, ok, e := m.intentaStub([]string{list}, "clear", "()V", nil, w); !ok || e == nil {
		t.Fatal("wrapper accepted mutation")
	}
	a := call(nil, coll, "emptyList", "()Ljava/util/List;")
	b, e := m.leeEstatico(dexField{owner: coll, name: "EMPTY_LIST", typeOf: list})
	if e != nil || a != b || call(a, list, "isEmpty", "()Z") != int32(1) {
		t.Fatal("empty singleton")
	}
	p := &objetoDalvik{clase: "Landroid/widget/FrameLayout;", campos: map[string]any{}}
	child := &objetoDalvik{clase: "Landroid/view/View;", campos: map[string]any{}}
	params := &objetoDalvik{clase: "Landroid/view/ViewGroup$LayoutParams;", campos: map[string]any{}}
	call(p, group, "addView", "(Landroid/view/View;Landroid/view/ViewGroup$LayoutParams;)V", child, params)
	call(p, group, "detachViewFromParent", "(I)V", int32(0))
	if len(p.hijosCodigo) != 0 || child.campos[clavePadreVista] != nil {
		t.Fatal("child still attached")
	}
	call(p, group, "attachViewToParent", "(Landroid/view/View;ILandroid/view/ViewGroup$LayoutParams;)V", child, int32(0), params)
	if len(p.hijosCodigo) != 1 || p.hijosCodigo[0] != child || child.campos[clavePadreVista] != p {
		t.Fatal("child identity lost")
	}
}
