import assert from "node:assert/strict";
import {crearDesplazamientoGuardado,deltaDp} from "./desplazamiento-guardado.mjs";
const modelo=(alto=1200)=>({paquete:"ejemplo.test",actividad:"Main",layout:"res/layout/main.xml",
  decorSistema:false,pantalla:{ancho:360,alto:640},raiz:{tipo:"LinearLayout",rect:{x:0,y:0,ancho:360,alto},
  hijos:[{tipo:"TextView",rect:{x:0,y:alto-40,ancho:360,alto:40}}]}});
const s={sesion:"sesion-1",visible:true,ocupada:false,fase:"lista",modelo:modelo()};
const scroll=crearDesplazamientoGuardado();
const d=()=>({valida:true,modelo:s.modelo,alto:320,escala:1,escalaY:.5,maxDesplazamiento:s.modelo.raiz.rect.alto-640});
assert.equal(scroll.sincronizar(s),true);
assert.equal(scroll.medir(d()),false);
assert.equal(scroll.maximo(),560);
assert.equal(scroll.desplazar(200),true);
assert.equal(scroll.leer(),200);
// Update model without a layout change: retain position, cancel the old touch.
s.modelo=modelo();assert.equal(scroll.sincronizar(s),true);
assert.equal(scroll.medir(d()),false);assert.equal(scroll.leer(),200);
assert.equal(scroll.desplazar(Infinity),false);
assert.equal(scroll.desplazar(-100),true);assert.equal(scroll.leer(),0);
assert.equal(scroll.desplazar(10000),true);assert.equal(scroll.leer(),560);
// Modal blocks background scroll, but preserves position on dismiss.
s.modelo={...s.modelo,dialogoVista:{titulo:"Hola"}};
assert.equal(scroll.sincronizar(s),true);assert.equal(scroll.desplazar(0),false);
assert.equal(scroll.leer(),560);
s.modelo=modelo(740);scroll.sincronizar(s);
assert.equal(scroll.medir(d()),true);assert.equal(scroll.leer(),100);
s.visible=false;assert.equal(scroll.sincronizar(s),true);
assert.equal(scroll.desplazar(0),false);
s.visible=true;scroll.sincronizar(s);assert.equal(scroll.leer(),100);
s.ocupada=true;scroll.sincronizar(s);assert.equal(scroll.desplazar(0),false);
s.ocupada=false;scroll.sincronizar(s);
s.modelo={...s.modelo,layout:"res/layout/other.xml"};
assert.equal(scroll.sincronizar(s),true);assert.equal(scroll.leer(),0);
scroll.medir(d());scroll.desplazar(40);
s.sesion="sesion-2";scroll.sincronizar(s);assert.equal(scroll.leer(),0);
assert.equal(deltaDp(50,0,d(),320),100);
assert.equal(deltaDp(2,1,d(),320),64);
assert.equal(deltaDp(1,2,d(),320),640);
assert.equal(deltaDp(5,0,d(),0),0);
assert.equal(deltaDp(Infinity,0,d(),320),0);
console.log("Scroll guardado: límites canónicos, posición, modal, actividad/sesión y unidades.");
// A ListView can reuse one resource ID across inflated rows; the renderer
// must leave that identity intact while sending the registered row index.
const {rectsEscalados,autorizaFilaAdaptador}=await import("./vendor/vista-previa.js");
const {oyenteEnPunto}=await import("./interaccion.js");
const repetidos={pantalla:{ancho:360,alto:640},decorSistema:false,
  ejecucion:{oyentesItem:[{id:"id/lista",idRef:"0x7f010000"}]},
  raiz:{tipo:"ListView",id:"id/lista",idRef:"0x7f010000",rect:{x:0,y:0,ancho:360,alto:640},
  hijos:Array.from({length:20},(_,i)=>({tipo:"TextView",id:"id/nombre",idRef:"0x7f010001",texto:"Fila "+i,
  rect:{x:0,y:i*64,ancho:360,alto:64}}))}};
const rects=rectsEscalados(repetidos,360,320,null,640);
assert.equal(rects.find(r=>r.texto==="Fila 10").idRef,"0x7f010001");
assert.equal(oyenteEnPunto(repetidos,360,320,180,10,640,0,rects).idRef,"id/lista:10");
assert.equal(autorizaFilaAdaptador(repetidos,"id/lista:10"),true);
assert.equal(autorizaFilaAdaptador(repetidos,"id/lista:20"),false);
repetidos.raiz.hijos[10].visible=false;
assert.equal(autorizaFilaAdaptador(repetidos,"id/lista:10"),false);
repetidos.ejecucion.oyentesItem=[];
assert.equal(autorizaFilaAdaptador(repetidos,"id/lista:11"),false);
