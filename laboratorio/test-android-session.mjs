import { test } from "node:test";
import assert from "node:assert/strict";
import { ANDROID_SESSION_CONTRACT_VERSION, crearSesionAndroid } from "./android-session.mjs";

function banco() {
  let ahora = 0, indice = 0;
  const cola = [], mensajes = [];
  const programar = (ms, value, error = false) => new Promise((resolve, reject) =>
    cola.push({ t: ahora + ms, orden: ++indice, ejecutar: () => error ? reject(value) : resolve(value) }));
  const avanzar = async ms => {
    ahora += ms;
    cola.sort((a,b) => a.t-b.t || a.orden-b.orden);
    while (cola[0]?.t <= ahora) {
      cola.shift().ejecutar();
      await Promise.resolve();
    }
    // Allow async transport continuations one event-loop turn, not wall-clock delay.
    await new Promise(resolve => setImmediate(resolve));
  };
  const transporte = {
    abrir(p) {
      mensajes.push(["abrir", p]);
      return programar(5, { ref:p.referencia, contador:0 });
    },
    orden(p) {
      mensajes.push(["orden", p]);
      return programar(p.datos.t, p.datos.resultado, !!p.datos.fallo);
    },
    cerrar(p) {
      mensajes.push(["cerrar", p]);
      return programar(2, null);
    }
  };
  return { avanzar, mensajes, transporte };
}
const nombres = mensajes => mensajes.map(([tipo,p]) => [tipo,p.sesion]);
const abortada = { name:"AbortError" };

test("v1: dos montajes conservan sus sesiones al ocultarse", async () => {
  assert.equal(ANDROID_SESSION_CONTRACT_VERSION,1);
  const { avanzar, mensajes, transporte } = banco();
  const a=crearSesionAndroid({ clave:"primera", transporte }), b=crearSesionAndroid({ clave:"segunda", transporte });
  const registro=[];
  const quitar=a.suscribir(s => registro.push(s));
  const ref=Object.freeze({ sha256:"opaque-host-owned-ref" });
  const aperturas=Promise.all([a.abrir(ref), b.abrir("otro")]);
  await avanzar(0);
  await avanzar(5);
  await aperturas;
  assert.equal(a.estado().modelo.ref,ref);
  a.visible(false);
  await assert.rejects(a.ordenar("primera-1","back",{t:0}),abortada);
  assert.deepEqual(nombres(mensajes),[["abrir","primera-1"],["abrir","segunda-1"]]);
  a.visible(true);
  assert.equal(a.estado().sesion,"primera-1");
  await assert.rejects(a.ordenar("segunda-1","back",{t:0}),abortada);
  const orden=a.ordenar("primera-1","back",{t:4,resultado:{contador:1}});
  await assert.rejects(a.ordenar("primera-1","back",{t:0}),/en curso/);
  a.visible(false); // the already issued result may settle without repainting a hidden view
  await avanzar(4);
  await orden;
  assert.equal(a.estado().modelo.contador,1);
  assert.equal(b.estado().modelo.contador,0);
  a.visible(true);
  const ultima=registro.at(-1);
  quitar();
  const apagar=a.cerrar();
  assert.equal(a.estado().fase,"cerrada");
  assert.equal(registro.at(-1),ultima);
  await avanzar(0);
  await avanzar(2);
  await apagar;
  assert.equal(b.estado().sesion,"segunda-1");
  assert.deepEqual(nombres(mensajes),
    [["abrir","primera-1"],["abrir","segunda-1"],["orden","primera-1"],["cerrar","primera-1"]]);
});

test("un callback tardío y un clic de la generación anterior no cambian un nuevo proceso", async () => {
  const { avanzar, mensajes, transporte }=banco();
  const a=crearSesionAndroid({clave:"app",transporte});
  const uno=a.abrir("antigua");
  await avanzar(0); await avanzar(5); await uno;
  const vieja=a.ordenar("app-1","back",{t:30,resultado:{contador:99}});
  const cancelada=assert.rejects(vieja,abortada);
  const nueva=a.abrir("nueva");
  await cancelada;
  await avanzar(0);
  assert(mensajes[1][1].signal.aborted);
  assert.deepEqual(nombres(mensajes),[["abrir","app-1"],["orden","app-1"],["cerrar","app-1"]]);
  await avanzar(2); await avanzar(5); await nueva;
  assert.equal(a.estado().sesion,"app-2");
  await assert.rejects(a.ordenar("app-1","back",{t:0}),abortada);
  await avanzar(40);
  assert.deepEqual(a.estado().modelo,{ref:"nueva",contador:0});
  assert.equal(mensajes.filter(([k])=>k==="orden").length,1);
});

test("abrir cancelado por destruir no añade un modelo ni toca otro worker", async () => {
  const { avanzar, mensajes, transporte }=banco();
  const a=crearSesionAndroid({clave:"borrador",transporte});
  const apertura=assert.rejects(a.abrir("apk"),abortada);
  await avanzar(0);
  const fin=a.destruir();
  assert.equal(a.destruir(),fin);
  await apertura;
  await avanzar(0); await avanzar(2); await fin; await avanzar(10);
  assert.equal(a.estado().fase,"destruida");
  assert.equal(a.estado().modelo,null);
  assert.deepEqual(nombres(mensajes),[["abrir","borrador-1"],["cerrar","borrador-1"]]);
  assert(mensajes[0][1].signal.aborted);
  await assert.rejects(a.abrir("no"),abortada);
  assert.throws(()=>a.suscribir(()=>{}),abortada);
});

test("falla el cierre: no inicia otra app sobre una máquina no liberada", async () => {
  const { avanzar, mensajes, transporte }=banco();
  transporte.cerrar=async () => { throw Error("no se liberó"); };
  const a=crearSesionAndroid({clave:"cierre",transporte});
  const proceso=a.abrir("primera");
  await avanzar(0); await avanzar(5); await proceso;
  await assert.rejects(a.abrir("segunda"),/no se liberó/);
  assert.equal(a.estado().fase,"error");
  assert.equal(a.estado().modelo,null);
  await assert.rejects(a.abrir("tercera"),/no se liberó/);
  assert.deepEqual(nombres(mensajes),[["abrir","cierre-1"]]);
});

test("fallo tardío, fallo síncrono y baja durante un aviso no bloquean otra app", async () => {
  const { avanzar, mensajes, transporte }=banco();
  const ordenOriginal=transporte.orden;
  transporte.orden=p=>{
    if(p.accion==="falla")throw Error("orden rechazada");
    return ordenOriginal(p);
  };
  const a=crearSesionAndroid({clave:"baja",transporte});
  const proceso=a.abrir("primera");
  await avanzar(0); await avanzar(5); await proceso;
  await assert.rejects(a.ordenar("baja-1","falla",{}),/orden rechazada/);
  assert.equal(a.estado().ocupada,false);
  let fin;
  const baja=a.suscribir(s=>{if(s.ocupada) fin=a.cerrar();});
  await assert.rejects(a.ordenar("baja-1","back",{t:1}),abortada);
  baja();
  await avanzar(0); await avanzar(2); await fin;
  const otro=a.abrir("segunda");
  await avanzar(0); await avanzar(5); await otro;
  const vieja=assert.rejects(a.ordenar("baja-2","back",{t:20,resultado:Error("fallo tardío"),fallo:true}),abortada);
  const ultima=a.abrir("tercera");
  await vieja;
  await avanzar(0); await avanzar(2); await avanzar(5); await ultima;
  await avanzar(40);
  assert.equal(a.estado().modelo.ref,"tercera");
  assert.deepEqual(nombres(mensajes),[["abrir","baja-1"],["cerrar","baja-1"],["abrir","baja-2"],
    ["orden","baja-2"],["cerrar","baja-2"],["abrir","baja-3"]]);
});

test("una reapertura síncrona al abortar conserva la barrera de cierre", async () => {
  const { avanzar, mensajes, transporte }=banco();
  const a=crearSesionAndroid({clave:"barrera",transporte});
  const una=a.abrir("primera");
  await avanzar(0); await avanzar(5); await una;
  let interna;
  mensajes[0][1].signal.addEventListener("abort", () => {
    interna=a.abrir("más reciente");
  }, {once:true});
  await assert.rejects(a.abrir("petición desplazada"),abortada);
  await avanzar(0);
  assert.deepEqual(nombres(mensajes),[["abrir","barrera-1"],["cerrar","barrera-1"]]);
  await avanzar(2); await avanzar(5);
  assert.equal((await interna).ref,"más reciente");
  assert.deepEqual(nombres(mensajes),[["abrir","barrera-1"],["cerrar","barrera-1"],["abrir","barrera-3"]]);
});
