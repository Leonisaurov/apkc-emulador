import {crearSesionAndroid} from "./android-session.mjs";
import {mountEmulatorControls} from "./shared-emulator.mjs";

// Surface only. The owner supplies the APK reference, rendering policy and
// transport; no cross-frame bridge, network, worker creation or OPFS here.
export function montarSuperficieAndroid(root, {clave, transporte, obtenerReferencia, pintar, vistaEnPunto} = {}) {
  if (!root?.ownerDocument || ![obtenerReferencia,pintar,vistaEnPunto].every(fn=>typeof fn==="function"))
    throw new TypeError("Faltan los adaptadores de la superficie Android.");
  const controller=crearSesionAndroid({clave,transporte});
  const doc=root.ownerDocument, dom=doc.createElement("section");
  const botones=doc.createElement("div"), canvas=doc.createElement("canvas");
  const estado=doc.createElement("p");
  estado.setAttribute("role","status");
  canvas.setAttribute("aria-label","Pantalla Android compartida");
  const abrir=doc.createElement("button"), atras=doc.createElement("button"), cerrar=doc.createElement("button");
  for(const [node,label] of [[abrir,"Abrir APK"],[atras,"Atrás Android"],[cerrar,"Cerrar Android"]]) {
    node.type="button";node.textContent=label;botones.append(node);
  }
  dom.append(botones,canvas,estado);
  root.append(dom);
  const listeners=new AbortController();
  let dibujo=null, modeloDibujado=null, pending=false, ultimaMedida="", error="";
  let disposing=null;
  function pintarAhora(s=controller.estado()) {
    canvas.hidden=!s.visible||s.fase!=="lista"||!s.modelo;
    if(canvas.hidden) {dibujo=null;modeloDibujado=null;ultimaMedida="";return;}
    const rect=canvas.getBoundingClientRect();
    if(!rect.width||!rect.height) {dibujo=null;modeloDibujado=null;ultimaMedida="";return;}
    const medida=rect.width+":"+rect.height;
    if(modeloDibujado===s.modelo&&ultimaMedida===medida)return;
    dibujo=pintar(canvas,s.modelo,{ancho:rect.width,alto:rect.height});
    modeloDibujado=s.modelo;ultimaMedida=medida;
  }
  function actualizar(s=controller.estado()) {
    abrir.disabled=pending||s.fase==="lista";
    cerrar.disabled=pending||s.fase!=="lista";
    estado.textContent=error||(s.fase==="lista"?"Android en ejecución":s.fase==="abriendo"?"Abriendo Android…":"Android cerrado");
    pintarAhora(s);
  }
  const unsub=controller.suscribir(actualizar);
  const toolbar=mountEmulatorControls(botones,{
    state:{
      read:()=>({enabled:{back:controller.estado().visible&&controller.estado().fase==="lista"}}),
      subscribe:fn=>controller.suscribir(fn),
    },
    actions:{back:()=>controller.ordenar(controller.estado().sesion,"atras")},
  },{existing:{back:atras},reportStatus:texto=>{error=texto;actualizar();}});
  async function operar(fn,fallo) {
    if(pending||disposing)return;
    pending=true;error="";actualizar();
    try {await fn();}
    catch {error=fallo;}
    finally {pending=false;if(!disposing)actualizar();}
  }
  abrir.addEventListener("click",()=>void operar(async()=>{
    const ref=await obtenerReferencia();
    if(!disposing)await controller.abrir(ref);
  },"No se pudo abrir Android."),{signal:listeners.signal});
  cerrar.addEventListener("click",()=>void operar(()=>controller.cerrar(),"No se confirmó el cierre."),{signal:listeners.signal});
  canvas.addEventListener("click",event=>{
    const s=controller.estado();
    if(!event.isTrusted||s.ocupada||!s.visible||canvas.hidden||!dibujo||modeloDibujado!==s.modelo)return;
    const bounds=canvas.getBoundingClientRect();
    if(!bounds.width||!bounds.height)return;
    const x=(event.clientX-bounds.left)*dibujo.ancho/bounds.width;
    const y=(event.clientY-bounds.top)*dibujo.alto/bounds.height;
    const vista=vistaEnPunto(dibujo,x,y);
    if(typeof vista==="string"&&vista)
      void operar(()=>controller.ordenar(s.sesion,"pulsar",{vista}),"Android no respondió al toque.");
  },{signal:listeners.signal});
  const Resize=doc.defaultView.ResizeObserver;
  const observe=Resize?new Resize(()=>{if(!disposing)pintarAhora();}):null;
  observe?.observe(canvas);
  actualizar();
  return Object.freeze({
    estado:controller.estado,
    visible:controller.visible,
    dispose(){
      if(disposing)return disposing;
      listeners.abort();observe?.disconnect();unsub();toolbar.dispose();dom.remove();
      disposing=controller.destruir();
      return disposing;
    },
  });
}
