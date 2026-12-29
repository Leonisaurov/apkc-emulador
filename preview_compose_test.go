package main

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"math"
	"os"
	"strings"
	"testing"
)

const sha256ComposeNavigationFixture = "fe55cf2d3f473064996bcbcf172758e283233acd124d34457d12b9721b5d1284"
const sha256ComposeNavigationReproFixture = "bb31c50b762aea3587a719abfd6aed28f4a7cb86951ce20712e04d9e51a00bb2"

func verificaHashFixtureCompose(datos []byte) error {
	actual := sha256.Sum256(datos)
	if got := hex.EncodeToString(actual[:]); got != sha256ComposeNavigationFixture {
		return fmt.Errorf("APKC_COMPOSE_APK SHA-256 = %s; se esperaba la fixture histórica %s", got, sha256ComposeNavigationFixture)
	}
	return nil
}

func TestComposeNavigationFixtureRechazaUnAPKDistintoDelHistorico(t *testing.T) {
	err := verificaHashFixtureCompose([]byte("fixture equivocada"))
	if err == nil || !strings.Contains(err.Error(), sha256ComposeNavigationFixture) {
		t.Fatalf("el control negativo debe identificar el hash histórico esperado, error = %v", err)
	}
}

func TestArrayListAddAllReconoceEmptyListDeKotlinSinInventarElementos(t *testing.T) {
	for _, clase := range []string{
		"Lkotlin/collections/EmptyList;",
		"Ljava/util/Collections$EmptyList;",
		"Ljava/util/Collections$EmptySet;",
	} {
		got, ok := elementosDeColeccionFramework(&objetoDalvik{clase: clase, campos: map[string]any{}})
		if !ok || len(got) != 0 {
			t.Errorf("%s = (%v, %v), want an explicitly modeled empty collection", clase, got, ok)
		}
	}
	if _, ok := elementosDeColeccionFramework(&objetoDalvik{
		clase: "Lcom/fixture/UnknownCollection;", campos: map[string]any{},
	}); ok {
		t.Fatal("an unknown collection must remain unmodeled")
	}
}

func TestStringBuilderAppendObjectFormateaIntegerBoxeado(t *testing.T) {
	entero := &objetoDalvik{clase: "Ljava/lang/Integer;", campos: map[string]any{
		"Ljava/lang/Integer;.value": int32(7),
	}}
	if got := textoJavaValueOf(entero); got != "7" {
		t.Fatalf("StringBuilder.append(Object) Integer = %q; want 7", got)
	}
	otro := &objetoDalvik{clase: "Lcom/fixture/Unknown;", campos: map[string]any{}}
	if got := textoJavaValueOf(otro); got != "com.fixture.Unknown" {
		t.Fatalf("unknown object fallback = %q; want its qualified class label", got)
	}
}

func TestEncodedSignedStaticValuesSignExtendFromPayloadWidth(t *testing.T) {
	casos := []struct {
		tipo  byte
		valor uint64
		ancho byte
		want  any
	}{
		{valueInt, 0x9c, 1, int32(-100)},
		{valueInt, 0x809c, 2, int32(-32612)},
		{valueShort, 0x9c, 1, int32(-100)},
		{valueByte, 0x9c, 1, int32(-100)},
		{valueLong, 0x9c, 1, int64(-100)},
		{valueChar, 0x9c, 1, int32(156)},
	}
	for _, tc := range casos {
		if got := valorCodificado(tc.tipo, tc.valor, tc.ancho); got != tc.want {
			t.Errorf("valorCodificado(%#x, %#x, %d) = %v (%T), want %v (%T)",
				tc.tipo, tc.valor, tc.ancho, got, got, tc.want, tc.want)
		}
	}
}

// TestComposeNavigationFixtureReal verifica Navigation, Scaffold, LazyColumn y una recomposición
// local contra el APK compilado. Es opcional porque el APK de integración se conserva fuera del repo.
func TestComposeNavigationFixtureReal(t *testing.T) {
	ruta := os.Getenv("APKC_COMPOSE_APK")
	if ruta == "" {
		t.Skip("exporta APKC_COMPOSE_APK con el APK Compose de integración")
	}
	contenido, err := os.ReadFile(ruta)
	if err != nil {
		t.Fatal(err)
	}
	if err := verificaHashFixtureCompose(contenido); err != nil {
		t.Fatal(err)
	}
	z, err := zip.NewReader(bytes.NewReader(contenido), int64(len(contenido)))
	if err != nil {
		t.Fatal(err)
	}
	dexes, _, _, err := dexDelApkConNombres(z)
	if err != nil {
		t.Fatal(err)
	}
	res, _, err := ejecutaOnCreateConEventos(dexes, nil,
		"Lorg/example/composefixture/MainActivity;", nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	comp := res.maquina.composicionDe()
	if res.Error != "" {
		t.Fatalf("onCreate error: %s", res.Error)
	}
	for _, d := range res.Diagnosticos {
		if d.Categoria == "api-no-soportada" &&
			(d.Origen == "java.util.Map.isEmpty()Z" ||
				d.Origen == "java.util.LinkedHashSet.addAll(Ljava/util/Collection;)Z") {
			t.Fatalf("Navigation touched a collection method without its model: %+v", d)
		}
	}
	if !contieneTextoCompose(comp.emitidos, "Compose fixture") ||
		!contieneTextoCompose(comp.emitidos, "Pulsos: 0") ||
		!contieneTextoCompose(comp.emitidos, "Incrementar estado") ||
		!contieneTextoCompose(comp.emitidos, "Elemento 1") ||
		!contieneTextoCompose(comp.emitidos, "Elemento 8") {
		t.Fatalf("la composición inicial no publicó título, estado, botón y ocho filas: %v", comp.emitidos)
	}
	if len(comp.clics) == 0 || !comp.clics[0].asociaTexto {
		t.Fatalf("la acción Button no quedó asociada al texto: %+v", comp.clics)
	}
	if !res.maquina.pulsa(0xfd000001) {
		t.Fatal("el onClick de Button no se entregó")
	}
	if !contieneTextoCompose(comp.emitidos, "Pulsos: 1") {
		t.Fatalf("el estado no se actualizó al recomponer: %v", comp.emitidos)
	}
	if !res.maquina.pulsa(0xfd000002) {
		t.Fatal("el onClick de Navigation Compose no se entregó")
	}
	if !contieneTextoCompose(comp.emitidos, "Detalle 7") || !contieneTextoCompose(comp.emitidos, "Volver") {
		t.Fatalf("la ruta details/7 no publicó su destino con el argumento itemId=7: %v", comp.emitidos)
	}
}

// TestComposeNavigationReproFixtureReal runs the separate, pinned Kotlin/Compose D8 APK
// through the same activity and interaction entry points. It must never stand in for the
// historical APK checked by TestComposeNavigationFixtureReal.
func TestComposeNavigationReproFixtureReal(t *testing.T) {
	ruta := os.Getenv("APKC_COMPOSE_REPRO_APK")
	if ruta == "" {
		t.Skip("exporta APKC_COMPOSE_REPRO_APK con la fixture Kotlin/Compose reproducible")
	}
	contenido, err := os.ReadFile(ruta)
	if err != nil {
		t.Fatal(err)
	}
	// Exercise the same model entry point used by `apkc preview --pulsar`.
	modelo, err := modeloVistaDeAPKConPulsos(contenido, "", true, []string{"0xfd000001"})
	if err != nil {
		t.Fatal(err)
	}
	if modelo.Ejecucion == nil || modelo.Ejecucion.Error != "" {
		t.Fatalf("preview execution error: %+v", modelo.Ejecucion)
	}
	var textos []string
	var visita func(*nodoVista)
	visita = func(n *nodoVista) {
		if n == nil {
			return
		}
		if n.Texto != "" {
			textos = append(textos, n.Texto)
		}
		for _, hijo := range n.Hijos {
			visita(hijo)
		}
	}
	visita(modelo.Raiz)
	for _, esperado := range []string{"Compose fixture", "Pulsos: 1", "Incrementar estado", "Elemento 1", "Elemento 8", "Abrir detalle"} {
		if !contieneTextoCompose(textos, esperado) {
			t.Fatalf("preview real perdió %q tras el clic: %v", esperado, textos)
		}
	}
}

func TestComposeNavigationReproFixturePublishesTypedRoute(t *testing.T) {
	ruta := os.Getenv("APKC_COMPOSE_REPRO_APK")
	if ruta == "" {
		t.Skip("exporta APKC_COMPOSE_REPRO_APK con la fixture Kotlin/Compose reproducible")
	}
	contenido, err := os.ReadFile(ruta)
	if err != nil {
		t.Fatal(err)
	}

	detail, err := modeloVistaDeAPKConPulsos(contenido, "", true, []string{"0xfd000002"})
	if err != nil {
		t.Fatal(err)
	}
	if detail.Ejecucion == nil || detail.Ejecucion.Error != "" {
		t.Fatalf("preview execution error: %+v", detail.Ejecucion)
	}

	var nodos []*nodoVista
	var visita func(*nodoVista)
	visita = func(n *nodoVista) {
		if n == nil {
			return
		}
		nodos = append(nodos, n)
		for _, hijo := range n.Hijos {
			visita(hijo)
		}
	}
	visita(detail.Raiz)
	if !contieneTextoCompose(textosDeNodosCompose(nodos), "Detalle 7") ||
		!contieneTextoCompose(textosDeNodosCompose(nodos), "Volver") {
		t.Fatalf("Navigation click did not render details/7: %v", textosDeNodosCompose(nodos))
	}
}

func TestComposeNavigationReproFixtureReturnsHomeAfterRealPop(t *testing.T) {
	ruta := os.Getenv("APKC_COMPOSE_REPRO_APK")
	if ruta == "" {
		t.Skip("exporta APKC_COMPOSE_REPRO_APK con la fixture Kotlin/Compose reproducible")
	}
	contenido, err := os.ReadFile(ruta)
	if err != nil {
		t.Fatal(err)
	}
	if got := fmt.Sprintf("%x", sha256.Sum256(contenido)); got != sha256ComposeNavigationReproFixture {
		t.Fatalf("repro fixture SHA-256 = %s, want %s", got, sha256ComposeNavigationReproFixture)
	}
	modelo, err := modeloVistaDeAPKConPulsos(contenido, "", true,
		[]string{"0xfd000001", "0xfd000002", "0xfd000001"})
	if err != nil {
		t.Fatal(err)
	}
	if modelo.Ejecucion == nil || modelo.Ejecucion.Error != "" {
		t.Fatalf("preview execution error: %+v", modelo.Ejecucion)
	}
	var textos []string
	var visita func(*nodoVista)
	visita = func(n *nodoVista) {
		if n == nil {
			return
		}
		if n.Texto != "" {
			textos = append(textos, n.Texto)
		}
		for _, hijo := range n.Hijos {
			visita(hijo)
		}
	}
	visita(modelo.Raiz)
	if !contieneTextoCompose(textos, "Compose fixture") || !contieneTextoCompose(textos, "Pulsos: 1") ||
		contieneTextoCompose(textos, "Detalle 7") || contieneTextoCompose(textos, "Volver") {
		t.Fatalf("increment -> details/7 -> real pop did not return home with Pulsos: 1: clicks=%v texts=%v",
			modelo.Ejecucion.Pulsaciones, textos)
	}
}

func textosDeNodosCompose(nodos []*nodoVista) []string {
	var textos []string
	for _, n := range nodos {
		if n != nil && n.Texto != "" {
			textos = append(textos, n.Texto)
		}
	}
	return textos
}

func contieneTextoCompose(textos []string, buscado string) bool {
	for _, texto := range textos {
		if texto == buscado {
			return true
		}
	}
	return false
}

func TestComposeStateGetValueRecalculaDerivedStateDesdeSuLambda(t *testing.T) {
	datos := dexDeFuentes(t,
		fuenteJava{nombre: "Calculation.java", contenido: `package com.fixture;
public class Calculation {
    public Object invoke() { return "visible"; }
}`},
	)
	d, err := readDex(datos)
	if err != nil {
		t.Fatal(err)
	}
	programa, err := cargaPrograma(d)
	if err != nil {
		t.Fatal(err)
	}
	m := nuevaMaquina(programa, nil)
	m.composicion = nuevaComposicion()
	m.composicion.activa = true
	calculo := &objetoDalvik{clase: "Lkotlin/jvm/functions/Function0;",
		claseConcreta: "Lcom/fixture/Calculation;", campos: map[string]any{}}
	estado := &objetoDalvik{clase: "Landroidx/compose/runtime/State;",
		claseConcreta: "Landroidx/compose/runtime/DerivedSnapshotState;", campos: map[string]any{
			"Landroidx/compose/runtime/DerivedSnapshotState;.calculation": calculo,
		}}
	ref := &dexMethod{owner: "Landroidx/compose/runtime/State;", name: "getValue",
		proto: dexProto{returnType: "Ljava/lang/Object;"}}

	got, ok, err := m.atiendeCompose(ref, estado, nil)
	if err != nil || !ok || textoDe(got) != "visible" {
		t.Fatalf("State.getValue = %v, atendida=%v err=%v; want lambda result visible", got, ok, err)
	}
	if len(m.avisos) != 1 || m.avisos[0] != "compose:DerivedState: lambda del dex recalculada; no se modelan snapshots ni invalidación" {
		t.Fatalf("avisos = %v; want explicit snapshot limitation", m.avisos)
	}
}

func TestComposeSetContentDespachaLaClaseConcretaDeFunction2(t *testing.T) {
	datos := dexDeFuentes(t,
		fuenteJava{nombre: "Composer.java", contenido: `package androidx.compose.runtime;
public interface Composer {}`},
		fuenteJava{nombre: "Content.java", contenido: `package com.fixture;
import androidx.compose.runtime.Composer;
public class Content {
    public Object invoke(Composer composer, int changed) { return null; }
}`},
	)
	d, err := readDex(datos)
	if err != nil {
		t.Fatal(err)
	}
	programa, err := cargaPrograma(d)
	if err != nil {
		t.Fatal(err)
	}
	m := nuevaMaquina(programa, nil)
	raiz := &objetoDalvik{clase: "Lkotlin/jvm/functions/Function2;",
		claseConcreta: "Lcom/fixture/Content;", campos: map[string]any{}}
	ref := &dexMethod{owner: "Landroidx/activity/compose/ComponentActivityKt;", name: "setContent$default",
		proto: dexProto{params: []string{"Landroidx/activity/ComponentActivity;",
			"Landroidx/compose/runtime/CompositionContext;", "Lkotlin/jvm/functions/Function2;",
			"I", "Ljava/lang/Object;"}, returnType: "V"}}

	_, atendida, err := m.composeSetContent(ref, []any{
		&objetoDalvik{clase: "Landroidx/activity/ComponentActivity;", campos: map[string]any{}},
		nil, raiz, int32(0), nil,
	})
	if err != nil {
		t.Fatal(err)
	}
	if !atendida {
		t.Fatal("setContent no encontró invoke en la clase concreta de Function2")
	}
	if m.composicion == nil || !m.composicion.activa || !m.composicion.raices[raiz] {
		t.Fatal("setContent no activó la composición con la lambda del APK")
	}
}

func TestComposeScaffoldEjecutaRanurasFunction2YFunction3DelDex(t *testing.T) {
	datos := dexDeFuentes(t,
		fuenteJava{nombre: "Composer.java", contenido: `package androidx.compose.runtime;
public interface Composer {}`},
		fuenteJava{nombre: "PaddingValues.java", contenido: `package androidx.compose.foundation.layout;
public interface PaddingValues {}`},
		fuenteJava{nombre: "TopSlot.java", contenido: `package com.fixture;
import androidx.compose.runtime.Composer;
public class TopSlot {
    public int calls;
    public Object invoke(Composer composer, int changed) { calls++; return null; }
}`},
		fuenteJava{nombre: "BodySlot.java", contenido: `package com.fixture;
import androidx.compose.runtime.Composer;
import androidx.compose.foundation.layout.PaddingValues;
public class BodySlot {
    public int calls;
    public Object invoke(PaddingValues padding, Composer composer, int changed) { calls++; return null; }
}`},
	)
	d, err := readDex(datos)
	if err != nil {
		t.Fatal(err)
	}
	programa, err := cargaPrograma(d)
	if err != nil {
		t.Fatal(err)
	}
	m := nuevaMaquina(programa, nil)
	m.composicion = nuevaComposicion()
	m.composicion.activa = true
	composer := &objetoDalvik{clase: "Landroidx/compose/runtime/Composer;", campos: map[string]any{
		marcadorComposer: true,
	}}
	top := &objetoDalvik{clase: "Lkotlin/jvm/functions/Function2;", claseConcreta: "Lcom/fixture/TopSlot;", campos: map[string]any{}}
	body := &objetoDalvik{clase: "Lkotlin/jvm/functions/Function3;", claseConcreta: "Lcom/fixture/BodySlot;", campos: map[string]any{}}
	ref := &dexMethod{owner: "Landroidx/compose/material3/ScaffoldKt;", name: "Scaffold-test",
		proto: dexProto{params: []string{"Lkotlin/jvm/functions/Function2;", "Lkotlin/jvm/functions/Function3;",
			"Landroidx/compose/runtime/Composer;", "I"}, returnType: "V"}}

	_, atendida, err := m.atiendeCompose(ref, nil, []any{top, body, composer, int32(0)})
	if err != nil || !atendida {
		t.Fatalf("Scaffold: atendida=%v err=%v", atendida, err)
	}
	if top.campos["Lcom/fixture/TopSlot;.calls"] != int32(1) || body.campos["Lcom/fixture/BodySlot;.calls"] != int32(1) {
		t.Fatalf("llamadas a ranuras = top %v, body %v; ambas deben ejecutarse una vez", top.campos, body.campos)
	}
	if len(m.avisos) != 1 || m.avisos[0] != "compose:Scaffold: ranuras ejecutadas; medidas y colocación no modeladas" {
		t.Fatalf("avisos = %v; debe declarar la limitación de layout", m.avisos)
	}
}

func TestComposeLazyColumnEjecutaBuilderUnaVezPorCallsite(t *testing.T) {
	datos := dexDeFuentes(t,
		fuenteJava{nombre: "Composer.java", contenido: `package androidx.compose.runtime;
public interface Composer {}`},
		fuenteJava{nombre: "LazyListScope.java", contenido: `package androidx.compose.foundation.lazy;
public interface LazyListScope {}`},
		fuenteJava{nombre: "Builder.java", contenido: `package com.fixture;
import androidx.compose.foundation.lazy.LazyListScope;
public class Builder {
    public int calls;
    public Object invoke(LazyListScope scope) { calls++; return null; }
}`},
	)
	d, err := readDex(datos)
	if err != nil {
		t.Fatal(err)
	}
	programa, err := cargaPrograma(d)
	if err != nil {
		t.Fatal(err)
	}
	m := nuevaMaquina(programa, nil)
	m.composicion = nuevaComposicion()
	m.composicion.activa = true
	m.composicion.sitioIdentidad = "fixture-lazy-site"
	m.composicion.pcActual = 42
	m.metodoActual = "Fixture.content()V"
	composer := &objetoDalvik{clase: "Landroidx/compose/runtime/Composer;", campos: map[string]any{marcadorComposer: true}}
	builder := &objetoDalvik{clase: "Lkotlin/jvm/functions/Function1;", claseConcreta: "Lcom/fixture/Builder;", campos: map[string]any{}}
	ref := &dexMethod{owner: "Landroidx/compose/foundation/lazy/LazyDslKt;", name: "LazyColumn",
		proto: dexProto{params: []string{"Lkotlin/jvm/functions/Function1;", "Landroidx/compose/runtime/Composer;", "I"}, returnType: "V"}}

	for vuelta := 0; vuelta < 2; vuelta++ {
		_, ok, err := m.atiendeCompose(ref, nil, []any{builder, composer, int32(0)})
		if err != nil || !ok {
			t.Fatalf("LazyColumn vuelta %d: atendida=%v err=%v", vuelta, ok, err)
		}
	}
	if builder.campos["Lcom/fixture/Builder;.calls"] != int32(1) {
		t.Fatalf("el builder corrió %v veces; debe ejecutarse una vez por callsite", builder.campos)
	}
}

func TestComposeLazyItemsLimitaElPreviewAOchoFilas(t *testing.T) {
	datos := dexDeFuentes(t,
		fuenteJava{nombre: "Composer.java", contenido: `package androidx.compose.runtime;
public interface Composer {}`},
		fuenteJava{nombre: "LazyItemScope.java", contenido: `package androidx.compose.foundation.lazy;
public interface LazyItemScope {}`},
		fuenteJava{nombre: "RowContent.java", contenido: `package com.fixture;
import androidx.compose.runtime.Composer;
import androidx.compose.foundation.lazy.LazyItemScope;
public class RowContent {
    public int calls;
    public Object invoke(LazyItemScope scope, int index, Composer composer, int changed) { calls++; return null; }
}`},
	)
	d, err := readDex(datos)
	if err != nil {
		t.Fatal(err)
	}
	programa, err := cargaPrograma(d)
	if err != nil {
		t.Fatal(err)
	}
	m := nuevaMaquina(programa, nil)
	m.composicion = nuevaComposicion()
	m.composicion.activa = true
	composer := &objetoDalvik{clase: "Landroidx/compose/runtime/Composer;", campos: map[string]any{marcadorComposer: true}}
	scope := &objetoDalvik{clase: "Landroidx/compose/foundation/lazy/LazyListScope;", campos: map[string]any{"compose.lazyComposer": composer}}
	callback := &objetoDalvik{clase: "Lkotlin/jvm/functions/Function4;", claseConcreta: "Lcom/fixture/RowContent;", campos: map[string]any{}}
	ref := &dexMethod{owner: "Landroidx/compose/foundation/lazy/LazyListScope;", name: "items",
		proto: dexProto{params: []string{"I", "Lkotlin/jvm/functions/Function1;", "Lkotlin/jvm/functions/Function1;",
			"Lkotlin/jvm/functions/Function4;"}, returnType: "V"}}

	_, ok, err := m.atiendeCompose(ref, scope, []any{int32(20), nil, nil, callback})
	if err != nil || !ok {
		t.Fatalf("items: atendida=%v err=%v", ok, err)
	}
	if callback.campos["Lcom/fixture/RowContent;.calls"] != int32(8) {
		t.Fatalf("el preview compuso %v filas; el límite esperado es ocho", callback.campos)
	}
}

func TestComposeButtonRegistraOnClickEnElTextoDeSuContenido(t *testing.T) {
	datos := dexDeFuentes(t,
		fuenteJava{nombre: "Composer.java", contenido: `package androidx.compose.runtime;
public interface Composer {}`},
		fuenteJava{nombre: "RowScope.java", contenido: `package androidx.compose.foundation.layout;
public interface RowScope {}`},
		fuenteJava{nombre: "Click.java", contenido: `package com.fixture;
public class Click { public Object invoke() { return null; } }`},
		fuenteJava{nombre: "Content.java", contenido: `package com.fixture;
import androidx.compose.runtime.Composer;
import androidx.compose.foundation.layout.RowScope;
public class Content { public Object invoke(RowScope scope, Composer composer, int changed) { return null; } }`},
	)
	d, err := readDex(datos)
	if err != nil {
		t.Fatal(err)
	}
	programa, err := cargaPrograma(d)
	if err != nil {
		t.Fatal(err)
	}
	m := nuevaMaquina(programa, nil)
	m.composicion = nuevaComposicion()
	m.composicion.activa = true
	composer := &objetoDalvik{clase: "Landroidx/compose/runtime/Composer;", campos: map[string]any{marcadorComposer: true}}
	click := &objetoDalvik{clase: "Lkotlin/jvm/functions/Function0;", claseConcreta: "Lcom/fixture/Click;", campos: map[string]any{}}
	content := &objetoDalvik{clase: "Lkotlin/jvm/functions/Function3;", claseConcreta: "Lcom/fixture/Content;", campos: map[string]any{}}
	ref := &dexMethod{owner: "Landroidx/compose/material3/ButtonKt;", name: "Button",
		proto: dexProto{params: []string{"Lkotlin/jvm/functions/Function0;", "Lkotlin/jvm/functions/Function3;",
			"Landroidx/compose/runtime/Composer;", "I"}, returnType: "V"}}

	_, atendida, err := m.atiendeCompose(ref, nil, []any{click, content, composer, int32(0)})
	if err != nil || !atendida {
		t.Fatalf("Button: atendida=%v err=%v", atendida, err)
	}
	if len(m.composicion.clics) != 1 || m.composicion.clics[0].fn != click ||
		!m.composicion.clics[0].asociaTexto || m.composicion.clics[0].indiceTexto != 0 {
		t.Fatalf("clics Compose = %+v; debe enlazar onClick con el primer texto del contenido", m.composicion.clics)
	}
}

func TestComposeLaunchedEffectSeMarcaComoNoEjecutado(t *testing.T) {
	m := nuevaMaquina(&programaDalvik{dex: &dexFile{}, clases: map[string]*claseDalvik{}}, nil)
	m.composicion = nuevaComposicion()
	m.composicion.activa = true
	ref := &dexMethod{owner: "Landroidx/compose/runtime/EffectsKt;", name: "LaunchedEffect",
		proto: dexProto{params: []string{"Ljava/lang/Object;", "Lkotlin/jvm/functions/Function2;",
			"Landroidx/compose/runtime/Composer;", "I"}, returnType: "V"}}

	_, ok, err := m.atiendeCompose(ref, nil, nil)
	if err != nil || !ok {
		t.Fatalf("LaunchedEffect: atendida=%v err=%v", ok, err)
	}
	if len(m.avisos) != 1 || m.avisos[0] != "compose:LaunchedEffect: coroutine no ejecutada en el preview" {
		t.Fatalf("avisos = %v; want explicit non-execution notice", m.avisos)
	}
}

func TestComposeComposerOfreceContextoVacioNoNulo(t *testing.T) {
	m := nuevaMaquina(&programaDalvik{dex: &dexFile{}, clases: map[string]*claseDalvik{}}, nil)
	m.composicion = nuevaComposicion()
	m.composicion.activa = true
	composer := &objetoDalvik{clase: "Landroidx/compose/runtime/Composer;", campos: map[string]any{
		marcadorComposer: true,
	}}
	ref := &dexMethod{owner: "Landroidx/compose/runtime/Composer;", name: "getApplyCoroutineContext",
		proto: dexProto{returnType: "Lkotlin/coroutines/CoroutineContext;"}}

	got, ok, err := m.atiendeCompose(ref, composer, nil)
	context, esObjeto := got.(*objetoDalvik)
	if err != nil || !ok || !esObjeto || context.clase != "Lkotlin/coroutines/EmptyCoroutineContext;" {
		t.Fatalf("getApplyCoroutineContext = %T(%v), atendida=%v err=%v", got, got, ok, err)
	}
}

func TestComposeClaveCompuestaEsEnteraYEstable(t *testing.T) {
	m := nuevaMaquina(&programaDalvik{dex: &dexFile{}, clases: map[string]*claseDalvik{}}, nil)
	m.composicion = nuevaComposicion()
	m.composicion.activa = true
	ref := &dexMethod{owner: "Landroidx/compose/runtime/ComposablesKt;", name: "getCurrentCompositeKeyHash",
		proto: dexProto{params: []string{"Landroidx/compose/runtime/Composer;", "I"}, returnType: "I"}}

	got, ok, err := m.atiendeCompose(ref, nil, []any{
		&objetoDalvik{clase: "Landroidx/compose/runtime/Composer;"}, int32(0),
	})
	if err != nil || !ok || got != int32(0) {
		t.Fatalf("getCurrentCompositeKeyHash = %v, atendida=%v err=%v; want stable 0", got, ok, err)
	}
	if len(m.avisos) != 1 || m.avisos[0] != "compose:clave de composición: se usa la clave raíz estable 0 (aproximación)" {
		t.Fatalf("avisos = %v; want explicit stable-key notice", m.avisos)
	}
}

func TestClassGetAnnotationLeeAnotacionRuntimeDelDex(t *testing.T) {
	datos := dexDeFuentes(t,
		fuenteJava{nombre: "Name.java", contenido: `package com.fixture;
import java.lang.annotation.ElementType;
import java.lang.annotation.Retention;
import java.lang.annotation.RetentionPolicy;
import java.lang.annotation.Target;
@Retention(RetentionPolicy.RUNTIME)
@Target(ElementType.TYPE)
public @interface Name {
    String value();
    int rank() default 2;
}`},
		fuenteJava{nombre: "Marked.java", contenido: `package com.fixture;
@Name(value = "compose-screen", rank = 7)
public class Marked {}`},
		fuenteJava{nombre: "DefaultMarked.java", contenido: `package com.fixture;
@Name("compose-default")
public class DefaultMarked {}`},
	)
	d, err := readDex(datos)
	if err != nil {
		t.Fatal(err)
	}
	annotation, found, err := d.classAnnotation("Lcom/fixture/Marked;", "Lcom/fixture/Name;")
	if err != nil {
		t.Fatal(err)
	}
	if !found || annotation.elements["value"].text != "compose-screen" ||
		annotation.elements["rank"].raw != 7 {
		t.Fatalf("annotation = %+v, found=%v; want runtime Name(value=compose-screen, rank=7)", annotation, found)
	}
	var annotationType *dexClass
	for i := range d.classes {
		if d.classes[i].name == "Lcom/fixture/Name;" {
			annotationType = &d.classes[i]
			break
		}
	}
	if annotationType == nil || annotationType.access&accAnnotation == 0 || annotationType.access&accInterface == 0 {
		t.Fatalf("annotation type access flags = %+v; want ACC_INTERFACE|ACC_ANNOTATION", annotationType)
	}

	programa, err := cargaPrograma(d)
	if err != nil {
		t.Fatal(err)
	}
	m := nuevaMaquina(programa, nil)
	class := &objetoDalvik{clase: "Ljava/lang/Class;", campos: map[string]any{
		"Ljava/lang/Class;.$tipo": "Lcom/fixture/Marked;",
	}}
	annotationClass := &objetoDalvik{clase: "Ljava/lang/Class;", campos: map[string]any{
		"Ljava/lang/Class;.$tipo": "Lcom/fixture/Name;",
	}}
	value, ok, err := m.intentaStub([]string{"Ljava/lang/Class;"}, "getAnnotation",
		"(Ljava/lang/Class;)Ljava/lang/annotation/Annotation;", []any{annotationClass}, class)
	if err != nil || !ok {
		t.Fatalf("Class.getAnnotation: ok=%v err=%v", ok, err)
	}
	proxy, ok := value.(*objetoDalvik)
	if !ok || proxy == nil {
		t.Fatalf("Class.getAnnotation returned %T(%v), want annotation proxy", value, value)
	}

	var valueMethod uint32
	for i, ref := range d.methods {
		if ref.owner == "Lcom/fixture/Name;" && ref.name == "value" && descDeProto(ref.proto) == "()Ljava/lang/String;" {
			valueMethod = uint32(i)
			break
		}
	}
	got, err := m.invoca(0x72, d, valueMethod, []int{0}, []any{proxy}, "Lcom/fixture/Caller;")
	if err != nil || textoDe(got) != "compose-screen" {
		t.Fatalf("Name.value() = %v, err=%v; want compose-screen", got, err)
	}

	defaultAnnotation, found, err := d.classAnnotation("Lcom/fixture/DefaultMarked;", "Lcom/fixture/Name;")
	if err != nil || !found || defaultAnnotation.elements["value"].text != "compose-default" {
		t.Fatalf("default annotation = %+v, found=%v err=%v", defaultAnnotation, found, err)
	}
	defaultClass := &objetoDalvik{clase: "Ljava/lang/Class;", campos: map[string]any{
		"Ljava/lang/Class;.$tipo": "Lcom/fixture/DefaultMarked;",
	}}
	defaultProxyValue, ok, err := m.intentaStub([]string{"Ljava/lang/Class;"}, "getAnnotation",
		"(Ljava/lang/Class;)Ljava/lang/annotation/Annotation;", []any{annotationClass}, defaultClass)
	if err != nil || !ok {
		t.Fatalf("Class.getAnnotation on DefaultMarked: ok=%v err=%v", ok, err)
	}
	defaultProxy, ok := defaultProxyValue.(*objetoDalvik)
	if !ok || defaultProxy == nil {
		t.Fatalf("default annotation proxy returned %T(%v)", defaultProxyValue, defaultProxyValue)
	}
	var rankMethod uint32
	for i, ref := range d.methods {
		if ref.owner == "Lcom/fixture/Name;" && ref.name == "rank" && descDeProto(ref.proto) == "()I" {
			rankMethod = uint32(i)
			break
		}
	}
	got, err = m.invoca(0x72, d, rankMethod, []int{0}, []any{defaultProxy}, "Lcom/fixture/Caller;")
	if err != nil || got != int32(2) {
		t.Fatalf("Name.rank() default = %v, err=%v; want 2", got, err)
	}
}

func TestClassHierarchyMethodsReadDex(t *testing.T) {
	datos := dexDeFuentes(t,
		fuenteJava{nombre: "Marker.java", contenido: `package com.fixture;
public interface Marker {}`},
		fuenteJava{nombre: "Base.java", contenido: `package com.fixture;
public class Base {}`},
		fuenteJava{nombre: "Child.java", contenido: `package com.fixture;
public class Child extends Base implements Marker {}`},
	)
	d, err := readDex(datos)
	if err != nil {
		t.Fatal(err)
	}
	programa, err := cargaPrograma(d)
	if err != nil {
		t.Fatal(err)
	}
	m := nuevaMaquina(programa, nil)
	literal := func(descriptor string) *objetoDalvik {
		return &objetoDalvik{clase: "Ljava/lang/Class;", campos: map[string]any{
			"Ljava/lang/Class;.$tipo": descriptor,
		}}
	}

	superclass, ok, err := m.intentaStub([]string{"Ljava/lang/Class;"}, "getSuperclass",
		"()Ljava/lang/Class;", nil, literal("Lcom/fixture/Child;"))
	if err != nil || !ok || claseDeLiteral(superclass) != "Lcom/fixture/Base;" {
		t.Fatalf("Child.getSuperclass() = %v, ok=%v err=%v; want Base.class", superclass, ok, err)
	}
	interfacesValue, ok, err := m.intentaStub([]string{"Ljava/lang/Class;"}, "getInterfaces",
		"()[Ljava/lang/Class;", nil, literal("Lcom/fixture/Child;"))
	if err != nil || !ok {
		t.Fatalf("Child.getInterfaces(): ok=%v err=%v", ok, err)
	}
	interfaces, ok := interfacesValue.(*arregloDalvik)
	if !ok || interfaces == nil || interfaces.tipo != "[Ljava/lang/Class;" || len(interfaces.datos) != 1 ||
		claseDeLiteral(interfaces.datos[0]) != "Lcom/fixture/Marker;" {
		t.Fatalf("Child.getInterfaces() = %v; want [Marker.class]", interfacesValue)
	}
	baseInterfaces, ok, err := m.intentaStub([]string{"Ljava/lang/Class;"}, "getInterfaces",
		"()[Ljava/lang/Class;", nil, literal("Lcom/fixture/Base;"))
	if err != nil || !ok {
		t.Fatalf("Base.getInterfaces(): ok=%v err=%v", ok, err)
	}
	baseArray, ok := baseInterfaces.(*arregloDalvik)
	if !ok || baseArray == nil || baseArray.datos == nil || len(baseArray.datos) != 0 {
		t.Fatalf("Base.getInterfaces() = %v; want exact non-null empty array", baseInterfaces)
	}
	interfaceSuper, ok, err := m.intentaStub([]string{"Ljava/lang/Class;"}, "getSuperclass",
		"()Ljava/lang/Class;", nil, literal("Lcom/fixture/Marker;"))
	if err != nil || !ok || interfaceSuper != nil {
		t.Fatalf("Marker.getSuperclass() = %v, ok=%v err=%v; want null", interfaceSuper, ok, err)
	}
	arraySuper, ok, err := m.intentaStub([]string{"Ljava/lang/Class;"}, "getSuperclass",
		"()Ljava/lang/Class;", nil, literal("[I"))
	if err != nil || !ok || claseDeLiteral(arraySuper) != "Ljava/lang/Object;" {
		t.Fatalf("int[].getSuperclass() = %v, ok=%v err=%v; want Object.class", arraySuper, ok, err)
	}
	arrayInterfacesValue, ok, err := m.intentaStub([]string{"Ljava/lang/Class;"}, "getInterfaces",
		"()[Ljava/lang/Class;", nil, literal("[I"))
	if err != nil || !ok {
		t.Fatalf("int[].getInterfaces(): ok=%v err=%v", ok, err)
	}
	arrayInterfaces, ok := arrayInterfacesValue.(*arregloDalvik)
	if !ok || arrayInterfaces == nil || len(arrayInterfaces.datos) != 2 ||
		claseDeLiteral(arrayInterfaces.datos[0]) != "Ljava/lang/Cloneable;" ||
		claseDeLiteral(arrayInterfaces.datos[1]) != "Ljava/io/Serializable;" {
		t.Fatalf("int[].getInterfaces() = %v; want [Cloneable.class, Serializable.class]", arrayInterfacesValue)
	}
	for _, tc := range []struct {
		destino, origen string
		want            int32
	}{
		{"Lcom/fixture/Base;", "Lcom/fixture/Child;", 1},
		{"Lcom/fixture/Marker;", "Lcom/fixture/Child;", 1},
		{"Lcom/fixture/Marker;", "Lcom/fixture/Base;", 0},
		{"Ljava/lang/Object;", "[I", 1},
		{"Ljava/lang/Cloneable;", "[I", 1},
		{"[Ljava/lang/Object;", "[Ljava/lang/String;", 1},
		{"[I", "[J", 0},
	} {
		got, ok, err := m.intentaStub([]string{"Ljava/lang/Class;"}, "isAssignableFrom",
			"(Ljava/lang/Class;)Z", []any{literal(tc.origen)}, literal(tc.destino))
		if err != nil || !ok || got != tc.want {
			t.Errorf("%s.isAssignableFrom(%s) = %v, ok=%v err=%v; want %d",
				tc.destino, tc.origen, got, ok, err, tc.want)
		}
	}
	if _, conocido := claseAsignableDesdeDex(programa, "Lcom/fixture/Marker;", "Lexternal/Unknown;"); conocido {
		t.Fatal("an unknown external class must keep the result unresolved")
	}
	if len(m.avisos) != 0 {
		t.Fatalf("metadata available in the DEX produced approximation warnings: %v", m.avisos)
	}
}

func TestMapPutAllCopiesOnlyExistingEntries(t *testing.T) {
	m := nuevaMaquina(nil, nil)
	destino := &objetoDalvik{clase: "Ljava/util/HashMap;", campos: map[string]any{
		"mapa.datos": map[string]any{"kept": int32(1)},
	}}
	origen := &objetoDalvik{clase: "Ljava/util/LinkedHashMap;", campos: map[string]any{
		"mapa.datos": map[string]any{"copied": int32(2)},
	}}
	got, ok, err := m.intentaStub([]string{"Ljava/util/Map;", "Ljava/util/HashMap;"},
		"putAll", "(Ljava/util/Map;)V", []any{origen}, destino)
	if err != nil || !ok || got != nil {
		t.Fatalf("Map.putAll() = %v, ok=%v err=%v; want handled void call", got, ok, err)
	}
	data := datosDelMapa(destino)
	if data["kept"] != int32(1) || data["copied"] != int32(2) {
		t.Fatalf("Map.putAll destination = %#v; want original and copied entries", data)
	}
	datosDelMapa(origen)["later"] = int32(3)
	if _, exists := data["later"]; exists {
		t.Fatal("Map.putAll shared the source map instead of copying its entries")
	}
}

func TestActivityFragmentManagerKeepsLifecycleReportFragmentInert(t *testing.T) {
	m := nuevaMaquina(nil, nil)
	activity := &objetoDalvik{clase: "Landroid/app/Activity;", campos: map[string]any{}}
	managerValue, ok, err := m.intentaStub([]string{"Landroid/app/Activity;"}, "getFragmentManager",
		"()Landroid/app/FragmentManager;", nil, activity)
	manager, isManager := managerValue.(*objetoDalvik)
	if err != nil || !ok || !isManager || manager.clase != "Landroid/app/FragmentManager;" {
		t.Fatalf("Activity.getFragmentManager() = %v, ok=%v err=%v", managerValue, ok, err)
	}
	fragmentValue, ok, err := m.intentaStub([]string{"Landroid/app/FragmentManager;"}, "findFragmentByTag",
		"(Ljava/lang/String;)Landroid/app/Fragment;",
		[]any{cadenaObjeto("androidx.lifecycle.LifecycleDispatcher.report_fragment_tag")}, manager)
	fragment, isFragment := fragmentValue.(*objetoDalvik)
	if err != nil || !ok || !isFragment || fragment.clase != "Landroid/app/Fragment;" ||
		fragment.campos["fragment.tag"] != "androidx.lifecycle.LifecycleDispatcher.report_fragment_tag" {
		t.Fatalf("findFragmentByTag(ReportFragment) = %v, ok=%v err=%v", fragmentValue, ok, err)
	}
	other, ok, err := m.intentaStub([]string{"Landroid/app/FragmentManager;"}, "findFragmentByTag",
		"(Ljava/lang/String;)Landroid/app/Fragment;", []any{cadenaObjeto("other")}, manager)
	if err != nil || !ok || other != nil {
		t.Fatalf("findFragmentByTag(other) = %v, ok=%v err=%v; want null in empty preview manager", other, ok, err)
	}
}

func TestFloatingPointPredicatesMatchJavaSemantics(t *testing.T) {
	m := nuevaMaquina(nil, nil)
	for _, tc := range []struct {
		class, proto, name string
		value              any
		want               int32
	}{
		{"Ljava/lang/Double;", "(D)Z", "isNaN", math.NaN(), 1},
		{"Ljava/lang/Double;", "(D)Z", "isInfinite", math.Inf(1), 1},
		{"Ljava/lang/Float;", "(F)Z", "isNaN", float32(1.5), 0},
		{"Ljava/lang/Float;", "(F)Z", "isInfinite", float32(math.Inf(-1)), 1},
	} {
		got, ok, err := m.intentaStub([]string{tc.class}, tc.name, tc.proto,
			[]any{tc.value}, nil)
		if err != nil || !ok || got != tc.want {
			t.Errorf("%s.%s(%v) = %v, ok=%v err=%v; want %d",
				tc.class, tc.name, tc.value, got, ok, err, tc.want)
		}
	}
}

func TestFloatingPointCompareMatchesJavaOrdering(t *testing.T) {
	m := nuevaMaquina(nil, nil)
	for _, tc := range []struct {
		class, proto string
		a, b         any
		want         int32
	}{
		{"Ljava/lang/Double;", "(DD)I", float64(0), math.Copysign(0, -1), 1},
		{"Ljava/lang/Double;", "(DD)I", math.NaN(), math.Inf(1), 1},
		{"Ljava/lang/Double;", "(DD)I", float64(-2), float64(1), -1},
		{"Ljava/lang/Float;", "(FF)I", float32(0), float32(math.Copysign(0, -1)), 1},
		{"Ljava/lang/Float;", "(FF)I", math.Float32frombits(0xff800001), float32(math.NaN()), 0},
		{"Ljava/lang/Float;", "(FF)I", float32(3), float32(3), 0},
	} {
		got, ok, err := m.intentaStub([]string{tc.class}, "compare", tc.proto,
			[]any{tc.a, tc.b}, nil)
		if err != nil || !ok || got != tc.want {
			t.Errorf("%s.compare(%v, %v) = %v, ok=%v err=%v; want %d",
				tc.class, tc.a, tc.b, got, ok, err, tc.want)
		}
	}
}

func TestFloatingPointBitConversionsMatchJavaSemantics(t *testing.T) {
	m := nuevaMaquina(nil, nil)
	floatNaN := math.Float32frombits(0xffc00001)
	doubleNaN := math.Float64frombits(0xfff8000000000001)
	checks := []struct {
		class, name, proto string
		arg                any
		want               any
	}{
		{"Ljava/lang/Float;", "floatToRawIntBits", "(F)I", floatNaN, int32(-4194303)},
		{"Ljava/lang/Float;", "floatToIntBits", "(F)I", floatNaN, int32(0x7fc00000)},
		{"Ljava/lang/Double;", "doubleToRawLongBits", "(D)J", doubleNaN, int64(-2251799813685247)},
		{"Ljava/lang/Double;", "doubleToLongBits", "(D)J", doubleNaN, int64(0x7ff8000000000000)},
	}
	for _, tc := range checks {
		got, ok, err := m.intentaStub([]string{tc.class}, tc.name, tc.proto, []any{tc.arg}, nil)
		if err != nil || !ok || got != tc.want {
			t.Errorf("%s.%s(%v) = %v, ok=%v err=%v; want %v", tc.class, tc.name, tc.arg, got, ok, err, tc.want)
		}
	}
	f, ok, err := m.intentaStub([]string{"Ljava/lang/Float;"}, "intBitsToFloat", "(I)F",
		[]any{int32(-2147483648)}, nil)
	if err != nil || !ok || !math.Signbit(float64(f.(float32))) {
		t.Fatalf("Float.intBitsToFloat(-0) = %v, ok=%v err=%v; want negative zero", f, ok, err)
	}
	d, ok, err := m.intentaStub([]string{"Ljava/lang/Double;"}, "longBitsToDouble", "(J)D",
		[]any{int64(-9223372036854775808)}, nil)
	if err != nil || !ok || !math.Signbit(d.(float64)) {
		t.Fatalf("Double.longBitsToDouble(-0) = %v, ok=%v err=%v; want negative zero", d, ok, err)
	}
}

func TestAppCompatLayoutInflaterFactoryReflectionIsInMemory(t *testing.T) {
	m := nuevaMaquina(nil, nil)
	layoutInflaterClass := &objetoDalvik{clase: "Ljava/lang/Class;", campos: map[string]any{
		"Ljava/lang/Class;.$tipo": "Landroid/view/LayoutInflater;",
	}}
	fieldValue, ok, err := m.intentaStub([]string{"Ljava/lang/Class;"}, "getDeclaredField",
		"(Ljava/lang/String;)Ljava/lang/reflect/Field;", []any{cadenaObjeto("mFactory2")}, layoutInflaterClass)
	field, isField := fieldValue.(*objetoDalvik)
	if err != nil || !ok || !isField || field.clase != "Ljava/lang/reflect/Field;" {
		t.Fatalf("LayoutInflater.getDeclaredField(mFactory2) = %v, ok=%v err=%v", fieldValue, ok, err)
	}
	if _, ok, err = m.intentaStub([]string{"Ljava/lang/reflect/Field;"}, "setAccessible",
		"(Z)V", []any{int32(1)}, field); err != nil || !ok {
		t.Fatalf("Field.setAccessible(true): ok=%v err=%v", ok, err)
	}
	inflater := &objetoDalvik{clase: "Landroid/view/LayoutInflater;", campos: map[string]any{}}
	factory1 := objetoInerte("Landroid/view/LayoutInflater$Factory2;", markerInerteNativo)
	if _, ok, err = m.intentaStub([]string{"Ljava/lang/reflect/Field;"}, "set",
		"(Ljava/lang/Object;Ljava/lang/Object;)V", []any{inflater, factory1}, field); err != nil || !ok {
		t.Fatalf("Field.set(LayoutInflater, Factory2): ok=%v err=%v", ok, err)
	}
	got, ok, err := m.intentaStub([]string{"Landroid/view/LayoutInflater;"}, "getFactory",
		"()Landroid/view/LayoutInflater$Factory;", nil, inflater)
	if err != nil || !ok || got != factory1 {
		t.Fatalf("LayoutInflater.getFactory() = %v, ok=%v err=%v; want the reflected Factory2", got, ok, err)
	}
	factory2 := objetoInerte("Landroid/view/LayoutInflater$Factory2;", markerInerteNativo)
	if _, ok, err = m.intentaStub([]string{"Landroid/view/LayoutInflater;"}, "setFactory2",
		"(Landroid/view/LayoutInflater$Factory2;)V", []any{factory2}, inflater); err != nil || !ok {
		t.Fatalf("LayoutInflater.setFactory2: ok=%v err=%v", ok, err)
	}
	got, ok, err = m.intentaStub([]string{"Landroid/view/LayoutInflater;"}, "getFactory",
		"()Landroid/view/LayoutInflater$Factory;", nil, inflater)
	if err != nil || !ok || got != factory2 {
		t.Fatalf("LayoutInflater.getFactory() after setFactory2 = %v, ok=%v err=%v", got, ok, err)
	}
	_, ok, err = m.intentaStub([]string{"Ljava/lang/Class;"}, "getDeclaredField",
		"(Ljava/lang/String;)Ljava/lang/reflect/Field;", []any{cadenaObjeto("unknown")}, layoutInflaterClass)
	if err != nil || ok {
		t.Fatalf("getDeclaredField(unknown): ok=%v err=%v; want unsupported field to remain unhandled", ok, err)
	}
}
