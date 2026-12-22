// Profile choice is unrelated to the visual frame. Only the bounded engine
// profiles measured in its startup tests are offered, with an explicit reset.
const perfiles=Object.freeze(["","400x700","700x400","600x960","960x600"]);
export function perfilInvitadoValido(perfil){return perfiles.includes(perfil);}
export function argumentosPerfilInvitado(perfil){
  if(!perfilInvitadoValido(perfil))throw new TypeError("Perfil invitado no admitido.");
  return perfil?["--pantalla-dp",perfil,"--variantes-pantalla"]:[];
}
export function modeloConfirmaPerfil(modelo,perfil){
  if(!perfilInvitadoValido(perfil))return false;
  const [ancho,alto]=(perfil||"360x640").split("x").map(Number);
  const c=modelo?.configuracion,p=modelo?.pantalla;
  return c?.locale==="default"&&c?.densidadDpi===160&&
    c?.nivelApi===null&&c?.pantallaDp?.ancho===ancho&&c?.pantallaDp?.alto===alto&&p?.ancho===ancho&&p?.alto===alto;
}
export function montarPerfilInvitado(montaje,{comprobar,confirmar,puede,signal,alCambiar=()=>{}}){
  const doc=montaje.ownerDocument,detalle=doc.createElement("details");
  detalle.className="apkc-perfil-invitado";const titulo=doc.createElement("summary");
  titulo.textContent="Perfil invitado (experimental)";
  const label=doc.createElement("label"),select=doc.createElement("select");
  label.textContent="Medida lógica Android ";
  select.setAttribute("aria-label","Medida lógica Android");
  for(const perfil of perfiles){const o=doc.createElement("option");o.value=perfil;o.textContent=perfil||"Predeterminado (360×640)";select.append(o);}
  label.append(select);
  const nota=doc.createElement("p");nota.textContent="Independiente del marco visual. Solo mdpi y recursos de pantalla admitidos. Comprobar no reinicia.";
  const verificar=doc.createElement("button"),reiniciar=doc.createElement("button"),cancelar=doc.createElement("button"),estado=doc.createElement("p");
  for(const b of [verificar,reiniciar,cancelar])b.type="button";
  verificar.textContent="Comprobar perfil";reiniciar.textContent="Reiniciar APK con perfil";cancelar.textContent="Cancelar perfil";
  reiniciar.hidden=cancelar.hidden=true;estado.setAttribute("aria-live","polite");
  detalle.append(titulo,label,nota,verificar,reiniciar,cancelar,estado);montaje.append(detalle);
  let prueba=null,aborto=null,ocupado=false,pendiente=null,desmontado=false;
  function descartar(mensaje=""){aborto?.abort();aborto=null;prueba=null;estado.textContent=mensaje;}
  function refrescar(){
    if(desmontado)return;
    verificar.disabled=ocupado||!puede(select.value);
    select.disabled=ocupado;
    reiniciar.hidden=!prueba;reiniciar.disabled=ocupado||!puede(select.value);
    cancelar.hidden=!prueba&&!ocupado;
    alCambiar();
  }
  detalle.addEventListener("toggle",alCambiar,{signal});
  select.addEventListener("change",()=>{descartar();refrescar();},{signal});
  cancelar.addEventListener("click",e=>{if(!e.isTrusted)return;descartar("Cancelado; la sesión no cambió.");refrescar();},{signal});
  verificar.addEventListener("click",async e=>{
    if(desmontado||!e.isTrusted||verificar.disabled)return;
    descartar("Comprobando los recursos sin ejecutar la APK…");ocupado=true;
    const a=aborto=new AbortController(),perfil=select.value;refrescar();
    const tarea=pendiente=Promise.resolve().then(()=>{a.signal.throwIfAborted();return comprobar(perfil,a.signal);});
    try{
      const preparada=await tarea;
      if(desmontado||a.signal.aborted||aborto!==a)return;
      prueba={perfil,preparada};
      estado.textContent="Comprobación estática aprobada. Reiniciar cierra esta sesión y pierde su estado en memoria.";
    }catch(err){if(!a.signal.aborted)estado.textContent="Perfil rechazado; la sesión no cambió. "+String(err?.message||err);}
    finally{if(pendiente===tarea)pendiente=null;if(aborto===a)aborto=null;ocupado=false;refrescar();}
  },{signal});
  reiniciar.addEventListener("click",async e=>{
    if(desmontado||!e.isTrusted||reiniciar.disabled||!prueba)return;
    const p=prueba;prueba=null;ocupado=true;refrescar();
    try{await confirmar(p.perfil,p.preparada);estado.textContent="Perfil invitado aplicado.";}
    catch(err){estado.textContent=String(err?.message||err);}
    finally{ocupado=false;refrescar();}
  },{signal});
  function dispose(){
    if(!desmontado){desmontado=true;descartar();detalle.remove();}
    return pendiente?.catch(e=>{if(e?.code==="PERFIL_TEMPORAL_NO_RETIRADO")throw e;})||Promise.resolve();
  }
  signal.addEventListener("abort",()=>void dispose().catch(()=>{}),{once:true});
  refrescar();
  return {actualizar:refrescar,descartar,dispose};
}
