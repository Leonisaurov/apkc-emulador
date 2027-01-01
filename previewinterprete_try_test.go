package main

// Pruebas del try/catch del intérprete de la vista previa: el dex trae tabla de excepciones y el
// intérprete la ejecuta.
//
// El dex se genera en caliente con el emisor del fork (`compilarProyectoJava` + `dexDeClases`), el
// mismo camino que `apkc build --compiler go`: la tabla que se ejecuta es la que produce nuestro
// compilador, no una escrita a mano. El R.java sale de la tabla de recursos, para que los ids del
// fuente no discrepen de los del apk.

import (
	"strings"
	"testing"
)

// fuenteTryCatch lanza la NumberFormatException desde un método propio, dentro del try: la excepción
// cruza una llamada y el catch deja su mensaje en el TextView. El `setText` de dentro del try no
// llega a ejecutarse, porque su argumento es lo que revienta.
const fuenteTryCatch = `package com.hola.contador;

import android.app.Activity;
import android.os.Bundle;
import android.widget.TextView;

public class TryCatch extends Activity {
    TextView total;

    int convierte(String s) {
        return Integer.parseInt(s);
    }

    @Override
    public void onCreate(Bundle savedInstanceState) {
        super.onCreate(savedInstanceState);
        setContentView(R.layout.main);
        total = (TextView) findViewById(R.id.total);
        try {
            total.setText("valor: " + convierte("x"));
        } catch (NumberFormatException e) {
            total.setText("capturado: " + e.getMessage());
        }
    }
}
`

// fuenteThrowSuelto lanza una excepción que ningún catch del método recoge: el intérprete tiene que
// propagarla con su tipo y su mensaje, no seguir como si nada.
const fuenteThrowSuelto = `package com.hola.contador;

import android.app.Activity;
import android.os.Bundle;

public class Revienta extends Activity {
    @Override
    public void onCreate(Bundle savedInstanceState) {
        super.onCreate(savedInstanceState);
        throw new IllegalStateException("boom");
    }
}
`

// TestElInterpreteEjecutaElTryCatchYDejaElTexto mide el camino completo: `Integer.parseInt("x")`
// revienta dentro de un método llamado desde el try, el handler del `try_item` cubre esa unidad, el
// `move-exception` deja el objeto en el registro del catch y `getMessage()` devuelve su mensaje, que
// acaba en la vista.
func TestElInterpreteEjecutaElTryCatchYDejaElTexto(t *testing.T) {
	d, err := readDex(dexDeFuentes(t,
		fuenteJava{nombre: "R.java", contenido: rContador(t)},
		fuenteJava{nombre: "TryCatch.java", contenido: fuenteTryCatch}))
	if err != nil {
		t.Fatalf("el dex del try/catch no se relee: %v", err)
	}
	res, _ := ejecutaOnCreate(d, nil, "Lcom/hola/contador/TryCatch;")
	if res.Error != "" {
		t.Fatalf("el onCreate con try/catch falló: %s", res.Error)
	}
	if len(res.Capturas) != 1 {
		t.Fatalf("se esperaba una sola escritura (la del catch) y hay %+v", res.Capturas)
	}
	c := res.Capturas[0]
	if c.Texto != `capturado: For input string: "x"` {
		t.Errorf("el catch dejó %q y el mensaje de la NumberFormatException es "+
			`«capturado: For input string: "x"»`, c.Texto)
	}
	if c.IDRef != "0x7f010001" {
		t.Errorf("la escritura fue sobre %q y el TextView del layout es 0x7f010001", c.IDRef)
	}
	if len(res.Avisos) != 0 {
		t.Errorf("la ejecución dejó avisos que no debería: %v", res.Avisos)
	}
}

// TestElInterpretePropagaElThrowNoCapturado mide el otro lado: sin handler en la tabla, el error sale
// con el tipo y el mensaje de la excepción. Ni éxito fingido ni «dex malformado»: es una app que se
// cae, que es lo que hace en el aparato.
func TestElInterpretePropagaElThrowNoCapturado(t *testing.T) {
	d, err := readDex(dexDeFuentes(t,
		fuenteJava{nombre: "R.java", contenido: rContador(t)},
		fuenteJava{nombre: "Revienta.java", contenido: fuenteThrowSuelto}))
	if err != nil {
		t.Fatalf("el dex del throw no se relee: %v", err)
	}
	res, _ := ejecutaOnCreate(d, nil, "Lcom/hola/contador/Revienta;")
	if res.Error == "" {
		t.Fatal("el onCreate lanza IllegalStateException y la ejecución no falló")
	}
	for _, parte := range []string{"IllegalStateException", "boom"} {
		if !strings.Contains(res.Error, parte) {
			t.Errorf("el error %q no nombra %q", res.Error, parte)
		}
	}
	if res.malformado {
		t.Errorf("una excepción de la app no invalida los bytes del dex: %q", res.Error)
	}
	if len(res.Capturas) != 0 {
		t.Errorf("nadie escribió en una vista y hay capturas: %+v", res.Capturas)
	}
}

// fuenteMiExcepcion y fuenteFalloApp son excepciones del proyecto cuyos nombres NO llevan el sufijo
// `Exception` ni `Error`: es lo que destapó que el intérprete decidía «esto es un Throwable» por el
// nombre del descriptor y les perdía el mensaje.
const fuenteMiExcepcion = `package com.hola.contador;

public class MiExcepcion extends Exception {
    MiExcepcion(String m) {
        super(m);
    }
}
`

const fuenteFalloApp = `package com.hola.contador;

public class FalloApp extends Exception {
    FalloApp(String m) {
        super(m);
    }
}
`

const fuenteFalloRuntimeApp = `package com.hola.contador;

public class FalloRuntimeApp extends RuntimeException {
    FalloRuntimeApp(String m) {
        super(m);
    }
}
`

// fuenteCapturaPropia lanza y captura una MiExcepcion: el `getMessage` del catch tiene que devolver el
// texto que recibió el constructor.
const fuenteCapturaPropia = `package com.hola.contador;

import android.app.Activity;
import android.os.Bundle;
import android.widget.TextView;

public class CapturaPropia extends Activity {
    TextView total;

    @Override
    public void onCreate(Bundle savedInstanceState) {
        super.onCreate(savedInstanceState);
        setContentView(R.layout.main);
        total = (TextView) findViewById(R.id.total);
        try {
            throw new MiExcepcion("boomcustom");
        } catch (MiExcepcion e) {
            total.setText("capturado: " + e.getMessage());
        }
    }
}
`

// fuenteSueltaPropia conserva el caso inválido: Activity.onCreate no puede lanzar una excepción
// comprobada que no capture ni declare.
const fuenteSueltaPropia = `package com.hola.contador;

import android.app.Activity;
import android.os.Bundle;

public class SueltaPropia extends Activity {
    @Override
    public void onCreate(Bundle savedInstanceState) {
        super.onCreate(savedInstanceState);
        throw new FalloApp("boomcustom");
    }
}
`

const fuenteSueltaRuntime = `package com.hola.contador;

import android.app.Activity;
import android.os.Bundle;

public class SueltaRuntime extends Activity {
    @Override
    public void onCreate(Bundle savedInstanceState) {
        super.onCreate(savedInstanceState);
        throw new FalloRuntimeApp("boomcustom");
    }
}
`

// TestElInterpreteConservaElMensajeDeUnaExcepcionPropia mide la jerarquía real y no el sufijo: una
// excepción comprobada capturada conserva su mensaje; la no capturada que se ejecuta en onCreate es
// no comprobada. La variante que lanza FalloApp directamente se conserva como control inválido.
func TestElInterpreteConservaElMensajeDeUnaExcepcionPropia(t *testing.T) {
	_, err := compilarProyectoJava([]fuenteJava{
		{nombre: "R.java", contenido: rContador(t)},
		{nombre: "FalloApp.java", contenido: fuenteFalloApp},
		{nombre: "SueltaPropia.java", contenido: fuenteSueltaPropia},
	}, jarDelSDK(t))
	if err == nil || !strings.Contains(err.Error(), "excepción comprobada") || !strings.Contains(err.Error(), "FalloApp") {
		t.Fatalf("el control Java inválido debía rechazar la excepción comprobada no capturada; error=%v", err)
	}
	d, err := readDex(dexDeFuentes(t,
		fuenteJava{nombre: "R.java", contenido: rContador(t)},
		fuenteJava{nombre: "MiExcepcion.java", contenido: fuenteMiExcepcion},
		fuenteJava{nombre: "FalloApp.java", contenido: fuenteFalloApp},
		fuenteJava{nombre: "FalloRuntimeApp.java", contenido: fuenteFalloRuntimeApp},
		fuenteJava{nombre: "CapturaPropia.java", contenido: fuenteCapturaPropia},
		fuenteJava{nombre: "SueltaRuntime.java", contenido: fuenteSueltaRuntime}))
	if err != nil {
		t.Fatalf("el dex de las excepciones propias no se relee: %v", err)
	}

	// capturada: el mensaje viaja del constructor al getMessage del catch
	res, _ := ejecutaOnCreate(d, nil, "Lcom/hola/contador/CapturaPropia;")
	if res.Error != "" {
		t.Fatalf("el onCreate que captura su MiExcepcion falló: %s", res.Error)
	}
	if len(res.Capturas) != 1 {
		t.Fatalf("se esperaba una sola escritura (la del catch) y hay %+v", res.Capturas)
	}
	if res.Capturas[0].Texto != "capturado: boomcustom" {
		t.Errorf("el catch dejó %q y el mensaje de la MiExcepcion es «boomcustom»",
			res.Capturas[0].Texto)
	}
	if len(res.Avisos) != 0 {
		t.Errorf("la excepción propia dejó avisos que no debería: %v", res.Avisos)
	}

	// sin captura: el error del modelo nombra el tipo y el mensaje
	res, _ = ejecutaOnCreate(d, nil, "Lcom/hola/contador/SueltaRuntime;")
	if res.Error == "" {
		t.Fatal("el onCreate lanza FalloApp y la ejecución no falló")
	}
	for _, parte := range []string{"FalloRuntimeApp", "boomcustom"} {
		if !strings.Contains(res.Error, parte) {
			t.Errorf("el error %q no nombra %q", res.Error, parte)
		}
	}
	if res.malformado {
		t.Errorf("una excepción de la app no invalida los bytes del dex: %q", res.Error)
	}
}

// TestInvokeNuloDEXCapturaTipo compara la semántica del receptor nulo tras compilar
// Java a DEX: la excepción atraviesa invocaciones, selecciona el catch por tipo y
// no afecta la ruta protegida ni al receptor válido. No usa una excepción a mano.
func TestInvokeNuloDEXCapturaTipo(t *testing.T) {
	datos := dexDeFuentes(t, fuenteJava{nombre: "Nulos.java", contenido: `package demostracion;
public class Nulos {
    static int leaf(String s) { return s.length(); }
    public static int exact(String s) {
        try { return leaf(s); } catch (NullPointerException e) { return 19; }
    }
    public static int parent(String s) {
        try { return leaf(s); } catch (RuntimeException e) { return 23; }
    }
    public static int guard(String s) {
        if (s == null) return 31;
        return leaf(s);
    }
    public static int wrong(String s) {
        try { return leaf(s); } catch (IllegalArgumentException e) { return 41; }
    }
    public static int direct(String s) { return s.length(); }
}`})
	d, err := readDex(datos)
	if err != nil {
		t.Fatal(err)
	}
	p, err := cargaPrograma(d)
	if err != nil {
		t.Fatal(err)
	}
	clase := "Ldemostracion/Nulos;"
	for _, c := range []struct {
		nombre    string
		valor     any
		esperado  int32
		excepcion bool
	}{
		{"exact", nil, 19, false}, {"parent", nil, 23, false}, {"guard", nil, 31, false},
		{"wrong", nil, 0, true}, {"direct", nil, 0, true},
		{"exact", cadenaObjeto("abc"), 3, false}, {"parent", cadenaObjeto("abc"), 3, false},
		{"guard", cadenaObjeto("abc"), 3, false},
	} {
		nombre := c.nombre + "_valido"
		if c.valor == nil {
			nombre = c.nombre + "_nulo"
		}
		t.Run(nombre, func(t *testing.T) {
			m := nuevaMaquina(p, nil)
			metodo := p.clases[clase].metodos[c.nombre+"(Ljava/lang/String;)I"]
			if metodo == nil {
				t.Fatalf("falta %s en DEX", c.nombre)
			}
			v, err := m.ejecutaCuerpo(clase, metodo, []any{c.valor}, []string{"Ljava/lang/String;"})
			if c.excepcion {
				ex := excepcionDe(err)
				if ex == nil || ex.tipo != "Ljava/lang/NullPointerException;" || !strings.Contains(err.Error(), "String.length sobre un objeto nulo") {
					t.Fatalf("excepción no capturada: valor=%v error=%v", v, err)
				}
				return
			}
			if err != nil || v != c.esperado {
				t.Fatalf("DEX devolvió %v, error=%v, esperado=%d", v, err, c.esperado)
			}
		})
	}
}

// TestListenerNuloCapturaYActualizaContador reproduce el fixture real de Pages.
func TestListenerNuloCapturaYActualizaContador(t *testing.T) {
	fuentes := fuentesDelContador(t)
	const reemplazo = "try { String receptorNulo = null; receptorNulo.length(); pulsos = -1000; } catch (NullPointerException e) { if ((pulsos != 0 && 1 / pulsos >= 0) || pulsos == 0) { pulsos = pulsos + 1; } }"
	if strings.Count(fuentes[1].contenido, "pulsos = pulsos + 1;") != 1 {
		t.Fatal("fixture inesperado")
	}
	fuentes[1].contenido = strings.Replace(fuentes[1].contenido, "pulsos = pulsos + 1;", reemplazo, 1)
	apk := apkDelContador(t, fuentes...)
	m, err := modeloVistaDeAPKConPulsos(apk, "", true, []string{"id/pulsar", "id/pulsar"})
	if err != nil {
		t.Fatal(err)
	}
	if m.Ejecucion == nil || m.Ejecucion.Error != "" || m.Raiz == nil || len(m.Raiz.Hijos) == 0 || m.Raiz.Hijos[0].TextoDinamico != "Pulsos: 2" {
		t.Fatalf("captura APK real: ejecucion=%+v; raiz=%+v", m.Ejecucion, m.Raiz)
	}
	t.Logf("captura listener DEX: %s", m.Raiz.Hijos[0].TextoDinamico)
}

// TestInvokeReceptorCeroEsNulo comprueba la frontera referencial del opcode; el cero
// como argumento primitivo no se normaliza globalmente.
func TestInvokeReceptorCeroEsNulo(t *testing.T) {
	m := maquinaDeStubs()
	d := &dexFile{methods: []dexMethod{{owner: "Ljava/lang/String;", name: "length", proto: dexProto{returnType: "I"}}}}
	for _, valor := range []any{nil, int32(0), int64(0)} {
		_, err := m.invoca(0x6e, d, 0, []int{0}, []any{valor}, "Ldemostracion/Nulos;")
		if ex := excepcionDe(err); ex == nil || ex.tipo != "Ljava/lang/NullPointerException;" {
			t.Fatalf("receptor %T(%v) no lanzó NPE: %v", valor, valor, err)
		}
	}
	if got := normalizaNuloDalvik(int32(0)); got != int32(0) {
		t.Fatalf("el cero primitivo se cambió a %v", got)
	}
}
