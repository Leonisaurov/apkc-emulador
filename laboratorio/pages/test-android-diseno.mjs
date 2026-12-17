import assert from "node:assert/strict";
import * as render from "../vendor/vista-previa.js";
import * as diseno from "../android-diseno/index.mjs";

const xml = `<LinearLayout xmlns:android="http://schemas.android.com/apk/res/android"
    android:layout_width="match_parent" android:layout_height="match_parent"
    android:orientation="vertical">
  <Button android:id="@+id/play" android:layout_width="wrap_content"
      android:layout_height="wrap_content" android:text="@string/play" />
</LinearLayout>`;
const canvas = {};
const renders = [];
const motor = diseno.crearDisenoAndroid({ ...render, pintarModelo(c, m) {
  assert.equal(c, canvas);
  renders.push(m);
  return { valida: true };
}}, { pantalla: { ancho: 280, alto: 480 } });
const opciones = { strings: { play: "Jugar" }, medirHoja: () => ({ ancho: 80, alto: 44 }) };
const primero = motor.pintarLayout(canvas, xml, opciones);
assert.equal(primero.pintado.valida, true);
assert.equal(primero.modelo.pantalla.ancho, 280);
const boton = primero.modelo.raiz.hijos[0];
assert.equal(boton.texto, "Jugar");
const r = boton.rect;
assert.deepEqual(motor.golpeEn(primero.modelo, r.x + r.ancho / 2, r.y + r.alto / 2).ruta, [0]);

const cambio = diseno.escribirPropiedad(xml, [0], "android:layout_width", "10dp");
assert.equal(cambio.ok, true, cambio.error);
assert.match(cambio.xml, /layout_width="10dp"/);
assert.match(xml, /layout_width="wrap_content"/);
const despues = motor.pintarLayout(canvas, cambio.xml, opciones);
assert.equal(despues.modelo.raiz.hijos[0].rect.ancho, 10);
assert.equal(motor.pintarLayout(canvas, "<FrameLayout", opciones).ok, false);
assert.equal(renders.length, 2, "broken XML must keep last good render");
assert.ok(diseno.diagnosticarXml("<FrameLayout", { ruta: "res/layout/main.xml" }).length);

const real = structuredClone(despues.modelo.raiz);
const realBoton = real.hijos[0];
realBoton.idRef = "0x7f080005";
assert.deepEqual(motor.rutaXmlDeVistaEjecutada(real, despues.modelo.raiz, realBoton), [0]);
realBoton.tipo = "TextView";
assert.equal(motor.rutaXmlDeVistaEjecutada(real, despues.modelo.raiz, realBoton), null);
console.log("APKC_ANDROID_DISENO_REUSABLE_XML_RENDER_SELECTION_EDIT_OK");

// A real listener-bearing model exercises the execution-facing geometry path.
assert.deepEqual(motor.oyentesDeModelo({ejecucion:{oyentes:[{id:"id/pulsar",idRef:"0x7f010000"}]}}),
  [{id:"id/pulsar",idRef:"0x7f010000",tipo:"",texto:""}]);
