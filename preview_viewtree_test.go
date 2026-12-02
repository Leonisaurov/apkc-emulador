package main

import "testing"

func TestViewTreeOwnersSeBuscanEnLaCadenaDePadres(t *testing.T) {
	m := nuevaMaquina(&programaDalvik{dex: &dexFile{}, clases: map[string]*claseDalvik{}}, nil)
	root := &objetoDalvik{clase: "Landroid/view/ViewGroup;", campos: map[string]any{}}
	child := &objetoDalvik{clase: "Landroid/view/View;", campos: map[string]any{}}
	layoutParams := &objetoDalvik{clase: "Landroid/view/ViewGroup$LayoutParams;", campos: map[string]any{}}

	if _, ok, err := m.intentaStub([]string{"Landroid/view/ViewGroup;"}, "addView",
		"(Landroid/view/View;Landroid/view/ViewGroup$LayoutParams;)V",
		[]any{child, layoutParams}, root); !ok || err != nil {
		t.Fatalf("addView no enlazó el hijo: ok=%v err=%v", ok, err)
	}
	if child.campos[clavePadreVista] != root {
		t.Fatal("addView no conservó el padre de la vista")
	}

	tipos := []struct {
		clase string
		tipo  string
	}{
		{"Landroidx/lifecycle/ViewTreeLifecycleOwner;", "Landroidx/lifecycle/LifecycleOwner;"},
		{"Landroidx/lifecycle/ViewTreeViewModelStoreOwner;", "Landroidx/lifecycle/ViewModelStoreOwner;"},
		{"Landroidx/savedstate/ViewTreeSavedStateRegistryOwner;", "Landroidx/savedstate/SavedStateRegistryOwner;"},
	}
	refs := &dexFile{}
	llama := func(owner, nombre string, params []string, retorno string, valores ...any) any {
		idx := uint32(len(refs.methods))
		refs.methods = append(refs.methods, dexMethod{owner: owner, name: nombre,
			proto: dexProto{params: params, returnType: retorno}})
		registros := make([]int, len(valores))
		regs := make([]any, len(valores))
		for i, valor := range valores {
			registros[i], regs[i] = i, valor
		}
		resultado, err := m.invoca(0x71, refs, idx, registros, regs, "Lprueba/Caller;")
		if err != nil {
			t.Fatalf("%s.%s: %v", owner, nombre, err)
		}
		return resultado
	}

	for i, tipo := range tipos {
		owner := &objetoDalvik{clase: tipo.tipo, campos: map[string]any{}, texto: string(rune('A' + i))}
		llama(tipo.clase, "set", []string{"Landroid/view/View;", tipo.tipo}, "V", root, owner)
		if got := llama(tipo.clase, "get", []string{"Landroid/view/View;"}, tipo.tipo, child); got != owner {
			t.Errorf("%s.get(child) = %v; want el propietario fijado en su padre", tipo.clase, got)
		}
	}

	lifecycle := tipos[0]
	local := &objetoDalvik{clase: lifecycle.tipo, campos: map[string]any{}}
	llama(lifecycle.clase, "set", []string{"Landroid/view/View;", lifecycle.tipo}, "V", child, local)
	if got := llama(lifecycle.clase, "get", []string{"Landroid/view/View;"}, lifecycle.tipo, child); got != local {
		t.Fatal("el propietario local no tuvo precedencia sobre el del padre")
	}
	llama(lifecycle.clase, "set", []string{"Landroid/view/View;", lifecycle.tipo}, "V", child, nil)
	if got := llama(lifecycle.clase, "get", []string{"Landroid/view/View;"}, lifecycle.tipo, child); got != root.campos["viewtree.owner:"+lifecycle.clase] {
		t.Fatal("set(view, null) no quitó el propietario local para volver al del padre")
	}

	if _, ok, err := m.intentaStub([]string{"Landroid/view/ViewGroup;"}, "removeAllViews", "()V", nil, root); !ok || err != nil {
		t.Fatalf("removeAllViews no se atendió: ok=%v err=%v", ok, err)
	}
	if got := llama(lifecycle.clase, "get", []string{"Landroid/view/View;"}, lifecycle.tipo, child); got != nil {
		t.Fatalf("la vista retirada heredó un propietario de su padre anterior: %v", got)
	}
}
