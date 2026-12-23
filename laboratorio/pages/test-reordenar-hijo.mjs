// Exact sibling permutations; source gaps are anchored to their slots.
import assert from "node:assert/strict";
import {reordenarHijo} from "../android-diseno/layout-editor.mjs";
import {crearDisenoAndroid} from "../android-diseno/index.mjs";
import * as render from "../vendor/vista-previa.js";
const ns="http://schemas.android.com/apk/res/android";
const motor=crearDisenoAndroid({...render,pintarModelo:()=>({valida:true})});
const uno='<View a:id="@+id/uno" a:layout_width="20dp" a:layout_height="10dp" tools:tag="&lt;intacto&gt; 🐢"/>';
const dos='<FrameLayout a:id="@+id/dos" a:layout_width="30dp" a:layout_height="18dp"><!-- subárbol --> <View xmlns:b="'+ns+'" b:layout_width="4dp" b:layout_height="5dp"/></FrameLayout>';
const tres='<View a:id="@+id/tres" a:layout_width="40dp" a:layout_height="13dp"/>';
const raiz='<LinearLayout xmlns:a="'+ns+'" xmlns:tools="http://schemas.android.com/tools" a:layout_width="match_parent" a:layout_height="match_parent" a:orientation="vertical">';
const fin="</LinearLayout>";
function comprobar(xml,ruta,indice,esperado){
 const cambiado=reordenarHijo(xml,ruta,indice);
 assert.equal(cambiado.ok,true,cambiado.error);
 assert.deepEqual(cambiado.ruta,[...ruta.slice(0,-1),indice]);
 assert.equal(cambiado.xml,esperado,"Only element spans must move; preserve exact gaps");
 assert.equal(cambiado.xml.length,xml.length);
 assert.equal(cambiado.cambio,xml!==esperado);
 const inverso=reordenarHijo(cambiado.xml,cambiado.ruta,ruta.at(-1));
 assert.equal(inverso.ok,true,inverso.error);
 assert.equal(inverso.xml,xml,"Inverse must restore exact original bytes");
 return cambiado;
}
// Mixed spacing, comment in sibling gap and unrelated prefix/attribute.
const prefijo="\uFEFF<?xml version='1.0' encoding='UTF-8'?>\r\n<!-- cabecera -->\r\n"+raiz;
const g0="\r\n\t",g1="\r\n  <!-- nota de posición -->\r\n    ",g2=" <!-- nota inline --> ",g3="\r\n\r\n";
const formato=(a,b,c)=>prefijo+g0+a+g1+b+g2+c+g3+fin+"\r\n";
const base=formato(uno,dos,tres);
const movido=comprobar(base,[0],2,formato(dos,tres,uno));
comprobar(base,[2],0,formato(tres,uno,dos));
comprobar(base,[1],1,base);
for(let i=0;i<3;i++)for(let j=0;j<3;j++){
 const al=[uno,dos,tres];al.splice(j,0,...al.splice(i,1));
 comprobar(base,[i],j,formato(...al));
}
const identicos=raiz+uno+uno+fin;
comprobar(identicos,[0],1,identicos);
const compacto=raiz+uno+dos+tres+fin;
comprobar(compacto,[0],1,raiz+dos+uno+tres+fin);
// Nested siblings in a different parent: ancestor / sibling subtree unchanged.
const linea='<LinearLayout a:layout_width="120dp" a:layout_height="60dp" a:orientation="horizontal">';
const nested=(a,b)=>raiz+tres+"\n"+linea+a+"<!-- separación -->"+b+fin+"\n"+dos+fin;
const anidado=comprobar(nested(uno,tres),[1,0],1,nested(tres,uno));
const hijosAnidados=xml=>motor.modeloDeLayout(xml).modelo.raiz.hijos[1].hijos.map(n=>[n.rect.x,n.rect.y,n.rect.ancho,n.rect.alto]);
assert.deepEqual(hijosAnidados(nested(uno,tres)),[[0,13,20,10],[20,13,40,13]]);
assert.deepEqual(hijosAnidados(anidado.xml),[[0,13,40,13],[40,13,20,10]]);

function rects(xml){
 const m=motor.modeloDeLayout(xml);
 assert.equal(m.ok,true,m.error);
 return m.modelo.raiz.hijos.map(n=>[n.rect.x,n.rect.y,n.rect.ancho,n.rect.alto]);
}
assert.deepEqual(rects(base),[[0,0,20,10],[0,10,30,18],[0,28,40,13]]);
assert.deepEqual(rects(movido.xml),[[0,0,30,18],[0,18,40,13],[0,31,20,10]]);
// The API already reordered framed layouts before the preservation fix. They
// may overlap without changing positions: element order/identity still matters.
for(const tipo of ["FrameLayout","RelativeLayout"]){
 const marco=(a,b,c)=>formato(a,b,c).replace("<LinearLayout","<"+tipo).replace(fin,"</"+tipo+">");
 const antes=marco(uno,dos,tres), despues=marco(dos,tres,uno);
 comprobar(antes,[0],2,despues);
 const m1=motor.modeloDeLayout(antes).modelo,m2=motor.modeloDeLayout(despues).modelo;
 assert.deepEqual(m1.raiz.hijos.map(n=>n.id),["id/uno","id/dos","id/tres"]);
 assert.deepEqual(m2.raiz.hijos.map(n=>n.id),["id/dos","id/tres","id/uno"]);
 assert.deepEqual(rects(antes),[[0,0,20,10],[0,0,30,18],[0,0,40,13]]);
 assert.deepEqual(rects(despues),[[0,0,30,18],[0,0,40,13],[0,0,20,10]]);
 const marcoAnidado=(a,b)=>raiz+'<'+tipo+' a:layout_width="120dp" a:layout_height="60dp">'+a+g1+b+'</'+tipo+'>'+tres+fin;
 comprobar(marcoAnidado(uno,dos),[0,0],1,marcoAnidado(dos,uno));
}
for(const [xml,ruta,destino] of [
 [base,[],0],[base,[3],0],[base,[0],3],[base,[0],-1],[base,[0],1.4],[base,[0],NaN],
 [base,["0"],1],[base,[0,-1],0],[base,[0,0],1],
 [base.replace("<LinearLayout","<TextView").replace(fin,"</TextView>"),[0],1],
 [base.replace(g1,"texto"),[0],2],
 [nested(uno,tres).replace(/^<LinearLayout/, "<TextView").replace(/<\/LinearLayout>$/, "</TextView>"),[1,0],1],
 [base.replace("<LinearLayout","<LinearLayout xmlns=\"urn:other\""),[0],1],
 [base.replace('a:layout_width="20dp"','a:layout_width="20dp" a:layout_width="25dp"'),[0],1],
 [base+raiz+fin,[0],1],
 [base.replace("</LinearLayout>",""),[0],1],
]){
 const r=reordenarHijo(xml,ruta,destino);
 assert.equal(r.ok,false,JSON.stringify({ruta,destino,r}));
 assert(!Object.hasOwn(r,"xml"));
}
console.log("APKC_REORDER_EXACT_SIBLING_SPANS_GEOMETRY_AND_REFUSALS_OK");
