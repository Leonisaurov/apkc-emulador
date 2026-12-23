import "./test-reordenar-hijo.mjs";
import "./test-inspector-espaciado.mjs";
import "./test-inspector-texto.mjs";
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

const ladosXml = '<FrameLayout xmlns:a="http://schemas.android.com/apk/res/android" ' +
  'xmlns:tools="http://schemas.android.com/tools" a:layout_width="160dp" a:layout_height="120dp" a:paddingRight="9dp">' +
  '<ImageView a:layout_width="18dp" a:layout_height="20dp" a:layout_marginBottom="6dp" tools:layout_margin="1dp"/>' +
  '<View a:layout_width="10dp" a:layout_height="10dp"/><!-- intacto --></FrameLayout>';
const fichaLado = (fuente, ruta) => diseno.leerPropiedades(fuente, ruta).propiedades.map(p => p.nombre);
for (const lado of ["Left", "Top", "Right", "Bottom"]) {
  assert(fichaLado(ladosXml, []).includes("android:padding" + lado));
  assert(!fichaLado(ladosXml, []).includes("android:layout_margin" + lado));
  assert(fichaLado(ladosXml, [0]).includes("android:layout_margin" + lado));
}
assert.equal(diseno.escribirPropiedad(ladosXml, [], "android:layout_marginTop", "3dp").ok, false);
const relleno = diseno.escribirPropiedad(ladosXml, [], "android:paddingLeft", "11 dp");
assert.equal(relleno.ok, true, relleno.error);
assert.equal(relleno.xml.replace(' a:paddingLeft="11dp"', ''), ladosXml);
const margen = diseno.escribirPropiedad(relleno.xml, [0], "android:layout_marginTop", "5dp");
assert.equal(margen.ok, true, margen.error);
assert.equal(margen.xml.replace(' a:layout_marginTop="5dp"', ''), relleno.xml);
assert.equal(diseno.leerPropiedades(margen.xml, [0]).valores["android:layout_marginTop"], "5dp");
const rectangulos = fuente => motor.modeloDeLayout(fuente).modelo.raiz.hijos.map(n => n.rect);
const iniciales = rectangulos(ladosXml), separados = rectangulos(margen.xml);
assert.equal(separados[0].x, iniciales[0].x + 11);
assert.equal(separados[0].y, iniciales[0].y + 5);
assert.equal(separados[1].x, iniciales[1].x + 11);
assert.equal(separados[1].y, iniciales[1].y);
assert.equal(diseno.escribirPropiedad(margen.xml, [0], "android:layout_marginTop", "").xml, relleno.xml);
assert.equal(diseno.escribirPropiedad(margen.xml, [0], "android:layout_marginTop", "auto").ok, false);
for (const [propiedad, atajo, ruta] of [
  ["paddingLeft","padding",[]], ["paddingLeft","paddingStart",[]], ["paddingLeft","paddingEnd",[]],
  ["paddingRight","paddingHorizontal",[]], ["paddingBottom","paddingVertical",[]],
  ["layout_marginTop","layout_margin",[0]], ["layout_marginTop","layout_marginVertical",[0]],
  ["layout_marginRight","layout_marginStart",[0]], ["layout_marginRight","layout_marginEnd",[0]],
  ["layout_marginRight","layout_marginHorizontal",[0]],
]) {
  const conAtajo = ladosXml.replace(ruta.length ? "<ImageView " : "<FrameLayout ",
    (ruta.length ? "<ImageView " : "<FrameLayout ") + 'a:' + atajo + '="0dp" ');
  const nombre = "android:" + propiedad;
  assert(!fichaLado(conAtajo, ruta).includes(nombre));
  assert.equal(diseno.escribirPropiedad(conAtajo, ruta, nombre, "5dp").ok, false);
}
const conEstilo = ladosXml.replace("<ImageView ", '<ImageView style="@style/Estilo" ');
assert(!fichaLado(conEstilo, [0]).includes("android:layout_marginTop"));
assert.equal(diseno.escribirPropiedad(conEstilo, [0], "android:layout_marginTop", "5dp").ok, false);
const ejeAjeno = ladosXml.replace("<FrameLayout ", '<FrameLayout a:paddingHorizontal="3dp" ');
assert(fichaLado(ejeAjeno, []).includes("android:paddingTop"));
// Un prefijo alternativo real gana incluso si tools: declara antes el mismo
// nombre local. El editor quita solamente su atributo, incluida su propia línea.
const conPrefijos = ladosXml.replace('<ImageView ', '<ImageView\n  tools:layout_marginTop="99dp"\n  a:layout_marginTop="17dp"\n  ');
assert.equal(rectangulos(conPrefijos)[0].y, iniciales[0].y + 17);
assert.equal(diseno.leerPropiedades(conPrefijos, [0]).valores["android:layout_marginTop"], "17dp");
const sinMargen = diseno.escribirPropiedad(conPrefijos, [0], "android:layout_marginTop", "");
assert.equal(sinMargen.xml, conPrefijos.replace('\n  a:layout_marginTop="17dp"', ""));
assert.equal(rectangulos(sinMargen.xml)[0].y, iniciales[0].y);
console.log("APKC_ANDROID_DISENO_LADOS_EXPLICITOS_PRESERVAN_XML_Y_RECTANGULOS_OK");
