const {readFile}=require("node:fs/promises");
const {resolve}=require("node:path");
const assert=require("node:assert/strict");
(async()=>{
 const xml=await readFile(resolve(__dirname,process.argv[3]||"espaciado.xml"),"utf8");
 const referencia=JSON.parse(await readFile(process.argv[2],"utf8"));
 const {compararEspaciado}=await import("./prueba-espaciado.mjs");
 const r=compararEspaciado(xml,referencia);
 console.log(JSON.stringify(r));
 if(process.env.APKC_BASELINE==="1")assert.ok(r.diferencias.length>0);
 else assert.deepEqual(r.diferencias,[]);
})().catch(e=>{console.error(e);process.exitCode=1});
