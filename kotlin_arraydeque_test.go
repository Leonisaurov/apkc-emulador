package main

import "testing"

func TestKotlinArrayDequeIteratorRecorreLaVentanaCircular(t *testing.T) {
	m := nuevaMaquina(&programaDalvik{dex: &dexFile{}, clases: map[string]*claseDalvik{}}, nil)
	deque := arrayDequeDePrueba()
	iterator, ok, err := m.intentaStub([]string{"Ljava/lang/Iterable;", deque.clase}, "iterator",
		"()Ljava/util/Iterator;", nil, deque)
	if err != nil || !ok {
		t.Fatalf("ArrayDeque.iterator: ok=%v err=%v", ok, err)
	}
	items := []string{"head", "middle", "tail"}
	for _, want := range items {
		if got, ok, err := m.intentaStub([]string{"Ljava/util/Iterator;"}, "hasNext", "()Z", nil, iterator); err != nil || !ok || got != int32(1) {
			t.Fatalf("hasNext = %v, ok=%v err=%v before %q", got, ok, err, want)
		}
		got, ok, err := m.intentaStub([]string{"Ljava/util/Iterator;"}, "next", "()Ljava/lang/Object;", nil, iterator)
		if err != nil || !ok || textoDe(got) != want {
			t.Fatalf("next = %v, ok=%v err=%v; want %q", got, ok, err, want)
		}
	}
	if got, ok, err := m.intentaStub([]string{"Ljava/util/Iterator;"}, "hasNext", "()Z", nil, iterator); err != nil || !ok || got != int32(0) {
		t.Fatalf("final hasNext = %v, ok=%v err=%v; want false", got, ok, err)
	}
}

func TestKotlinArrayDequeListIteratorRecorreHaciaAtras(t *testing.T) {
	m := nuevaMaquina(&programaDalvik{dex: &dexFile{}, clases: map[string]*claseDalvik{}}, nil)
	deque := arrayDequeDePrueba()
	iterator, ok, err := m.intentaStub([]string{"Ljava/util/List;", deque.clase}, "listIterator",
		"(I)Ljava/util/ListIterator;", []any{int32(3)}, deque)
	if err != nil || !ok {
		t.Fatalf("ArrayDeque.listIterator: ok=%v err=%v", ok, err)
	}
	for _, want := range []string{"tail", "middle", "head"} {
		if got, ok, err := m.intentaStub([]string{"Ljava/util/ListIterator;"}, "hasPrevious", "()Z", nil, iterator); err != nil || !ok || got != int32(1) {
			t.Fatalf("hasPrevious = %v, ok=%v err=%v before %q", got, ok, err, want)
		}
		got, ok, err := m.intentaStub([]string{"Ljava/util/ListIterator;"}, "previous", "()Ljava/lang/Object;", nil, iterator)
		if err != nil || !ok || textoDe(got) != want {
			t.Fatalf("previous = %v, ok=%v err=%v; want %q", got, ok, err, want)
		}
	}
	if got, ok, err := m.intentaStub([]string{"Ljava/util/ListIterator;"}, "hasPrevious", "()Z", nil, iterator); err != nil || !ok || got != int32(0) {
		t.Fatalf("final hasPrevious = %v, ok=%v err=%v; want false", got, ok, err)
	}
}

func arrayDequeDePrueba() *objetoDalvik {
	return &objetoDalvik{clase: "Lkotlin/collections/ArrayDeque;", campos: map[string]any{
		"Lkotlin/collections/ArrayDeque;.elementData": &arregloDalvik{tipo: "[Ljava/lang/Object;",
			datos: []any{cadenaObjeto("tail"), cadenaObjeto("head"), cadenaObjeto("middle")}},
		"Lkotlin/collections/ArrayDeque;.head": int32(1),
		"Lkotlin/collections/ArrayDeque;.size": int32(3),
	}}
}
