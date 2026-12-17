// Run with the synthetic fixture's primary, original secondary, and changed secondary DEX.
import assert from 'node:assert/strict';
import {createHash} from 'node:crypto';
import {readFileSync} from 'node:fs';
import {dexDeMetodoEnBuild} from '../metodos-dex.mjs';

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
