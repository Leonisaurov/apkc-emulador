import assert from "node:assert/strict";
import {modeloConEjecucion} from "./vendor/vista-previa.js";

const labels = ["SDK Sample A", "SDK Sample B", "", "SDK Sample D"];
const nodo = textoDinamico => ({id:"id/row_title", idRef:"0x7f020003", tipo:"TextView", textoDinamico});
const titulos = labels.map(nodo);
const raiz = {tipo:"LinearLayout", hijos:[
  {tipo:"ListView", id:"id/apps", hijos:titulos.map(titulo => ({tipo:"LinearLayout", hijos:[titulo]}))},
  {tipo:"TextView", id:"id/toolbar_title", idRef:"0x7f020004", textoDinamico:"Inicial"},
]};
const ejecucion = {capturas:[
  ...labels.map(texto => ({origen:"TextView.setText",idRef:"0x7f020003",texto})),
  {origen:"TextView.setText",idRef:"0x7f020004",texto:"Actualizado"},
]};
const mostrado = modeloConEjecucion({raiz, ejecucion});
assert.deepEqual(mostrado.raiz.hijos[0].hijos.map(fila => fila.hijos[0].textoDinamico), labels);
assert.equal(mostrado.raiz.hijos[1].textoDinamico, "Actualizado");
assert.equal(raiz.hijos[1].textoDinamico, "Inicial");
console.log("Conserva nombres y texto vacío de instancias de filas con el mismo ID");

const {rectsEscalados} = await import("./vendor/vista-previa.js");
const {oyenteEnPunto} = await import("./interaccion.js");
const fila = (indice, t) => {
  const y = 40 + indice * 75;
  return {tipo:"LinearLayout", rect:{x:0,y,ancho:200,alto:75}, hijos:[
    {...nodo(t),rect:{x:20,y,ancho:180,alto:75}},
  ]};
};
const filas = labels.map((s,i)=>fila(i,s));
const base = {
  ejecucion: {...ejecucion, oyentesItem: [{id:"id/apps",idRef:"0x7f020000"}]},
  pantalla:{x:0,y:0,ancho:200,alto:200},
  raiz:{tipo:"LinearLayout",rect:{x:0,y:0,ancho:200,alto:200},hijos:[
    {tipo:"ListView",id:"id/apps",idRef:"0x7f020000",rect:{x:0,y:40,ancho:200,alto:300},hijos:filas},
  ]},
};
const modelo = modeloConEjecucion(base);
const rects = rectsEscalados(modelo,200,200,null,145);
assert.deepEqual(rects.filter(x => x.oyente).map(x => x.idRef), labels.map((_,i)=>"id/apps:"+i));
assert.equal(oyenteEnPunto(modelo,200,200,30,143,145,0,rects)?.idRef, "id/apps:3");
const sinRegistro = {...modelo,ejecucion:{capturas:ejecucion.capturas}};
assert.equal(oyenteEnPunto(sinRegistro,200,200,30,143,145), null);
console.log("Una fila revelada al desplazar conserva su índice original y exige registro del adaptador");

const {objetivoDialogoAndroid} = await import("./shared-emulator.mjs");
const zona = {id:"dialogo/vista-7f020009",x:10,y:90,ancho:70,alto:40};
const dibujo = {modelo:{dialogoVista:{mensaje:"Fixture D\norg.fixture.d"}},dialogo:{zonas:[zona]}};
assert.deepEqual(objetivoDialogoAndroid(dibujo,{x:30,y:100}), {zona});
assert.deepEqual(objetivoDialogoAndroid(dibujo,{x:80,y:100}), {zona:null});
assert.deepEqual(objetivoDialogoAndroid(dibujo,{x:15,y:20}), {zona:null});
assert.equal(objetivoDialogoAndroid({...dibujo,modelo:{}},{x:30,y:100}), null);
console.log("Los botones del diálogo usan la geometría pintada; fuera no hay clic a la Activity");

const cancelar = "dialogo/afuera-7";
const flotante = {...dibujo,modelo:{dialogoVista:{cancelarFuera:cancelar}},dialogo:{
  zonas:[zona], limites:{x:5,y:80,ancho:92,alto:55},fondo:{x:0,y:0,ancho:100,alto:200}
}};
assert.deepEqual(objetivoDialogoAndroid(flotante,{x:30,y:100}), {zona});
assert.deepEqual(objetivoDialogoAndroid(flotante,{x:85,y:100}), {zona:null});
assert.deepEqual(objetivoDialogoAndroid(flotante,{x:85,y:50}), {zona:null,cancelar});
assert.deepEqual(objetivoDialogoAndroid(flotante,{x:100,y:50}), {zona:null});
assert.deepEqual(objetivoDialogoAndroid(flotante,{x:NaN,y:50}), {zona:null});
assert.deepEqual(objetivoDialogoAndroid({...flotante,modelo:{dialogoVista:{}}},{x:85,y:50}), {zona:null});
console.log("Solo el fondo dentro del dispositivo pide cancelar la generación pintada");
