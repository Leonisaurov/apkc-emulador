package main

import "testing"

func TestLANConnectExceptionIsCaughtByJavaException(t *testing.T) {
	m := &maquinaDalvik{prog: &programaDalvik{clases: map[string]*claseDalvik{}}}
	for _, catcher := range []string{"Ljava/io/IOException;", "Ljava/lang/Exception;", "Ljava/lang/Throwable;"} {
		if !m.tipoAcepta(catcher, "Ljava/net/ConnectException;") {
			t.Errorf("catch %s must accept java.net.ConnectException", catcher)
		}
	}
}

func TestLANSocketRequiresInternetAndExplicitAttachment(t *testing.T) {
	m := &maquinaDalvik{}
	receptor := &objetoDalvik{clase: "Ljava/net/Socket;", campos: map[string]any{}}
	_, atendido, err := m.intentaSocketLANVirtual([]string{"Ljava/net/Socket;"}, "<init>", "(Ljava/lang/String;I)V", nil, receptor)
	if !atendido {
		t.Fatal("Socket constructor without INTERNET declaration fell through to a generic stub")
	}
	ex, ok := err.(*excepcionDalvik)
	if !ok || ex.tipo != "Ljava/lang/SecurityException;" || ex.objeto.mensajeExcepcion != "Permission denied (missing INTERNET permission?)" {
		t.Fatalf("missing INTERNET must match Android's SecurityException, got %#v", err)
	}

	m.rom = &romDalvik{declarados: map[string]bool{"android.permission.INTERNET": true}}
	_, atendido, err = m.intentaSocketLANVirtual([]string{"Ljava/net/Socket;"}, "<init>", "(Ljava/lang/String;I)V", nil, receptor)
	if !atendido {
		t.Fatal("unattached Socket constructor fell through to a generic stub")
	}
	ex, ok = err.(*excepcionDalvik)
	if !ok || ex.tipo != "Ljava/net/ConnectException;" || ex.objeto.mensajeExcepcion != "Network is unreachable (no LAN virtual attached)" {
		t.Fatalf("declared INTERNET without LAN membership must fail as an unreachable connection, got %#v", err)
	}
}

func TestUnconnectedSocketLifecycleDoesNotRequireInternetOrLAN(t *testing.T) {
	m := &maquinaDalvik{}
	receptor := &objetoDalvik{clase: "Ljava/net/Socket;"}
	if _, atendido, err := m.intentaSocketLANVirtual([]string{"Ljava/net/Socket;"}, "<init>", "()V", nil, receptor); !atendido || err != nil {
		t.Fatalf("new Socket() must be harmless without INTERNET/LAN: handled=%v err=%v", atendido, err)
	}
	for _, method := range []string{"isConnected", "isBound", "isClosed"} {
		got, atendido, err := m.intentaSocketLANVirtual([]string{"Ljava/net/Socket;"}, method, "()Z", nil, receptor)
		if !atendido || err != nil || got != false {
			t.Fatalf("unconnected Socket.%s must be false without INTERNET/LAN, got %v handled=%v err=%v", method, got, atendido, err)
		}
	}
	if _, atendido, err := m.intentaSocketLANVirtual([]string{"Ljava/net/Socket;"}, "close", "()V", nil, receptor); !atendido || err != nil {
		t.Fatalf("closing an unconnected socket should be harmless, handled=%v err=%v", atendido, err)
	}
	got, atendido, err := m.intentaSocketLANVirtual([]string{"Ljava/net/Socket;"}, "isClosed", "()Z", nil, receptor)
	if !atendido || err != nil || got != true {
		t.Fatalf("closed unconnected Socket.isClosed must be true, got %v handled=%v err=%v", got, atendido, err)
	}
	connected := &objetoDalvik{clase: "Ljava/net/Socket;", campos: map[string]any{
		"lan.enlace": "retired-handle", "lan.conectado": true, "lan.bound": true,
	}}
	if _, atendido, err := m.intentaSocketLANVirtual([]string{"Ljava/net/Socket;"}, "close", "()V", nil, connected); !atendido || err != nil {
		t.Fatalf("close remains harmless after its LAN is detached, handled=%v err=%v", atendido, err)
	}
	for method, want := range map[string]bool{"isConnected": true, "isBound": true, "isClosed": true} {
		got, atendido, err := m.intentaSocketLANVirtual([]string{"Ljava/net/Socket;"}, method, "()Z", nil, connected)
		if !atendido || err != nil || got != want {
			t.Fatalf("Socket.%s after close = %v handled=%v err=%v, want %v", method, got, atendido, err, want)
		}
	}
}
