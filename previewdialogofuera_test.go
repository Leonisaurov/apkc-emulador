package main

import "testing"

func TestDialogoFueraSoloCancelaLaGeneracionSuperior(t *testing.T) {
	m := &maquinaDalvik{apkTargetSDK: 33}
	inferior := &objetoDalvik{campos: map[string]any{}}
	m.apilaDialogo(inferior)
	anterior := m.accionFueraDialogo(inferior)
	superior := &objetoDalvik{campos: map[string]any{"dialogo.tema": uint32(0x01030132)}}
	m.apilaDialogo(superior)
	accion := m.accionFueraDialogo(superior)
	if anterior == "" || accion == "" || accion == anterior {
		t.Fatal(anterior, accion)
	}
	if m.pulsaBotonDeDialogo(anterior) == nil || len(m.dialogos) != 2 {
		t.Fatal("la orden obsoleta canceló la capa superior")
	}
	superior.campos["dialogo.cancelable"] = false
	if m.accionFueraDialogo(superior) != "" || m.pulsaBotonDeDialogo(accion) == nil {
		t.Fatal("la cancelación desactivada aceptó una orden vieja")
	}
	superior.campos["dialogo.cancelable"] = true
	if err := m.pulsaBotonDeDialogo(accion); err != nil || len(m.dialogos) != 1 || m.dialogos[0] != inferior {
		t.Fatalf("la capa superior debió salir sola: %v", err)
	}
	m.apilaDialogo(superior)
	if m.pulsaBotonDeDialogo(accion) == nil || len(m.dialogos) != 2 {
		t.Fatal("el diálogo reabierto aceptó la orden anterior")
	}
}

func TestDialogoFueraRespetaTemaYConfiguracion(t *testing.T) {
	m := &maquinaDalvik{apkTargetSDK: 33}
	d := &objetoDalvik{campos: map[string]any{"dialogo.tema": uint32(0x0103012b)}}
	m.apilaDialogo(d)
	if m.accionFueraDialogo(d) != "" {
		t.Fatal("tema principal no implica una ventana cancelable")
	}
	d.campos["dialogo.tema"] = uint32(0x01030132)
	if m.accionFueraDialogo(d) == "" {
		t.Fatal("tema flotante por defecto")
	}
	d.campos["dialogo.fuera"] = false
	if m.accionFueraDialogo(d) != "" {
		t.Fatal("la configuración explícita tiene prioridad")
	}
	delete(d.campos, "dialogo.fuera")
	m.apkTargetSDK = 10
	if m.accionFueraDialogo(d) != "" {
		t.Fatal("la regla del tema solo se aplica desde API 11")
	}
	d.campos["dialogo.fuera"] = true
	if m.accionFueraDialogo(d) == "" {
		t.Fatal("la configuración explícita también funciona antes de API 11")
	}
}

func TestDialogoFueraDEXCallbacks(t *testing.T) {
	const fuente = `package com.hola.contador;
import android.app.Activity;
import android.app.Dialog;
import android.content.DialogInterface;
import android.os.Bundle;
import android.view.View;
import android.widget.TextView;
public class MainActivity extends Activity {
    public void onCreate(Bundle estado) {
        super.onCreate(estado);
        setContentView(R.layout.main);
        final TextView fondo = (TextView)findViewById(R.id.total);
        findViewById(R.id.pulsar).setOnClickListener(new View.OnClickListener() {
            public void onClick(View v) {
                final Dialog d = new Dialog(MainActivity.this);
                d.setContentView(R.layout.main);
                d.setCancelable(false);
                d.setCanceledOnTouchOutside(true); // Android also re-enables cancelable.
                d.setOnCancelListener(new DialogInterface.OnCancelListener() {
                    public void onCancel(DialogInterface dialogo) {
                        fondo.setText("cancel");
                    }
                });
                d.setOnDismissListener(new DialogInterface.OnDismissListener() {
                    public void onDismiss(DialogInterface dialogo) {
                        fondo.setText("dismiss");
                    }
                });
                d.show();
            }
        });
    }
}
`
	apk := apkDelContador(t, fuenteJava{nombre: "R.java", contenido: rContador(t)},
		fuenteJava{nombre: "MainActivity.java", contenido: fuente})
	abrir := ordenEjecucion{Tipo: ordenPulsarTipo, Valor: "id/pulsar"}
	m, err := modeloVistaDeAPKConOrdenes(apk, "", true, []ordenEjecucion{abrir})
	if err != nil || m.Dialogo == nil || m.Dialogo.CancelarFuera == "" {
		t.Fatalf("setCanceledOnTouchOutside(true) no reactivó la cancelación: %v", err)
	}
	cerrar := ordenEjecucion{Tipo: ordenPulsarTipo, Valor: m.Dialogo.CancelarFuera}
	m, err = modeloVistaDeAPKConOrdenes(apk, "", true, []ordenEjecucion{abrir, cerrar})
	if err != nil || m.Dialogo != nil {
		t.Fatalf("el toque fuera no cerró el diálogo: %v", err)
	}
	var llamadas []string
	for _, c := range m.Ejecucion.Capturas {
		if c.Texto == "cancel" || c.Texto == "dismiss" {
			llamadas = append(llamadas, c.Texto)
		}
	}
	if len(llamadas) != 2 || llamadas[0] != "cancel" || llamadas[1] != "dismiss" {
		t.Fatalf("callbacks de cancelación, luego dismiss, una sola vez: %v", llamadas)
	}
}

func TestDialogoAtrasIndependienteDeFuera(t *testing.T) {
	m := &maquinaDalvik{apkTargetSDK: 33}
	d := &objetoDalvik{campos: map[string]any{"dialogo.fuera": false}}
	m.apilaDialogo(d)
	token := m.accionAtrasDialogo(d)
	if token == "" || m.accionFueraDialogo(d) != "" {
		t.Fatal("Atrás no depende de toque fuera")
	}
	d.campos["dialogo.cancelable"] = false
	if m.accionAtrasDialogo(d) != "" || m.pulsaBotonDeDialogo(token) == nil {
		t.Fatal("cancelable=false debe bloquear Atrás")
	}
	d.campos["dialogo.cancelable"] = true
	if err := m.pulsaBotonDeDialogo(token); err != nil || len(m.dialogos) != 0 {
		t.Fatal(err)
	}
	m.apilaDialogo(d)
	if m.pulsaBotonDeDialogo(token) == nil {
		t.Fatal("token obsoleto aceptado")
	}
}
