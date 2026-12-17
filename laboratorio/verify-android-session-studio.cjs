// Opt-in: actual packaged Studio, original compiler/preview Worker, authored APK.
// Usage: CHROME=/path/chromium node verify-android-session-studio.cjs STUDIO_SITE SDK34.zip CALLBACK.apk
const assert = require("node:assert/strict"), fs = require("node:fs");
const path = require("node:path"), http = require("node:http");
const { chromium } = require("playwright");
const [siteArg,sdk,apk] = process.argv.slice(2);
assert(siteArg&&sdk&&apk,"Pass a packaged Studio, your existing API34 SDK ZIP and the authored callback test APK");
const site=fs.realpathSync(siteArg);
const synth=fs.readFileSync(apk);
assert(synth.length<8192);
const concurrent=process.env.APKC_STUDIO_CONCURRENT_WITNESS==="1";
const guarded=process.env.APKC_STUDIO_GUARDED_WITNESS==="1";
const transporte=process.env.APKC_STUDIO_TRANSPORT_WITNESS==="1";
const superficie=process.env.APKC_STUDIO_SURFACE_WITNESS==="1";
const initialModules=new Map(["android-superficie.mjs","android-session.mjs","shared-emulator.mjs"].map(n=>
  [n,()=>fs.readFileSync(path.join(__dirname,n))]));
const controller=fs.readFileSync(path.join(__dirname,"android-session.mjs"));
const prefix="/apkc-studio/";
const mime={".js":"text/javascript",".mjs":"text/javascript",".wasm":"application/wasm",".json":"application/json",
  ".html":"text/html",".css":"text/css",".png":"image/png",".svg":"image/svg+xml",".webmanifest":"application/manifest+json"};
const server=http.createServer((req,res)=>{
  const pathname=new URL(req.url,"http://127.0.0.1").pathname;
  if(req.method!=="GET"||!pathname.startsWith(prefix)) return res.writeHead(404).end();
  const send=(data,contentType)=>res.writeHead(200,{"Content-Type":contentType}).end(data);
  if(initialModules.has(pathname.slice(prefix.length))) return send(initialModules.get(pathname.slice(prefix.length))(),"text/javascript");
  if(pathname===prefix+"__session-test-controller.mjs") return send(controller,"text/javascript");
  if(pathname===prefix+"__session-test-callback.apk") return send(synth,"application/vnd.android.package-archive");
  try{
    const local=path.resolve(site,decodeURIComponent(pathname.slice(prefix.length))||"index.html");
    assert(local.startsWith(site+path.sep));
    send(fs.readFileSync(local),mime[path.extname(local)]||"application/octet-stream");
  }catch{res.writeHead(404).end();}
});
(async ()=>{
  await new Promise(resolve=>server.listen(0,"127.0.0.1",resolve));
  let browser, timeout;
  try{
    const origin="http://127.0.0.1:"+server.address().port;
    browser=await chromium.launch({executablePath:process.env.CHROME||undefined,
      args:["--disable-background-networking","--disable-dev-shm-usage"]});
    const context=await browser.newContext({viewport:{width:1440,height:1000}});
    await context.addInitScript(() => {
      const Original=Worker, terminate=Worker.prototype.terminate, compilerWorkers=new Set(), ended=[];
      window.__studioWorkerAudit={ compilerWorkers, ended };
      window.Worker=new Proxy(Original,{construct(target,args,newTarget){
        const worker=Reflect.construct(target,args,newTarget);
        if(new URL(String(args[0]),document.baseURI).pathname.endsWith("/hospedador.js")) compilerWorkers.add(worker);
        return worker;
      }});
      Worker.prototype.terminate=function() {
        if(compilerWorkers.has(this)) ended.push(this);
        return terminate.call(this);
      };
    });
    const p=await context.newPage(), denied=[],errors=[];
    p.on("pageerror",e=>errors.push(String(e)));
    await p.route("**/*",r=>{
      if(r.request().url().startsWith(origin+"/")) return r.continue();
      denied.push(r.request().url()); return r.abort();
    });
    await p.goto(origin+prefix);
    await p.waitForFunction(()=>Boolean(window.LAUNCHER)&&crossOriginIsolated,null,{timeout:60000});
    await p.locator("#api-version").selectOption("34");
    await p.locator("#plantilla").selectOption("contador");
    await p.locator("#crear-proyecto").click();
    await p.waitForFunction(()=>/proyecto creado/i.test(document.querySelector("#estado-crear").textContent));
    await p.locator("#alternar-panel").click();
    await p.locator("#detalle-sdk summary").click();
    await p.locator("#android-jar").setInputFiles(sdk);
    await p.locator("#usar-android-jar").click();
    await p.waitForFunction(()=>/34 verificada por huella/i.test(document.querySelector("#estado-jar").textContent),null,{timeout:45000});
    await p.locator("#compilar-debug").click();
    await p.waitForFunction(()=>/v2.*ok/i.test(document.querySelector("#estado-verificacion").textContent),null,{timeout:60000});
    const roundTrip=p.evaluate(async ({concurrent,guarded,transporte,superficie})=>{
      const {hospedador,PREVIA_PANEL}=await import("./pestana.js");
      const {modeloDeSalida}=await import("./vista-previa.js");
      const {crearSesionAndroid}=await import("./__session-test-controller.mjs");
      const {RUTA_ULTIMA_APK,RUTA_ULTIMA_META}=await import("./ultima-apk.js");
      const verify=(cond,message)=>{if(!cond) throw Error(message);};
      const {compilerWorkers,ended}=window.__studioWorkerAudit;
      verify(compilerWorkers.size===1 && ended.length===0,"expected one live original Studio Worker");
      // This isolated fixture compile leaves the preview idle. Do not claim
      // concurrent ownership if the packaged build changes that behavior.
      const inicial=await hospedador.cerrarSesion();
      verify(inicial.cerrada===false,"Studio preview was not idle before the controller witness");
      const sha=async bytes=>[...new Uint8Array(await crypto.subtle.digest("SHA-256",bytes))]
        .map(x=>x.toString(16).padStart(2,"0")).join("");
      const protegidas=["/sdk/android.jar","/proyecto/AndroidManifest.xml","/proyecto/res/layout/main.xml",
        "/proyecto/src/com/mi/app/MainActivity.java","/proyecto/build/app.apk",RUTA_ULTIMA_APK,RUTA_ULTIMA_META];
      async function bytesDe(ruta){
        const data=await hospedador.bytes(ruta);
        verify(data?.length>0,"missing real OPFS file "+ruta);
        return data;
      }
      async function inventario(){
        const datos={};
        for(const ruta of protegidas) datos[ruta]=await sha(await bytesDe(ruta));
        return datos;
      }
      // MainActivity's project location is taken from the compiler worker's tree.
      const arbol=await hospedador.arbol();
      const java=arbol.nodos.find(n=>String(n.ruta).startsWith("/proyecto/")&&n.ruta.endsWith("/MainActivity.java"));
      verify(java,"missing project source");
      protegidas[3]=java.ruta;
      const antes=await inventario();
      verify(antes["/sdk/android.jar"]==="6cea1df3efb77103ac3e2beb9bf4718964b0e0869ab16d39d29d5cbae1c147ad","wrong SDK34 binary");
      const prueba = "/studio-session-witness-" + crypto.randomUUID() + ".apk";
      const datos = new Uint8Array(await (await fetch("./__session-test-callback.apk")).arrayBuffer());
      const ref=Object.freeze({ruta:prueba,sha256:await sha(datos)});
      const montado=await hospedador.escribir(prueba,datos);
      verify(montado?.tipo!=="error","could not mount authored APK");
      let propietaria=null, relecturas=0, cierres=0, overlap=null, unscopedCloseDisplaced=null, leaseWitness=null;
      async function orden(argv,pkgExpected="com.hola.navega") {
        const r=await hospedador.ejecutar(argv);
        verify(r.codigo===0,"Studio rejected command "+r.codigo);
        const m=modeloDeSalida(r.consola);
        verify(m?.paquete===pkgExpected,"unexpected application model");
        return m;
      }
      const control=crearSesionAndroid({clave:"studio-test",transporte:{
        async abrir({sesion,referencia,signal}){
          verify(!propietaria&&referencia===ref,"wrong Android ownership or reopen reference");
          propietaria=sesion;
          verify(await sha(await bytesDe(referencia.ruta))===ref.sha256,"owned APK hash changed");
          ++relecturas;
          signal.throwIfAborted();
          await orden(["preview",referencia.ruta]);
          signal.throwIfAborted();
          return orden(["preview","--sesion",sesion]);
        },
        orden({sesion,accion,signal}){
          verify(propietaria===sesion,"wrong Studio worker session ID");
          signal.throwIfAborted();
          verify(accion==="abrir"||accion==="back","unsupported synthetic action");
          return orden(["preview","--sesion",sesion,...(accion==="abrir"?["--pulsar","id/abrir"]:["--atras"])]);
        },
        async cerrar({sesion}){
          verify(propietaria===sesion,"attempt to close a session not owned by test controller");
          const r=await hospedador.cerrarSesion();
          verify(r.tipo==="sesion-cerrada"&&r.cerrada===true,"shared Studio Worker did not acknowledge a live session close");
          propietaria=null;
          ++cierres;
        }
      }});
      const stateSession=()=>control.estado().sesion;
      const operar=accion=>control.ordenar(stateSession(),accion);
      const texto=(modelo,frase)=>JSON.stringify(modelo).includes(frase);
      try{
        verify((await control.abrir(ref)).actividad.endsWith("MainActivity"),"open");
        const primera=control.estado().sesion;
        verify((await operar("abrir")).actividad.endsWith("SegundaActivity"),"child");
        control.visible(false);
        verify(control.estado().sesion===primera,"hidden scope changed");
        control.visible(true);
        if(concurrent) {
          // Both requests are submitted while the child Activity is alive.
          // One Worker queues them; this is not a multi-threaded interpreter.
          const scratch="/studio-compile-concurrent-"+crypto.randomUUID();
          try {
            const preparado=await hospedador.ejecutar(["create",scratch]);
            verify(preparado.codigo===0,"scratch project creation failed");
            const key=scratch+"/debug.jks";
            verify((await hospedador.ejecutar(["debug-keystore","--out",key])).codigo===0,"scratch signing key failed");
            verify((await hospedador.cwd(scratch)).tipo==="cwd","scratch cwd failed");
            const build=hospedador.ejecutar(["build","--linker","go","--compiler","go","--android-jar","/sdk/android.jar",
              "--sdk-version","34","--codename","14","--keystore",key,"--storepass","android",
              "--keyalias","androiddebugkey","--v4=false"]);
            const back=operar("back");
            const [compiled,callback]=await Promise.all([build,back]);
            verify(compiled.codigo===0,"scratch compiler build failed: "+String(compiled.error||compiled.consola||"").slice(-750));
            const salida=await bytesDe(scratch+"/build/app.apk");
            verify(salida.length>3000&&salida[0]===80&&salida[1]===75,"scratch compiler output not an APK");
            verify(stateSession()===primera&&texto(callback,"Android recibió Atrás"),"compile queue changed Android activity");
            overlap={apk:await sha(salida),sesion:stateSession(),callback:true};
          }finally{
            await hospedador.cwd("/proyecto");
            await hospedador.limpiar(scratch);
          }
        }else{
          verify(texto(await operar("back"),"Android recibió Atrás"),"callback first");
        }
        const retorno=await operar("back");
        verify(retorno.actividad.endsWith("MainActivity")&&texto(retorno,"Pulsos: 1"),"callback return");
        await control.cerrar();
        verify(compilerWorkers.size===1&&ended.length===0,"Android close reset compiler Worker");
        verify((await hospedador.cerrarSesion()).cerrada===false,"Android session still alive after close");
        const despues=await inventario();
        verify(JSON.stringify(despues)===JSON.stringify(antes),"SDK, project, build or last APK changed");
        // A compiler command runs on the same Worker after closing Android. Use
        // an owned project path outside the working project, and remove it.
        const proyectoPrueba="/studio-compiler-witness-"+crypto.randomUUID();
        try{
          const test=await hospedador.ejecutar(["create",proyectoPrueba]);
          verify(test.codigo===0,"compiler not usable after closing Android");
          verify((await bytesDe(proyectoPrueba+"/AndroidManifest.xml")).length>32,"compiler produced no manifest");
        }finally{await hospedador.limpiar(proyectoPrueba);}
        const nueva=await control.abrir(ref);
        verify(control.estado().sesion!==primera&&texto(nueva,"Pulsos: 0"),"existing reference did not reopen cleanly");
        await control.destruir();
        verify(compilerWorkers.size===1&&ended.length===0&&cierres===2&&relecturas===2,"compiler lost, stale fixture or leaked close");
        verify(JSON.stringify(await inventario())===JSON.stringify(antes),"workspace bytes changed upon controller disposal");
        if(concurrent){
          // Negative ownership witness, only on the authored fixture. An
          // out-of-date close has no expected ID at the Studio worker boundary.
          try {
            await orden(["preview",ref.ruta]);
            await orden(["preview","--sesion","fixture-owner-old"]);
            await orden(["preview",ref.ruta]); // legitimate replacement by another host view
            await orden(["preview","--sesion","fixture-owner-new"]);
            verify((await orden(["preview","--sesion","fixture-owner-new","--pulsar","id/abrir"]))
              .actividad.endsWith("SegundaActivity"),"replacement had no child activity");
            verify((await hospedador.cerrarSesion()).cerrada===true,"unexpected absence of unscoped close");
            const perdida=await orden(["preview","--sesion","fixture-owner-new"]);
            verify(perdida.actividad.endsWith("MainActivity")&&texto(perdida,"Pulsos: 0"),
              "ownership gap changed: unscoped close did not replace expected state");
            unscopedCloseDisplaced=true;
          } finally { await hospedador.cerrarSesion(); }
          verify(compilerWorkers.size===1&&ended.length===0,"ownership witness reset the compiler Worker");
          verify(JSON.stringify(await inventario())===JSON.stringify(antes),"scratch witnesses changed owned Studio files");
        }
        if(guarded){
          const worker=[...compilerWorkers][0];
          let numero=0;
          function rpc(tipo, datos={}) {
            return new Promise((resolve,reject)=>{
              const id="studio-lease-witness-"+ ++numero;
              let timer;
              const recibir=evento=>{
                if(evento.data?.id!==id) return;
                clearTimeout(timer);
                worker.removeEventListener("message",recibir);
                resolve(evento.data);
              };
              timer=setTimeout(()=>{
                worker.removeEventListener("message",recibir);
                reject(Error("No response to "+tipo));
              },15000);
              worker.addEventListener("message",recibir);
              worker.postMessage({id,tipo,...datos});
            });
          }
          const capacidad=await rpc("android-sesion-capacidad");
          verify(capacidad.ok&&capacidad.version===1&&capacidad.epoca,"guarded RPC unavailable");
          const abrir=(epoca,sesion)=>rpc("android-sesion-abrir",{epoca,sesion,apk:ref.ruta});
          const paso=(lease,accion,vista)=>rpc("android-sesion-orden",{lease,accion,vista});
          const cerrar=lease=>rpc("android-sesion-cerrar",{lease});
          const esperado=(r,motivo)=>verify(r.ok===false&&r.motivo===motivo,"expected "+motivo+": "+JSON.stringify(r));
          const live=(r,nombre)=>{
            const m=modeloDeSalida(r.consola);
            verify(r.ok===true&&r.codigo===0&&m?.actividad?.endsWith(nombre),"wrong guarded model: "+JSON.stringify(r).slice(0,150));
            return m;
          };
          let a,b;
          try {
            esperado(await abrir("worker-foreign","lease-synthetic"),"epoca-obsoleta");
            a=await abrir(capacidad.epoca,"lease-synthetic");
            live(a,"MainActivity");
            verify(a.lease,"missing lease");
            live(await paso(a.lease,"pulsar","id/abrir"),"SegundaActivity");
            esperado(await abrir(capacidad.epoca,"intruder-synthetic"),"sesion-ocupada");
            live(await paso(a.lease,"modelo"),"SegundaActivity");

            // Send before awaiting any result: the stale command is already
            // queued when the same textual ID is granted a new incarnation.
            const enCola=[
              cerrar(a.lease),
              abrir(capacidad.epoca,"lease-synthetic"),
              paso(a.lease,"pulsar","id/abrir"),
            ];
            const [cerrada,reabierta,antigua]=await Promise.all(enCola);
            b=reabierta;
            verify(cerrada.ok&&cerrada.cerrada,"old guarded session not closed");
            verify(b.lease?.sesion===a.lease.sesion&&b.lease.instancia!==a.lease.instancia,"same-ID reopen reused the lease");
            live(b,"MainActivity");
            esperado(antigua,"sesion-obsoleta");
            live(await paso(b.lease,"modelo"),"MainActivity");
            live(await paso(b.lease,"pulsar","id/abrir"),"SegundaActivity");
            esperado(await cerrar(a.lease),"sesion-obsoleta");
            esperado(await cerrar({...b.lease,epoca:"worker-foreign"}),"sesion-obsoleta");
            esperado(await paso(b.lease,"--guardar-rom"),"orden-invalida");
            const legacyDuringLease=[
              ["cerrar-sesion",{}],
              ["forzar-nueva-instancia",{}],
              ["ejecutar",{argv:["preview",ref.ruta]}],
              ["ejecutar",{argv:["preview","--sesion",b.lease.sesion]}],
            ];
            for(const [type,payload] of legacyDuringLease)
              esperado(await rpc(type,payload),"sesion-guardada");
            const primero=live(await paso(b.lease,"atras"),"SegundaActivity");
            verify(texto(primero,"Android recibió Atrás"),"stale close affected replacement callback");
            const segundo=live(await paso(b.lease,"atras"),"MainActivity");
            verify(texto(segundo,"Pulsos: 1"),"stale close reset replacement model");
            const fin=await cerrar(b.lease);
            verify(fin.ok&&fin.cerrada,"current lease cannot close");
            esperado(await cerrar(b.lease),"sesion-obsoleta");
            leaseWitness={old:a.lease.instancia,reopened:b.lease.instancia,
              queuedOldDispatchRejected:true,staleCloseRejected:true,busyOpenRejected:true,
              legacyCommandsRejected:legacyDuringLease.length};
          }finally{
            // Cleanup uses the lease if it is still live; no forced takeover.
            if(b?.lease) await cerrar(b.lease);
            if(a?.lease) await cerrar(a.lease);
          }
          verify(compilerWorkers.size===1&&ended.length===0,"guarded operation reset the compiler Worker");
          verify(JSON.stringify(await inventario())===JSON.stringify(antes),"guarded operations changed Studio files");
        }
        let studioTransportWitness=null;
        if(transporte) {
          verify(typeof hospedador.transporteAndroidGuardado==="function","Studio facade lacks shared transport");
          const compartido=crearSesionAndroid({clave:"studio-facade-test",
            transporte:hospedador.transporteAndroidGuardado()});
          const scratch="/studio-compile-guarded-"+crypto.randomUUID();
          let id;
          try {
            verify((await compartido.abrir(ref)).actividad.endsWith("MainActivity"),"open through Studio facade");
            id=compartido.estado().sesion;
            const hijo=await compartido.ordenar(id,"pulsar",{vista:"id/abrir"});
            verify(hijo.actividad.endsWith("SegundaActivity"),"typed click not delivered");
            const legado=await hospedador.cerrarSesion();
            verify(legado.ok===false&&legado.motivo==="sesion-guardada","legacy close evicted facade");
            compartido.visible(false);
            verify(compartido.estado().sesion===id,"visibility reset facade session");
            compartido.visible(true);
            verify((await hospedador.ejecutar(["create",scratch])).codigo===0,"scratch project failed");
            const key=scratch+"/debug.jks";
            verify((await hospedador.ejecutar(["debug-keystore","--out",key])).codigo===0,"scratch key failed");
            verify((await hospedador.cwd(scratch)).tipo==="cwd","scratch cwd failed");
            const [build,callback]=await Promise.all([
              hospedador.ejecutar(["build","--linker","go","--compiler","go","--android-jar","/sdk/android.jar",
                "--sdk-version","34","--codename","14","--keystore",key,"--storepass","android",
                "--keyalias","androiddebugkey","--v4=false"]),
              compartido.ordenar(id,"atras"),
            ]);
            verify(build.codigo===0,"compiler rejected work while guarded Android live");
            const apk=await bytesDe(scratch+"/build/app.apk");
            verify(apk[0]===80&&apk[1]===75&&apk.length>3000,"scratch output not an APK");
            verify(texto(callback,"Android recibió Atrás"),"actual Android back callback missing");
            const raiz=await compartido.ordenar(id,"atras");
            verify(raiz.actividad.endsWith("MainActivity")&&texto(raiz,"Pulsos: 1"),"typed session lost counter");
            await compartido.cerrar();
            verify((await hospedador.cerrarSesion()).cerrada===false,"shared shutdown left Android worker session");
            const nueva=await compartido.abrir(ref);
            verify(compartido.estado().sesion!==id&&texto(nueva,"Pulsos: 0"),"facade reused old session");
            studioTransportWitness={retainedCounter:1, compilerApk:await sha(apk), legacyCloseRejected:true, reopened:true};
          } finally {
            await compartido.destruir();
            await hospedador.cwd("/proyecto");
            await hospedador.limpiar(scratch);
          }
          verify(compilerWorkers.size===1&&ended.length===0,"Studio facade replaced compiler worker");
          verify(JSON.stringify(await inventario())===JSON.stringify(antes),"Studio facade mutated protected files");
        }
        let surfaceWitness=null;
        if(superficie) {
          const {montarSuperficieAndroid}=await import("./android-superficie.mjs");
          const {pintarModelo,modeloConMinimos}=await import("./vista-previa.js");
          const {oyenteEnPunto}=await import("./previa-panel.js");
          const host=document.createElement("div");
          host.id="qa-shared-surface";
          Object.assign(host.style,{position:"fixed",inset:"24px auto auto 24px",zIndex:"9999",background:"#111",width:"320px"});
          document.body.append(host);
          let dibujado;
          const hit=(d,x,y)=>{
            if(!d?.valida||d.modelo?.dialogoVista||d.modelo?.ejecucion?.menu?.abierto)return null;
            const top=d.decor?.arriba||0, bottom=d.decor?.abajo||0;
            if(y<top||y>=d.alto-bottom)return null;
            return oyenteEnPunto(d.modelo,d.ancho,d.alto,x,y-top)?.idRef??null;
          };
          const montado=montarSuperficieAndroid(host,{clave:"studio-surface-witness",
            transporte:hospedador.transporteAndroidGuardado(),obtenerReferencia:()=>ref,
            pintar:(canvas,modelo,tam)=>(dibujado=pintarModelo(canvas,modeloConMinimos(modelo),tam)),
            vistaEnPunto:hit});
          const cuadro=host.querySelector("canvas");
          Object.assign(cuadro.style,{width:"300px",height:"430px"});
          window.__androidSurfaceTest={
            estado:montado.estado, visible:montado.visible,
            punto(){
              if(!dibujado?.valida)return null;
              const rect=cuadro.getBoundingClientRect();
              for(let y=1;y<dibujado.alto;y+=3)for(let x=1;x<dibujado.ancho;x+=3)
                if(["id/abrir","0x7f010000"].includes(hit(dibujado,x,y)))
                  return {x:rect.left+x*rect.width/dibujado.ancho,y:rect.top+y*rect.height/dibujado.alto};
              return null;
            },
            terminado:null,
          };
          try {
            await new Promise((resolve,reject)=>{
              window.__androidSurfaceTest.terminado=resolve;
              setTimeout(()=>reject(Error("Studio DOM Android witness timeout")),50000);
            });
            verify(montado.estado().fase==="cerrada","shared surface did not close");
            surfaceWitness={nativeCanvas:true,iframe:host.querySelectorAll("iframe").length,closed:true};
          }finally{
            delete window.__androidSurfaceTest;await montado.dispose();host.remove();
          }
          verify(compilerWorkers.size===1&&ended.length===0,"DOM surface replaced compiler");
          verify(JSON.stringify(await inventario())===JSON.stringify(antes),"DOM surface changed project files");
        }
        return { fixture:ref.sha256, initialPreviewWasLive:inicial.cerrada,
          apkCompilada:antes["/proyecto/build/app.apk"], protectedFiles:protegidas.length,
          compilerWorkers:compilerWorkers.size, terminated:ended.length,
          appSessionCloses:cierres, referenceReads:relecturas, previewPanelPresent:!!PREVIA_PANEL,
          overlap, unscopedCloseDisplaced, leaseWitness, studioTransportWitness, surfaceWitness };
      }finally{
        try { await control.destruir(); }
        finally { await hospedador.limpiar(prueba); }
      }
    },{concurrent,guarded,transporte,superficie});
    roundTrip.catch(()=>{}); // Always observe failures while driving page interactions.
    if(superficie) {
      await Promise.race([p.waitForFunction(()=>!!window.__androidSurfaceTest,null,{timeout:30000}),roundTrip]);
      const mount=p.locator("#qa-shared-surface");
      await mount.getByRole("button",{name:"Abrir APK",exact:true}).click();
      await p.waitForFunction(()=>window.__androidSurfaceTest?.estado().fase==="lista");
      console.log("APKC_STUDIO_DOM_SURFACE_OPENED");
      const inicial=await p.evaluate(()=>window.__androidSurfaceTest.estado().sesion);
      const canvas=mount.locator("canvas");
      const imagen=await canvas.evaluate(c=>c.toDataURL());
      await p.waitForFunction(()=>!!window.__androidSurfaceTest?.punto(),null,{timeout:7000});
      const punto=await p.evaluate(()=>window.__androidSurfaceTest.punto());
      assert(await p.evaluate(({x,y})=>document.elementFromPoint(x,y)?.tagName==="CANVAS",punto));
      await p.mouse.click(punto.x,punto.y);
      await p.waitForFunction(()=>window.__androidSurfaceTest?.estado().modelo?.actividad.endsWith("SegundaActivity"));
      console.log("APKC_STUDIO_DOM_SURFACE_CLICKED");
      assert.notEqual(await canvas.evaluate(c=>c.toDataURL()),imagen);
      await p.evaluate(()=>window.__androidSurfaceTest.visible(false));
      assert(!(await canvas.isVisible()));
      await p.evaluate(()=>window.__androidSurfaceTest.visible(true));
      assert(await canvas.isVisible());
      assert.equal(await p.evaluate(()=>window.__androidSurfaceTest.estado().sesion),inicial);
      const atras=mount.getByRole("button",{name:"Atrás Android",exact:true});
      await atras.click();
      await p.waitForFunction(()=>JSON.stringify(window.__androidSurfaceTest?.estado().modelo).includes("Android recibió Atrás"));
      await p.waitForFunction(()=>!window.__androidSurfaceTest?.estado().ocupada);
      await atras.click();
      await p.waitForFunction(()=>window.__androidSurfaceTest?.estado().modelo?.actividad.endsWith("MainActivity"));
      assert(await p.evaluate(()=>JSON.stringify(window.__androidSurfaceTest.estado().modelo).includes("Pulsos: 1")));
      await mount.getByRole("button",{name:"Cerrar Android",exact:true}).click();
      await p.waitForFunction(()=>window.__androidSurfaceTest?.estado().fase==="cerrada");
      await p.evaluate(()=>window.__androidSurfaceTest.terminado());
    }
    const witness=await Promise.race([roundTrip,new Promise((_,reject)=>{
      timeout=setTimeout(()=>reject(Error("Studio controller witness timed out")),90000);
    })]);
    assert.deepEqual([errors,denied],[[],[]]);
    console.log("APKC_STUDIO_CONTROLLER_SHARED_COMPILER_WORKER_SURVIVES_OK",JSON.stringify(witness));
  }finally{
    clearTimeout(timeout);
    await browser?.close();
    server.close();
  }
})().catch(error=>{console.error(error);process.exitCode=1;});
