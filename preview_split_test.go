package main

import "testing"

func TestStringSplitMatchesJavaLeadingZeroWidthAndQuotedPatterns(t *testing.T) {
	d := &dexFile{methods: []dexMethod{
		{owner: "Ljava/lang/String;", name: "split", proto: dexProto{
			params: []string{"Ljava/lang/String;"}, returnType: "[Ljava/lang/String;",
		}},
		{owner: "Ljava/lang/String;", name: "split", proto: dexProto{
			params: []string{"Ljava/lang/String;", "I"}, returnType: "[Ljava/lang/String;",
		}},
	}}
	programa := &programaDalvik{dex: d, clases: map[string]*claseDalvik{}}
	m := nuevaMaquina(programa, nil)

	cases := []struct {
		name    string
		method  uint32
		input   string
		pattern string
		limit   any
		want    []string
	}{
		{name: "zero-width start is omitted", method: 0, input: "abc", pattern: "^", want: []string{"abc"}},
		{name: "positive-width start keeps leading empty", method: 0, input: "abc", pattern: "a", want: []string{"", "bc"}},
		{name: "Java quoted literal pattern", method: 0, input: "a.b.", pattern: `\Q.\E`, want: []string{"a", "b"}},
		{name: "positive limit keeps remainder", method: 1, input: "a.b.c", pattern: `\Q.\E`, limit: int32(2), want: []string{"a", "b.c"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			regs := []any{cadenaObjeto(tc.input), cadenaObjeto(tc.pattern)}
			words := []int{0, 1}
			if tc.method == 1 {
				regs = append(regs, tc.limit)
				words = append(words, 2)
			}
			got, err := m.invoca(0x6e, d, tc.method, words, regs, "")
			if err != nil {
				t.Fatal(err)
			}
			arr, ok := got.(*arregloDalvik)
			if !ok || arr == nil {
				t.Fatalf("String.split returned %T (%v), want String[]", got, got)
			}
			if len(arr.datos) != len(tc.want) {
				t.Fatalf("String.split result length = %d, want %d", len(arr.datos), len(tc.want))
			}
			for i, want := range tc.want {
				if got := textoDe(arr.datos[i]); got != want {
					t.Errorf("result[%d] = %q, want %q", i, got, want)
				}
			}
		})
	}
}
