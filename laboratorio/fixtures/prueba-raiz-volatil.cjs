// Contrato acotado al adaptador del arnés; no prueba OPFS de Chromium.
const assert = require('node:assert/strict');
const fs = require('node:fs');
const vm = require('node:vm');
const path = require('node:path');
const crear = vm.runInThisContext(fs.readFileSync(path.join(__dirname,'raiz-volatil.js'),'utf8')+'\ncrearRaizVolatil');
async function main() {
  const r=crear(8), d=await r.getDirectoryHandle('d',{create:true}), f=await d.getFileHandle('f',{create:true});
  const h=await f.createSyncAccessHandle();
  assert.equal(h.write(Uint8Array.of(1,2,3),{at:2}),3);
  const b=new Uint8Array(5);assert.equal(h.read(b),5);assert.deepEqual([...b],[0,0,1,2,3]);
  assert.equal(h.getSize(),5); h.truncate(3); assert.equal(h.getSize(),3); h.flush();
  await assert.rejects(f.createSyncAccessHandle(),{name:'NoModificationAllowedError'});
  await assert.rejects(r.removeEntry('d',{recursive:true}),{name:'NoModificationAllowedError'});
  assert.throws(()=>h.write(Uint8Array.of(9),{at:8}),{name:'QuotaExceededError'});
  assert.equal(h.getSize(),3); h.close(); assert.throws(()=>h.getSize(),{name:'InvalidStateError'});
  assert.deepEqual([...new Uint8Array(await (await f.getFile()).arrayBuffer())],[0,0,1]);
  await assert.rejects(r.getFileHandle('d'),{name:'TypeMismatchError'});
  await assert.rejects(r.removeEntry('d'),{name:'InvalidModificationError'});
  await r.removeEntry('d',{recursive:true}); await assert.rejects(r.getDirectoryHandle('d'),{name:'NotFoundError'});
  const fresh=crear(8);await assert.rejects(fresh.getDirectoryHandle('d'),{name:'NotFoundError'});
  const nuevo=await r.getFileHandle('nuevo',{create:true}), nh=await nuevo.createSyncAccessHandle();
  assert.equal(nh.write(new Uint8Array(8)),8);nh.close();
  console.log('PASS: offset, huecos, lectura, truncado, exclusión, cuota, errores, borrado y raíz nueva');
}
main().catch(e=>{console.error(e);process.exitCode=1});
