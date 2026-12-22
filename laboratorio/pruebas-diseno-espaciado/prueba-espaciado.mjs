import assert from "node:assert/strict";
import {modeloDeLayout} from "../android-diseno/vista-xml.mjs";

export function compararEspaciado(xml,referencia) {
  const salida=modeloDeLayout(xml);
  assert.equal(salida.ok,true);
  const pares=[];
  function comparar(a,b,ruta){
    assert.equal(a.tipo,b.tipo,ruta);
    assert.equal(a.hijos.length,b.hijos?.length??0,ruta);
    pares.push({ruta,diseno:a.rect,modelo:b.rect,
      visibilidad:[a.visibilidad||"",b.visibilidad||""],visible:[a.visible!==false,b.visible!==false]});
    for(let i=0;i<a.hijos.length;i++)comparar(a.hijos[i],b.hijos[i],ruta+"/"+i);
  }
  comparar(salida.modelo.raiz,referencia.raiz,"raiz");
  const diferencias=pares.filter(p=>["x","y","ancho","alto"].some(k=>p.diseno[k]!==p.modelo[k]) || p.visibilidad[0]!==p.visibilidad[1] || p.visible[0]!==p.visible[1]);
  return {pares,diferencias};
}
