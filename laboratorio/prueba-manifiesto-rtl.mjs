import assert from "node:assert/strict";
import {soporteRTLDeManifiesto,modeloDeLayout} from "./android-diseno/index.mjs";
import {rectsEscalados} from "./vendor/vista-previa.js";
const NS="http://schemas.android.com/apk/res/android";
const manifest=(sdk,app,ns=`xmlns:a="${NS}"`)=>`<manifest ${ns}>${sdk??""}<application ${app??""}/></manifest>`;
assert.equal(soporteRTLDeManifiesto(manifest('<uses-sdk a:targetSdkVersion="34"/>','a:supportsRtl="true"')),true);
assert.equal(soporteRTLDeManifiesto(manifest('<uses-sdk a:minSdkVersion="21"/>','a:supportsRtl="true"')),true);
assert.equal(soporteRTLDeManifiesto(manifest('<uses-sdk a:minSdkVersion="21" a:targetSdkVersion="16"/>','a:supportsRtl="true"')),false);
assert.equal(soporteRTLDeManifiesto(manifest(null,'a:supportsRtl="true"')),false);
assert.equal(soporteRTLDeManifiesto(manifest('<uses-sdk a:targetSdkVersion="34"/>','')),false);
assert.equal(soporteRTLDeManifiesto(manifest('<uses-sdk a:targetSdkVersion="34"/>','a:supportsRtl="false"')),false);
assert.equal(soporteRTLDeManifiesto(manifest('<uses-sdk a:targetSdkVersion="34"/>','a:supportsRtl="true"','xmlns:a="http://schemas.android.com/tools"')),false);
assert.equal(soporteRTLDeManifiesto(manifest('<uses-sdk a:targetSdkVersion="34"/>','xmlns:a="http://schemas.android.com/tools" a:supportsRtl="true"')),false);
assert.equal(soporteRTLDeManifiesto(manifest('<uses-sdk xmlns:b="'+NS+'" b:targetSdkVersion="34"/>','xmlns:b="'+NS+'" b:supportsRtl="true"')),true);
assert.equal(soporteRTLDeManifiesto(manifest('<uses-sdk a:targetSdkVersion="34"/>','a:supportsRtl="@bool/rtl"')),undefined);
assert.equal(soporteRTLDeManifiesto(manifest('<uses-sdk a:targetSdkVersion="Future"/>','a:supportsRtl="true"')),undefined);
assert.equal(soporteRTLDeManifiesto(manifest('<uses-sdk a:targetSdkVersion="0"/>','a:supportsRtl="true"')),undefined);
for(const xml of [null,undefined,"<manifest><application>","<manifest/><manifest/>","<manifest><application/><application/></manifest>",
  manifest('<uses-sdk a:targetSdkVersion="34"/><uses-sdk a:targetSdkVersion="35"/>','a:supportsRtl="true"'),
  manifest('<uses-sdk a:targetSdkVersion="34"/>','a:supportsRtl="true" a:supportsRtl="false"'),
  manifest('<uses-sdk a:targetSdkVersion="34"/>','xmlns:b="'+NS+'" a:supportsRtl="true" b:supportsRtl="false"'),
  manifest('<uses-sdk a:targetSdkVersion="34"/>','a:supportsRtl=true'),
  manifest('<uses-sdk a:targetSdkVersion="34"/>','android:supportsRtl="true"'),
  "<!DOCTYPE manifest><manifest><application/></manifest>", " ".repeat(65537)])
  assert.equal(soporteRTLDeManifiesto(xml),undefined,String(xml).slice(0,100));
const layout=`<TextView xmlns:android="${NS}" android:layout_width="match_parent" android:layout_height="match_parent" android:layoutDirection="rtl" android:textAlignment="viewStart" android:text="Label"/>`;
const con=manifest('<uses-sdk a:targetSdkVersion="34"/>','a:supportsRtl="true"');
const sin=manifest('<uses-sdk a:targetSdkVersion="34"/>','');
for(const [m,esperado,desconocido] of [[con,"right",false],[sin,undefined,false],[null,undefined,true]]){
  const r=modeloDeLayout(layout,{manifiesto:m,soporteRTL:true});
  assert.equal(r.ok,true);
  assert.equal(r.modelo.soporteRTL,esperado==="right");
  assert.equal(!!r.modelo.soporteRTLDesconocido,desconocido);
  assert.equal(rectsEscalados(r.modelo,360,640)[0].alineacionHorizontal,esperado);
}
assert.equal(rectsEscalados(modeloDeLayout(layout).modelo,360,640)[0].alineacionHorizontal,"right","preview sin host manifiesto conserva exploración declarativa");
console.log("Manifiesto RTL: target/min, default, namespace, conflicto/ambiguo, cota y renderer");
