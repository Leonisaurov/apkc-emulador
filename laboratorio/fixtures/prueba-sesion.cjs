// Ejecuta el WASM de producción en Node, con la misma cola del contrato preview --sesion.
// No sustituye el intérprete ni fabrica el JSON. Archivo APK real en FS de Node.
const fs = require('node:fs'), assert = require('node:assert/strict'), path = require('node:path');
const [wasm, apk, salida, goroot] = process.argv.slice(2);
if (!goroot) throw Error('uso: node prueba-sesion.cjs apkc.wasm contador.apk directorio GOROOT');
globalThis.fs = fs;
require(path.join(goroot, 'lib/wasm/wasm_exec.js'));
const go = new Go();
go.argv = ['apkc','preview','--sesion','lab-node',apk];
go.env = {...process.env, APKC_SESION_ID:'lab-node'};
const texto = 'Hola APKC: ñ / 42';
const ordenes = [[], ['--pulsar','0x7f010004'], ['--pulsar','0x7f010004'], ['--escribir','0x7f010002/'+texto], ['--pulsar','0x7f010001'], ['--escribir','0x7f010002/'], ['--pulsar','0x7f010001']];
let indice = 0, pendientes = [{id:1,argv:ordenes[0]}], lineas = [];
function nodo(m,id){return m.raiz.hijos.find(n=>n.id===id)}
function valor(m,id){const c=(m.ejecucion?.capturas||[]).filter(c=>c.id===id); if(c.length)return c.at(-1).texto;let n=nodo(m,id);return n?.textoDinamico??n?.texto??''}
const temporizador = setTimeout(()=>{console.error('TIMEOUT sesión');process.exit(1)},15000);
globalThis.apkcSesion = { id:'lab-node', siguiente:()=>pendientes.length?JSON.stringify(pendientes.shift()):'', linea:s=>lineas.push(JSON.parse(s)) };
globalThis.postMessage = m=>{
 if(m.tipo!=='apkc:fin-orden')return;
 try{
  assert.equal(m.codigo,0);assert.equal(m.id,indice+1);let modelo=lineas.at(-1);assert.equal(modelo.paquete,'com.apkc.lab');
  const esperado=['0','1','2','2','2','2','2'][indice]; assert.equal(valor(modelo,'id/contador'),esperado);
  if(indice===4)assert.equal(valor(modelo,'id/salida'),texto);
  if(indice===6)assert.equal(valor(modelo,'id/salida'),'');
  fs.writeFileSync(path.join(salida,`modelo-${indice}.json`),JSON.stringify(modelo,null,2));
  console.log(JSON.stringify({orden:m.id,codigo:m.codigo,contador:esperado,salida:valor(modelo,'id/salida')}));
  indice++; if(indice===ordenes.length){clearTimeout(temporizador);console.log('PASS: 7 órdenes, una instancia WASM');setTimeout(()=>process.exit(0),10);}else setTimeout(()=>pendientes.push({id:indice+1,argv:ordenes[indice]}),0);
 }catch(e){console.error(e);process.exit(1)}
};
WebAssembly.instantiate(fs.readFileSync(wasm),go.importObject).then(({instance})=>go.run(instance)).catch(e=>{console.error(e);process.exit(1)});
