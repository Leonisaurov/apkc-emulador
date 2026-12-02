package main

import (
	"archive/zip"
	"bytes"
	"os"
	"testing"
)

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
