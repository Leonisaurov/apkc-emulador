import {tamanosAndroid as presets, tamanoAndroidValido, presetTamanoAndroid, montarSelectorTamanoAndroid} from "./shared-emulator.mjs";
const clavePredeterminada = "apkc-laboratorio:tamano-marco";
const base = presets["360x640"];

export const medidasMarcoValidas = tamanoAndroidValido;

// A touch drag in the neighbouring canvas can suppress the browser's
// following synthesized click. The saved toolbar accepts a completed primary
// touch directly, while native mouse/keyboard activation remains intact.
// A moved/cancelled touch never activates, nor can its following click double it.
export function activarToque(button,activar,signal){
  let inicio=null,ultimo=null;
  const opciones={signal};
  button.addEventListener("pointerdown",e=>{
    if(e.isTrusted&&e.isPrimary&&e.pointerType==="touch"&&e.button===0)
      inicio={id:e.pointerId,x:e.clientX,y:e.clientY,movido:false};
  },opciones);
  button.addEventListener("pointermove",e=>{
    if(inicio?.id===e.pointerId)
      inicio.movido||=Math.hypot(e.clientX-inicio.x,e.clientY-inicio.y)>8;
  },opciones);
  const cancelar=e=>{if(inicio?.id===e.pointerId)inicio=null;};
  button.addEventListener("pointercancel",cancelar,opciones);
  button.addEventListener("lostpointercapture",cancelar,opciones);
  button.addEventListener("pointerup",e=>{
    if(!e.isTrusted||inicio?.id!==e.pointerId)return;
    const g=inicio;inicio=null;
    ultimo={id:e.pointerId,x:e.clientX,y:e.clientY,t:e.timeStamp};
    if(g.movido||e.button!==0||button.disabled||Math.hypot(e.clientX-g.x,e.clientY-g.y)>8)return;
    const b=button.getBoundingClientRect();
    if(e.clientX<b.left||e.clientX>b.right||e.clientY<b.top||e.clientY>b.bottom)return;
    activar();
  },opciones);
  button.addEventListener("click",e=>{
    if(!ultimo||!e.isTrusted||e.detail===0||e.timeStamp-ultimo.t>1000)return;
    const esMismo=e.pointerType==="touch"&&e.pointerId===ultimo.id||
      !e.pointerType&&Math.hypot(e.clientX-ultimo.x,e.clientY-ultimo.y)<8;
    if(esMismo){ultimo=null;e.preventDefault();e.stopImmediatePropagation();}
  },{signal,capture:true});
}

export function crearControlMarco(contenedor, cambiar, almacenamiento, {
  clave=clavePredeterminada,id="tamano-marco",rotacion=false
}={}) {
  if (!almacenamiento) {
    try { almacenamiento = globalThis.sessionStorage; } catch {}
  }
  let medidas = base;
  try {
    const previa = JSON.parse(almacenamiento?.getItem(clave) || "null");
    if (medidasMarcoValidas(previa?.ancho, previa?.alto)) medidas = previa;
  } catch {}
  let actualizarControles=()=>{}, desmontar=()=>{};
  function aplicar(ancho, alto) {
    if (!medidasMarcoValidas(ancho, alto)) return false;
    medidas = {ancho, alto};
    try { almacenamiento?.setItem(clave, JSON.stringify(medidas)); } catch {}
    actualizarControles();
    cambiar();
    return true;
  }
  if (contenedor) {
    const doc = contenedor.ownerDocument;
    const nodo = (tag, texto) => {
      const e = doc.createElement(tag);
      if (texto) e.textContent = texto;
      return e;
    };
    const etiqueta = nodo("label", "Tamaño del marco");
    const select = nodo("select");
    select.id = id;
    select.setAttribute("aria-label", "Tamaño del marco");
    select.setAttribute("aria-describedby", id+"-ayuda");
    for (const [valor, texto] of [...Object.keys(presets).map(id => [id,id.replace("x"," × ")]),["personalizado","Personalizado"]]) {
      const opcion = nodo("option", texto);
      opcion.value = valor;
      select.append(opcion);
    }
    const ayuda = nodo("small", rotacion?"Marco visual; no cambia la resolución de la app.":"Ajusta la vista sin reiniciar. No cambia la resolución de la app.");
    ayuda.id = id+"-ayuda";
    const formulario = nodo("form");
    formulario.id = id==="tamano-marco"?"marco-personalizado":id+"-personalizado";
    const campo = (titulo, eje) => {
      const l = nodo("label", titulo);
      const e = nodo("input");
      e.type = "number"; e.name = eje; e.required = true;
      e.value = String(medidas[eje]);
      l.append(e);
      formulario.append(l);
      return e;
    };
    const x = campo("Ancho", "ancho");
    const y = campo("Alto", "alto");
    const guardar = nodo("button", "Aplicar");
    guardar.type = "submit"; guardar.className = "previa-control";
    formulario.append(guardar);
    const estado = nodo("small");
    estado.setAttribute("role","status");
    formulario.append(estado);
    select.value = presetTamanoAndroid(medidas);
    formulario.hidden = select.value !== "personalizado";
    const retirarSelector=montarSelectorTamanoAndroid({select, personalizada:formulario, ancho:x, alto:y, estado, ayuda,
      confirmar:formulario, medida:()=>medidas, aplicar:m=>aplicar(m.ancho,m.alto)});
    etiqueta.append(select);
    const girar=rotacion?nodo("button","Girar marco"):null;
    const eventos=new AbortController();
    if(girar){
      girar.type="button";girar.className="previa-control";
      girar.setAttribute("aria-describedby",ayuda.id);
      const rotar=()=>aplicar(medidas.alto,medidas.ancho);
      girar.addEventListener("click",rotar,{signal:eventos.signal});
      activarToque(girar,rotar,eventos.signal);
      activarToque(guardar,()=>formulario.requestSubmit(guardar),eventos.signal);
      actualizarControles=()=>{
        select.value=presetTamanoAndroid(medidas);
        formulario.hidden=select.value!=="personalizado";
        x.value=String(medidas.ancho);y.value=String(medidas.alto);
        girar.disabled=!medidasMarcoValidas(medidas.alto,medidas.ancho);
      };
      actualizarControles();
    }
    contenedor.replaceChildren(etiqueta,...(girar?[girar]:[]),ayuda,formulario);
    desmontar=()=>{retirarSelector();eventos.abort();};
  }
  return Object.freeze({medida: () => ({ancho: medidas.ancho, alto: medidas.alto}),desmontar});
}
