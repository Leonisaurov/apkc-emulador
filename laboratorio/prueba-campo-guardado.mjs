import assert from "node:assert/strict";
import {campoModeloGuardado,campoGuardadoEnPunto,textoGuardadoValido} from "./campo-editable.js";
const n={tipo:"EditText",id:"id/total",idRef:"0x7f010001",visible:true,texto:"Edit here"};
const m={actividad:"com.fixture.Main",raiz:{tipo:"LinearLayout",visible:true,hijos:[n]}};
const rect={tipo:n.tipo,id:n.id,idRef:n.idRef,x:4,y:5,ancho:60,alto:20,profundidad:1,clip:{x:5,y:5,ancho:40,alto:20}};
const d={valida:true,alto:100,decor:{arriba:10,abajo:10},rects:[rect]};
assert.equal(campoModeloGuardado(m,n.idRef).valor,"Edit here");
assert.equal(campoGuardadoEnPunto(d,m,10,20).campo.vista,n.idRef);
assert.equal(campoGuardadoEnPunto(d,m,4,20),null); // clip
assert.equal(campoGuardadoEnPunto(d,m,10,5),null); // status bar
assert.equal(campoGuardadoEnPunto(d,m,10,99),null); // nav bar
assert.equal(campoModeloGuardado({...m,dialogoVista:{}},n.idRef),null);
assert.equal(campoModeloGuardado({...m,ejecucion:{menu:{abierto:true}}},n.idRef),null);
assert.equal(campoModeloGuardado({...m,raiz:{...m.raiz,visible:false}},n.idRef),null);
const ambiguo={...m,raiz:{...m.raiz,hijos:[n,{...n,visible:false}]}};
assert.equal(campoModeloGuardado(ambiguo,n.idRef),null);
assert.equal(campoGuardadoEnPunto(d,ambiguo,10,20).campo,null); // consume hit, no click-through
assert.equal(campoModeloGuardado({...m,raiz:{...m.raiz,hijos:[{...n,tipo:"Button"}]}},n.idRef),null);
assert.equal(campoModeloGuardado({...m,ejecucion:{capturas:[{idRef:n.idRef,origen:"usuario.escribir",texto:""}]}},n.idRef).valor,"");
assert.equal(campoModeloGuardado({...m,ejecucion:{capturas:[{idRef:n.idRef,origen:"TextView.append",texto:"a/b"}]}},n.idRef).valor,"a/b");
assert(textoGuardadoValido("a/b 🎮"));assert(textoGuardadoValido(""));
assert(!textoGuardadoValido("x".repeat(4097)));assert(!textoGuardadoValido("a\0b"));assert(!textoGuardadoValido(null));
console.log("Campo guardado: modelo/actividad/ID vivo único, clip, modal, texto vacío y cota");
