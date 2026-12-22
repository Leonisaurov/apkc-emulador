// The production WASM guest with a real synthetic APK; no DOM model mock.
const fs=require("node:fs"),path=require("node:path"),assert=require("node:assert/strict");
const [wasm,apk,goroot,medida]=process.argv.slice(2);
const casos={"400x700":["PORT",2],"700x400":["LAND",3],"600x960":["SW",4],"960x600":["SW_LAND",5]};
if(!casos[medida])throw Error("Medida de fixture no admitida");
const [marca,indice]=casos[medida], [w,h]=medida.split("x").map(Number);
globalThis.fs=fs;globalThis.crypto=require("node:crypto").webcrypto;
require(path.join(goroot,"lib/wasm/wasm_exec.js"));
const go=new Go();
go.argv=["apkc","preview","--sesion","pantalla-variantes","--pantalla-dp",medida,"--variantes-pantalla",apk];
go.env={...process.env,APKC_SESION_ID:"pantalla-variantes"};
const ordenes=[[],["--pulsar","id/pulsar"],["--variantes-pantalla"],["--recrear"]], esperados=[0,1,null,0];
let siguiente=0,pendientes=[{id:1,argv:ordenes[0]}],lineas=[];
const timeout=setTimeout(()=>{console.error("TIMEOUT");process.exit(1)},45000);
globalThis.apkcSesion={siguiente:()=>pendientes.length?JSON.stringify(pendientes.shift()):"",linea:s=>{lineas.push(JSON.parse(s));}};
function comprueba(m,n){
 assert.equal(m.pantalla.ancho,w);assert.equal(m.pantalla.alto,h);assert.equal(m.configuracion.nivelApi,null);
 const ns={};function walk(a){ns[a.id]=a;for(const b of a.hijos||[])walk(b);}walk(m.raiz);
 assert.equal(ns["id/metrics"].textoDinamico,`${marca}/${marca}:${medida}:${Math.min(w,h)}:${w>h?2:1}:160:${medida}:${medida}:35:${n}`);
 assert.equal(ns["id/main_probe"].texto,marca);assert.equal(ns["id/inc_probe"].texto,"INCLUDE_"+marca);
 const color="#"+indice.toString(16).padStart(2,"0")+"2233",s=ns["id/style_probe"];
 assert.equal(s.color,color);assert.equal(s.fondo,color);assert.equal(s.rect.alto,indice*10);
}
globalThis.postMessage=m=>{
 if(m.tipo!=="apkc:fin-orden")return;
 try{
  assert.equal(m.id,siguiente+1);assert.equal(m.codigo,esperados[siguiente]===null?2:0);
  if(esperados[siguiente]!==null)comprueba(lineas.at(-1),esperados[siguiente]);
  siguiente++;
  if(siguiente===ordenes.length){clearTimeout(timeout);console.log("WASM live",medida,"resource/layout/style/include/callback/recreate PASS");setTimeout(()=>process.exit(0),0);}
  else setTimeout(()=>pendientes.push({id:siguiente+1,argv:ordenes[siguiente]}),0);
 }catch(e){console.error(e);process.exit(1);}
};
WebAssembly.instantiate(fs.readFileSync(wasm),go.importObject).then(({instance})=>go.run(instance)).catch(e=>{console.error(e);process.exit(1);});
