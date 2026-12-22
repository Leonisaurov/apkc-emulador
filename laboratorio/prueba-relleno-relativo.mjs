import assert from "node:assert/strict";
import {modeloDeLayout,paddingDe} from "./android-diseno/vista-xml.mjs";
const ns="http://schemas.android.com/apk/res/android";
const xml=`<LinearLayout xmlns:a="${ns}" xmlns:tools="http://schemas.android.com/tools" a:orientation="vertical" a:layoutDirection="rtl" a:layout_width="match_parent" a:layout_height="match_parent"><TextView a:layout_width="240dp" a:layout_height="64dp" a:paddingStart="0dp" a:paddingEnd="@dimen/fin" a:paddingRight="12dp" a:paddingLeft="7dp"/><TextView a:layout_width="240dp" a:layout_height="64dp" a:layoutDirection="ltr" a:paddingStart="9dp" a:paddingLeft="7dp" tools:paddingEnd="90dp"/></LinearLayout>`;
const test=soporteRTL=>modeloDeLayout(xml,{soporteRTL,dimenes:{fin:"8dp"}}).modelo.raiz.hijos.map(paddingDe);
assert.deepEqual(test(true),[{izq:8,der:0,arriba:0,abajo:0},{izq:9,der:0,arriba:0,abajo:0}]);
assert.deepEqual(test(false),[{izq:7,der:12,arriba:0,abajo:0},{izq:7,der:0,arriba:0,abajo:0}]);
assert.deepEqual(modeloDeLayout(xml.replace('a:layoutDirection="rtl"','a:layoutDirection="locale"'),{soporteRTL:true,dimenes:{fin:"8dp"}}).modelo.raiz.hijos.map(paddingDe),[{izq:7,der:12,arriba:0,abajo:0},{izq:9,der:0,arriba:0,abajo:0}]);
console.log("Relleno relativo: cero, @dimen, namespace, herencia, LTR y gate compatibilidad");
