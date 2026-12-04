package main

import "strings"

const descriptorObjetoDalvik = "Ljava/lang/Object;"

// dexesPrograma conserva los DEX de la APK para consultas de metadata cuya clase puede vivir en
// cualquier módulo multidex. Los programas de pruebas antiguos solo rellenan `dex`, así que ese
// campo sigue siendo el fallback.
func dexesPrograma(prog *programaDalvik) []*dexFile {
	if prog == nil {
		return nil
	}
	if len(prog.dexes) > 0 {
		return prog.dexes
	}
	if prog.dex != nil {
		return []*dexFile{prog.dex}
	}
	return nil
}

func campoDeclaradoEnDex(prog *programaDalvik, owner, name, tipo string) bool {
	for _, d := range dexesPrograma(prog) {
		for _, field := range d.fields {
			if field.owner == owner && field.name == name && field.typeOf == tipo {
				return true
			}
		}
	}
	return false
}

func campoEstadoJob(prog *programaDalvik, owner string) string {
	for _, name := range []string{"_state$volatile", "_state"} {
		if campoDeclaradoEnDex(prog, owner, name, descriptorObjetoDalvik) {
			return owner + "." + name
		}
	}
	return ""
}

// esTransicionDeCompletadoJob reconoce `tryMakeCompleting(Object,Object):Object` también cuando
// R8 renombra la clase y el método. El campo `_state` y el AtomicReferenceFieldUpdater son parte
// de la estructura de JobSupport: no se depende de nombres de una app ni de su namespace.
func esTransicionDeCompletadoJob(prog *programaDalvik, ref dexMethod) bool {
	if prog == nil {
		return false
	}
	if ref.proto.returnType != descriptorObjetoDalvik || len(ref.proto.params) != 2 ||
		ref.proto.params[0] != descriptorObjetoDalvik || ref.proto.params[1] != descriptorObjetoDalvik {
		return false
	}
	clave := ref.owner + "\x00" + ref.name
	if prog.jobTransicionesVistas[clave] {
		return prog.jobTransicionesCache[clave]
	}
	if prog.jobTransicionesVistas == nil {
		prog.jobTransicionesVistas = map[string]bool{}
	}
	if prog.jobTransicionesCache == nil {
		prog.jobTransicionesCache = map[string]bool{}
	}
	prog.jobTransicionesVistas[clave] = true
	if campoEstadoJob(prog, ref.owner) == "" ||
		!hayCampoConTipoEnDex(prog, ref.owner, "Ljava/util/concurrent/atomic/AtomicReferenceFieldUpdater;") {
		return false
	}
	clase := prog.clases[ref.owner]
	if clase == nil {
		return false
	}
	candidatos := 0
	for _, metodo := range clase.metodos {
		if metodo != nil && metodo.proto == "(Ljava/lang/Object;Ljava/lang/Object;)Ljava/lang/Object;" {
			candidatos++
		}
	}
	prog.jobTransicionesCache[clave] = candidatos == 1
	return candidatos == 1
}

func hayCampoConTipoEnDex(prog *programaDalvik, owner, tipo string) bool {
	for _, d := range dexesPrograma(prog) {
		for _, field := range d.fields {
			if field.owner == owner && field.typeOf == tipo {
				return true
			}
		}
	}
	return false
}

// esEstadoVacioActivoJob identifica el estado Empty activo usado por JobSupport. En builds sin
// minificación conserva el descriptor `Empty`; en R8 el estado mantiene el marcador Incomplete,
// un solo booleano activo y su getter booleano, aunque se renombren clase e interfaz.
func esEstadoVacioActivoJob(prog *programaDalvik, estado *objetoDalvik) bool {
	if prog == nil || estado == nil {
		return false
	}
	if strings.HasSuffix(estado.clase, "Lkotlinx/coroutines/Empty;") {
		return true
	}
	clase := prog.clases[estado.clase]
	if clase == nil || len(clase.interfaces) == 0 {
		return false
	}
	booleanos := 0
	campos := 0
	for _, d := range dexesPrograma(prog) {
		for _, field := range d.fields {
			if field.owner != estado.clase {
				continue
			}
			campos++
			if field.typeOf == "Z" {
				booleanos++
			}
		}
	}
	if campos != 1 || booleanos != 1 {
		return false
	}
	getterBooleano := false
	for _, metodo := range clase.metodos {
		if metodo != nil && metodo.proto == "()Z" {
			getterBooleano = true
			break
		}
	}
	if !getterBooleano {
		return false
	}
	for clave, valor := range estado.campos {
		if !strings.HasPrefix(clave, estado.clase+".") {
			continue
		}
		switch activo := valor.(type) {
		case bool:
			return activo
		case int32:
			return activo != 0
		case int:
			return activo != 0
		}
	}
	return false
}

// esPropuestaExcepcionalJob detecta el wrapper CompletedExceptionally por su dato estructural: un
// Throwable como causa, un flag `_handled` y el updater atómico que protege ese flag. R8 puede
// cambiar el descriptor de clase y el nombre del campo de causa, pero no sus tipos.
func esPropuestaExcepcionalJob(prog *programaDalvik, propuesta *objetoDalvik) bool {
	if prog == nil || propuesta == nil {
		return false
	}
	if strings.HasSuffix(propuesta.clase, "Lkotlinx/coroutines/CompletedExceptionally;") {
		return true
	}
	if !campoDeclaradoEnDex(prog, propuesta.clase, "_handled", "I") ||
		!hayCampoConTipoEnDex(prog, propuesta.clase, "Ljava/util/concurrent/atomic/AtomicIntegerFieldUpdater;") {
		return false
	}
	_, tieneHandled := propuesta.campos[propuesta.clase+"._handled"]
	if !tieneHandled {
		return false
	}
	for clave, valor := range propuesta.campos {
		if !strings.HasPrefix(clave, propuesta.clase+".") {
			continue
		}
		if _, ok := valor.(*objetoDalvik); !ok {
			continue
		}
		if campoDeclaradoEnDex(prog, propuesta.clase, clave[len(propuesta.clase)+1:], "Ljava/lang/Throwable;") {
			return true
		}
	}
	return false
}
