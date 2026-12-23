import assert from "node:assert/strict";
import fs from "node:fs";
import {crearCatalogoEstilos,modeloDeLayout} from "./android-diseno/vista-xml.mjs";
const fix=new URL("pruebas-estilo-texto/",import.meta.url);
const leer=n=>fs.readFileSync(new URL(n,fix),"utf8");
const cat=crearCatalogoEstilos([{ruta:"res/values/styles.xml",xml:leer("values.xml")}],{paquete:"org.apkc.stylefixture"});
const opts={catalogoEstilos:cat,manifiesto:leer("manifest.xml"),
  dimenes:{size:"18sp"},colores:{foreground:"#123456",foreground_alias:"@color/foreground",background:"#ffffff",background_alias:"@color/background"}};
const rows=modeloDeLayout(leer("layout.xml"),opts).modelo.raiz.hijos;
const attrs=n=>[n.tamTexto,n.colorTexto,n.fondo,n.colorPista];
assert.deepEqual(rows.map(attrs),[
 ["24sp","#123456","#ffffff","#80112233"],
 ["18dp","#123456","#ffffff","#80112233"],
 ["20sp","#abc","","#80112233"],
 ["18dp","#123456","#ffffff","#80112233"],
 ["","","","#80112233"],
 ["24sp","#123456","#ffffff","#80112233"],
]);
assert.equal(rows[3].fondoCampoPropio,true);
assert.equal(rows[3].pista,"Hint");
assert.ok(!Object.hasOwn(rows[1].atributos,"android:textSize"));
assert.equal(rows[2].atributos["android:background"],"@null");
assert.deepEqual(modeloDeLayout(leer("layout.xml"),{...opts,dimenes:{size:"@dimen/size"}}).modelo.raiz.hijos[1].tamTexto,"");
console.log("Texto de estilos: herencia, referencias, overrides explícitos, namespace tools, tema no resuelto");
