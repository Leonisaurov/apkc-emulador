package main

import (
	"encoding/json"
	"testing"
)

func TestModeloGattVirtualAtributos(t *testing.T) {
	ant := radioVirtualInvocar
	t.Cleanup(func() { radioVirtualInvocar = ant })
	habilitado := false
	radioVirtualInvocar = func(op string, args map[string]any) (json.RawMessage, error) {
		if op != "estado" {
			t.Fatalf("RPC imprevisto: %s", op)
		}
		return json.Marshal(map[string]any{"gatt": habilitado})
	}
	m := &maquinaDalvik{}
	u := func(id string) *objetoDalvik {
		return objetoRadioVirtual("Ljava/util/UUID;", map[string]any{"radio.uuid": id})
	}
	a := u("00001101-0000-1000-8000-00805f9b34fb")
	b := u("00001102-0000-1000-8000-00805f9b34fb")
	const servicio = "Landroid/bluetooth/BluetoothGattService;"
	const caracteristica = "Landroid/bluetooth/BluetoothGattCharacteristic;"
	s, c := objetoRadioVirtual(servicio, nil), objetoRadioVirtual(caracteristica, nil)
	call := func(o *objetoDalvik, n, p string, args ...any) any {
		t.Helper()
		v, ok, e := m.intentaModeloGattVirtual([]string{o.clase}, n, p, args, o)
		if !ok || e != nil {
			t.Fatalf("%s %s: ok=%v err=%v", n, p, ok, e)
		}
		return v
	}
	if _, ok, e := m.intentaModeloGattVirtual([]string{servicio}, "<init>", "(Ljava/util/UUID;I)V", []any{a, int32(0)}, s); ok || e != nil {
		t.Fatal("sesión clásica habilitó GATT")
	}
	habilitado = true
	call(s, "<init>", "(Ljava/util/UUID;I)V", a, int32(0))
	call(c, "<init>", "(Ljava/util/UUID;II)V", b, int32(10), int32(17))
	n, p := "addCharacteristic", "(Landroid/bluetooth/BluetoothGattCharacteristic;)Z"
	if call(s, n, p, c) != boolAInt(true) || call(s, n, p, c) != boolAInt(false) {
		t.Fatal("inserción repetida")
	}
	if call(s, "getCharacteristic", "(Ljava/util/UUID;)Landroid/bluetooth/BluetoothGattCharacteristic;", a) != nil {
		t.Fatal("UUID ajeno")
	}
	if call(s, "getCharacteristic", "(Ljava/util/UUID;)Landroid/bluetooth/BluetoothGattCharacteristic;", b) != c {
		t.Fatal("identidad")
	}
	if call(c, "getService", "()Landroid/bluetooth/BluetoothGattService;") != s {
		t.Fatal("servicio padre")
	}
	v := arregloBytesDalvik([]byte{0, 255, 128})
	if call(c, "setValue", "([B)Z", v) != boolAInt(true) {
		t.Fatal("setValue")
	}
	v.datos[0] = int32(9)
	if call(c, "setValue", "([B)Z", arregloBytesDalvik(make([]byte, 513))) != boolAInt(false) {
		t.Fatal("valor excesivo")
	}
	res := call(c, "getValue", "()[B").(*arregloDalvik)
	data, e := bytesDeArregloDalvik(res)
	if e != nil || len(data) != 3 || data[0] != 0 || data[1] != 255 || data[2] != 128 {
		t.Fatalf("bytes=%v err=%v", data, e)
	}
	for _, flags := range []int32{0, 4, 16, 32, 128} {
		o := objetoRadioVirtual(caracteristica, nil)
		if _, ok, e := m.intentaModeloGattVirtual([]string{caracteristica}, "<init>", "(Ljava/util/UUID;II)V", []any{b, flags, int32(17)}, o); !ok || e == nil {
			t.Fatalf("propiedad no soportada aceptada: %d", flags)
		}
	}
	s.campos["gatt.publicado"] = true
	c2 := objetoRadioVirtual(caracteristica, nil)
	call(c2, "<init>", "(Ljava/util/UUID;II)V", a, int32(2), int32(1))
	if call(s, n, p, c2) != boolAInt(false) {
		t.Fatal("servicio publicado mutable")
	}
}

func TestServidorGattVirtualRespuestaYRevocacion(t *testing.T) {
	ant := radioVirtualInvocar
	t.Cleanup(func() { radioVirtualInvocar = ant })
	const servicio = "00001101-0000-1000-8000-00805f9b34fb"
	const caracteristica = "00001102-0000-1000-8000-00805f9b34fb"
	const handle = "00112233-4455-6677-8899-aabbccddeeff"
	const direccion = "02:00:00:00:00:01"
	var respuestas, retiradas int
	radioVirtualInvocar = func(op string, args map[string]any) (json.RawMessage, error) {
		switch op {
		case "estado":
			return json.Marshal(map[string]any{"gatt": true, "radio": true, "permisos": map[string]bool{"connect": true}})
		case "gattPublicar":
			if args["servicio"] != servicio {
				t.Fatalf("servicio: %v", args)
			}
			return json.Marshal(map[string]any{"servicio": servicio})
		case "gattResponder":
			respuestas++
			if args["solicitud"] != handle || args["estado"] != int32(0) {
				t.Fatalf("respuesta: %v", args)
			}
			if respuestas == 2 {
				if _, ok := args["datos"]; ok {
					t.Fatal("respuesta de escritura contiene datos")
				}
				return json.Marshal(map[string]any{"respondida": true})
			}
			want := []int{0, 255, 7}
			got, ok := args["datos"].([]int)
			if !ok || len(got) != 3 || got[0] != want[0] || got[1] != want[1] || got[2] != want[2] {
				t.Fatalf("datos: %v", got)
			}
			return json.Marshal(map[string]any{"respondida": true})
		case "gattRetirar":
			retiradas++
			return json.Marshal(map[string]any{"cerrado": true})
		default:
			t.Fatalf("RPC imprevisto: %s", op)
			return nil, nil
		}
	}
	p := "android.permission.BLUETOOTH_CONNECT"
	m := &maquinaDalvik{rom: &romDalvik{targetSdk: 34, declarados: map[string]bool{p: true}, concedidos: map[string]bool{p: true}}}
	obj := objetoRadioVirtual(claseServidorGatt, nil)
	s := &servidorGattVirtual{objeto: obj, pendientes: map[int32]solicitudServidorGatt{}}
	m.gattServidor = s
	u := func(s string) *objetoDalvik {
		return objetoRadioVirtual("Ljava/util/UUID;", map[string]any{"radio.uuid": s})
	}
	c := objetoRadioVirtual(claseCaracteristicaGatt, map[string]any{"gatt.uuid": caracteristica, "gatt.objetoUUID": u(caracteristica), "gatt.propiedades": int32(10)})
	a := objetoRadioVirtual(claseServicioGatt, map[string]any{"gatt.uuid": servicio, "gatt.objetoUUID": u(servicio), "gatt.caracteristicas": []any{c}})
	call := func(n, p string, args ...any) any {
		t.Helper()
		v, ok, e := m.intentaServidorGattVirtual([]string{claseServidorGatt}, n, p, args, obj)
		if !ok || e != nil {
			t.Fatalf("%s: %v %v", n, ok, e)
		}
		return v
	}
	if call("addService", "(Landroid/bluetooth/BluetoothGattService;)Z", a) != boolAInt(true) || len(m.cola) != 2 {
		t.Fatal("publicación/cola")
	}
	q := mensajeGattVirtual{Estado: "solicitud", Solicitud: handle, Tipo: "leer", Servicio: servicio, Caracteristica: caracteristica, Remoto: radioVirtualDispositivo{Direccion: direccion, Virtual: true}}
	if e := m.entregaSolicitudGatt(s, q); e != nil || len(s.pendientes) != 1 || respuestas != 0 {
		t.Fatalf("petición no explícita: %v", e)
	}
	proto := "(Landroid/bluetooth/BluetoothDevice;III[B)Z"
	d := objetoDispositivoRadioVirtual(q.Remoto)
	ajeno := objetoDispositivoRadioVirtual(radioVirtualDispositivo{Direccion: "02:00:00:00:00:02", Virtual: true})
	datos := arregloBytesDalvik([]byte{0, 255, 7})
	if call("sendResponse", proto, ajeno, int32(1), int32(0), int32(0), datos) != boolAInt(false) || call("sendResponse", proto, d, int32(1), int32(0), int32(1), datos) != boolAInt(false) || respuestas != 0 {
		t.Fatal("respuesta ajena/offset")
	}
	if call("sendResponse", proto, d, int32(1), int32(0), int32(0), datos) != boolAInt(true) || respuestas != 1 || len(s.pendientes) != 0 {
		t.Fatal("respuesta real")
	}
	if call("sendResponse", proto, d, int32(1), int32(0), int32(0), datos) != boolAInt(false) || respuestas != 1 {
		t.Fatal("replay")
	}
	// En DEX un null de byte[] llega como const/4 0, no como nil de Go.
	q.Tipo = "escribir"
	q.Datos = []int{7, 0, 255}
	if e := m.entregaSolicitudGatt(s, q); e != nil {
		t.Fatal(e)
	}
	if call("sendResponse", proto, d, int32(2), int32(0), int32(0), int32(7)) != boolAInt(false) || respuestas != 1 {
		t.Fatal("referencia no nula inválida")
	}
	if call("sendResponse", proto, d, int32(2), int32(0), int32(0), int32(0)) != boolAInt(true) || respuestas != 2 || len(s.pendientes) != 0 {
		t.Fatal("null DEX de respuesta de escritura")
	}
	// Una revocación del permiso Android retira los servicios del host.
	m.rom.concedidos[p] = false
	for _, tarea := range append([]tareaReloj(nil), m.cola...) {
		if e := tarea.ejecuta(); e != nil {
			t.Fatal(e)
		}
	}
	if !s.cerrado || retiradas != 1 || len(s.servicios) != 0 || a.campos["gatt.publicado"] == true {
		t.Fatal("revocación no limpia")
	}
}

func TestClienteGattVirtualRespuestaNoCache(t *testing.T) {
	ant := radioVirtualInvocar
	t.Cleanup(func() { radioVirtualInvocar = ant })
	const servicio = "00001101-0000-1000-8000-00805f9b34fb"
	const caracteristica = "00001102-0000-1000-8000-00805f9b34fb"
	const handle = "00112233-4455-6677-8899-aabbccddeeff"
	var solicitudes, resultados, cierres int
	radioVirtualInvocar = func(op string, args map[string]any) (json.RawMessage, error) {
		switch op {
		case "estado":
			return json.Marshal(map[string]any{"gatt": true, "radio": true, "permisos": map[string]bool{"connect": true}})
		case "gattServicios":
			return json.RawMessage(`[{"uuid":"` + servicio + `","caracteristicas":[{"uuid":"` + caracteristica + `","lectura":true,"escritura":true}]}]`), nil
		case "gattSolicitar":
			solicitudes++
			if args["tipo"] != "leer" || args["servicio"] != servicio || args["caracteristica"] != caracteristica {
				t.Fatalf("solicitud inválida %v", args)
			}
			return json.Marshal(map[string]any{"solicitud": handle})
		case "gattResultado":
			resultados++
			if args["solicitud"] != handle {
				t.Fatal("id incorrecto")
			}
			if resultados == 1 {
				return json.Marshal(map[string]any{"estado": "espera"})
			}
			return json.Marshal(map[string]any{"estado": "respuesta", "estadoGatt": 0, "datos": []int{7, 0, 255}})
		case "gattCerrar":
			cierres++
			return json.Marshal(map[string]any{"cerrado": true})
		default:
			t.Fatalf("RPC imprevisto o acceso directo a cache: %s", op)
			return nil, nil
		}
	}
	p := "android.permission.BLUETOOTH_CONNECT"
	m := &maquinaDalvik{rom: &romDalvik{targetSdk: 34, declarados: map[string]bool{p: true}, concedidos: map[string]bool{p: true}}, gattClientes: 1}
	// Callback ausente es válido en Android; el modelo no simula callback ni eco.
	obj := objetoRadioVirtual(claseClienteGatt, nil)
	c := &clienteGattVirtual{objeto: obj, callback: objetoRadioVirtual(claseCallbackClienteGatt, nil), enlace: handle}
	obj.campos["gatt.cliente"] = c
	call := func(n, p string, args ...any) any {
		t.Helper()
		v, ok, e := m.intentaClienteGattVirtual([]string{claseClienteGatt}, n, p, args, obj)
		if !ok || e != nil {
			t.Fatalf("%s: %v %v", n, ok, e)
		}
		return v
	}
	tick := func() {
		t.Helper()
		if len(m.cola) != 1 {
			t.Fatalf("cola=%d", len(m.cola))
		}
		q := m.cola[0]
		m.cola = nil
		if e := q.ejecuta(); e != nil {
			t.Fatal(e)
		}
	}
	if call("discoverServices", "()Z") != boolAInt(true) || len(c.servicios) != 0 {
		t.Fatal("descubrimiento prematuro")
	}
	tick()
	a := c.servicios[0].(*objetoDalvik).campos["gatt.caracteristicas"].([]any)[0].(*objetoDalvik)
	extranjera := objetoRadioVirtual(claseCaracteristicaGatt, a.campos)
	n, proto := "readCharacteristic", "(Landroid/bluetooth/BluetoothGattCharacteristic;)Z"
	if call(n, proto, extranjera) != boolAInt(false) || solicitudes != 0 {
		t.Fatal("atributo extranjero")
	}
	if call(n, proto, a) != boolAInt(true) || call(n, proto, a) != boolAInt(false) || solicitudes != 1 {
		t.Fatal("solicitud no exclusiva")
	}
	if len(a.campos["gatt.valor"].([]byte)) != 0 {
		t.Fatal("valor inventado")
	}
	tick()
	if c.pendiente == "" || len(a.campos["gatt.valor"].([]byte)) != 0 {
		t.Fatal("resultado anticipado")
	}
	tick()
	d := a.campos["gatt.valor"].([]byte)
	if c.pendiente != "" || len(d) != 3 || d[0] != 7 || d[1] != 0 || d[2] != 255 {
		t.Fatalf("resultado %v", d)
	}
	call("close", "()V")
	call("close", "()V")
	if cierres != 1 || m.gattClientes != 0 {
		t.Fatal("cierre doble")
	}
}

func TestDescubrimientoGattVirtualAnuncioYEscaneo(t *testing.T) {
	ant := radioVirtualInvocar
	t.Cleanup(func() { radioVirtualInvocar = ant })
	const servicio = "00001101-0000-1000-8000-00805f9b34fb"
	activo := false
	anuncios, escaneos := 0, 0
	radioVirtualInvocar = func(op string, args map[string]any) (json.RawMessage, error) {
		switch op {
		case "estado":
			return json.Marshal(map[string]any{"gatt": true, "radio": true, "permisos": map[string]bool{"connect": true, "advertise": true, "scan": true}})
		case "gattAnunciar":
			activo = args["activo"].(bool)
			anuncios++
			return json.Marshal(map[string]any{"activo": activo})
		case "gattDescubrir":
			escaneos++
			return json.RawMessage(`[{"direccion":"02:00:00:00:00:01","nombre":"peer","virtual":true,"servicios":["` + servicio + `"]}]`), nil
		default:
			t.Fatalf("RPC inesperado %s", op)
			return nil, nil
		}
	}
	perms := map[string]bool{}
	for _, s := range []string{"CONNECT", "ADVERTISE", "SCAN"} {
		perms["android.permission.BLUETOOTH_"+s] = true
	}
	m := &maquinaDalvik{rom: &romDalvik{declarados: perms, concedidos: perms, targetSdk: 34}}
	m.gattServidor = &servidorGattVirtual{servicios: []any{objetoRadioVirtual(claseServicioGatt, map[string]any{"gatt.uuid": servicio})}}
	adapter := objetoRadioVirtual("Landroid/bluetooth/BluetoothAdapter;", nil)
	call := func(o *objetoDalvik, n, p string, args ...any) any {
		t.Helper()
		v, ok, e := m.intentaDescubrimientoGattVirtual([]string{o.clase}, n, p, args, o)
		if !ok || e != nil {
			t.Fatalf("%s %s: %v %v", n, p, ok, e)
		}
		return v
	}
	adv := call(adapter, "getBluetoothLeAdvertiser", "()"+claseAnuncianteGatt).(*objetoDalvik)
	cb := objetoRadioVirtual(claseCallbackAnuncianteGatt, nil)
	cfg := objetoRadioVirtual(claseAdvertiseSettingsGatt, map[string]any{"gatt.connectable": true})
	data := objetoRadioVirtual(claseAdvertiseDataGatt, map[string]any{"gatt.ids": []string{servicio}})
	start := "(" + claseAdvertiseSettingsGatt + claseAdvertiseDataGatt + claseCallbackAnuncianteGatt + ")V"
	call(adv, "startAdvertising", start, cfg, data, cb)
	if !activo || anuncios != 1 || len(m.cola) != 1 {
		t.Fatal("publicación no real")
	}
	// No repetir con callback nuevo ni permitir que éste retire el anuncio.
	ajeno := objetoRadioVirtual(claseCallbackAnuncianteGatt, nil)
	call(adv, "startAdvertising", start, cfg, data, ajeno)
	call(adv, "stopAdvertising", "("+claseCallbackAnuncianteGatt+")V", ajeno)
	if anuncios != 1 || !activo {
		t.Fatal("callback ajeno")
	}
	call(adv, "stopAdvertising", "("+claseCallbackAnuncianteGatt+")V", cb)
	if anuncios != 2 || activo {
		t.Fatal("retirada")
	}
	m.cola = nil
	sc := call(adapter, "getBluetoothLeScanner", "()"+claseEscanerGatt).(*objetoDalvik)
	scb := objetoRadioVirtual(claseCallbackEscanerGatt, nil)
	call(sc, "startScan", "("+claseCallbackEscanerGatt+")V", scb)
	if escaneos != 0 || len(m.cola) != 1 {
		t.Fatal("escaneo anticipado")
	}
	q := m.cola[0]
	m.cola = nil
	if e := q.ejecuta(); e != nil {
		t.Fatal(e)
	}
	if escaneos != 1 || len(m.cola) != 1 {
		t.Fatal("escaneo no entregado")
	}
	call(sc, "stopScan", "("+claseCallbackEscanerGatt+")V", scb)
	q = m.cola[0]
	m.cola = nil
	if e := q.ejecuta(); e != nil {
		t.Fatal(e)
	}
	if escaneos != 1 || len(m.cola) != 0 {
		t.Fatal("escaneo cancelado consultó host")
	}
}
