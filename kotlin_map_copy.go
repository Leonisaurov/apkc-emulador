package main

// atiendeCopiaMapaKotlin implements Kotlin's MapsKt.toMap(Map): a shallow, independent copy that
// preserves the entries already modeled by the source map. Navigation uses this before it exposes
// NavigatorProvider.getNavigators(), so losing the entries here leaves its Navigator states
// unattached.
func (m *maquinaDalvik) atiendeCopiaMapaKotlin(ref *dexMethod, vals []any) (any, bool, error) {
	if ref == nil || ref.owner != "Lkotlin/collections/MapsKt;" || ref.name != "toMap" ||
		descDeProto(ref.proto) != "(Ljava/util/Map;)Ljava/util/Map;" || len(vals) != 1 {
		return nil, false, nil
	}
	origen, ok := vals[0].(*objetoDalvik)
	if !ok || origen == nil {
		return nil, true, nil
	}
	datos := datosDelMapa(origen)
	copia := make(map[string]any, len(datos))
	for clave, valor := range datos {
		copia[clave] = valor
	}
	return &objetoDalvik{clase: "Ljava/util/LinkedHashMap;", campos: map[string]any{
		"mapa.datos": copia,
	}}, true, nil
}
