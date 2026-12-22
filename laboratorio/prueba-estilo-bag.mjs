import assert from "node:assert/strict";
import fs from "node:fs";
import {crearCatalogoEstilos,atributosAndroidConEstilo} from "./android-diseno/vista-xml.mjs";
const paquete="org.apkc.stylefixture",uri="http://schemas.android.com/apk/res/android";
const src=fs.readFileSync(new URL("pruebas-estilos/values.xml",import.meta.url),"utf8");
const fuente=(xml,ruta="res/values/styles.xml")=>({ruta,xml});
const cat=crearCatalogoEstilos([fuente(src)],{paquete});
assert.deepEqual(cat.diagnosticos,[]);
const entries=b=>Object.fromEntries(b.items.map(i=>[i.paquete+":"+i.nombre,i.valor]));
const root=cat.resolver("@style/Alternate");
assert.equal(root.estado,"resuelto");
assert.deepEqual(entries(root),{
 "android:paddingStart":"0dp","android:paddingEnd":"11dp","android:layoutDirection":"rtl",
 "android:layout_marginLeft":"4dp","android:layout_marginEnd":"9dp",[paquete+":paddingStart"]:"88dp"
});
assert.deepEqual(Object.fromEntries(root.items.map(i=>[i.paquete+":"+i.nombre,i.estilo])),{
 "android:paddingStart":"Base.Child","android:paddingEnd":"Alternate","android:layoutDirection":"Base",
 "android:layout_marginLeft":"Base","android:layout_marginEnd":"Alternate",[paquete+":paddingStart"]:"Base.Child"
});
assert.deepEqual(entries(cat.resolver("@style/Alternate.Reset")),{"android:paddingLeft":"5dp"});
assert.deepEqual(entries(cat.resolver("@"+paquete+":style/Alternate")),entries(root));
const attrs=Object.freeze({style:"@style/Alternate","xmlns:a":uri,"a:paddingEnd":"14dp",
 "xmlns:app":"http://schemas.android.com/apk/res-auto","app:paddingStart":"700dp",
 "xmlns:tools":"http://schemas.android.com/tools","tools:paddingStart":"800dp","paddingStart":"900dp"});
const result=atributosAndroidConEstilo(attrs,cat);
assert.equal(result.efectivos.get("paddingStart"),"0dp");
assert.equal(result.efectivos.get("paddingEnd"),"14dp");
assert.deepEqual([...result.propios],[["paddingEnd","14dp"]]);
assert.equal(attrs["a:paddingEnd"],"14dp");
assert.equal(atributosAndroidConEstilo({style:"@style/Alternate","android:paddingEnd":"50dp"},cat).efectivos.get("paddingEnd"),"11dp");
assert.equal(atributosAndroidConEstilo({style:"@style/Alternate","xmlns:android":"http://schemas.android.com/tools","android:paddingEnd":"50dp"},cat).efectivos.get("paddingEnd"),"11dp");
assert.equal(atributosAndroidConEstilo({style:"@style/Alternate","android:paddingEnd":"50dp"},cat,new Map([["android",uri]])).efectivos.get("paddingEnd"),"50dp");
result.efectivos.set("paddingStart","100dp");assert.equal(entries(cat.resolver("@style/Alternate"))["android:paddingStart"],"0dp");
assert.equal(cat.resolver("@android:style/Widget").estado,"no-resuelto");

const bad=crearCatalogoEstilos([fuente(`<resources xmlns:a="${uri}" xmlns:tools="http://schemas.android.com/tools">
 <style name="Cycle1" parent="Cycle2"><item name="a:paddingStart">7dp</item></style>
 <style name="Cycle2" parent="Cycle1"/>
 <style name="ThirdParty" parent="@android:style/Theme"><item name="a:paddingEnd">8dp</item><item name="a:background">?android:attr/colorAccent</item></style>
 <style name="Duplicado"><item name="a:paddingStart">1dp</item></style>
 <style name="Duplicado.Child"/>
 <style name="Duplicado"><item name="a:paddingStart">2dp</item></style>
 <style name="Items"><item name="a:paddingStart">1dp</item><item name="android:paddingStart">2dp</item></style>
 <style name="Bogus"><item name="tools:paddingStart">99dp</item></style>
 <style name="Base"><item name="a:paddingStart">3dp</item><item name="a:textColor">#ff0000</item></style>
 <style name="Base.Complex"><item name="a:paddingStart"><b>bad</b></item><item name="a:textColor">@null</item></style>
 <style name="Dot.Reset" parent=""><item name="a:paddingEnd">0dp</item></style>
 <style name="Product" product="demo"><item name="a:paddingStart">20dp</item></style>
 <style name="Flag"><item name="a:paddingStart" a:featureFlag="flags.demo">10dp</item></style>
 <style name="BadValue"><item name="a:text">&#x110000;</item></style>
 <style name="Escaped"><item name="a:text">A &amp; B</item></style>
 </resources>`),fuente("<resources><style", "res/values/bad.xml"),fuente(src,"res/values-night/styles.xml")],{paquete});
for(const name of ["Cycle1","Cycle2","Duplicado","Duplicado.Child","Items","Bogus","Product","Flag","BadValue"]){
 const b=bad.resolver("@style/"+name);assert.equal(b.estado,"invalido",name);assert.deepEqual(b.items,[]);
}
const partial=bad.resolver("@style/ThirdParty");
assert.equal(partial.estado,"parcial");
assert.deepEqual(entries(partial),{"android:paddingEnd":"8dp","android:background":"?android:attr/colorAccent"});
assert.equal(bad.resolver("@style/Base.Complex").estado,"parcial");
const complex=atributosAndroidConEstilo({style:"@style/Base.Complex"},bad).efectivos;
assert.ok(!complex.has("paddingStart"));assert.equal(complex.get("textColor"),"@null");
assert.deepEqual(entries(bad.resolver("@style/Dot.Reset")),{"android:paddingEnd":"0dp"});
assert.equal(entries(bad.resolver("@style/Escaped"))["android:text"],"A & B");
assert.ok(bad.diagnosticos.some(d=>d.ruta==="res/values-night/styles.xml"));
assert.ok(bad.diagnosticos.some(d=>d.ruta==="res/values/bad.xml"));
const cross=crearCatalogoEstilos([fuente('<resources><style name="Root"><item name="android:paddingStart">7dp</item></style></resources>'),fuente('<resources><style name="Root.Child"/></resources>','res/values/other.xml')],{paquete});
assert.deepEqual(entries(cross.resolver("@style/Root.Child")),{"android:paddingStart":"7dp"});
assert.throws(()=>crearCatalogoEstilos([fuente(src),fuente(src)],{paquete}),/duplicada/);
assert.throws(()=>crearCatalogoEstilos(Array.from({length:257},()=>fuente(src)),{paquete}),/demasiados/);
console.log("Style bags: parent explícito e implícito, reset, namespace/pkg, precedencia, ciclo, duplicado, item complejo y theme sin inferir");
