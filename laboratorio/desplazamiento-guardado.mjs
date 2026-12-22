// Scroll of the saved Android surface. State belongs to a single mount, never
// to the guest worker. The canonical renderer owns the geometry and hit test.
import {montarGestosAndroid,dialogoModeloAndroid} from "./shared-emulator.mjs";

const limitado=(n,max)=>Math.max(0,Math.min(max,n));
const esModal=m=>!!(dialogoModeloAndroid(m)||m?.ejecucion?.menu?.abierto);
const identidad=s=>s?.sesion&&s.fase==="lista"&&s.modelo
  ? JSON.stringify([s.sesion,s.modelo.paquete??null,s.modelo.actividad??null,s.modelo.layout??null])
  : null;

export function crearDesplazamientoGuardado(){
  let clave=null, modelo=null, utilizable=false, modal=false, valor=0, maximo=0;
  const leer=()=>valor;
  function sincronizar(s,{bloqueado=false}={}){
    const siguiente=identidad(s), cambio=siguiente!==clave;
    const nuevaModal=esModal(s?.modelo);
    const nuevaActividad=!!siguiente&&s.visible===true&&!s.ocupada&&!bloqueado;
    // A fresh frame may reuse view IDs. Cancel a pending gesture even if its
    // scroll position survives an ordinary update to the same activity/layout.
    const cancelar=cambio||modelo!==s?.modelo||modal!==nuevaModal||!nuevaActividad;
    if(cambio){valor=0;maximo=0;}
    clave=siguiente; modelo=s?.modelo; utilizable=nuevaActividad; modal=nuevaModal;
    return cancelar;
  }
  function medir(dibujo){
    const anterior=valor;
    maximo=dibujo?.valida&&clave&&Number.isFinite(dibujo.maxDesplazamiento)?Math.max(0,dibujo.maxDesplazamiento):0;
    valor=limitado(valor,maximo);
    return anterior!==valor;
  }
  function desplazar(n){
    if(!utilizable||modal||!Number.isFinite(n))return false;
    const siguiente=limitado(n,maximo);
    if(siguiente===valor)return false;
    valor=siguiente;
    return true;
  }
  return Object.freeze({leer,sincronizar,medir,desplazar,
    permitido:()=>utilizable,
    puedeDesplazar:()=>utilizable&&!modal&&maximo>0,
    maximo:()=>maximo});
}

// Converts wheel/drag deltas to the dp used by pintarModelo. deltaMode
// 1 and 2 are CSS lines/pages, not pixels. DPR does not enter: the renderer
// publishes its logical CSS size and scale.
export function deltaDp(delta,modo,dibujo,altoCSS){
  if(!Number.isFinite(delta)||!(Number.isFinite(altoCSS)&&altoCSS>0)||
     !(Number.isFinite(dibujo?.alto)&&dibujo.alto>0)||
     !(Number.isFinite(dibujo?.escala)&&dibujo.escala>0))return 0;
  const css=delta*(modo===1?16:modo===2?altoCSS:1);
  // Canvas dimensions can stretch X and Y independently; use the renderer's
  // own vertical transform rather than assuming its horizontal scale.
  const escalaY=dibujo.escalaY;
  if(!(Number.isFinite(escalaY)&&escalaY>0))return 0;
  const dp=css*dibujo.alto/altoCSS/escalaY;
  return Number.isFinite(dp)?dp:0;
}

// Reuses the live surface's pointer lifecycle: no parallel click listener.
// On mount, call sincronizar before painting; medir after each valid paint.
// A true medir return requests one repaint with the now-clamped offset.
export function montarDesplazamientoGuardado(canvas,{dibujo,estado,pulsar,cambiar,antes,menuVisible,signal}={}){
  if(![dibujo,estado,pulsar,cambiar].every(fn=>typeof fn==="function")||!signal)
    throw new TypeError("Faltan adaptadores del desplazamiento guardado.");
  const scroll=crearDesplazamientoGuardado();
  const activo=e=>e.isTrusted===true&&scroll.permitido()&&!!dibujo()?.valida;
  const movible=()=>scroll.puedeDesplazar()&&!menuVisible?.();
  const medida=()=>canvas.getBoundingClientRect().height;
  const aplicar=n=>{if(scroll.desplazar(n))cambiar(scroll.leer());};
  const gestos=montarGestosAndroid(canvas,{
    admite:e=>e.isPrimary&&activo(e),
    admiteMover:e=>activo(e),
    preparar(e){
      antes?.(e);
      return {base:scroll.leer(),escala:deltaDp(1,0,dibujo(),medida()),modelo:estado().modelo};
    },
    mover(_e,g,_dx,dy){
      if(movible()&&g.datos.modelo===estado().modelo)aplicar(g.datos.base-dy*g.datos.escala);
    },
    pulsar:(e,g)=>{
      if(activo(e)&&g.datos.modelo===estado().modelo)return pulsar(e);
    },
    admiteRueda:e=>activo(e)&&!e.ctrlKey&&!gestos.actual(),
    rueda:e=>{if(movible())aplicar(scroll.leer()+deltaDp(e.deltaY,e.deltaMode,dibujo(),medida()));},
  },signal);
  return Object.freeze({
    leer:scroll.leer, maximo:scroll.maximo, medir:scroll.medir,
    sincronizar(s,opciones){
      if(scroll.sincronizar(s,opciones)||menuVisible?.())gestos.cancelar();
    },
    cancelar:gestos.cancelar,
  });
}
