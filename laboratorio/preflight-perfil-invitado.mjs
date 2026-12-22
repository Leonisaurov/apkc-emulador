import {crearHost} from "./host.js";
import {modeloDeSalida} from "./vendor/vista-previa.js";
import {argumentosPerfilInvitado,modeloConfirmaPerfil} from "./perfil-invitado.mjs";

// Temporary disposable worker and OPFS mount. Only the exact APK snapshot
// is supplied. Never opens the active worker, its root, ROM or live machine.
export async function preflightPerfilInvitado(bytes,perfil,paquete,signal){
  const args=argumentosPerfilInvitado(perfil);
  signal.throwIfAborted();
  const origen=await navigator.storage.getDirectory(),base=await origen.getDirectoryHandle("apkc-perfil-preflight",{create:true});
  const nombre=crypto.randomUUID();
  const raiz=await base.getDirectoryHandle(nombre,{create:true});
  const host=crearHost(undefined,undefined,{raizPrivada:raiz});
  const abortar=()=>host.cerrar("Comprobación cancelada.");
  signal.addEventListener("abort",abortar,{once:true});
  try{
    signal.throwIfAborted();await host.abrir();signal.throwIfAborted();
    await host.pedir({tipo:"montar",ruta:"/entrada.apk",datos:bytes});
    signal.throwIfAborted();
    const r=await host.pedir({tipo:"ejecutar",argv:["preview","--sin-ejecutar",...args,"/entrada.apk"]});
    signal.throwIfAborted();
    if(r.codigo!==0)throw Error("Recursos no admitidos: "+String(r.consola||r.error||"").slice(0,500));
    const m=modeloDeSalida(r.consola);
    if(m?.paquete!==paquete||!modeloConfirmaPerfil(m,perfil)||m.ejecucion)
      throw Error("El preflight no confirmó el perfil de este APK sin ejecución.");
    return m;
  }finally{
    signal.removeEventListener("abort",abortar);host.cerrar();
    // Worker termination may release its last synchronous access handle on
    // the next tick. Wait/retry only the directory we created; never sweep
    // unrelated preflights or the active APK storage.
    for(let intento=0;;intento++){
      try{await base.removeEntry(nombre,{recursive:true});break;}
      catch(e){
        if(e?.name==="NotFoundError")break;
        if(intento>=3)throw Object.assign(Error("No se pudo retirar la comprobación temporal propia."),{code:"PERFIL_TEMPORAL_NO_RETIRADO"});
        await new Promise(r=>setTimeout(r,25));
      }
    }
  }
}
