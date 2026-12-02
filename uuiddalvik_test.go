package main

import "testing"

func TestUUIDAleatorioEsUnicoYTextoValidoEnLaSesion(t *testing.T) {
	m := nuevaMaquina(&programaDalvik{dex: &dexFile{}, clases: map[string]*claseDalvik{}}, nil)
	crear := dexMethod{owner: "Ljava/util/UUID;", name: "randomUUID",
		proto: dexProto{returnType: "Ljava/util/UUID;"}}
	formatear := dexMethod{owner: "Ljava/util/UUID;", name: "toString",
		proto: dexProto{returnType: "Ljava/lang/String;"}}

	primero, ok, err := m.atiendeUUID(&crear, nil, nil)
	if err != nil || !ok {
		t.Fatalf("UUID.randomUUID #1: ok=%v err=%v", ok, err)
	}
	segundo, ok, err := m.atiendeUUID(&crear, nil, nil)
	if err != nil || !ok {
		t.Fatalf("UUID.randomUUID #2: ok=%v err=%v", ok, err)
	}
	a, ok, err := m.atiendeUUID(&formatear, primero, nil)
	if err != nil || !ok {
		t.Fatalf("UUID.toString #1: ok=%v err=%v", ok, err)
	}
	b, ok, err := m.atiendeUUID(&formatear, segundo, nil)
	if err != nil || !ok {
		t.Fatalf("UUID.toString #2: ok=%v err=%v", ok, err)
	}
	if textoDe(a) != "00000000-0000-4001-8000-000000000001" || textoDe(b) != "00000000-0000-4002-8000-000000000002" {
		t.Fatalf("UUID strings = %q, %q; want sequential, valid deterministic ids", textoDe(a), textoDe(b))
	}
}
