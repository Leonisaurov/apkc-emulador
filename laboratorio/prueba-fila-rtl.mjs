import assert from "node:assert/strict";
import fs from "node:fs";
import {modeloDeLayout} from "./android-diseno/vista-xml.mjs";
const xml=fs.readFileSync(new URL("../previewfilartl_test.go",import.meta.url),"utf8").match(/const fixtureFilaRTLXML = `([\s\S]*?)`/)[1];
const modern=[[260,191,143],[260,191,143],[136,67,19],[136,67,19],[260,191,143],[198,129,81],[12,51,121],[12,51,121],[260,191,143],[260,-1,215],[260,177,19]];
const compat=[[12,51,121],[12,51,121],[136,175,245],[12,51,121],[136,175,245],[74,113,183],[12,51,121],[12,51,121],[12,51,121],[12,-1,49],[12,51,135]];
for(const [support,want] of [[true,modern],[false,compat]]){
 const rows=modeloDeLayout(xml,{soporteRTL:support}).modelo.raiz.hijos;
 assert.deepEqual(rows.map(row=>row.hijos.map(h=>h.visibilidad==="gone"?-1:h.rect.x)),want);
 assert.deepEqual(rows[10].hijos.map(h=>h.rect.ancho),[30,74,150]);
 assert.deepEqual(rows.map((row,i)=>row.hijos.map(h=>h.texto)),rows.map((row,i)=>["A","B","C"].map(x=>x+i)));
}
const mixto=xml.replace('android:gravity="end|top"','android:gravity="end|left|top"');
assert.deepEqual(modeloDeLayout(mixto,{soporteRTL:true}).modelo.raiz.hijos[2].hijos.map(n=>n.rect.x),[260,191,143]);
console.log("Fila RTL: 11 filas, orden de árbol conservado, gravedad relativa/física e invisible/gone");
