import assert from "node:assert/strict";
import {leerPropiedades,escribirPropiedad} from "../android-diseno/layout-editor.mjs";
import {modeloDeLayout} from "../android-diseno/vista-xml.mjs";
const ns="http://schemas.android.com/apk/res/android";
const xml='<FrameLayout xmlns:a="'+ns+'" xmlns:tools="http://schemas.android.com/tools" a:layout_width="160dp" a:layout_height="120dp"><View a:layout_width="20dp" a:layout_height="30dp" tools:paddingHorizontal="99dp"/><!-- intacto --></FrameLayout>';
const recursos={dimenes:{pad:"11dp",margen:"7dp",h:"12dp",v:"6dp"}};
const ficha=(x,r,k)=>leerPropiedades(x,r).propiedades.find(p=>p.nombre==="android:"+k);
const valor=(x,r,k)=>leerPropiedades(x,r).valores["android:"+k];
const escribir=(x,r,k,v)=>{const q=escribirPropiedad(x,r,"android:"+k,v);assert.equal(q.ok,true,q.error);return q.xml;};
const fallo=(x,r,k,v)=>assert.equal(escribirPropiedad(x,r,"android:"+k,v).ok,false,k);
const modelo=x=>modeloDeLayout(x,recursos).modelo.raiz;
const caja=x=>{const r=modelo(x).hijos[0].rect;return [r.x,r.y,r.ancho,r.alto];};
// Existing geometry already resolves local dimensions; the old inspector
// incorrectly rejects the same references in physical and uniform fields.
let lados=escribir(xml,[],"paddingLeft","@dimen/pad");
assert.equal(lados,xml.replace('a:layout_height="120dp"','a:layout_height="120dp" a:paddingLeft="@dimen/pad"'));
lados=escribir(lados,[0],"layout_marginTop","@dimen/margen");
assert.equal(valor(lados,[0],"layout_marginTop"),"@dimen/margen");
assert.deepEqual(caja(lados),[11,7,20,30]);
assert.equal(escribir(lados,[0],"layout_marginTop",""),escribir(xml,[],"paddingLeft","@dimen/pad"));
for(const k of ["paddingLeft","paddingTop","paddingRight","paddingBottom","padding"]){
 assert.ok(ficha(xml,[],k));fallo(xml,[],k,"@android:dimen/pad");fallo(xml,[],k,"-3dp");
}
for(const k of ["layout_marginLeft","layout_marginTop","layout_marginRight","layout_marginBottom","layout_margin"]){
 assert.ok(ficha(xml,[0],k));fallo(xml,[0],k,"?attr/foo");fallo(xml,[0],k,"-3dp");
}
const uniforme=escribir(escribir(xml,[],"padding","@dimen/pad"),[0],"layout_margin","@dimen/margen");
assert.deepEqual(caja(uniforme),[18,18,20,30]);
// Axis shortcuts are supported by the existing model when no competing
// declaration can override them. A real zero overrides the default.
for(const k of ["paddingHorizontal","paddingVertical"])assert.ok(ficha(xml,[],k),k);
for(const k of ["layout_marginHorizontal","layout_marginVertical"]){
 assert.ok(!ficha(xml,[],k));assert.ok(ficha(xml,[0],k),k);fallo(xml,[],k,"3dp");
}
let ejes=escribir(xml,[],"paddingHorizontal","@dimen/h");
ejes=escribir(ejes,[],"paddingVertical","0 dp");
ejes=escribir(ejes,[0],"layout_marginHorizontal","@dimen/margen");
ejes=escribir(ejes,[0],"layout_marginVertical","@dimen/v");
assert.deepEqual(modelo(ejes).padding,{izq:12,der:12,arriba:0,abajo:0});
assert.deepEqual(caja(ejes),[19,6,20,30]);
assert.ok(!ficha(ejes,[],"paddingLeft")&&!ficha(ejes,[0],"layout_marginTop"));
assert.ok(ejes.includes('tools:paddingHorizontal="99dp"'));
const sin=escribir(ejes,[],"paddingHorizontal","");
assert.ok(ficha(sin,[],"paddingLeft"));
assert.equal(sin,ejes.replace(' a:paddingHorizontal="@dimen/h"',""));
const fisico=escribir(xml,[],"paddingRight","9dp");
assert.ok(!ficha(fisico,[],"paddingHorizontal"));fallo(fisico,[],"paddingHorizontal","7dp");
assert.ok(ficha(fisico,[],"paddingVertical"));
const literalEje=xml.replace('a:layout_height="120dp"','a:layout_height="120dp" a:paddingHorizontal = \'3dp\'');
assert.equal(escribir(literalEje,[],"paddingHorizontal","@dimen/h"),literalEje.replace("= '3dp'","= '@dimen/h'"));
const general=escribir(xml,[0],"layout_margin","5dp");
assert.ok(!ficha(general,[0],"layout_marginVertical"));fallo(general,[0],"layout_marginVertical","7dp");
const relativo=xml.replace("<View ","<View a:layout_marginStart=\"3dp\" ");
assert.ok(!ficha(relativo,[0],"layout_marginHorizontal"));fallo(relativo,[0],"layout_marginHorizontal","7dp");
for(const direccion of ["ltr","rtl"]){
 const dirigido=relativo.replace("<FrameLayout ","<FrameLayout a:layoutDirection=\""+direccion+"\" ");
 assert.ok(!ficha(dirigido,[0],"layout_marginHorizontal"));assert.ok(ficha(dirigido,[0],"layout_marginVertical"));
}
// Imported ambiguous axes may be removed, never newly written over the
// declarations that make Android precedence uncertain in this approximation.
const importado=fisico.replace('a:paddingRight="9dp"','a:paddingRight="9dp" a:paddingHorizontal = \'3dp\'');
assert.equal(ficha(importado,[],"paddingHorizontal").soloQuitar,true);
fallo(importado,[],"paddingHorizontal","5dp");
assert.equal(escribir(importado,[],"paddingHorizontal","3dp"),importado);
assert.equal(escribir(importado,[],"paddingHorizontal",""),fisico);
const estilo=xml.replace("<View ","<View style=\"@style/Unknown\" a:layout_marginVertical=\"4dp\" ");
assert.equal(ficha(estilo,[0],"layout_marginVertical").soloQuitar,true);
fallo(estilo,[0],"layout_marginVertical","@dimen/v");
assert.equal(escribir(estilo,[0],"layout_marginVertical",""),estilo.replace(' a:layout_marginVertical="4dp"',""));
const vacio=importado.replace("= '3dp'","= ''");
assert.equal(escribir(vacio,[],"paddingHorizontal",""),fisico);
const prefijo=xml.replace('<View ','<View xmlns:android="urn:otro" android:layout_marginHorizontal="9dp" ');
const conAlias=escribir(prefijo,[0],"layout_marginHorizontal","@dimen/margen");
assert.equal(conAlias,prefijo.replace('tools:paddingHorizontal="99dp"','tools:paddingHorizontal="99dp" a:layout_marginHorizontal="@dimen/margen"'));
assert.equal(escribir(conAlias,[0],"layout_marginHorizontal",""),prefijo);
console.log("PASS spacing inspector: local dimen refs, unambiguous axes, literal clearing with conflicting declarations and XML namespace/geometry invariants");
