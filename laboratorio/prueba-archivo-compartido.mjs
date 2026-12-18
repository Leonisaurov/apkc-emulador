import assert from "node:assert/strict";
import { crearPuenteArchivosInvitado, crearOfertaCompartida, materializarArchivoCompartido,
  retirarArchivoCompartido, ordenDeArchivoReservada, BLOQUE_ARCHIVO_COMPARTIDO as BLOQUE,
  MAX_ARCHIVO_COMPARTIDO } from "./archivo-compartido.mjs";

const cuerpo = Uint8Array.from({length:BLOQUE + 71}, (_,i)=> i % 251);
const hash = (await crypto.subtle.digest("SHA-256", cuerpo));
const ficha = { id:"1234567890abcdef1234567890abcdef", nombre:"datos de prueba.txt", tipo:"text/plain",
  bytes:cuerpo.length, sha256:Buffer.from(hash).toString("hex") };
const modelo = {codigo:0, consola:JSON.stringify({raiz:{},pantalla:{},ejecucion:{archivoCompartido:ficha}})+"\n"};
let viva = {id:"guest-42"}, atendidas = [], estaDiferida = null, corrupto = false;
const puente = crearPuenteArchivosInvitado({
  sesionActiva:()=>viva,
  ejecutarInterno:async (sesion, args) => {
    atendidas.push(args);
    assert.equal(sesion.id,"guest-42");
    if (estaDiferida) await estaDiferida;
    if (args[0]==="--retirar-archivo-compartido") return {codigo:0,consola:""};
    const offset=+args[2], datos=cuerpo.slice(offset,offset+BLOQUE);
    if (corrupto) datos[0]=255-datos[0];
    return {codigo:0,consola:JSON.stringify({archivoCompartidoBloque:{
      id:args[1],offset,datos:Buffer.from(datos).toString("base64"),
      fin:offset+datos.length===cuerpo.length,
    }})};
  },
});
const ofrecer = () => crearOfertaCompartida(ficha,{sesion:viva.id,
  selloArchivo:puente.registrar(modelo,viva).selloArchivo});
assert.ok(ordenDeArchivoReservada(["preview","-leer-archivo-compartido=x"]));
assert.ok(ordenDeArchivoReservada(["preview","--retirar-archivo-compartido",ficha.id]));
assert.ok(!ordenDeArchivoReservada(["preview","--escribir","id/input/leer-archivo-compartido"]));
const oferta = ofrecer();
assert.ok(oferta && !atendidas.length);
assert.equal(crearOfertaCompartida({...ficha,nombre:"../secret"},oferta),null);
assert.equal(crearOfertaCompartida({...ficha,bytes:MAX_ARCHIVO_COMPARTIDO+1},oferta),null);
const pedir=rpc=>puente.operar(rpc);
const rpc=(extra={})=>({tipo:"share-leer",sesion:oferta.sesion, selloArchivo:oferta.selloArchivo,
  idArchivo:ficha.id,offset:0,...extra});
for(const invalido of [{offset:BLOQUE},{offset:-1},{idArchivo:"otro"},{selloArchivo:crypto.randomUUID()},{sesion:"otra"}])
  assert.equal((await pedir(rpc(invalido))).tipo,"error");
assert.equal(atendidas.length,0);
const archivo=await materializarArchivoCompartido(oferta,{pedir});
assert.equal(archivo.name,ficha.nombre);
assert.equal(archivo.type,ficha.tipo);
assert.deepEqual(new Uint8Array(await archivo.arrayBuffer()),cuerpo);
assert.deepEqual(atendidas.map(a=>a[2]),["0",String(BLOQUE)]);
assert.equal((await pedir(rpc())).tipo,"error"); // copia de una sola lectura
await retirarArchivoCompartido(oferta,{pedir});
assert.equal(atendidas.at(-1)[0],"--retirar-archivo-compartido");
assert.equal(ofrecer(),null); // una instantánea tardía no puede rearmar la concesión

viva={id:"guest-42"}; // mismo id visible, instancia distinta
const nueva=ofrecer();
assert.ok(nueva);
assert.notEqual(nueva.selloArchivo,oferta.selloArchivo);
assert.equal((await pedir(rpc())).tipo,"error");
let soltar;
estaDiferida=new Promise(r=>{soltar=r});
const viejo=pedir(rpc({selloArchivo:nueva.selloArchivo}));
assert.equal((await pedir(rpc({selloArchivo:nueva.selloArchivo}))).tipo,"error");
viva={id:"guest-42"};
const reemplazo=ofrecer();
soltar();
assert.equal((await viejo).tipo,"error");
estaDiferida=null;

const control=new AbortController();
control.abort();
await assert.rejects(materializarArchivoCompartido(reemplazo,{pedir,signal:control.signal}),{name:"AbortError"});
corrupto=true;
await assert.rejects(materializarArchivoCompartido(reemplazo,{pedir}),/no coincide/);
assert.ok(archivo instanceof File);
console.log("APK_SHARE_TRANSPORT_CHUNKS_SHA_REVOCATION_ONLY_AFTER_REQUEST");

// Incluso el archivo vacío exige obtener el bloque final de la concesión.
const vacia={...ficha,id:"abcdef1234567890abcdef1234567890",bytes:0,
  sha256:"e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"};
let lecturas=0;
const e=crearPuenteArchivosInvitado({sesionActiva:()=>viva, ejecutarInterno:async()=>{
  lecturas++;
  return {codigo:0,consola:JSON.stringify({archivoCompartidoBloque:{
    id:vacia.id,offset:0,datos:"",fin:true,
  }})};
}});
const registro=e.registrar({codigo:0,consola:JSON.stringify({raiz:{},pantalla:{},
  ejecucion:{archivoCompartido:vacia}})},viva);
const vaciaOferta=crearOfertaCompartida(vacia,{sesion:viva.id,selloArchivo:registro.selloArchivo});
assert.equal(lecturas,0);
assert.equal((await materializarArchivoCompartido(vaciaOferta,{pedir:e.operar})).size,0);
assert.equal(lecturas,1);
assert.equal((await e.operar({...rpc(),idArchivo:vacia.id,selloArchivo:registro.selloArchivo})).tipo,"error");

// Cancelación invalida antes de salir de la cola; el bloque tardío no sale.
viva={id:"guest-42"};
const cancelable=ofrecer();
let terminarLectura;
estaDiferida=new Promise(r=>{terminarLectura=r});
const solicitud=rpc({selloArchivo:cancelable.selloArchivo});
const lecturaEnCurso=pedir(solicitud);
const retiro=puente.prepararRetiro({...solicitud,tipo:"share-retirar"});
terminarLectura();
assert.equal((await lecturaEnCurso).tipo,"error");
assert.equal((await retiro()).tipo,"share-retirado");
assert.equal(ofrecer(),null);

// Límite grande, ritmo y cancelación mientras el Worker está esperando a Go.
for (const bytes of [4*1024*1024, MAX_ARCHIVO_COMPARTIDO]) {
  const block = new Uint8Array(BLOQUE).fill(127);
  const { createHash } = await import("node:crypto");
  const oracle = createHash("sha256");
  for (let o=0;o<bytes;o+=BLOQUE) oracle.update(block);
  const sha256 = oracle.digest("hex");
  const fichaGrande = {...reemplazo,bytes,sha256};
  let pedidos = 0;
  let pico = 0;
  const t = performance.now();
  globalThis.gc?.();
  const inicio = process.memoryUsage().arrayBuffers;
  const resultado = await materializarArchivoCompartido(fichaGrande,{
    async pedir(m) {
      assert.equal(m.offset,pedidos++*BLOQUE);
      pico = Math.max(pico,process.memoryUsage().arrayBuffers-inicio);
      return {tipo:"share-bloque",idArchivo:m.idArchivo,selloArchivo:m.selloArchivo,offset:m.offset,
        fin:m.offset+BLOQUE===bytes,datos:block.slice().buffer};
    },
  });
  pico = Math.max(pico, process.memoryUsage().arrayBuffers-inicio);
  assert.equal(pedidos,bytes/BLOQUE);
  assert.equal(resultado.size,bytes);
  assert.equal((new Uint8Array(await resultado.slice(-1).arrayBuffer()))[0],127);
  console.log("APKC_SHARE_BOUNDED_ASSEMBLY",{bytes,bloques:pedidos,
    picoArrayBuffersBytes:pico,ms:Math.round(performance.now()-t)});
  let desbloquear;
  const lenta = new Promise(ok=>{desbloquear=ok});
  const ctl = new AbortController();
  const cancelada = materializarArchivoCompartido(fichaGrande,{pedir:()=>lenta,signal:ctl.signal});
  await Promise.resolve(); // El RPC existe, pero no responde hasta después del rechazo local.
  ctl.abort();
  await assert.rejects(cancelada,{name:"AbortError"});
  desbloquear({tipo:"error"});
}

// Oferta nueva sin huella: no se permite su lectura sin un compromiso válido
// en el primer bloque. Ni el host ni el Worker aceptan cambiarlo posteriormente.
for (const modo of ["correcta","ausente","cambiante"]) {
  viva={id:"guest-42"};
  const metadatos={...ficha,sha256:undefined};
  const diferido = crearPuenteArchivosInvitado({sesionActiva:()=>viva,ejecutarInterno:async (_,args)=>{
    const offset=Number(args[2]), datos=cuerpo.slice(offset,offset+BLOQUE);
    const result = {id:ficha.id,offset,datos:Buffer.from(datos).toString("base64"),
      fin:offset+datos.length===cuerpo.length};
    if (offset===0 && modo!=="ausente") result.sha256=ficha.sha256;
    if (offset!==0 && modo==="cambiante") result.sha256="0".repeat(64);
    return {codigo:0,consola:JSON.stringify({archivoCompartidoBloque:result})};
  }});
  const r=diferido.registrar({codigo:0,consola:JSON.stringify({raiz:{},pantalla:{},
    ejecucion:{archivoCompartido:metadatos}})},viva);
  assert.equal(r.ofertaArchivo.sha256,"");
  const promesa=materializarArchivoCompartido(r.ofertaArchivo,{pedir:diferido.operar});
  if (modo==="correcta") assert.equal((await promesa).size,cuerpo.length);
  else await assert.rejects(promesa,/cambió o llegó incompleto/);
}
