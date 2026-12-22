import {montarPerfilInvitado,perfilInvitadoValido} from "./perfil-invitado.mjs";
import {crearControlLocaleApp} from "./locale-app.js";
import {montarMarcoGuardado,espacioMarcoGuardado} from "./marco-guardado.mjs";
import {montarDesplazamientoGuardado} from "./desplazamiento-guardado.mjs";
import {crearSesionAndroid} from "./android-session.mjs";
import {montarCampoEditable,posicionarRectEditable,campoGuardadoEnPunto,campoModeloGuardado,textoGuardadoValido} from "./campo-editable.js";
import {mountEmulatorControls,montarLimitacionesAndroid,montarRegistroInvitadoAndroid,objetivoDialogoAndroid,dialogoModeloAndroid,dialogoAutorizaAccion,destinoFilaAndroid} from "./shared-emulator.mjs";

// Surface only. The owner supplies the APK reference, rendering policy and
// transport; no cross-frame bridge, network, worker creation or OPFS here.
export function montarSuperficieAndroid(root, {clave, transporte, obtenerReferencia, pintar, vistaEnPunto, referenciaReinicio, adaptarMenu, elegirRecursos, adaptarPermisos, pantallaCompleta=false, edicionTexto=false,dialogos=false,marcoFijo=false,locale=false,prepararPerfil} = {}) {
  if (!root?.ownerDocument || ![obtenerReferencia,pintar,vistaEnPunto].every(fn=>typeof fn==="function"))
    throw new TypeError("Faltan los adaptadores de la superficie Android.");
  const controller=crearSesionAndroid({clave,transporte});
  const doc=root.ownerDocument, dom=doc.createElement("section");
  const botones=doc.createElement("div"), canvas=doc.createElement("canvas");
  dom.className="apkc-superficie-guardada";botones.className="apkc-barra-guardada";
  const estado=doc.createElement("p");
  estado.setAttribute("role","status");
  canvas.setAttribute("aria-label","Pantalla Android compartida");
  const abrir=doc.createElement("button"), atras=doc.createElement("button"), cerrar=doc.createElement("button");
  for(const [node,label] of [[abrir,"Abrir APK"],[atras,"Atrás Android"],[cerrar,"Cerrar Android"]]) {
    node.type="button";node.textContent=label;botones.append(node);
  }
  const reiniciar=typeof referenciaReinicio==="function"?doc.createElement("button"):null;
  if(reiniciar) {
    reiniciar.type="button";
    reiniciar.textContent="Reiniciar Android";
    botones.insertBefore(reiniciar,cerrar);
  }
  const pantalla=pantallaCompleta===true?doc.createElement("button"):null;
  if(pantalla) {
    pantalla.type="button";
    botones.insertBefore(pantalla,cerrar);
  }
  const botonMenu=typeof adaptarMenu==="function"?doc.createElement("button"):null;
  const listaMenu=botonMenu?doc.createElement("div"):null;
  if(botonMenu) {
    botonMenu.type="button";botonMenu.textContent="Menú Android";
    listaMenu.id="menu-android-"+clave;listaMenu.className="apkc-menu-compartido";listaMenu.hidden=true;
    listaMenu.setAttribute("role","group");listaMenu.setAttribute("aria-label","Opciones de la aplicación");
    botonMenu.setAttribute("aria-controls",listaMenu.id);
    botones.insertBefore(botonMenu,atras);
  }
  const recargar=typeof elegirRecursos==="function"?doc.createElement("button"):null;
  if(recargar) {
    recargar.type="button";
    recargar.textContent="Actualizar recursos sin reiniciar";
    botones.insertBefore(recargar,cerrar);
  }
  // La selección es propia de esta superficie, no del idioma del host ni
  // de otra APK. Una recreación explícita consume el valor elegido.
  const idiomaCaja=locale===true?doc.createElement("div"):null;
  if(idiomaCaja){idiomaCaja.className="apkc-locale-guardado";botones.append(idiomaCaja);}
  const idioma=idiomaCaja?crearControlLocaleApp(idiomaCaja,{}, {id:"idioma-app-"+clave}):null;
  const referenciaConIdioma=ref=>idioma?Object.freeze({...ref,locale:idioma.valor()}):ref;
  dom.append(botones);
  if(listaMenu)dom.append(listaMenu);
  const entrada=edicionTexto===true?doc.createElement("input"):null;
  dom.append(canvas);
  if(entrada){
    entrada.className="apkc-campo-editable-compartido";
    entrada.maxLength=4096;entrada.style.zIndex="40";
    dom.append(entrada);
  }
  dom.append(estado);
  const limitaciones=montarLimitacionesAndroid(dom);
  const registroInvitado=montarRegistroInvitadoAndroid(dom);
  root.append(dom);
  const listeners=new AbortController();
  let dibujo=null, modeloDibujado=null, pending=false, ultimaMedida="", error="";
  let disposing=null, referenciaActiva=null, campo=null, guardando=null,marcoGuardado=null,perfilControl=null;
  function cerrarCampo() {campo=null;guardando=null;editorTexto?.cerrar();perfilControl?.actualizar();}
  function posicionCampo(){
    if(!campo||!dibujo?.valida)return false;
    const r=(dibujo.rects||[]).find(z=>z.idRef===campo.vista&&z.tipo===campo.tipo&&(z.id||"")===campo.recurso);
    return !!r&&posicionarRectEditable(entrada,canvas,dibujo,r,{bajada:dibujo.decor?.arriba||0});
  }
  function vigenteCampo(c,s=controller.estado()){
    return !!c&&s.visible&&s.fase==="lista"&&s.sesion===c.sesion&&s.modelo===c.modelo;
  }
  function abrirCampo(e,x,y){
    const s=controller.estado(),encontrado=campoGuardadoEnPunto(dibujo,s.modelo,x,y);
    if(!encontrado?.campo)return false;
    if(campo?.vista===encontrado.campo.vista&&vigenteCampo(campo,s)){entrada.focus({preventScroll:true});return true;}
    cerrarCampo();
    campo={...encontrado.campo,borrador:encontrado.campo.valor,modelo:s.modelo,sesion:s.sesion};
    if(!posicionCampo()){cerrarCampo();return false;}
    editorTexto.abrir({valor:campo.valor,pista:campo.pista,etiqueta:campo.pista||"Editar texto Android",origenX:e.clientX});
    perfilControl?.actualizar();
    return true;
  }
  async function guardarCampo(mantener=false){
    const c=campo;if(!c)return;
    if(!vigenteCampo(c)||!textoGuardadoValido(c.borrador)){cerrarCampo();throw Error("El campo Android cambió.");}
    const valor=c.borrador;
    if(valor===c.valor){if(!mantener)cerrarCampo();return;}
    if(!mantener)cerrarCampo();else{guardando=c;entrada.readOnly=true;}
    try{
      const nuevo=await controller.ordenar(c.sesion,"escribir",{vista:c.vista,actividad:c.actividad,
        tipo:c.tipo,recurso:c.recurso,esperado:c.valor,texto:valor});
      if(mantener&&campo===c){
        const actual=campoModeloGuardado(nuevo,c.vista);
        if(!actual||actual.actividad!==c.actividad||actual.tipo!==c.tipo||actual.recurso!==c.recurso){cerrarCampo();return;}
        Object.assign(c,actual,{modelo:nuevo,borrador:actual.valor});
        // No cambiar selección nativa si el invitado conservó lo tecleado.
        if(entrada.value!==actual.valor)entrada.value=actual.valor;
      }
    }catch(e){cerrarCampo();throw e;}
    finally{guardando=null;entrada.readOnly=false;if(campo&&!posicionCampo())cerrarCampo();}
  }
  const puedePerfil=perfil=>{
    const s=controller.estado();
    return perfilInvitadoValido(perfil)&&s.visible&&s.fase==="lista"&&!pending&&!s.ocupada&&!!referenciaActiva&&!campo&&
      !idioma?.valor()&&s.modelo?.configuracion?.locale==="default"&&perfil!==(referenciaActiva.perfil||"");
  };
  if(reiniciar&&typeof prepararPerfil==="function"){
    perfilControl=montarPerfilInvitado(botones,{
      signal:listeners.signal,puede:puedePerfil,alCambiar:()=>marcoGuardado?.refrescar(),
      async comprobar(perfil,signal){
        if(!puedePerfil(perfil))throw Error("El perfil requiere una sesión estable y predeterminada de idioma.");
        const s=controller.estado(),ref=referenciaActiva;
        const preparada=await prepararPerfil({referencia:ref,perfil,sesion:s.sesion,modelo:s.modelo,signal});
        signal.throwIfAborted();
        if(!preparada||preparada.perfil!==perfil)throw Error("El adaptador no confirmó la medida solicitada.");
        if(!puedePerfil(perfil)||referenciaActiva!==ref||controller.estado().modelo!==s.modelo||controller.estado().sesion!==s.sesion)
          throw Error("La APK cambió durante la comprobación.");
        return {s,ref,preparada};
      },
      async confirmar(perfil,p){
        if(!puedePerfil(perfil)||referenciaActiva!==p.ref||controller.estado().modelo!==p.s.modelo||controller.estado().sesion!==p.s.sesion)
          throw Error("Comprobación obsoleta; la sesión no cambió.");
        pending=true;error="";actualizar();
        try{
          await controller.abrir(referenciaConIdioma(p.preparada));
          if(!disposing)referenciaActiva=p.preparada;
        }catch(e){
          error="La APK no pudo reiniciarse con el perfil seleccionado.";
          throw Error(error);
        }finally{pending=false;if(!disposing)actualizar();}
      },
    });
  }
  idiomaCaja?.addEventListener("change",()=>perfilControl?.actualizar(),{signal:listeners.signal});
  const editorTexto=entrada?montarCampoEditable(entrada,{
    activo:()=>!!campo,
    cambiar:valor=>{if(campo&&!guardando)campo.borrador=valor;},
    confirmar:()=>void operar(()=>guardarCampo(true),"No se pudo guardar el texto Android."),
    cancelar:()=>cerrarCampo(),
    perderFoco:()=>void operar(()=>guardarCampo(),"No se pudo guardar el texto Android."),
  }):null;
  const menu=botonMenu?adaptarMenu(botonMenu,listaMenu,{
    abrir:()=>pedirMenu("menu"),
    cerrar:()=>pedirMenu("atras"),
    pulsar:vista=>pedirMenu("menu-item",vista),
  }):null;
  const permisos = typeof adaptarPermisos==="function" ? adaptarPermisos(botones,
    async (ficha,nombre,conceder)=>{
      const s=controller.estado();
      if(pending||s.ocupada||!s.visible||s.fase!=="lista"||s.sesion!==ficha.sesion||
        s.modelo?.paquete!==ficha.paquete)return;
      await operar(()=>controller.ordenar(s.sesion,"permiso-virtual",{nombre,conceder}),
        "No se pudo cambiar el permiso virtual de esta APK.");
    },{contenedor:dom,clave}):null;
  function pedirMenu(accion,vista) {
    const s=controller.estado();
    if(pending||s.ocupada||!s.visible||s.fase!=="lista"||!s.modelo||s.modelo.dialogoVista)return;
    void operar(async()=>{
      await guardarCampo();
      if(controller.estado().sesion!==s.sesion)return;
      await controller.ordenar(s.sesion,accion,vista?{vista}:undefined);
      if(accion==="menu"&&!menu.visible())error="La app no publicó un menú de opciones.";
    },"Android no respondió al menú.");
  }
  if(menu)dom.addEventListener("keydown",event=>{
    if(event.defaultPrevented||event.key!=="Escape"||!menu.visible())return;
    event.preventDefault();event.stopPropagation();
    pedirMenu("atras");
  },{signal:listeners.signal});
  const claseExpandida="apkc-superficie-expandida";
  const ampliada=()=>doc.fullscreenElement===dom||dom.classList.contains(claseExpandida);
  function sincronizarPantalla() {
    if(!pantalla)return;
    const activa=ampliada();
    pantalla.textContent=activa?"Salir de pantalla completa":"Pantalla completa";
    pantalla.setAttribute("aria-pressed",String(activa));
    marcoGuardado?.refrescar();
  }
  async function reducirPantalla() {
    dom.classList.remove(claseExpandida);
    if(doc.fullscreenElement===dom)await doc.exitFullscreen();
    sincronizarPantalla();
  }
  async function alternarPantalla() {
    if(ampliada())return reducirPantalla();
    if(doc.fullscreenElement)throw Error("Otra vista está en pantalla completa.");
    try {
      if(typeof dom.requestFullscreen!=="function")throw Error("No hay pantalla completa nativa.");
      await dom.requestFullscreen();
      if(!dom.isConnected||!controller.estado().visible||controller.estado().fase!=="lista")
        await reducirPantalla();
    } catch {
      const s=controller.estado();
      if(dom.isConnected&&!disposing&&s.visible&&s.fase==="lista"&&!doc.fullscreenElement)
        dom.classList.add(claseExpandida);
    }
    sincronizarPantalla();
  }
  if(pantalla) {
    sincronizarPantalla();
    doc.addEventListener("fullscreenchange",sincronizarPantalla,{signal:listeners.signal});
    doc.addEventListener("keydown",event=>{
      if(!event.defaultPrevented&&event.key==="Escape"&&dom.classList.contains(claseExpandida))
        void reducirPantalla().catch(()=>{});
    },{signal:listeners.signal});
  }
  function pintarAhora(s=controller.estado()) {
    scroll.sincronizar(s,{bloqueado:pending||!!disposing});
    canvas.hidden=!s.visible||s.fase!=="lista"||!s.modelo;
    marcoGuardado?.refrescar();
    if(canvas.hidden) {dibujo=null;modeloDibujado=null;ultimaMedida="";return;}
    const rect=canvas.getBoundingClientRect();
    if(!rect.width||!rect.height) {dibujo=null;modeloDibujado=null;ultimaMedida="";return;}
    const medida=rect.width+":"+rect.height+":"+scroll.leer();
    if(modeloDibujado===s.modelo&&ultimaMedida===medida)return;
    const pintarConScroll=()=>pintar(canvas,s.modelo,{ancho:rect.width,alto:rect.height,desplazamiento:scroll.leer()});
    dibujo=pintarConScroll();
    if(scroll.medir(dibujo))dibujo=pintarConScroll();
    modeloDibujado=s.modelo;ultimaMedida=rect.width+":"+rect.height+":"+scroll.leer();
  }
  function actualizar(s=controller.estado()) {
    idioma?.actualizar(pending||s.ocupada,s.fase==="lista"?s.modelo?.configuracion?.locale:null);
    perfilControl?.actualizar();
    abrir.disabled=pending||s.fase==="lista";
    cerrar.disabled=pending||s.fase!=="lista";
    if(reiniciar)
      reiniciar.disabled=pending||s.ocupada||!s.visible||s.fase!=="lista"||!referenciaActiva;
    menu?.actualizar(s.modelo?.ejecucion?.menu,
      s.visible&&s.fase==="lista"&&!!s.modelo&&!dialogoModeloAndroid(s.modelo),pending||s.ocupada);
    const modeloPermisos=s.visible&&s.fase==="lista"?s.modelo:null;
    permisos?.actualizar(s.sesion,modeloPermisos?.paquete,modeloPermisos?.ejecucion?.permisosSimulados,pending||s.ocupada);
    limitaciones.actualizar(modeloPermisos);
    registroInvitado.actualizar(s);
    estado.textContent=error||(s.fase==="lista"?"Android en ejecución":s.fase==="abriendo"?"Abriendo Android…":"Android cerrado");
    if(pantalla&&(!s.visible||s.fase!=="lista")&&ampliada())
      void reducirPantalla().catch(()=>{});
    pintarAhora(s);
    if(campo&&(!s.visible||s.sesion!==campo.sesion||(!guardando&&(!vigenteCampo(campo,s)||!posicionCampo()))))cerrarCampo();
  }
  const unsub=controller.suscribir(actualizar);
  const toolbar=mountEmulatorControls(botones,{
    state:{
      read:()=>{
        const s=controller.estado(), listo=s.visible&&s.fase==="lista"&&!s.ocupada;
        return {enabled:{back:listo,fullscreen:listo,reload:listo&&!!s.modelo?.paquete}};
      },
      subscribe:fn=>controller.suscribir(fn),
    },
    actions:{back:()=>operar(async()=>{await guardarCampo();await controller.ordenar(controller.estado().sesion,"atras");},"Android no respondió.") ,
      fullscreen:pantalla?alternarPantalla:null, reload:recargar?pedirRecursos:null},
  },{existing:{back:atras,fullscreen:pantalla,reload:recargar},reportStatus:texto=>{error=texto;actualizar();}});
  async function operar(fn,fallo) {
    if(pending||disposing)return;
    pending=true;error="";actualizar();
    try {await fn();}
    catch {error=fallo;}
    finally {pending=false;if(!disposing)actualizar();}
  }
  async function pedirRecursos() {
    const s=controller.estado(), archivo=await elegirRecursos();
    if(!archivo)return;
    const actual=controller.estado();
    if(!actual.visible||actual.fase!=="lista"||s.sesion!==actual.sesion) {
      error="No se actualizaron los recursos: la sesión cambió.";
      actualizar();
      return;
    }
    await operar(async()=>{
      await controller.ordenar(s.sesion,"recursos",{archivo});
      error="Recursos actualizados sin reiniciar.";
    },"No se pudieron actualizar los recursos de esta APK.");
  }
  async function abrirReferencia(ref) {
    if(pending||disposing||controller.estado().ocupada)throw Error("Android está ocupado.");
    pending=true;error="";actualizar();
    try {
      const copia=reiniciar?referenciaReinicio(ref):null;
      const modelo=await controller.abrir(referenciaConIdioma(ref));
      if(!disposing)referenciaActiva=copia;
      return modelo;
    } catch(e) {error="No se pudo abrir Android.";throw e;}
    finally {pending=false;if(!disposing)actualizar();}
  }
  abrir.addEventListener("click",()=>void operar(async()=>{
    const ref=await obtenerReferencia();
    if(disposing)return;
    const copia=reiniciar?referenciaReinicio(ref):null;
    await controller.abrir(referenciaConIdioma(ref));
    if(!disposing)referenciaActiva=copia;
  },"No se pudo abrir Android."),{signal:listeners.signal});
  reiniciar?.addEventListener("click",event=>{
    if(!event.isTrusted||reiniciar.disabled)return;
    const ref=referenciaActiva;
    if(ref?.perfil&&idioma?.valor()){
      error="El perfil invitado experimental no combina idioma: elige Predeterminado o restablece el perfil.";
      actualizar();return;
    }
    cerrarCampo();void operar(()=>controller.abrir(referenciaConIdioma(ref)),"No se pudo reiniciar la misma APK.");
  },{signal:listeners.signal});
  cerrar.addEventListener("click",()=>void operar(async()=>{
    referenciaActiva=null;cerrarCampo();
    await controller.cerrar();
  },"No se confirmó el cierre."),{signal:listeners.signal});
  // Un toque al lienzo no debe disparar blur antes de saber qué vista se
  // pulsó. Así una sola operación guarda el texto y después entrega el clic.
  const conservarFocoAntesDeOrden=event=>{
    if(campo&&event.isPrimary&&event.button===0&&!event.target?.closest?.(".apkc-controles-marco,.apkc-selector-marco-compacto,.apkc-locale-guardado"))event.preventDefault();
  };
  botones.addEventListener("pointerdown",conservarFocoAntesDeOrden,{signal:listeners.signal});
  function pulsarCanvas(event){
    const s=controller.estado();
    if(!event.isTrusted||event.button!==0||pending||s.ocupada||!s.visible||canvas.hidden||!dibujo||modeloDibujado!==s.modelo)return;
    const punto=()=>{
      const bounds=canvas.getBoundingClientRect();
      if(!bounds.width||!bounds.height||!dibujo)return null;
      return {x:(event.clientX-bounds.left)*dibujo.ancho/bounds.width,y:(event.clientY-bounds.top)*dibujo.alto/bounds.height};
    };
    const p=punto();if(!p)return;
    if(menu?.visible()){pedirMenu("atras");return;}
    // La capa modal consume el toque incluso cuando no hay zona accionable.
    // No se usa el hit-test de Activity ni se abre un campo que esté debajo.
    if(dialogoModeloAndroid(s.modelo)||dibujo.modelo?.dialogoVista){
      const modal=objetivoDialogoAndroid(dibujo,p);
      if(!dialogos||!dibujo.valida||!modal||modal.zona?.editable)return;
      const vista=modal.zona?.id||modal.cancelar;
      const limites=dibujo.dialogo?.limites;
      if(modal.zona&&(!limites||p.x<limites.x||p.y<limites.y||
          p.x>=limites.x+limites.ancho||p.y>=limites.y+limites.alto))return;
      if(!dialogoAutorizaAccion(s.modelo,vista))return;
      cerrarCampo();
      void operar(()=>controller.ordenar(s.sesion,"dialogo",{vista,actividad:s.modelo.actividad,
        paquete:s.modelo.paquete}),"Android no respondió al diálogo.");
      return;
    }
    const editable=entrada&&campoGuardadoEnPunto(dibujo,s.modelo,p.x,p.y);
    if(editable&&!campo){abrirCampo(event,p.x,p.y);return;}
    if(editable?.campo&&campo?.vista===editable.campo.vista){entrada.focus({preventScroll:true});return;}
    const vista=editable?null:vistaEnPunto(dibujo,p.x,p.y);
    if(!campo&&!vista)return;
    void operar(async()=>{
      await guardarCampo(); // si falla o caduca, NO se envía el clic
      const actual=controller.estado(),q=punto();
      if(!q||actual.sesion!==s.sesion||modeloDibujado!==actual.modelo)return;
      if(editable){
        const ahora=campoGuardadoEnPunto(dibujo,actual.modelo,q.x,q.y);
        if(editable.campo&&ahora?.campo?.vista===editable.campo.vista)abrirCampo(event,q.x,q.y);
      }else if(vista&&vistaEnPunto(dibujo,q.x,q.y)===vista){
        if(destinoFilaAndroid(vista))await controller.ordenar(s.sesion,"pulsar-fila",{
          vista,actividad:actual.modelo.actividad,paquete:actual.modelo.paquete,modelo:actual.modelo});
        else await controller.ordenar(s.sesion,"pulsar",{vista});
      }
    },"Android no respondió al toque o al texto.");
  }
  const scroll=montarDesplazamientoGuardado(canvas,{
    dibujo:()=>dibujo,estado:controller.estado,pulsar:pulsarCanvas,
    antes:conservarFocoAntesDeOrden,menuVisible:()=>menu?.visible(),
    cambiar:()=>{
      pintarAhora();
      if(campo&&!posicionCampo()){
        // The field left the viewport. Keep its draft through operar's
        // synchronous busy repaint, then commit via the existing lease guard.
        guardando=campo;
        void operar(()=>guardarCampo(),"No se pudo guardar el texto Android.");
      }
    },
    signal:listeners.signal,
  });
  const moverCampo=()=>{
    if(campo&&!guardando&&!posicionCampo()){
      if(!pending&&vigenteCampo(campo)){
        guardando=campo;
        void operar(()=>guardarCampo(),"No se pudo guardar el texto Android.");
      }else cerrarCampo();
    }
  };
  let resizePendiente=false;
  marcoGuardado=montarMarcoGuardado({
    canvas,barra:botones,clave,observar:root,signal:listeners.signal,compacto:marcoFijo,
    controlesExtra:marcoFijo?idiomaCaja:null,etiquetaExtra:"Idioma",
    pantallaModelo:()=>controller.estado().modelo?.pantalla,
    disponible:()=>espacioMarcoGuardado(dom,canvas,{fijo:marcoFijo||ampliada()}),
    ampliar:ampliada,
    alCambiar(){
      scroll.cancelar(); // no entregar un toque con coordenadas del marco anterior
      if(resizePendiente)return;
      resizePendiente=true;
      queueMicrotask(()=>{
        resizePendiente=false;
        if(!disposing&&!listeners.signal.aborted){pintarAhora();moverCampo();}
      });
    },
  });
  // In the fixed phone host, language is an explicit advanced choice. Once
  // selected the visual settings collapse again, reclaiming the guest area;
  // the actual locale still changes only on Open/Restart.
  if(marcoFijo&&idiomaCaja)idiomaCaja.addEventListener("change",()=>{
    const detalles=idiomaCaja.closest(".apkc-selector-marco-compacto");
    if(detalles)detalles.open=false;
  },{signal:listeners.signal});
  doc.defaultView?.addEventListener("scroll",moverCampo,{capture:true,signal:listeners.signal});
  doc.defaultView?.visualViewport?.addEventListener("resize",moverCampo,{signal:listeners.signal});
  doc.defaultView?.visualViewport?.addEventListener("scroll",moverCampo,{signal:listeners.signal});
  const Resize=doc.defaultView.ResizeObserver;
  const observe=Resize?new Resize(()=>{if(!disposing){pintarAhora();moverCampo();}}):null;
  observe?.observe(canvas);
  actualizar();
  return Object.freeze({
    estado:controller.estado,
    abrirReferencia,
    visible:controller.visible,
    dispose(){
      if(disposing)return disposing;
      const finPerfil=perfilControl?.dispose()||Promise.resolve();
      cerrarCampo();listeners.abort();observe?.disconnect();unsub();toolbar.dispose();permisos?.dispose();limitaciones.dispose();registroInvitado.dispose();
      if(pantalla&&ampliada())void reducirPantalla().catch(()=>{});
      dom.remove();
      disposing=Promise.all([controller.destruir(),finPerfil]).then(()=>{});
      return disposing;
    },
  });
}
