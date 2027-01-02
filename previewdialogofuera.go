package main

import "fmt"

func dialogoCancelable(d *objetoDalvik) bool {
	return d.campos["dialogo.cancelable"] != false
}

// Atrás no depende de windowCloseOnTouchOutside. Publica un token de la
// generación superior únicamente si Dialog.setCancelable lo permite.
func (m *maquinaDalvik) accionAtrasDialogo(d *objetoDalvik) string {
	serial, _ := d.campos["dialogo.serial"].(uint64)
	if !dialogoCancelable(d) || serial == 0 {
		return ""
	}
	return fmt.Sprintf("dialogo/atras-%d", serial)
}

// Android Dialog uses the window theme only starting at target API 11.
// An explicit setCanceledOnTouchOutside or AlertDialog.Builder wins.
func (m *maquinaDalvik) accionFueraDialogo(d *objetoDalvik) string {
	if !dialogoCancelable(d) {
		return ""
	}
	permite, explicito := d.campos["dialogo.fuera"].(bool)
	if !explicito && m.apkTargetSDK >= 11 {
		tema, _ := d.campos["dialogo.tema"].(uint32)
		if tema == 0 {
			act, _ := d.campos["dialogo.contexto"].(*objetoDalvik)
			if act == nil {
				act = m.actividad
			}
			id, _ := aInt32(m.temaSintetico(act).campos["tema.id"])
			tema = uint32(id)
			permite = m.temaCierraDialogoFuera(tema, true, 0)
		} else {
			permite = m.temaCierraDialogoFuera(tema, false, 0)
		}
	}
	serial, _ := d.campos["dialogo.serial"].(uint64)
	if !permite || serial == 0 {
		return ""
	}
	return fmt.Sprintf("dialogo/afuera-%d", serial)
}

func (m *maquinaDalvik) temaCierraDialogoFuera(id uint32, contexto bool, profundidad int) bool {
	const atributoFuera = 0x0101035b
	const atributoDialogo = 0x01010308
	if profundidad >= profundidadMaxima {
		return false
	}
	if m.tabla != nil {
		if _, e, ok := m.tabla.entradaDeId(id); ok && !e.ausente && e.compleja {
			ctx := contextoVista{tabla: m.tabla}
			valores := ctx.valoresDeEstilo(id, 0)
			attr := uint32(atributoFuera)
			if contexto {
				attr = atributoDialogo
			}
			if v, ok := valores[attr]; ok {
				if contexto && v.tipo == tipoReferencia {
					return m.temaCierraDialogoFuera(v.datos, false, profundidad+1)
				}
				for i := 0; i < profundidadMaxima && !contexto && v.tipo == tipoReferencia; i++ {
					next, ok := m.tabla.valorDeId(v.datos)
					if !ok {
						return false
					}
					v = next
				}
				return !contexto && v.tipo == tipoBooleano && v.datos != 0
			}
			return m.temaCierraDialogoFuera(e.padre, contexto, profundidad+1)
		}
	}
	// Known framework resource IDs (the APK resource table does not contain
	// android's table). Do not guess the flag on arbitrary/unknown themes.
	if contexto {
		switch id {
		case 0, 0x01030005, 0x0103000c, 0x0103006b, 0x0103006e,
			0x01030128, 0x0103012b, 0x01030224, 0x01030237:
			return true
		default:
			return false
		}
	}
	switch id {
	case 0x0103000b, 0x0103006f, 0x01030070, 0x01030071, 0x01030072,
		0x01030073, 0x01030074, 0x01030075, 0x01030076,
		0x0103012e, 0x0103012f, 0x01030130, 0x01030131,
		0x01030132, 0x01030133, 0x01030134, 0x01030135,
		0x01030225, 0x01030226, 0x01030227, 0x01030228, 0x01030229,
		0x01030239, 0x0103023a, 0x0103023b, 0x0103023c, 0x0103023d,
		0x010302d1, 0x010302d2:
		return true
	}
	return false
}

// Cancel removes the shown generation before callbacks, so reentrant cancel/dismiss
// cannot notify the same dialog twice. Explicit cancel does not require cancelable.
func (m *maquinaDalvik) cancelaDialogo(d *objetoDalvik) {
	if !m.dialogoAbierto(d) {
		return
	}
	m.cierraDialogo(d)
	defer m.notificaDismissD213(d)
	if oy, _ := d.campos["dialogo.oyenteCancelacion"].(*objetoDalvik); oy != nil {
		cl := oy.clase
		if oy.claseConcreta != "" {
			cl = oy.claseConcreta
		}
		if met := m.buscaMetodo(cl, "onCancel", "(Landroid/content/DialogInterface;)V"); met != nil {
			if _, err := m.ejecutaCuerpo(cl, met, []any{oy, d}, []string{cl, "Landroid/content/DialogInterface;"}); err != nil {
				m.avisa("dialog onCancel: %v", err)
			}
		}
	}
}
