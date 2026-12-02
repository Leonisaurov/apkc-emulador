package main

import "fmt"

// atiendeUUID modela la identidad de UUID que AndroidX Navigation asigna a cada entrada del back
// stack. Los valores son únicos y repetibles dentro de una sesión; el preview no lee entropía del
// sistema ni pretende modelar un generador criptográfico.
func (m *maquinaDalvik) atiendeUUID(ref *dexMethod, receptor any, vals []any) (any, bool, error) {
	if ref == nil || ref.owner != "Ljava/util/UUID;" {
		return nil, false, nil
	}
	switch ref.name {
	case "randomUUID":
		if descDeProto(ref.proto) != "()Ljava/util/UUID;" || len(vals) != 0 {
			return nil, false, nil
		}
		m.uuidGenerados++
		seq := m.uuidGenerados
		// RFC 4122 version 4 / variant 1 bits are kept so Java and libraries see a valid UUID.
		msb := int64(0x0000000000004000 | (seq & 0x0fff))
		lsb := int64(0x8000000000000000 | (seq & 0x3fffffffffffffff))
		return &objetoDalvik{clase: "Ljava/util/UUID;", campos: map[string]any{
			"uuid.msb": msb,
			"uuid.lsb": lsb,
		}}, true, nil
	case "toString":
		if descDeProto(ref.proto) != "()Ljava/lang/String;" || len(vals) != 0 {
			return nil, false, nil
		}
		obj, ok := receptor.(*objetoDalvik)
		if !ok || obj == nil {
			return nil, false, nil
		}
		msb, okMSB := obj.campos["uuid.msb"].(int64)
		lsb, okLSB := obj.campos["uuid.lsb"].(int64)
		if !okMSB || !okLSB {
			return nil, true, fmt.Errorf("UUID.toString: faltan los campos de identidad")
		}
		texto := fmt.Sprintf("%08x-%04x-%04x-%04x-%012x",
			uint32(uint64(msb)>>32), uint16(uint64(msb)>>16), uint16(msb),
			uint16(uint64(lsb)>>48), uint64(lsb)&0x0000ffffffffffff)
		return cadenaObjeto(texto), true, nil
	}
	return nil, false, nil
}
