package main

// Los IDs siguientes son claves simbólicas del almacén de metadatos Java invitado. No son offsets
// del host ni direcciones de ART. HiddenApiBypass usa Unsafe para hacer aritmética sobre metadatos
// privados de una VM; el preview solo puede contestar esa secuencia con objetos virtuales Go.
const (
	unsafeCampoArtMethod        int64 = 0x10
	unsafeCampoDeclaringClass   int64 = 0x11
	unsafeCampoArtFieldOrMethod int64 = 0x12
	unsafeCampoClassIFields     int64 = 0x20
	unsafeCampoClassSFields     int64 = 0x21
	unsafeCampoClassMethods     int64 = 0x22
)

const claseHiddenApiNeverCall = "Lorg/lsposed/hiddenapibypass/Helper$NeverCall;"

func claseRuntimeVirtual(descriptor string) bool {
	switch descriptor {
	case "Ljava/lang/Class;", "Ljava/lang/ClassLoader;", "Ljava/lang/reflect/Field;",
		"Ljava/lang/reflect/Method;", "Ljava/lang/reflect/Executable;",
		"Ljava/lang/invoke/MethodHandle;", "Ljava/lang/invoke/MethodHandles;",
		"Ljava/lang/invoke/MethodHandles$Lookup;", "Lsun/misc/Unsafe;",
		"Ldalvik/system/VMRuntime;":
		return true
	default:
		return false
	}
}

func descriptorRuntimeCampo(owner, name string) (string, bool) {
	switch owner {
	case "Ljava/lang/reflect/Executable;":
		switch name {
		case "artMethod":
			return "J", true
		case "declaringClass":
			return "Ljava/lang/Class;", true
		}
	case "Ljava/lang/invoke/MethodHandle;":
		if name == "artFieldOrMethod" {
			return "J", true
		}
	case "Ljava/lang/Class;":
		switch name {
		case "iFields", "sFields", "methods":
			return "J", true
		}
	case "Lorg/lsposed/hiddenapibypass/Helper$Executable;":
		switch name {
		case "artMethod":
			return "J", true
		case "declaringClass":
			return "Ljava/lang/Class;", true
		}
	case "Lorg/lsposed/hiddenapibypass/Helper$MethodHandle;":
		if name == "artFieldOrMethod" {
			return "J", true
		}
	case "Lorg/lsposed/hiddenapibypass/Helper$Class;":
		switch name {
		case "iFields", "sFields", "methods":
			return "J", true
		}
	}
	return "", false
}

func offsetRuntimeCampo(owner, name string) (int64, bool) {
	switch owner + "." + name {
	case "Ljava/lang/reflect/Executable;.artMethod":
		return unsafeCampoArtMethod, true
	case "Ljava/lang/reflect/Executable;.declaringClass":
		return unsafeCampoDeclaringClass, true
	case "Ljava/lang/invoke/MethodHandle;.artFieldOrMethod":
		return unsafeCampoArtFieldOrMethod, true
	case "Lorg/lsposed/hiddenapibypass/Helper$Executable;.artMethod":
		return unsafeCampoArtMethod, true
	case "Lorg/lsposed/hiddenapibypass/Helper$Executable;.declaringClass":
		return unsafeCampoDeclaringClass, true
	case "Lorg/lsposed/hiddenapibypass/Helper$MethodHandle;.artFieldOrMethod":
		return unsafeCampoArtFieldOrMethod, true
	case "Ljava/lang/Class;.iFields":
		return unsafeCampoClassIFields, true
	case "Ljava/lang/Class;.sFields":
		return unsafeCampoClassSFields, true
	case "Ljava/lang/Class;.methods":
		return unsafeCampoClassMethods, true
	case "Lorg/lsposed/hiddenapibypass/Helper$Class;.iFields":
		return unsafeCampoClassIFields, true
	case "Lorg/lsposed/hiddenapibypass/Helper$Class;.sFields":
		return unsafeCampoClassSFields, true
	case "Lorg/lsposed/hiddenapibypass/Helper$Class;.methods":
		return unsafeCampoClassMethods, true
	default:
		return 0, false
	}
}

func metodoRuntimeAddr(owner, name string) (int64, bool) {
	if owner != claseHiddenApiNeverCall {
		return 0, false
	}
	switch name {
	case "a":
		return 0x800030, true
	case "b":
		return 0x800040, true
	default:
		return 0, false
	}
}

func campoRuntimeAddr(owner, name string) (int64, bool) {
	if owner != claseHiddenApiNeverCall {
		return 0, false
	}
	switch name {
	case "i":
		return 0x900030, true
	case "j":
		return 0x900040, true
	default:
		return 0, false
	}
}

func argumentoLongVirtual(valor any) (int64, bool) {
	switch v := valor.(type) {
	case int64:
		return v, true
	case int32:
		return int64(v), true
	case int:
		return int64(v), true
	default:
		return 0, false
	}
}

// intentaRuntimeUnsafe atiende solamente la superficie que el DEX real de HiddenApiBypass usa al
// inicializarse. Refleja clases y campos concretos y calcula valores en un espacio simbólico. No
// abre reflexión general, no apunta a memoria del proceso y no permite que Unsafe toque el host.
func (m *maquinaDalvik) intentaRuntimeUnsafe(candidatos []string, nombre, proto string,
	vals []any, receptor any) (any, bool, error) {
	es := func(descriptor string) bool {
		for _, candidato := range candidatos {
			if candidato == descriptor || (len(candidato) > len(descriptor) && candidato[len(candidato)-len(descriptor):] == descriptor) {
				return true
			}
		}
		return false
	}
	obj, _ := receptor.(*objetoDalvik)
	esClassLoader := obj != nil && (m.esDe(obj, "Ljava/lang/ClassLoader;") ||
		m.esDe(obj, "Ldalvik/system/PathClassLoader;") ||
		obj.clase == "Lorg/lsposed/hiddenapibypass/CoreOjClassLoader;")
	if nombre == "findClass" && esClassLoader && len(vals) == 1 &&
		proto == "(Ljava/lang/String;)Ljava/lang/Class;" {
		// ClassLoader.findClass es el fallback que CoreOjClassLoader captura para traducir tres
		// clases ART a Helper$* del APK. Solo esa clase pasa después por esa traducción.
		return nil, true, nuevaExcepcion("Ljava/lang/ClassNotFoundException;", "%s", textoDe(vals[0]))
	}

	if nombre == "loadClass" && esClassLoader &&
		(proto == "(Ljava/lang/String;)Ljava/lang/Class;" && len(vals) == 1 ||
			proto == "(Ljava/lang/String;Z)Ljava/lang/Class;" && len(vals) == 2) {
		descriptor := descriptorDeNombreBinario(textoDe(vals[0]))
		if claseRuntimeVirtual(descriptor) {
			return &objetoDalvik{clase: "Ljava/lang/Class;", campos: map[string]any{
				"Ljava/lang/Class;.$tipo": descriptor,
			}}, true, nil
		}
	}

	if nombre == "getDeclaredField" && len(vals) == 1 && obj != nil && obj.clase == "Ljava/lang/Class;" &&
		proto == "(Ljava/lang/String;)Ljava/lang/reflect/Field;" {
		owner, fieldName := claseDeLiteral(obj), textoDe(vals[0])
		if !claseRuntimeVirtual(owner) {
			return nil, false, nil
		}
		tipo, existe := descriptorRuntimeCampo(owner, fieldName)
		if !existe {
			return nil, true, nuevaExcepcion("Ljava/lang/NoSuchFieldException;", "%s.%s", owner, fieldName)
		}
		return &objetoDalvik{clase: "Ljava/lang/reflect/Field;", campos: map[string]any{
			"reflection.field.owner":   owner,
			"reflection.field.name":    fieldName,
			"reflection.field.type":    tipo,
			"reflection.field.static":  false,
			"reflection.field.virtual": true,
		}}, true, nil
	}

	if nombre == "getDeclaredMethod" && len(vals) == 2 && obj != nil && obj.clase == "Ljava/lang/Class;" &&
		proto == "(Ljava/lang/String;[Ljava/lang/Class;)Ljava/lang/reflect/Method;" &&
		claseDeLiteral(obj) == "Lsun/misc/Unsafe;" && textoDe(vals[0]) == "getUnsafe" {
		parametros, ok := vals[1].(*arregloDalvik)
		if !ok || parametros == nil || len(parametros.datos) != 0 {
			return nil, true, nuevaExcepcion("Ljava/lang/NoSuchMethodException;", "Unsafe.getUnsafe")
		}
		return &objetoDalvik{clase: "Ljava/lang/reflect/Method;", campos: map[string]any{
			"reflection.method.owner":   "Lsun/misc/Unsafe;",
			"reflection.method.name":    "getUnsafe",
			"reflection.method.proto":   "()Lsun/misc/Unsafe;",
			"reflection.method.params":  []string{},
			"reflection.method.static":  true,
			"reflection.method.virtual": true,
		}}, true, nil
	}

	if nombre == "setAccessible" && len(vals) == 1 && proto == "(Z)V" && obj != nil &&
		obj.clase == "Ljava/lang/reflect/Method;" && obj.campos["reflection.method.virtual"] == true {
		obj.campos["reflection.method.accessible"] = vals[0] == int32(1)
		return nil, true, nil
	}

	if nombre == "invoke" && len(vals) == 2 && obj != nil && obj.clase == "Ljava/lang/reflect/Method;" &&
		proto == "(Ljava/lang/Object;[Ljava/lang/Object;)Ljava/lang/Object;" &&
		obj.campos["reflection.method.owner"] == "Lsun/misc/Unsafe;" &&
		obj.campos["reflection.method.name"] == "getUnsafe" {
		args, ok := vals[1].(*arregloDalvik)
		nulo := vals[0] == nil || vals[0] == int32(0)
		if !nulo || !ok || args == nil || len(args.datos) != 0 {
			return nil, true, nuevaExcepcion("Ljava/lang/IllegalArgumentException;", "wrong number or receiver for static invocation")
		}
		m.avisaAproximacionApi(candidatos, nombre, proto, "unsafe-metadata-virtual",
			"Unsafe se limita a metadatos simbólicos Go; no expone direcciones ni memoria ART/host")
		return &objetoDalvik{clase: "Lsun/misc/Unsafe;", campos: map[string]any{
			"unsafe.virtual": true,
		}}, true, nil
	}

	if nombre == "lookup" && es("Ljava/lang/invoke/MethodHandles;") && proto == "()Ljava/lang/invoke/MethodHandles$Lookup;" && len(vals) == 0 {
		return &objetoDalvik{clase: "Ljava/lang/invoke/MethodHandles$Lookup;", campos: map[string]any{
			"methodhandles.lookup.virtual": true,
		}}, true, nil
	}

	if obj != nil && obj.clase == "Ljava/lang/invoke/MethodHandles$Lookup;" && len(vals) == 1 &&
		proto == "(Ljava/lang/reflect/Method;)Ljava/lang/invoke/MethodHandle;" && nombre == "unreflect" {
		metodo, ok := vals[0].(*objetoDalvik)
		if !ok || metodo == nil || metodo.clase != "Ljava/lang/reflect/Method;" {
			return nil, true, nuevaExcepcion("Ljava/lang/IllegalArgumentException;", "unreflect requires a Method")
		}
		owner, _ := metodo.campos["reflection.method.owner"].(string)
		name, _ := metodo.campos["reflection.method.name"].(string)
		addr, ok := metodoRuntimeAddr(owner, name)
		if !ok {
			return nil, true, nuevaExcepcion("Ljava/lang/IllegalArgumentException;", "method has no virtual ART metadata: %s.%s", owner, name)
		}
		return &objetoDalvik{clase: "Ljava/lang/invoke/MethodHandle;", campos: map[string]any{
			"unsafe.virtual.artFieldOrMethod": addr,
			"methodhandle.owner":              owner,
			"methodhandle.name":               name,
		}}, true, nil
	}

	if obj != nil && obj.clase == "Ljava/lang/invoke/MethodHandles$Lookup;" && len(vals) == 1 &&
		proto == "(Ljava/lang/reflect/Field;)Ljava/lang/invoke/MethodHandle;" && nombre == "unreflectGetter" {
		field, ok := vals[0].(*objetoDalvik)
		if !ok || field == nil || field.clase != "Ljava/lang/reflect/Field;" {
			return nil, true, nuevaExcepcion("Ljava/lang/IllegalArgumentException;", "unreflectGetter requires a Field")
		}
		owner, _ := field.campos["reflection.field.owner"].(string)
		name, _ := field.campos["reflection.field.name"].(string)
		addr, ok := campoRuntimeAddr(owner, name)
		if !ok {
			return nil, true, nuevaExcepcion("Ljava/lang/IllegalArgumentException;", "field has no virtual ART metadata: %s.%s", owner, name)
		}
		return &objetoDalvik{clase: "Ljava/lang/invoke/MethodHandle;", campos: map[string]any{
			"unsafe.virtual.artFieldOrMethod": addr,
			"methodhandle.owner":              owner,
			"methodhandle.name":               name,
		}}, true, nil
	}

	if obj != nil && obj.clase == "Lsun/misc/Unsafe;" && obj.campos["unsafe.virtual"] == true {
		switch nombre {
		case "objectFieldOffset":
			if len(vals) == 1 && proto == "(Ljava/lang/reflect/Field;)J" {
				field, ok := vals[0].(*objetoDalvik)
				if !ok || field == nil || field.clase != "Ljava/lang/reflect/Field;" {
					return nil, true, nuevaExcepcion("Ljava/lang/IllegalArgumentException;", "objectFieldOffset requires a Field")
				}
				owner, _ := field.campos["reflection.field.owner"].(string)
				name, _ := field.campos["reflection.field.name"].(string)
				token, ok := offsetRuntimeCampo(owner, name)
				if !ok {
					return nil, true, nuevaExcepcion("Ljava/lang/IllegalArgumentException;", "field has no virtual Unsafe slot: %s.%s", owner, name)
				}
				return token, true, nil
			}
		case "getLong":
			if len(vals) == 2 && proto == "(Ljava/lang/Object;J)J" {
				token, ok := argumentoLongVirtual(vals[1])
				if !ok {
					return nil, true, nuevaExcepcion("Ljava/lang/IllegalArgumentException;", "Unsafe.getLong offset is not a long")
				}
				target, _ := vals[0].(*objetoDalvik)
				if token == unsafeCampoArtFieldOrMethod && target != nil && target.clase == "Ljava/lang/invoke/MethodHandle;" {
					if addr, ok := argumentoLongVirtual(target.campos["unsafe.virtual.artFieldOrMethod"]); ok {
						return addr, true, nil
					}
				}
				if target != nil && target.clase == "Ljava/lang/Class;" && claseDeLiteral(target) == claseHiddenApiNeverCall {
					switch token {
					case unsafeCampoClassMethods:
						return int64(0x800000), true, nil
					case unsafeCampoClassIFields:
						return int64(0x900000), true, nil
					case unsafeCampoClassSFields:
						return int64(0xa00000), true, nil
					}
				}
				if target != nil && target.clase == "Ljava/lang/Class;" &&
					claseDeLiteral(target) == "Ldalvik/system/VMRuntime;" && token == unsafeCampoClassMethods {
					// El perfil guest no publica VMRuntime ni setHiddenApiExemptions. Un método-table
					// vacío hace que HiddenApiBypass tome su NoSuchMethodException de recuperación.
					return int64(0), true, nil
				}
				targetDescriptor := "null"
				if target != nil {
					targetDescriptor = target.clase
					if tipo := claseDeLiteral(target); tipo != "" {
						targetDescriptor += "[" + tipo + "]"
					}
				}
				return nil, true, nuevaExcepcion("Ljava/lang/IllegalArgumentException;",
					"Unsafe.getLong target/slot is outside the virtual ART metadata model (target=%s offset=%#x)",
					targetDescriptor, token)
			}
		}
	}

	// Runtime classes outside this model remain loadable only as class literals. Their unsupported
	// methods and fields keep the regular fail-closed reflection path.
	return nil, false, nil
}
