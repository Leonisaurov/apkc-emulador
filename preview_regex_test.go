package main

import (
	"strings"
	"testing"
)

func TestRegexPatternYMatcherParaRutasDeNavigation(t *testing.T) {
	m := nuevaMaquina(&programaDalvik{dex: &dexFile{}, clases: map[string]*claseDalvik{}}, nil)
	compila := dexMethod{owner: "Ljava/util/regex/Pattern;", name: "compile",
		proto: dexProto{params: []string{"Ljava/lang/String;"}, returnType: "Ljava/util/regex/Pattern;"}}
	matcherRef := dexMethod{owner: "Ljava/util/regex/Pattern;", name: "matcher",
		proto: dexProto{params: []string{"Ljava/lang/CharSequence;"}, returnType: "Ljava/util/regex/Matcher;"}}
	findRef := dexMethod{owner: "Ljava/util/regex/Matcher;", name: "find",
		proto: dexProto{returnType: "Z"}}
	startRef := dexMethod{owner: "Ljava/util/regex/Matcher;", name: "start",
		proto: dexProto{returnType: "I"}}
	endRef := dexMethod{owner: "Ljava/util/regex/Matcher;", name: "end",
		proto: dexProto{returnType: "I"}}

	pattern, ok, err := m.atiendeRegex(&compila,
		nil, []any{`^[a-zA-Z]+[+\w\-.]*:`})
	if err != nil || !ok {
		t.Fatalf("Pattern.compile: ok=%v err=%v", ok, err)
	}
	matcher, ok, err := m.atiendeRegex(&matcherRef, pattern, []any{"https://host/path"})
	if err != nil || !ok {
		t.Fatalf("Pattern.matcher: ok=%v err=%v", ok, err)
	}
	if got, ok, err := m.atiendeRegex(&findRef, matcher, nil); err != nil || !ok || got != int32(1) {
		t.Fatalf("Matcher.find() = %v, ok=%v err=%v; want true", got, ok, err)
	}
	if got, ok, err := m.atiendeRegex(&startRef, matcher, nil); err != nil || !ok || got != int32(0) {
		t.Fatalf("Matcher.start() = %v, ok=%v err=%v; want 0", got, ok, err)
	}
	if got, ok, err := m.atiendeRegex(&endRef, matcher, nil); err != nil || !ok || got != int32(6) {
		t.Fatalf("Matcher.end() = %v, ok=%v err=%v; want 6", got, ok, err)
	}

	compileMime := compila
	mime, ok, err := m.atiendeRegex(&compileMime, nil, []any{`^[\s\S]+/[\s\S]+$`})
	if err != nil || !ok {
		t.Fatalf("Pattern.compile mime: ok=%v err=%v", ok, err)
	}
	matcher, ok, err = m.atiendeRegex(&matcherRef, mime, []any{"text/plain"})
	if err != nil || !ok {
		t.Fatalf("Pattern.matcher mime: ok=%v err=%v", ok, err)
	}
	matchesRef := dexMethod{owner: "Ljava/util/regex/Matcher;", name: "matches",
		proto: dexProto{returnType: "Z"}}
	if got, ok, err := m.atiendeRegex(&matchesRef, matcher, nil); err != nil || !ok || got != int32(1) {
		t.Fatalf("Matcher.matches() = %v, ok=%v err=%v; want true", got, ok, err)
	}
}

func TestRegexPatternQuoteEscapaLiteralJava(t *testing.T) {
	m := nuevaMaquina(&programaDalvik{dex: &dexFile{}, clases: map[string]*claseDalvik{}}, nil)
	ref := dexMethod{owner: "Ljava/util/regex/Pattern;", name: "quote",
		proto: dexProto{params: []string{"Ljava/lang/String;"}, returnType: "Ljava/lang/String;"}}
	quoted, ok, err := m.atiendeRegex(&ref, nil, []any{`details/a+b\E[7]`})
	if err != nil || !ok {
		t.Fatalf("Pattern.quote: atendida=%v err=%v", ok, err)
	}
	pattern, err := compilaRegexJava(textoDe(quoted), 0)
	if err != nil {
		t.Fatal(err)
	}
	if !pattern.MatchString(`details/a+b\E[7]`) || pattern.MatchString(`details/abbbE7`) {
		t.Fatalf("Pattern.quote no conserva el literal: patrón %q", pattern.String())
	}
}

func TestCharSequenceStubLeeStringBuilder(t *testing.T) {
	m := nuevaMaquina(&programaDalvik{dex: &dexFile{}, clases: map[string]*claseDalvik{}}, nil)
	builder := &objetoDalvik{clase: "Ljava/lang/StringBuilder;", campos: map[string]any{}, cadena: &strings.Builder{}}
	builder.cadena.WriteString("á🙂")
	candidatos := []string{"Ljava/lang/CharSequence;", "Ljava/lang/StringBuilder;"}
	if got, ok, err := m.intentaStub(candidatos, "length", "()I", nil, builder); err != nil || !ok || got != int32(3) {
		t.Fatalf("CharSequence.length(StringBuilder) = %v, ok=%v err=%v; want 3 UTF-16 units", got, ok, err)
	}
	if got, ok, err := m.intentaStub(candidatos, "charAt", "(I)C", []any{int32(0)}, builder); err != nil || !ok || got != int32('á') {
		t.Fatalf("CharSequence.charAt(StringBuilder, 0) = %v, ok=%v err=%v", got, ok, err)
	}
}
