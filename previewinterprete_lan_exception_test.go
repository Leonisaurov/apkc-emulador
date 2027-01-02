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
