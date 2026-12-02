package main

import "testing"

func TestComposeLocalViewUsaOwnersDeLaActivity(t *testing.T) {
	const ownerLocalClass = "Landroidx/compose/ui/platform/AndroidCompositionLocals_androidKt;"
	local := &objetoDalvik{clase: "Landroidx/compose/runtime/ProvidableCompositionLocal;", campos: map[string]any{}}
	activity := &objetoDalvik{clase: "Landroidx/activity/ComponentActivity;", campos: map[string]any{}}
	prog := &programaDalvik{dex: &dexFile{}, clases: map[string]*claseDalvik{
		ownerLocalClass: {nombre: ownerLocalClass, estaticos: map[string]any{
			localVistaAndroidCompose: local,
		}},
	}}
	m := nuevaMaquina(prog, nil)
	m.actividad = activity
	composer := &objetoDalvik{clase: "Landroidx/compose/runtime/Composer;", campos: map[string]any{
		marcadorComposer: true,
	}}

	got, ok, err := m.composeComposer(composer, "consume",
		"(Landroidx/compose/runtime/CompositionLocal;)Ljava/lang/Object;", []any{local})
	if err != nil || !ok {
		t.Fatalf("Composer.consume(LocalView) = %v, ok=%v err=%v", got, ok, err)
	}
	vista, ok := got.(*objetoDalvik)
	if !ok || vista == nil || vista.clase != "Landroidx/compose/ui/platform/ComposeView;" {
		t.Fatalf("LocalView = %#v; want a ComposeView", got)
	}

	for _, owner := range []struct {
		ref  dexMethod
		tipo string
	}{
		{dexMethod{owner: "Landroidx/lifecycle/ViewTreeLifecycleOwner;", name: "get",
			proto: dexProto{params: []string{"Landroid/view/View;"}, returnType: "Landroidx/lifecycle/LifecycleOwner;"}},
			"Landroidx/lifecycle/LifecycleOwner;"},
		{dexMethod{owner: "Landroidx/lifecycle/ViewTreeViewModelStoreOwner;", name: "get",
			proto: dexProto{params: []string{"Landroid/view/View;"}, returnType: "Landroidx/lifecycle/ViewModelStoreOwner;"}},
			"Landroidx/lifecycle/ViewModelStoreOwner;"},
		{dexMethod{owner: "Landroidx/savedstate/ViewTreeSavedStateRegistryOwner;", name: "get",
			proto: dexProto{params: []string{"Landroid/view/View;"}, returnType: "Landroidx/savedstate/SavedStateRegistryOwner;"}},
			"Landroidx/savedstate/SavedStateRegistryOwner;"},
		{dexMethod{owner: "Landroidx/activity/ViewTreeOnBackPressedDispatcherOwner;", name: "get",
			proto: dexProto{params: []string{"Landroid/view/View;"}, returnType: "Landroidx/activity/OnBackPressedDispatcherOwner;"}},
			"Landroidx/activity/OnBackPressedDispatcherOwner;"},
	} {
		value, atendida, err := m.atiendePropietarioVista(owner.ref, []any{vista})
		if err != nil || !atendida || value != activity {
			t.Errorf("%s.get(LocalView) = %v, atendida=%v err=%v; want Activity", owner.ref.owner,
				value, atendida, err)
		}
	}
}
