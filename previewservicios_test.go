package main

import (
	"strings"
	"testing"
)

func TestServicioDeclaradoEjecutaCicloStartBindYCallback(t *testing.T) {
	dexBytes := dexDeFuentes(t,
		fuenteJava{nombre: "DemoService.java", contenido: `package com.apkc.test;
import android.app.Service;
import android.content.Intent;
import android.os.Binder;
import android.os.IBinder;
public class DemoService extends Service {
  public int created;
  public int started;
  public int bound;
  public int nonNullAction;
  private IBinder binder;
  @Override public void onCreate() { binder = new Binder(); created++; }
  @Override public int onStartCommand(Intent intent, int flags, int startId) {
    started++;
    if (intent.getAction() != null) nonNullAction++;
    return startId;
  }
  @Override public IBinder onBind(Intent intent) { bound++; return binder; }
}`},
		fuenteJava{nombre: "DemoActivity.java", contenido: `package com.apkc.test;
import android.app.Activity;
import android.content.ComponentName;
import android.content.ServiceConnection;
import android.os.IBinder;
public class DemoActivity extends Activity implements ServiceConnection {
  public int connected;
  public IBinder received;
  public ComponentName component;
  @Override public void onServiceConnected(ComponentName name, IBinder service) {
    connected++;
    component = name;
    received = service;
  }
  @Override public void onServiceDisconnected(ComponentName name) {}
}`},
	)
	dex, err := readDex(dexBytes)
	if err != nil {
		t.Fatal(err)
	}
	program, err := cargaPrograma(dex)
	if err != nil {
		t.Fatal(err)
	}
	const serviceClass = "Lcom/apkc/test/DemoService;"
	const activityClass = "Lcom/apkc/test/DemoActivity;"
	program.serviciosDeclarados = map[string]bool{serviceClass: true}
	machine := nuevaMaquina(program, nil)
	activity := &objetoDalvik{clase: activityClass, campos: map[string]any{}}
	machine.actividad = activity
	intent := &objetoDalvik{clase: "Landroid/content/Intent;", campos: map[string]any{}, intentClase: serviceClass}

	for wantStartID := int32(1); wantStartID <= 2; wantStartID++ {
		component, valid, err := machine.iniciaServicio(intent)
		if err != nil || !valid || component == nil {
			t.Fatalf("startService #%d: component=%v valid=%v err=%v", wantStartID, component, valid, err)
		}
	}
	service := program.servicios[serviceClass]
	if service == nil || !service.creado || !service.iniciada || service.ultimoIDInicio != 2 {
		t.Fatalf("Service lifecycle state = %+v", service)
	}
	for field, want := range map[string]int32{
		serviceClass + ".created": 1,
		serviceClass + ".started": 2,
	} {
		if got := service.instancia.campos[field]; got != want {
			t.Errorf("%s = %v, want %d", field, got, want)
		}
	}
	if got := service.instancia.campos[serviceClass+".nonNullAction"]; got != nil && got != int32(0) {
		t.Errorf("onStartCommand treated the explicit Intent as implicit: nonNullAction=%v", got)
	}

	if connected, err := machine.ligaServicio(intent, activity); err != nil || !connected {
		t.Fatalf("bindService: connected=%v err=%v", connected, err)
	}
	if got := service.instancia.campos[serviceClass+".bound"]; got != int32(1) {
		t.Fatalf("onBind count = %v, want 1", got)
	}
	if got := activity.campos[activityClass+".connected"]; got != nil {
		t.Fatalf("onServiceConnected ran synchronously before onResume: %v", got)
	}
	if err := machine.entregaVinculosServicio(); err != nil {
		t.Fatalf("deliver onServiceConnected: %v", err)
	}
	if got := activity.campos[activityClass+".connected"]; got != int32(1) {
		t.Fatalf("onServiceConnected count = %v, want 1", got)
	}
	if got := activity.campos[activityClass+".received"]; got != service.binder || got == nil {
		t.Fatalf("callback binder=%v, service binder=%v", got, service.binder)
	}
	if got := activity.campos[activityClass+".component"]; got == nil {
		t.Fatal("onServiceConnected did not receive a ComponentName")
	}

	if _, ok, err := machine.intentaStub([]string{activityClass, "Landroid/app/Activity;"}, "unbindService",
		"(Landroid/content/ServiceConnection;)V", []any{activity}, activity); err != nil || !ok {
		t.Fatalf("unbindService: ok=%v err=%v", ok, err)
	}
	if len(service.ligados) != 0 || len(machine.conexiones) != 0 {
		t.Fatalf("unbindService retained a live binding: service=%v activity=%v", service.ligados, machine.conexiones)
	}

	// Un Intent explícito de clase no recibe una acción implícita del sistema.
	if action, ok, err := machine.intentaStub([]string{"Landroid/content/Intent;"}, "getAction",
		"()Ljava/lang/String;", nil, intent); err != nil || !ok || action != nil {
		t.Fatalf("explicit Intent.getAction = %v, ok=%v, err=%v; want null", action, ok, err)
	}

	// La mera presencia de una clase Service en DEX no la instala.
	program.serviciosDeclarados = map[string]bool{}
	if component, valid, err := machine.iniciaServicio(intent); err != nil || valid || component != nil {
		t.Fatalf("undeclared Service start: component=%v valid=%v err=%v", component, valid, err)
	}
	if strings.Contains(strings.Join(machine.avisos, "\n"), "no está en el dex ni en los stubs") {
		t.Fatalf("service lifecycle fell through to a missing API stub: %v", machine.avisos)
	}
}
