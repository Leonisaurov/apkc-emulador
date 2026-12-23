import assert from 'node:assert/strict';
import {leerPropiedades,escribirPropiedad} from '../android-diseno/layout-editor.mjs';
import {crearCatalogoEstilos,modeloDeLayout} from '../android-diseno/vista-xml.mjs';
import {aparienciaDe} from '../vendor/vista-previa.js';
const source='<LinearLayout xmlns:a="http://schemas.android.com/apk/res/android" xmlns:tools="http://schemas.android.com/tools" a:layout_width="match_parent" a:layout_height="match_parent"><TextView a:textSize="18sp" a:textStyle="bold" a:visibility="visible" a:text="Hola" tools:textSize="99sp" /><ImageView a:layout_width="16dp" a:layout_height="16dp"/></LinearLayout>';
const names=(xml,r)=>leerPropiedades(xml,r).propiedades.map(p=>p.nombre);
const props=leerPropiedades(source,[0]);
for(const [key,v] of [['textSize','18sp'],['textStyle','bold'],['visibility','visible']]){
 assert.ok(names(source,[0]).includes('android:'+key),key);
 assert.equal(props.valores['android:'+key],v);
}
assert.ok(names(source,[1]).includes('android:visibility'));
for(const key of ['textSize','textStyle'])assert.ok(!names(source,[1]).includes('android:'+key));
for(const [key,invalid] of [['textSize','wrap_content'],['textSize','-2sp'],['textStyle','normal|bold'],['textStyle','bold|bold'],['visibility','hidden']]){
 assert.equal(escribirPropiedad(source,[0],'android:'+key,invalid).ok,false);
}
let xml=source;
for(const [key,value,old,normal] of [['textSize','@dimen/size','18sp','@dimen/size'],['textStyle','italic | bold','bold','italic|bold'],['visibility','gone','visible','gone']]){
 const r=escribirPropiedad(xml,[0],'android:'+key,value);
 assert.equal(r.ok,true);assert.equal(r.xml,xml.replace('a:'+key+'="'+old+'"','a:'+key+'="'+normal+'"'));
 xml=r.xml;
}
assert.equal(escribirPropiedad(xml,[0],'android:textSize','').xml,xml.replace(' a:textSize="@dimen/size"',''));
assert.equal(aparienciaDe({tipo:'TextView',estiloTexto:'italic|bold'}).cursiva,true);
assert.equal(aparienciaDe({tipo:'TextView',estiloTexto:'italic|bold'}).peso,700);
assert.equal(aparienciaDe({tipo:'ImageView'}).cursiva,false);
console.log('PASS inspector: Android namespace, typed validation, minimal XML, optional removal, font style');

const catalogoEstilos=crearCatalogoEstilos([{ruta:"res/values/styles.xml",xml:'<resources><style name="Titulo"><item name="android:textStyle">italic</item></style></resources>'}],{paquete:"org.apkc.inspector"});
const conEstilo=source.replace('a:textStyle="bold"','style="@style/Titulo" tools:textStyle="bold"');
const estilo=xml=>modeloDeLayout(xml,{catalogoEstilos}).modelo.raiz.hijos[0].estiloTexto;
assert.equal(estilo(conEstilo),"italic");
assert.equal(estilo(conEstilo.replace('style="@style/Titulo"','')),"");
assert.equal(estilo(conEstilo.replace('style="@style/Titulo"','style="@style/Titulo" a:textStyle="normal"')),"");
assert.equal(estilo(conEstilo.replace('style="@style/Titulo"','style="@style/Titulo" a:textStyle="italic|bold"')),"bold|italic");
