import assert from "node:assert/strict";
import {resolverMarcoGuardado} from "./marco-guardado.mjs";
const pantalla=Object.freeze({ancho:360,alto:640,densidad:3});
const ratio=(w,h)=>assert(Math.abs(w/h-360/640)<1e-8);
for(const w of [320,360,600]){
  for(const marco of [{ancho:360,alto:640},{ancho:640,alto:360},{ancho:600,alto:960},{ancho:320,alto:568}]){
    for(const ampliar of [false,true]){
      const res=resolverMarcoGuardado(marco,pantalla,{ancho:w,alto:480},{ampliar});
      assert(res.marco.ancho<=w+1e-8&&res.marco.alto<=480+1e-8);
      assert(res.canvas.ancho<=res.marco.ancho+1e-8&&res.canvas.alto<=res.marco.alto+1e-8);
      ratio(res.canvas.ancho,res.canvas.alto);
      assert(Math.abs(res.marco.ancho/res.marco.alto-marco.ancho/marco.alto)<1e-8);
    }
  }
}
assert.equal(resolverMarcoGuardado({ancho:360,alto:640},null,{ancho:320,alto:640}),null);
assert.equal(resolverMarcoGuardado({ancho:0,alto:640},pantalla,{ancho:320,alto:640}),null);
assert.equal(resolverMarcoGuardado({ancho:360,alto:640},pantalla,{ancho:0,alto:640}),null);
assert.equal(resolverMarcoGuardado({ancho:360,alto:640},pantalla,{ancho:Infinity,alto:640}),null);
assert.deepEqual(pantalla,{ancho:360,alto:640,densidad:3});
console.log("Marco visual: 320/360/600 px, vertical/horizontal, personalizado, sin inventar densidad.");
