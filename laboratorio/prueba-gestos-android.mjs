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
  Object.assign(e, {pointerId:1,pointerType:"touch",isPrimary:true,button:0,clientX:30,clientY:30}, datos);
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
// Secondary buttons and pen barrel cannot call the immediate or delayed tap.
for (const [pointerType,button] of [["mouse",1],["mouse",2],["pen",2]]) {
  emitir("pointerdown",{pointerType,button});
  emitir("pointerup",{pointerType,button});
  assert.equal(gesto.actual(),null);
  assert.deepEqual(eventos.splice(0),[]);
}
// A delayed primary gesture still cancels when the final release is secondary.
emitir("pointerdown",{pointerType:"pen"});
emitir("pointerup",{pointerType:"pen",button:2});
assert.deepEqual(eventos.splice(0),[["cancelar",1]]);
// The next ordinary touch remains usable.
emitir("pointerdown");
emitir("pointerup");
assert.deepEqual(eventos.splice(0),[["pulsar",1]]);
assert.equal(emitir("wheel", {deltaY:15}).defaultPrevented, true);
assert.deepEqual(eventos.splice(0), [["rueda",15]]);
emitir("pointerdown");
aborto.abort();
assert.equal(canvas.style.touchAction, "pan-y");
assert.equal(gesto.actual(), null);
emitir("pointerup");
assert.deepEqual(eventos, []);
console.log("Android: captura, segundo dedo, toque, arrastre, rueda, cancelación y desmontaje");
