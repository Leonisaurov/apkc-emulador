import assert from "node:assert/strict";
import {montarGestosAndroid} from "./shared-emulator.mjs";
const canvas = new EventTarget();
canvas.style = {touchAction: "pan-y"};
canvas.setPointerCapture = id => capturas.push(id);
const capturas = [];
const eventos = [];
const aborto = new AbortController();
const gesto = montarGestosAndroid(canvas, {
  admite:e => e.isPrimary,
  inmediato:e => e.pointerType === "mouse",
  preparar:() => 41,
  esArrastre:(_dx,dy) => Math.abs(dy) >= 6,
  mover:(_e,g,dx,dy) => eventos.push(["mover", g.datos, dx, dy]),
  pulsar:e => eventos.push(["pulsar",e.pointerId]),
  cancelar:e => eventos.push(["cancelar",e.pointerId]),
  rueda:e => eventos.push(["rueda",e.deltaY]),
}, aborto.signal);
assert.equal(canvas.style.touchAction, "none");
function emitir(tipo, datos = {}) {
  const e = new Event(tipo, {cancelable:true});
  Object.assign(e, {pointerId:1,pointerType:"touch",isPrimary:true,clientX:30,clientY:30}, datos);
  canvas.dispatchEvent(e);
  return e;
}
emitir("pointerdown");
emitir("pointerdown", {pointerId:2});
emitir("pointerup", {pointerId:2});
assert.equal(gesto.actual().id, 1);
emitir("pointermove", {clientY:35});
emitir("pointerup", {clientY:35});
assert.deepEqual(eventos.splice(0), [["pulsar",1]]);
emitir("pointerdown");
emitir("pointermove", {clientY:36});
emitir("pointerup", {clientY:36});
assert.deepEqual(eventos.splice(0), [["mover",41,0,6]]);
emitir("pointerdown");
emitir("lostpointercapture", {pointerId:2});
assert.ok(gesto.actual());
emitir("lostpointercapture");
emitir("pointerup");
assert.deepEqual(eventos.splice(0), [["cancelar",1]]);
emitir("pointerdown", {pointerType:"mouse",pointerId:3});
emitir("pointerup", {pointerType:"mouse",pointerId:3});
assert.deepEqual(eventos.splice(0), [["pulsar",3]]);
assert.deepEqual(capturas,[1,1,1]);
assert.equal(emitir("wheel", {deltaY:15}).defaultPrevented, true);
assert.deepEqual(eventos.splice(0), [["rueda",15]]);
emitir("pointerdown");
aborto.abort();
assert.equal(canvas.style.touchAction, "pan-y");
assert.equal(gesto.actual(), null);
emitir("pointerup");
assert.deepEqual(eventos, []);
console.log("Android: captura, segundo dedo, toque, arrastre, rueda, cancelación y desmontaje");
