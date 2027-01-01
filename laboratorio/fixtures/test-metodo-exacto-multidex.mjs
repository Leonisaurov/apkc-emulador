// Run with the synthetic fixture's primary, original secondary, and changed secondary DEX.
import assert from 'node:assert/strict';
import {createHash} from 'node:crypto';
import {readFileSync} from 'node:fs';
import {dexDeMetodoEnBuild,listarMetodosDex} from '../metodos-dex.mjs';

assert.equal(process.argv.length,5,'primary.dex original-secondary.dex changed-secondary.dex');
const [primero, segundo, cambio]=process.argv.slice(2).map(p=>readFileSync(p));
const paquete='com.hola.contador', firma='Lcom/hola/contador/Aux;/diez()I';
const entrada=(ruta,datos)=>({ruta,datos});
const original=[entrada('classes.dex',primero),entrada('classes2.dex',segundo)];
const build=[entrada('classes.dex',primero),entrada('classes2.dex',cambio)];
const huella=es=>['AndroidManifest.xml:'+'a'.repeat(64),...es.map(e=>e.ruta+':'+
  createHash('sha256').update(e.datos).digest('hex'))].sort().join('|');
const selecciona=(es=build,ref=original)=>dexDeMetodoEnBuild(es,paquete,firma,huella(ref),huella(es));
assert.deepEqual(selecciona(),Uint8Array.from(cambio));
assert.deepEqual(selecciona(original),Uint8Array.from(segundo)); // restore
assert.throws(()=>selecciona([entrada('classes.dex',Buffer.concat([primero,Buffer.from([0])])),build[1]]));
assert.throws(()=>selecciona([build[0],build[1],entrada('classes3.dex',segundo)]),/único/);
assert.throws(()=>selecciona([build[0],build[1],entrada('classes2.dex',segundo)]),/estructura/);
assert.throws(()=>selecciona([build[0],entrada('classes3.dex',cambio)]),/Cambió otro DEX/);
assert.throws(()=>dexDeMetodoEnBuild(build,paquete,firma,huella(original),
  huella(build).replace('a'.repeat(64),'b'.repeat(64))),/Cambió otro DEX o el manifiesto/);
assert.throws(()=>dexDeMetodoEnBuild(build,paquete,firma.replace('diez','ausente'),huella(original),huella(build)),/único/);
console.log('APKC_STUDIO_EXACT_METHOD_SELECTS_ONLY_ORIGINAL_MULTIDEX_SHARD_OK');

// Adversarial witness: the original historical selector accepted a missing method in
// a single shard and advertised constructors that the native runtime refuses.
const solo=[entrada('classes.dex',segundo)];
const selectSingle=(signature)=>dexDeMetodoEnBuild(solo,paquete,signature,huella(solo),huella(solo));
assert.deepEqual(selectSingle(firma),Uint8Array.from(segundo));
assert.throws(()=>selectSingle(firma.replace('diez','noExiste')),/único/);
assert.throws(()=>selectSingle('Lcom/hola/contador/Aux;/<init>()V'),/único/);
assert.ok(!listarMetodosDex(Uint8Array.from(segundo),paquete).some(s=>s.includes('/<')));
const oversized=entrada('classes3.dex',Buffer.alloc(2*1024*1024+1));
assert.throws(()=>selecciona([...build,oversized]),/verificar todos/);
const truncated=Buffer.from(segundo.subarray(0,111));
assert.throws(()=>listarMetodosDex(Uint8Array.from(truncated),paquete),/DEX no válido/);
console.log('APKC_EXACT_SELECTOR_NEGATIVE_SINGLE_SHARD_CONSTRUCTOR_OVERSIZE_TRUNCATION_OK');
