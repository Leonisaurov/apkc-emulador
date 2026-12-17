import assert from 'node:assert/strict';
import { File } from 'node:buffer';
import { webcrypto } from 'node:crypto';
import { catalogoIconosAndroid } from "../shared-emulator.mjs";
import { abrirInstalada, conInventario, iconosDeInventario, guardarInstalada, identidadInstalada, listarInstaladas } from '../instaladas.mjs';

const disco = new Map(), espera = Promise.resolve();
let ultimo = espera, cerrarConError = false;
const directorio = {
  async *entries() { for (const k of disco.keys()) yield [k, await this.getFileHandle(k)]; },
  async getFileHandle(nombre, {create=false}={}) {
    if (!disco.has(nombre)) {
      if (!create) throw new DOMException('No existe', 'NotFoundError');
      disco.set(nombre, new Blob());
    }
    return {
      kind:'file',
      getFile: async () => disco.get(nombre),
      createWritable: async () => {
        let provisional;
        return {
          write: async bytes => { provisional = bytes; },
          close: async () => {
            if (cerrarConError) throw new DOMException('Sin cuota', 'QuotaExceededError');
            disco.set(nombre, provisional);
          },
          abort: async () => {},
        };
      },
    };
  },
};
Object.defineProperty(globalThis, 'navigator', {value:{
  storage:{getDirectory:async()=>({getDirectoryHandle:async()=>directorio})},
  locks:{request:(_, fn)=>{ const p=ultimo.then(fn); ultimo=p.catch(()=>{}); return p; }},
}});
if (!globalThis.crypto) Object.defineProperty(globalThis, 'crypto', {value:webcrypto});
if (!globalThis.File) Object.defineProperty(globalThis, 'File', {value:File});
const sha = async b => Buffer.from(await crypto.subtle.digest('SHA-256', b)).toString('hex');
const bytes = (n) => new Uint8Array([80,75,3,4,n]);
const modelo = (p, nombre) => identidadInstalada({paquete:p, actividad:p+'.Main', nombre}, p+'.apk');
const alfa = modelo('ejemplo.alfa','Alfa'), beta = modelo('ejemplo.beta','Beta');
const huella1 = await sha(bytes(1)), huella2 = await sha(bytes(2)), huella3 = await sha(bytes(3));

assert.deepEqual(await listarInstaladas(), []);
await Promise.all([guardarInstalada(bytes(1),alfa,huella1),guardarInstalada(bytes(2),beta,huella2)]);
await guardarInstalada(bytes(1),alfa,huella1);
await guardarInstalada(bytes(3),alfa,huella3);
let fichas = await listarInstaladas();
assert.equal(fichas.length, 3, 'same package versions persist, exact copies do not duplicate');
assert.deepEqual([...new Uint8Array(await (await abrirInstalada(huella1)).arrayBuffer())], [...bytes(1)]);
assert.deepEqual([...new Uint8Array(await (await abrirInstalada(huella3)).arrayBuffer())], [...bytes(3)]);
assert.deepEqual(conInventario({arbol:['preservado'],apps:[{paquete:'stale'}]},fichas,alfa),
  {arbol:['preservado'],apps:[
    {paquete:alfa.paquete,actividad:alfa.actividad,etiqueta:alfa.etiqueta},
    {paquete:beta.paquete,actividad:beta.actividad,etiqueta:beta.etiqueta}]});
assert.deepEqual(conInventario({},[],null),{apps:[]});
await assert.rejects(abrirInstalada('../escape'), /no válido/);
assert.throws(()=>identidadInstalada({paquete:'../escape',actividad:'.Main'},'x'), /no declara/);

const seleccion = await iconosDeInventario(fichas,
  {...alfa, sha256:huella1, bytes:5, datos:bytes(1)});
assert.deepEqual(seleccion.map(x=>[x.paquete,x.sha256]),[[alfa.paquete,huella1],[beta.paquete,huella2]]);
const iconoRom = conInventario({},fichas,alfa,seleccion);
assert.equal(iconoRom.apps[0].iconoSha256,huella1);
assert.equal(iconoRom.apps[1].iconoSha256,huella2);
assert.equal(JSON.stringify(iconoRom).includes('"datos"'),false);
await assert.rejects(abrirInstalada(huella1,{paquete:beta.paquete,bytes:5}), /cambió/);
let lecturas = 0;
const lote = Array.from({length:40},(_,i)=>({paquete:'prueba.p'+i,etiqueta:'Prueba '+i,sha256:String(i).padStart(64,'0'),bytes:256*1024}));
const maximo = await iconosDeInventario(lote,null, async (_, f)=>{
  lecturas++;
  return new Blob([new Uint8Array(f.bytes)]);
});
assert.equal(maximo.length,32);
assert.equal(lecturas,32);
assert.equal(maximo[14].paquete,'prueba.p14');
assert.equal(catalogoIconosAndroid('b'.repeat(32),maximo).datos.size,32);
assert.throws(()=>catalogoIconosAndroid('b'.repeat(32),[...maximo,maximo[0]]), /inválido/);
assert.throws(()=>catalogoIconosAndroid('b'.repeat(32),[{...maximo[0], datos:new Uint8Array(4*1024*1024+1)}]), /inválidos/);
console.log('PAGES_ICON_OWNER_ACTIVE_VERSION_AND_AGGREGATE_BOUND_OK');

const blob=disco.get(huella2+'.apkpack');
disco.set(huella2+'.apkpack',new Blob([blob.slice(0,-1),new Uint8Array([99])]));
await assert.rejects(abrirInstalada(huella2), /SHA-256/);
disco.set(huella2+'.apkpack',new Blob([blob.slice(0,10)]));
assert.equal((await listarInstaladas()).length, 2, 'truncated bundle is never advertised');
cerrarConError = true;
await assert.rejects(guardarInstalada(bytes(4), alfa, await sha(bytes(4))), {name:'QuotaExceededError'});
fichas = await listarInstaladas();
assert.equal(fichas.length, 2, 'failed commit preserves prior bundles');
console.log('PAGES_APK_BUNDLE_ATOMIC_VERSIONS_QUOTA_AND_INVENTORY_OK');
