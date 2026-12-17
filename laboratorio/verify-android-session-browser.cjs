// Opt-in: actual standalone host.js, real Worker/OPFS and a trusted authored APK.
// Usage: CHROME=/path/chromium node verify-android-session-browser.cjs SITE CALLBACK.apk
const assert = require("node:assert/strict");
const fs = require("node:fs");
const path = require("node:path");
const http = require("node:http");
const { chromium } = require("playwright");
const [siteArg, fixtureArg] = process.argv.slice(2);
assert(siteArg && fixtureArg, "Pass a built emulator Pages artifact and the authored callback fixture");
const site = fs.realpathSync(siteArg), android = path.join(site, "android");
const moduleSource = fs.readFileSync(path.join(__dirname, "android-session.mjs"));
const apk = fs.readFileSync(fixtureArg);
assert(apk.length < 8192);
const html = '<!doctype html><meta charset="utf-8"><title>Android session witness</title>' +
  '<main><canvas id="A" width="360" height="640"></canvas><canvas id="B" width="360" height="640"></canvas></main>';
const server = http.createServer((req, res) => {
  const pathname = new URL(req.url, "http://127.0.0.1").pathname;
  const headers = { "Cross-Origin-Opener-Policy": "same-origin", "Cross-Origin-Embedder-Policy": "require-corp",
    "X-Content-Type-Options": "nosniff", "Cache-Control": "no-store" };
  const send = (body, contentType) => res.writeHead(200, { ...headers, "Content-Type":contentType }).end(body);
  if (req.method !== "GET") return res.writeHead(405).end();
  if (pathname === "/") return send(html,"text/html; charset=utf-8");
  if (pathname === "/android-session.mjs") return send(moduleSource,"text/javascript");
  if (pathname === "/callback.apk") return send(apk,"application/vnd.android.package-archive");
  if (!pathname.startsWith("/android/")) return res.writeHead(404).end();
  try {
    const file = path.resolve(site, "." + decodeURIComponent(pathname));
    assert(file.startsWith(android + path.sep));
    const mime = { ".js":"text/javascript", ".mjs":"text/javascript", ".wasm":"application/wasm", ".json":"application/json" };
    send(fs.readFileSync(file),mime[path.extname(file)] || "application/octet-stream");
  } catch { res.writeHead(404).end(); }
});
(async () => {
  await new Promise(resolve => server.listen(0,"127.0.0.1",resolve));
  let browser, timeout;
  try {
    const origin = "http://127.0.0.1:" + server.address().port;
    browser = await chromium.launch({executablePath:process.env.CHROME || undefined,
      args:["--disable-dev-shm-usage","--disable-background-networking"]});
    const page = await browser.newPage({viewport:{width:900,height:760}});
    const errors = [], denied = [];
    await page.route("**/*", route => {
      const url=route.request().url();
      if(url.startsWith(origin+"/")) return route.continue();
      denied.push(url); return route.abort();
    });
    page.on("pageerror", error => errors.push(String(error)));
    await page.goto(origin);
    const operation = page.evaluate(async () => {
      const {crearHost} = await import("/android/host.js");
      const {modeloDeSalida,pintarModelo} = await import("/android/vendor/vista-previa.js");
      const {crearSesionAndroid} = await import("/android-session.mjs");
      if(!crossOriginIsolated) throw Error("Test origin not isolated");
      const bytes = new Uint8Array(await (await fetch("/callback.apk")).arrayBuffer());
      const digest = [...new Uint8Array(await crypto.subtle.digest("SHA-256",bytes))]
        .map(x=>x.toString(16).padStart(2,"0")).join("");
      const prefijo = "/laboratorio/prueba-sesion-" + crypto.randomUUID();
      const created = new Set(), terminations = [];
      const WorkerReal = Worker;
      window.Worker = new Proxy(WorkerReal,{
        construct(target,args,newTarget) {
          const worker=Reflect.construct(target,args,newTarget);
          created.add(worker);
          return worker;
        },
      });
      const terminar = Worker.prototype.terminate;
      Worker.prototype.terminate = function() { terminations.push(this); return terminar.call(this); };
      function check(cond,msg) { if(!cond) throw Error(msg); }
      function spawn(nombre) {
        const host = crearHost();
        let cubierta, liberaTarde, esperaTarde, confirmaTarde, sesionReal, ruta;
        const workerVisible = document.getElementById(nombre);
        const tubo = async argv => {
          const respuesta = await host.pedir({tipo:"ejecutar",argv});
          if(respuesta.codigo!==0) throw Error("Worker rechazó orden: " + respuesta.codigo);
          const modelo = modeloDeSalida(respuesta.consola);
          check(modelo?.paquete==="com.hola.navega","unexpected fixture package");
          return modelo;
        };
        const transporte = {
          async abrir({sesion,referencia,signal}) {
            check(referencia===digest,"unexpected fixture digest");
            check(!sesionReal,"adapter already has an exclusive live session");
            sesionReal=sesion;
            await host.abrir(); signal.throwIfAborted();
            ruta=prefijo+"-"+nombre+".apk";
            await host.pedir({tipo:"montar",ruta,datos:bytes}); signal.throwIfAborted();
            await tubo(["preview",ruta]); signal.throwIfAborted();
            return tubo(["preview","--sesion",sesion]);
          },
          async orden({sesion,accion,signal}) {
            check(sesion===sesionReal,"wrong scoped session on order");
            const args = accion==="abrir" ? ["--pulsar","id/abrir"] :
              accion==="back" ? ["--atras"] : null;
            check(args,"unexpected fixture action");
            signal.throwIfAborted();
            const modelo = await tubo(["preview","--sesion",sesion,...args]);
            if(esperaTarde) {
              const gate=esperaTarde;
              esperaTarde=null;
              cubierta=modelo;
              confirmaTarde();
              await gate; // intentional delayed delivery of an actual old worker result
            }
            return modelo;
          },
          async cerrar({sesion}) {
            check(sesion===sesionReal,"wrong scoped session on close");
            await host.pedir({tipo:"cerrar-sesion"});
            if(ruta) await host.pedir({tipo:"limpiar",ruta});
            sesionReal=null; ruta=null;
          }
        };
        const control=crearSesionAndroid({clave:nombre,transporte});
        let pintado=0;
        control.suscribir(s => {
          workerVisible.hidden=!s.visible;
          if(s.visible && s.modelo) {
            pintarModelo(workerVisible,s.modelo,{ancho:360,alto:640});
            pintado++;
          }
        });
        return {host,control,pintados:()=>pintado, cubierta:()=>cubierta,
          diferir() {
            esperaTarde=new Promise(resolve=>{liberaTarde=resolve;});
            return new Promise(resolve=>{confirmaTarde=resolve;});
          }, liberar:()=>liberaTarde?.(),
        };
      }
      const next = (instance, action) => instance.control.ordenar(instance.control.estado().sesion,action);
      const visibleText = (m,text) => JSON.stringify(m).includes(text);
      const state = instance => instance.control.estado();
      const capaA=spawn("A"),capaB=spawn("B");
      try {
        // Serial start avoids concurrent Wasm compilation on small executors.
        check((await capaA.control.abrir(digest)).actividad.endsWith("MainActivity"),"A startup");
        check((await capaB.control.abrir(digest)).actividad.endsWith("MainActivity"),"B startup");
        check(created.size===2,"expected two different real Workers");
        const primeraA=state(capaA).sesion, primeraB=state(capaB).sesion;
        check(primeraA!==primeraB,"session scope collision");
        check((await next(capaA,"abrir")).actividad.endsWith("SegundaActivity"),"A opens child");
        capaA.control.visible(false);
        const oculto=capaA.pintados();
        let rechazadoOculto;
        try { await next(capaA,"back"); } catch (e) { rechazadoOculto=e.name; }
        check(rechazadoOculto==="AbortError","hidden command must fail");
        check((await next(capaB,"abrir")).actividad.endsWith("SegundaActivity"),"B opens child");
        check(visibleText(await next(capaB,"back"),"Android recibió Atrás"),"B callback first");
        check(capaA.pintados()===oculto && state(capaA).sesion===primeraA &&
          state(capaA).modelo.actividad.endsWith("SegundaActivity"),"A hidden session changed");
        capaA.control.visible(true);
        check(visibleText(await next(capaA,"back"),"Android recibió Atrás"),"A callback first");
        const listo = capaA.diferir();
        const tarde = next(capaA,"back").then(()=> "incorrect",e=>e.name);
        await listo;
        check(capaA.cubierta()?.actividad.endsWith("MainActivity") &&
          visibleText(capaA.cubierta(),"Pulsos: 1"),"old reply was not a real Android return");
        await capaA.control.cerrar();
        check(await tarde==="AbortError","old result not cancelled");
        check(capaA.host.activo() && capaB.host.activo() && terminations.length===0,"close terminated a worker");
        const b=await next(capaB,"back");
        check(state(capaB).sesion===primeraB && b.actividad.endsWith("MainActivity") &&
          visibleText(b,"Pulsos: 1"),"B lost its state when A closed");
        const nueva=await capaA.control.abrir(digest);
        check(state(capaA).sesion!==primeraA && visibleText(nueva,"Pulsos: 0"),"A reopen not fresh");
        capaA.liberar();
        await new Promise(resolve=>setTimeout(resolve,0));
        check(state(capaA).modelo===nueva,"late result replaced new state");
        let clicViejo;
        try { await capaA.control.ordenar(primeraA,"back"); } catch(e) { clicViejo=e.name; }
        check(clicViejo==="AbortError","stale ID accepted");
        await capaA.control.destruir();
        check(capaA.host.activo() && capaB.host.activo() && terminations.length===0,"dispose terminated a worker");
        check((await next(capaB,"abrir")).actividad.endsWith("SegundaActivity"),"B no longer runs after A dispose");
        return {digest, scopes:[primeraA,primeraB], transitions:{nextA:"Pulsos: 0",retainedB:"Pulsos: 1"},
          workers:created.size, terminatedBeforeCleanup:terminations.length};
      } finally {
        capaA.liberar();
        await Promise.allSettled([capaA.control.destruir(),capaB.control.destruir()]);
        capaA.host.cerrar(); capaB.host.cerrar(); // harness alone owns Worker termination
        Worker.prototype.terminate=terminar;
        window.Worker=WorkerReal;
      }
    });
    const witness = await Promise.race([operation,new Promise((_,reject)=>{
      timeout=setTimeout(()=>reject(Error("Android controller witness timed out")),90000);
    })]);
    assert.deepEqual([errors,denied],[[],[]]);
    console.log("APKC_TWO_WORKER_ANDROID_CONTROLLER_LIFECYCLE_OK",JSON.stringify(witness));
  } finally { clearTimeout(timeout); await browser?.close(); server.close(); }
})().catch(error=>{console.error(error);process.exitCode=1;});
