import assert from "node:assert/strict";
import {modeloDeLayout} from "./android-diseno/vista-xml.mjs";
const ns="http://schemas.android.com/apk/res/android";
const xml=`<LinearLayout xmlns:a="${ns}" xmlns:tools="http://schemas.android.com/tools" a:orientation="vertical" a:layoutDirection="rtl" a:layout_width="match_parent" a:layout_height="match_parent"><TextView a:layout_width="match_parent" a:layout_height="44dp" a:layout_marginStart="0dp" a:layout_marginEnd="@dimen/fin" a:layout_marginRight="12dp" a:layout_marginLeft="7dp"/><TextView a:layout_width="match_parent" a:layout_height="44dp" a:layoutDirection="ltr" a:layout_marginStart="9dp" a:layout_marginLeft="7dp" tools:layout_marginEnd="90dp"/></LinearLayout>`;
const test=(soporteRTL,source=xml)=>modeloDeLayout(source,{soporteRTL,dimenes:{fin:"8dp"}}).modelo.raiz.hijos.map(n=>[n.rect.x,n.rect.ancho]);
assert.deepEqual(test(true),[[8,352],[9,351]]);
assert.deepEqual(test(false),[[7,341],[7,353]]);
assert.deepEqual(test(true,xml.replace('a:layoutDirection="rtl"','a:layoutDirection="locale"')),[[7,341],[9,351]]);
console.log("Margen relativo: cero, @dimen, namespace, herencia, LTR y gate compatibilidad");
