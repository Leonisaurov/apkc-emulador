import assert from "node:assert/strict";
import {modeloDeLayout} from "./android-diseno/vista-xml.mjs";
import {rectsEscalados} from "./vendor/vista-previa.js";
const xml='<LinearLayout xmlns:android="http://schemas.android.com/apk/res/android" xmlns:d="http://schemas.android.com/apk/res/android" xmlns:tools="http://schemas.android.com/tools" android:layout_width="match_parent" android:layout_height="match_parent">'+
  ['android:textColorHint="#8f03"','android:textColorHint="@color/alias" android:textColor="#123456"','tools:textColorHint="#80000000"','d:textColorHint="#0f0" android:text="Normal"','android:textColorHint="@color/missing"'].map((attrs,i)=>'<EditText android:id="@+id/h'+i+'" android:layout_width="100dp" android:layout_height="40dp" android:hint="Pista" '+attrs+'/>').join('')+'</LinearLayout>';
const m=modeloDeLayout(xml,{colores:{alias:"@color/original",original:"#804000e0"}});
assert.equal(m.ok,true);
const campos=m.modelo.raiz.hijos;
assert.deepEqual(campos.map(n=>n.colorPista),["#88ff0033","#804000e0","","#0f0",""]);
assert.deepEqual(campos.map(n=>n.colorTexto),["","#123456","","",""]);
const rects=rectsEscalados(m.modelo,360,640).filter(r=>r.id?.startsWith("id/h"));
assert.deepEqual(rects.map(n=>n.colorPista),["#88ff0033","#804000e0","","#0f0",""]);
assert.deepEqual(rects.map(r=>[r.x,r.y,r.ancho,r.alto]),Array.from({length:5},(_,i)=>[0,i*40,100,40]));
console.log("Colores de pista declarados independientes, ARGB, referencias, namespace y rects intactos");
