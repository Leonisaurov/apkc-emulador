package main

import (
	"strings"
	"testing"
)

func TestUriParseYParametrosDeQuery(t *testing.T) {
	m := nuevaMaquina(&programaDalvik{dex: &dexFile{}, clases: map[string]*claseDalvik{}}, nil)
	parse := dexMethod{owner: "Landroid/net/Uri;", name: "parse",
		proto: dexProto{params: []string{"Ljava/lang/String;"}, returnType: "Landroid/net/Uri;"}}
	uri, ok, err := m.atiendeURI(&parse, nil, []any{"https://example.test:443/path?name=Ana%20Maria&tag=a&tag=b#frag"})
	if err != nil || !ok {
		t.Fatalf("Uri.parse: ok=%v err=%v", ok, err)
	}
	lee := func(name, proto string, vals ...any) any {
		ref := dexMethod{owner: "Landroid/net/Uri;", name: name, proto: dexProto{
			params: camposDelProto(proto), returnType: proto[strings.LastIndex(proto, ")")+1:],
		}}
		value, atendida, err := m.atiendeURI(&ref, uri, vals)
		if err != nil || !atendida {
			t.Fatalf("Uri.%s: atendida=%v err=%v", name, atendida, err)
		}
		return value
	}
	if got := textoDe(lee("getQuery", "()Ljava/lang/String;")); got != "name=Ana%20Maria&tag=a&tag=b" {
		t.Fatalf("getQuery() = %q", got)
	}
	if got := textoDe(lee("getHost", "()Ljava/lang/String;")); got != "example.test" {
		t.Fatalf("getHost() = %q", got)
	}
	if got := lee("getPort", "()I"); got != int32(443) {
		t.Fatalf("getPort() = %v", got)
	}
	if got := textoDe(lee("getFragment", "()Ljava/lang/String;")); got != "frag" {
		t.Fatalf("getFragment() = %q", got)
	}
	names, ok := lee("getQueryParameterNames", "()Ljava/util/Set;").(*objetoDalvik)
	if !ok || len(names.conjunto) != 2 {
		t.Fatalf("getQueryParameterNames() = %#v", names)
	}
	values, ok := lee("getQueryParameters", "(Ljava/lang/String;)Ljava/util/List;", "tag").(*objetoDalvik)
	if !ok || len(values.lista) != 2 || textoDe(values.lista[0]) != "a" || textoDe(values.lista[1]) != "b" {
		t.Fatalf("getQueryParameters(tag) = %#v", values)
	}
	if got := textoDe(lee("getQueryParameter", "(Ljava/lang/String;)Ljava/lang/String;", "name")); got != "Ana Maria" {
		t.Fatalf("getQueryParameter(name) = %q", got)
	}
}

func TestUriDecodeDesescapaArgumentoDeRuta(t *testing.T) {
	m := nuevaMaquina(&programaDalvik{dex: &dexFile{}, clases: map[string]*claseDalvik{}}, nil)
	decode := dexMethod{owner: "Landroid/net/Uri;", name: "decode",
		proto: dexProto{params: []string{"Ljava/lang/String;"}, returnType: "Ljava/lang/String;"}}
	got, ok, err := m.atiendeURI(&decode, nil, []any{cadenaObjeto("uno%20dos%2F3")})
	if err != nil || !ok || textoDe(got) != "uno dos/3" {
		t.Fatalf("Uri.decode = %v, atendida=%v err=%v", got, ok, err)
	}
}
