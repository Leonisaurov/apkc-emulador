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
