// Size is visual only. The Android model's measured screen and renderer are
// not rewritten. A different frame ratio letterboxes the guest, rather than
// stretching it or inventing device density/orientation/runtime configuration.
import {crearControlMarco,medidasMarcoValidas,activarToque} from "./pantalla-marco.js";

const positivo=n=>Number.isFinite(n)&&n>0;

export function resolverMarcoGuardado(marco,pantalla,disponible,{ampliar=false}={}){
  if(!medidasMarcoValidas(marco?.ancho,marco?.alto)||
    ![pantalla?.ancho,pantalla?.alto,disponible?.ancho,disponible?.alto].every(positivo))return null;
  const escala=Math.min(disponible.ancho/marco.ancho,disponible.alto/marco.alto,ampliar?Infinity:1);
  if(!positivo(escala))return null;
  const ancho=marco.ancho*escala,alto=marco.alto*escala;
  const encaje=Math.min(ancho/pantalla.ancho,alto/pantalla.alto);
  const w=pantalla.ancho*encaje,h=pantalla.alto*encaje;
  if(![ancho,alto,w,h].every(positivo))return null;
  return Object.freeze({marco:Object.freeze({ancho,alto}),canvas:Object.freeze({ancho:w,alto:h})});
}

// Measure the free CSS content box, not the canvas we just resized. In a
// fluid host (Studio's library/editor) use the outer viewport/dialog budget;
// in a fixed host or fullscreen use the measured section height.
export function espacioMarcoGuardado(superficie,canvas,{fijo=false}={}){
  const win=superficie.ownerDocument.defaultView,estilo=win.getComputedStyle(superficie);
  const px=v=>Number.parseFloat(v)||0;
  const marco=canvas.parentElement;
  const ancho=superficie.clientWidth-px(estilo.paddingLeft)-px(estilo.paddingRight);
  if(!fijo){
    // Library/editor content is scrollable. Do not subtract all its controls
    // from the viewport height: a narrow toolbar can otherwise reduce the
    // guest to tiny touch targets. The canvas remains bounded and the host
    // keeps ordinary page/dialog scrolling for its surrounding controls.
    const altoViewport=win.visualViewport?.height||win.innerHeight;
    const dialogo=superficie.closest("dialog");
    const maxDialogo=dialogo?Number.parseFloat(win.getComputedStyle(dialogo).maxHeight):NaN;
    return {ancho,alto:Math.min(altoViewport*.85,positivo(maxDialogo)?maxDialogo:Infinity)};
  }
  const altoMax=superficie.clientHeight;
  const hermanos=[...superficie.children].filter(n=>{
    if(n===marco||n.hidden)return false;
    const e=win.getComputedStyle(n);
    return e.display!=="none"&&e.position!=="fixed"&&e.position!=="absolute";
  });
  const ocupado=hermanos.reduce((total,n)=>{
    const e=win.getComputedStyle(n);
    return total+n.getBoundingClientRect().height+px(e.marginTop)+px(e.marginBottom);
  },0);
  const alto=altoMax-px(estilo.paddingTop)-px(estilo.paddingBottom)-ocupado-
    hermanos.length*px(estilo.rowGap);
  return {ancho,alto};
}

// The host supplies the available content area and model; this component
// does not own session, transport, painting, fullscreen or EditText. Repaint
// and pointer cancellation are delegated through alCambiar when size changes.
export function montarMarcoGuardado({canvas,barra,clave,disponible,pantallaModelo,
  ampliar=()=>false,alCambiar=()=>{},almacenamiento,observar,signal,compacto=false,controlesExtra=null,etiquetaExtra=""}={}){
  if(!canvas?.ownerDocument||!canvas.parentElement||barra?.ownerDocument!==canvas.ownerDocument||
     typeof clave!=="string"||!/^[a-zA-Z0-9_-]{1,64}$/.test(clave)||
     ![disponible,pantallaModelo,ampliar,alCambiar].every(fn=>typeof fn==="function")||!signal)
    throw new TypeError("Faltan los adaptadores del marco guardado.");
  if(signal.aborted)throw new DOMException("Montaje cancelado.","AbortError");
  const doc=canvas.ownerDocument;
  if(doc.getElementById("tamano-marco-"+clave)||canvas.parentElement.classList.contains("apkc-marco-visual"))
    throw new TypeError("El marco visual necesita su propio montaje.");
  const marco=doc.createElement("div"),controles=doc.createElement("div");
  const detalles=compacto?doc.createElement("details"):null;
  const resumen=detalles?doc.createElement("summary"):null;
  const extra=detalles&&controlesExtra?.ownerDocument===doc?controlesExtra:null;
  const origenExtra=extra?.parentElement,siguienteExtra=extra?.nextSibling;
  if(detalles){
    detalles.className="apkc-selector-marco-compacto";
    detalles.append(resumen,controles);
    if(extra)detalles.append(extra);
  }
  marco.className="apkc-marco-visual";
  controles.className="apkc-controles-marco";
  Object.assign(marco.style,{display:"none",placeItems:"center",background:"#000",maxWidth:"100%",
    boxSizing:"content-box",overflow:"hidden",margin:"0 auto",flexShrink:"0"});
  Object.assign(controles.style,{display:"flex",alignItems:"center",flexWrap:"wrap",gap:".35rem",touchAction:"manipulation"});
  const prev={},propiedades=["width","height","aspectRatio","maxWidth","maxHeight","margin"];
  for(const k of propiedades)prev[k]=canvas.style[k];
  canvas.before(marco);marco.append(canvas);barra.append(detalles||controles);
  let anterior="",destruido=false;
  const selector=crearControlMarco(controles,()=>{
    actualizarResumen();
    if(detalles)detalles.open=false; // reclaim the guest's touch area after applying
    refrescar();
  },almacenamiento,{
    clave:"apkc:marco-guardado:"+clave,id:"tamano-marco-"+clave,rotacion:true,
  });
  function actualizarResumen(){
    if(resumen){const m=selector.medida();resumen.textContent="Marco visual · "+m.ancho+" × "+m.alto+(extra&&etiquetaExtra?" · "+etiquetaExtra:"");}
  }
  actualizarResumen();
  function refrescar(){
    if(destruido)return false;
    const geometria=canvas.hidden?null:resolverMarcoGuardado(selector.medida(),pantallaModelo(),disponible(),{ampliar:ampliar()});
    const firma=geometria?JSON.stringify(geometria):"oculto";
    if(firma===anterior)return false;
    anterior=firma;
    marco.style.display=geometria?"grid":"none";
    if(!geometria)return false;
    marco.style.width=geometria.marco.ancho+"px";
    marco.style.height=geometria.marco.alto+"px";
    Object.assign(canvas.style,{width:geometria.canvas.ancho+"px",height:geometria.canvas.alto+"px",
      aspectRatio:"auto",maxWidth:"none",maxHeight:"none",margin:"0"});
    alCambiar();
    return true;
  }
  const eventos=new AbortController();
  detalles?.addEventListener("toggle",refrescar,{signal:eventos.signal});
  if(resumen)activarToque(resumen,()=>{detalles.open=!detalles.open;},eventos.signal);
  const Resize=doc.defaultView?.ResizeObserver;
  const observer=Resize&&observar?new Resize(()=>refrescar()):null;
  observer?.observe(observar);
  doc.defaultView?.addEventListener("resize",refrescar,{signal:eventos.signal});
  doc.addEventListener("fullscreenchange",refrescar,{signal:eventos.signal});
  function dispose(){
    if(destruido)return;
    destruido=true;observer?.disconnect();eventos.abort();signal.removeEventListener("abort",dispose);selector.desmontar();
    for(const k of propiedades)canvas.style[k]=prev[k];
    marco.before(canvas);marco.remove();
    if(origenExtra)origenExtra.insertBefore(extra,siguienteExtra?.parentElement===origenExtra?siguienteExtra:null);
    (detalles||controles).remove();
  }
  signal.addEventListener("abort",dispose,{once:true});
  // The caller refreshes after setting canvas visibility and current model;
  // this prevents a synchronous repaint from accessing a half-mounted host.
  return Object.freeze({refrescar,medida:selector.medida,dispose});
}
