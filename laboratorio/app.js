import { modeloDeSalida, pintarModelo, nodosAplanados, maxDesplazamiento,
  modeloConMinimos } from './vendor/vista-previa.js';
import { oyenteEnPunto, editableEnPunto, textoEditableDe, controlDialogoEnPunto } from './interaccion.js';
import { crearHost } from './host.js';
import { crearControlMetodoExacto } from './metodo-exacto.js';

const $ = id => document.getElementById(id);
const canvas = $('vista-previa'), marco = $('marco'), estado = $('estado'), registro = $('registro');
const limiteAPK = 128 * 1024 * 1024;
const rutaAPK = '/laboratorio/entrada.apk';
let rutaRom = null; // snapshot separado por SHA-256 de la APK, solo origen seguro
let modelo = null, pintado = null, ocupado = false, sesion = 0, ultimo = null;
let desplazamiento = 0, campo = null, gesto = null, epoca = 0;
let pulso = null, avanceReloj = null, relojSuspendido = false;
const cadenciaReloj = 50;
let marcaReloj = null;
const maxAvanceReloj = 1000; // catch-up acotado por respuesta; nunca al reactivar una pestaña oculta
// Fuentes virtuales de esta sesión, no enumeración de hardware del equipo.
const idsEntrada = {mouse:1,touch:2,pen:3,keyboard:4};
let observadas = new Set(), pendientesEntrada = new Set();
canvas.tabIndex = 0;
function observarEntrada(tipo, e) {
  if (e.isTrusted && modelo && !ocupado && Object.hasOwn(idsEntrada,tipo) && !observadas.has(tipo)) pendientesEntrada.add(tipo);
}
function comandosEntrada() {
  return [...pendientesEntrada].flatMap(tipo=>['--input-device',`set:${idsEntrada[tipo]}:${tipo}`]);
}
function log(s) { registro.textContent = (registro.textContent + '\n' + String(s)).slice(-16000); }
function status(s) { estado.textContent = s; log(s); }
const host = crearHost(log);
let deshacerExacto = null;
const botonDeshacerExacto = $('deshacerMetodoExacto');
function fichaMetodoExacto(anterior) {
  const paquete = modelo?.paquete;
  const instancia = Number(canvas.dataset.instanciasSesion);
  if (!paquete || !ultimo || !host.activo() || !Number.isSafeInteger(instancia) || instancia < 1) return null;
  const ficha = {sesion, paquete, instancia, archivo: ultimo, generacion: host.generacion()};
  if (anterior && Object.keys(ficha).some(k => anterior[k] !== ficha[k])) return null;
  return ficha;
}
const metodoExacto = crearControlMetodoExacto($('config-metodo-exacto'),
  anterior => ocupado && !anterior ? null : fichaMetodoExacto(anterior), cambiarMetodoExacto);
async function cambiarMetodoExacto(ficha, firma, archivo) {
  if (!fichaMetodoExacto(ficha)) { status('La sesión de la app cambió.'); return; }
  await trabajo(async turno => {
    if (!fichaMetodoExacto(ficha)) return;
    try {
      if (!/\.dex$/i.test(archivo.name) || archivo.size === 0 || archivo.size > 2 * 1024 * 1024)
        throw Error('Selecciona un archivo .dex de hasta 2 MiB.');
      if (!firma.startsWith('L' + ficha.paquete.replaceAll('.', '/') + '/') ||
          !/^L[^;]+;\/[^(/]+\([^)]*\).+$/.test(firma))
        throw Error('Indica la firma DEX completa de un método de esta app.');
      const datos = await archivo.arrayBuffer();
      vigente(turno);
      if (!fichaMetodoExacto(ficha)) throw Error('La sesión de la app cambió.');
      const r = await host.pedir({tipo:'metodo-exacto-local', sesion:ficha.sesion,
        instancia:ficha.instancia, paquete:ficha.paquete, firma, datos});
      vigente(turno);
      const nuevo = modeloDeSalida(r.consola);
      if (r.codigo !== 0 || nuevo?.paquete !== ficha.paquete ||
          r.instanciasSesion !== ficha.instancia || !fichaMetodoExacto(ficha)) {
        let detalle = '';
        try {
          const lineas = String(r.consola || '').trim().split('\n');
          const fallo = JSON.parse(lineas.at(-1));
          detalle = fallo.ejecucion?.error || fallo.error;
        } catch {}
        throw Error(detalle || 'El emulador no confirmó el cambio en la misma sesión.');
      }
      presentar(nuevo, true);
      deshacerExacto = {ficha, firma};
      status('Método actualizado en esta sesión. Tu APK no cambió.');
    } catch (e) {
      if (turno === epoca) status('No se cambió el método: ' + e.message);
    }
  });
}

botonDeshacerExacto.addEventListener('click', async e => {
  if (!e.isTrusted || ocupado || !deshacerExacto) return;
  const revision = deshacerExacto;
  if (!fichaMetodoExacto(revision.ficha)) { deshacerExacto = null; controles(); return; }
  await trabajo(async turno => {
    const {ficha, firma} = revision;
    if (deshacerExacto !== revision || !fichaMetodoExacto(ficha)) return;
    try {
      const r = await host.pedir({tipo:'metodo-exacto-deshacer', sesion:ficha.sesion,
        instancia:ficha.instancia, paquete:ficha.paquete, firma});
      vigente(turno);
      const nuevo = modeloDeSalida(r.consola);
      if (r.codigo !== 0 || nuevo?.paquete !== ficha.paquete || r.instanciasSesion !== ficha.instancia || !fichaMetodoExacto(ficha)) {
        let detalle='';
        try { const fallo=JSON.parse(String(r.consola||'').trim().split('\n').at(-1)); detalle=fallo.ejecucion?.error || fallo.error; } catch {}
        throw Error(detalle || 'El emulador no confirmó la revisión vigente.');
      }
      presentar(nuevo, true);
      deshacerExacto = null;
      status('Código anterior restaurado; se conserva el estado actual de la app.');
    } catch (e) {
      if (turno === epoca) { deshacerExacto=null; status('No se deshizo el método: '+e.message); }
    }
  });
});
function controles() {
  $('abrir').disabled = ocupado;
  $('permisoAlmacen').disabled = ocupado || !!ultimo;
  $('reiniciar').disabled = ocupado || !ultimo;
  // No se permite una segunda carga durante el arranque; apagar sí cancela el worker.
  $('cerrar').disabled = !ocupado && !ultimo && !modelo;
  canvas.setAttribute('aria-busy', String(ocupado));
  metodoExacto.actualizar();
  if (deshacerExacto && !fichaMetodoExacto(deshacerExacto.ficha)) deshacerExacto=null;
  botonDeshacerExacto.disabled=ocupado || !deshacerExacto;
  botonDeshacerExacto.title=deshacerExacto ? deshacerExacto.firma : "No hay cambio de código pendiente de deshacer";
}
function negro() {
  const d = Math.min(2, devicePixelRatio || 1);
  canvas.width = Math.max(1, Math.round(canvas.clientWidth * d));
  canvas.height = Math.max(1, Math.round(canvas.clientHeight * d));
  const ctx = canvas.getContext('2d');
  ctx.fillStyle = '#000'; ctx.fillRect(0, 0, canvas.width, canvas.height);
  canvas.dataset.nodos = ''; delete canvas.dataset.sesion; delete canvas.dataset.instanciasSesion;
  pintado = null;
}
function pintar() {
  if (!modelo) { negro(); return; }
  pintado = pintarModelo(canvas, modeloConMinimos(modelo), {
    ancho: canvas.clientWidth, alto: canvas.clientHeight, desplazamiento,
  });
}
function ajustarMarco() {
  // Mantiene exactamente la relación de pantalla base de Studio, incluso si la ventana
  // es apaisada. El borde y padding son las reglas originales de .previa-marco.
  const disponible = marco.parentElement.getBoundingClientRect();
  const estilo = getComputedStyle(marco);
  const dx = parseFloat(estilo.paddingLeft) + parseFloat(estilo.paddingRight) + 2;
  const dy = parseFloat(estilo.paddingTop) + parseFloat(estilo.paddingBottom) + 2;
  const factor = Math.max(0.01, Math.min((disponible.width - dx - 2) / 360,
    (disponible.height - dy - 2) / 640));
  marco.style.width = `${Math.floor(360 * factor + dx)}px`;
  marco.style.height = `${Math.floor(640 * factor + dy)}px`;
  pintar();
}
new ResizeObserver(ajustarMarco).observe(marco.parentElement);
function vigente(turno) { if (turno !== epoca) throw Error('Operación cancelada'); }
async function ejecutar(argv, turno) {
  const esOrdenViva = argv[0] === 'preview' && argv.includes('--sesion');
  // El volcado se produce desde la misma máquina viva; no se repiten los clics.
  if (esOrdenViva && rutaRom && !argv.includes('--avanzar')) argv = [...argv,'--guardar-rom',rutaRom];
  const r = await host.pedir({ tipo: 'ejecutar', argv });
  vigente(turno);
  if (r.codigo !== 0) throw Error('APKC devolvió ' + r.codigo + ': ' + String(r.consola || r.error || '').slice(0, 1000));
  const m = modeloDeSalida(r.consola);
  if (!m) throw Error('La ejecución no devolvió un modelo de pantalla compatible');
  if (r.instanciasSesion !== undefined) canvas.dataset.instanciasSesion = String(r.instanciasSesion);
  for (const k of ['avisos', 'errores', 'noSoportado']) {
    if (m.ejecucion?.[k]?.length) log(k + ': ' + JSON.stringify(m.ejecucion[k]).slice(0, 2000));
  }
  return m;
}
// El reloj lo mueve la cola real del intérprete. No se deduce del texto de una app
// ni se fabrica un reloj de Android. Se congela al ocultar el laboratorio.
function detenerReloj() { if (pulso !== null) clearTimeout(pulso); pulso = null; marcaReloj = null; }
function programarReloj() {
  if (pulso !== null || avanceReloj || ocupado || gesto?.tactil || document.hidden || relojSuspendido ||
      !host.activo() || modelo?.ejecucion?.relojPendiente !== true) {
    if (!avanceReloj && pulso === null) marcaReloj = null;
    return;
  }
  if (marcaReloj === null) marcaReloj = performance.now();
  pulso = setTimeout(() => {
    pulso = null;
    if (ocupado || document.hidden || !host.activo() || modelo?.ejecucion?.relojPendiente !== true) { marcaReloj = null; return; }
    const turno = epoca;
    // Compensa el tiempo de la respuesta anterior sin saltos ilimitados.
    const ahora = performance.now();
    const ms = Math.max(1, Math.min(maxAvanceReloj, Math.floor(ahora - (marcaReloj ?? ahora))));
    marcaReloj = ahora;
    avanceReloj = (async () => {
      try { presentar(await ejecutar(['preview', '--sesion', String(sesion), '--avanzar', String(ms)], turno), true); }
      catch (e) { if (turno === epoca) { relojSuspendido = true; status('Error: ' + e.message); } }
      finally { avanceReloj = null; programarReloj(); }
    })();
  }, cadenciaReloj);
}
async function trabajo(fn) {
  if (ocupado) return;
  ocupado = true; controles(); detenerReloj();
  const anterior = epoca;
  // No perder una pulsación por un latido en curso; esperar esa única orden antes de enviar otra.
  if (avanceReloj) await avanceReloj;
  if (anterior !== epoca) return; // apagado/cancelación durante la espera
  const turno = ++epoca;
  relojSuspendido = false;
  try { await fn(turno); }
  catch (e) {
    if (turno === epoca) {
      relojSuspendido = true;
      status('Error: ' + e.message);
      if (!host.activo()) { modelo = null; pintar(); }
    }
  } finally { if (turno === epoca) { ocupado = false; controles(); programarReloj(); } }
}
function presentar(m, silencioso = false) {
  const cambiaActividad = modelo?.actividad !== m.actividad;
  if (modelo && cambiaActividad) { desplazamiento = 0; gesto = null; cerrarCampo(); }
  // El lienzo del laboratorio representa el área cliente, no un SystemUI simulado.
  modelo = { ...m, decorSistema: false };
  desplazamiento = Math.min(desplazamiento, maxDesplazamiento(modelo));
  pintar();
  if (!silencioso || cambiaActividad) status(`${m.paquete || 'APK'} · ${m.aproximado === false ? 'modelo' : 'modelo aproximado'} · ${m.actividad || ''}`);
  canvas.dataset.sesion = String(sesion);
}
function cerrarCampo() { campo = null; $('entrada').hidden = true; }
async function arrancar(file) {
  await trabajo(async turno => {
    // No conserva una pantalla que pertenezca a otro APK, tampoco si el nuevo es inválido.
    modelo = null; desplazamiento = 0; ultimo = null; rutaRom = null; observadas.clear(); pendientesEntrada.clear(); cerrarCampo(); pintar();
    status('Abriendo ' + file.name + '…');
    if (!/\.apk$/i.test(file.name) || file.size === 0 || file.size > limiteAPK) {
      host.cerrar(); throw Error('Selecciona un APK de hasta 128 MiB');
    }
    const bytes = new Uint8Array(await file.arrayBuffer()); vigente(turno);
    if (bytes[0] !== 0x50 || bytes[1] !== 0x4b || bytes[2] !== 3 || bytes[3] !== 4) {
      host.cerrar(); throw Error('El archivo no contiene una cabecera ZIP válida');
    }
    try {
      await host.abrir(); vigente(turno);
      await host.pedir({ tipo: 'cerrar-sesion' }); vigente(turno);
      await host.pedir({ tipo: 'montar', ruta: rutaAPK, datos: bytes }); vigente(turno);
      // El worker de Studio recuerda la ruta en preview clásico y abre la sesión
      // persistente en la primera orden. El primer modelo se publica desde esa sesión.
      const permisos = $('permisoAlmacen').checked ? ['--permiso','android.permission.READ_EXTERNAL_STORAGE','--permiso','android.permission.WRITE_EXTERNAL_STORAGE'] : [];
      let rom = [];
      if (globalThis.isSecureContext && globalThis.crossOriginIsolated && globalThis.crypto?.subtle) {
        const hash = Array.from(new Uint8Array(await crypto.subtle.digest('SHA-256',bytes)),b=>b.toString(16).padStart(2,'0')).join('');
        rutaRom = '/laboratorio/rom-' + hash + '.json';
        const guardada = await host.pedir({tipo:'leer',ruta:rutaRom}); vigente(turno);
        if (guardada.bytes?.length) rom=['--rom',rutaRom];
      }
      await ejecutar(['preview', ...permisos, ...rom, rutaAPK], turno);
      sesion++;
      const m = await ejecutar(['preview', '--sesion', String(sesion)], turno);
      ultimo = file; presentar(m);
    } catch (e) { if (turno === epoca) host.cerrar(e.message); throw e; }
  });
}
async function orden(...args) {
  const origen = modelo?.actividad;
  await trabajo(async turno => {
    if (!modelo || modelo.actividad !== origen) return;
    const tipos = [...pendientesEntrada];
    presentar(await ejecutar(['preview', '--sesion', String(sesion), ...comandosEntrada(), ...args], turno));
    for (const tipo of tipos) { observadas.add(tipo); pendientesEntrada.delete(tipo); }
  });
}
function elegir(e) {
  if (!pintado?.valida || ocupado) return;
  const rect = canvas.getBoundingClientRect();
  const x = (e.clientX - rect.left) * pintado.ancho / rect.width;
  let y = (e.clientY - rect.top) * pintado.alto / rect.height;
  if (pintado.modelo?.dialogoVista) {
    cerrarCampo();
    const z = controlDialogoEnPunto(pintado,x,y);
    if (z?.editable) {
      campo=z.id; $('texto').value=z.texto || '';
      const form=$('entrada'); form.style.left='8px';form.style.right='8px';form.style.top=Math.max(4,Math.min(pintado.alto-40,z.y+z.alto+5))+'px';
      form.hidden=false; $('texto').focus();
    } else if(z) orden('--pulsar',z.id);
    return; // modal: nunca atraviesa la capa hacia vistas de la actividad
  }
  if (y >= pintado.alto - (pintado.decor?.abajo || 0)) return;
  y -= pintado.decor?.arriba || 0;
  let r = editableEnPunto(pintado.modelo, pintado.ancho, pintado.alto, x, y, desplazamiento, 0, pintado.rects);
  if (r) {
    campo = r.idRef;
    const n = nodosAplanados(pintado.modelo).map(v => v.nodo).find(n => n?.idRef === campo);
    const capturas = (modelo.ejecucion?.capturas || []).filter(c =>
      ['TextView.setText', 'usuario.escribir'].includes(c.origen) && (c.idRef || c.id) === campo && typeof c.texto === 'string');
    $('texto').value = capturas.length ? capturas.at(-1).texto : textoEditableDe(r, n);
    const form = $('entrada');
    form.style.left = '8px'; form.style.right = '8px';
    form.style.top = Math.max(4, Math.min(pintado.alto - 40, r.y + (pintado.decor?.arriba || 0) + 10)) + 'px';
    form.hidden = false; $('texto').focus(); return;
  }
  cerrarCampo();
  r = oyenteEnPunto(pintado.modelo, pintado.ancho, pintado.alto, x, y, desplazamiento, 0, pintado.rects);
  if (r) orden('--pulsar', r.idRef);
}
$('entrada').addEventListener('submit', e => {
  e.preventDefault(); const id = campo, valor = $('texto').value; cerrarCampo();
  if (id) orden('--escribir', id + '/' + valor);
});
$('cancelarTexto').onclick = cerrarCampo;
canvas.addEventListener('pointerdown', e => {
  if (!modelo || ocupado || !e.isPrimary) return;
  gesto = { id: e.pointerId, y: e.clientY, x: e.clientX, base: desplazamiento, movido: false, start:e.timeStamp };
  if (pintado?.valida && !pintado.modelo?.dialogoVista) {
    const bounds=canvas.getBoundingClientRect();
    const px=(e.clientX-bounds.left)*pintado.ancho/bounds.width;
    const py=(e.clientY-bounds.top)*pintado.alto/bounds.height-(pintado.decor?.arriba||0);
    const r=oyenteEnPunto(pintado.modelo,pintado.ancho,pintado.alto,px,py,desplazamiento,0,pintado.rects);
    const n=r && nodosAplanados(pintado.modelo).map(v=>v.nodo).find(n=>n?.idRef===r.idRef);
    if(n?.tactil && (r.idRef.startsWith('vista-dinamica-') || r.idRef.startsWith('vista-codigo-'))) {
      gesto.tactil={ref:r.idRef, fx:Math.max(0,Math.min(1,(px-r.x)/r.ancho)), fy:Math.max(0,Math.min(1,(py-r.y)/r.alto)), sx:pintado.ancho/bounds.width/pintado.escala,sy:pintado.alto/bounds.height/pintado.escala};
      detenerReloj();
    }
  }
  try { canvas.setPointerCapture(e.pointerId); } catch (_) { /* sin captura */ }
});
canvas.addEventListener('pointermove', e => {
  if (!gesto || gesto.id !== e.pointerId || ocupado) return;
  if (Math.hypot(e.clientX - gesto.x, e.clientY - gesto.y) > 8) gesto.movido = true;
  if (gesto.movido && !gesto.tactil && !pintado?.modelo?.dialogoVista) {
    desplazamiento = Math.max(0, Math.min(maxDesplazamiento(modelo), gesto.base + (gesto.y - e.clientY) / (pintado?.escala || 1)));
    pintar();
  }
});
canvas.addEventListener('pointerup', e => {
  if (!gesto || gesto.id !== e.pointerId) return;
  const g=gesto; gesto = null;
  observarEntrada(e.pointerType,e);
  if (g.movido && g.tactil) {
    const t=g.tactil;
    orden('--arrastrar',`${t.ref}:${(e.clientX-g.x)*t.sx}:${(e.clientY-g.y)*t.sy}:${t.fx}:${t.fy}:${Math.max(1,Math.min(10000,Math.round(e.timeStamp-g.start)))}`);
    return;
  }
  if (!g.movido) elegir(e);
  if (!ocupado && pendientesEntrada.size) orden();
  programarReloj();
});
canvas.addEventListener('pointercancel', () => {gesto = null;programarReloj();});
canvas.addEventListener('keydown', e => {
  // Solo se anuncia la fuente si el teclado realmente llegó al canvas. No se simula KeyEvent.
  if (e.key === 'Tab') return;
  observarEntrada('keyboard',e);
  if (!ocupado && pendientesEntrada.size) orden();
});
canvas.addEventListener('wheel', e => {
  if (!modelo || ocupado) return;
  e.preventDefault(); if (pintado?.modelo?.dialogoVista) return; desplazamiento = Math.max(0, Math.min(maxDesplazamiento(modelo), desplazamiento + e.deltaY / (pintado?.escala || 1))); pintar();
}, { passive: false });
$('abrir').onclick = () => $('apk').click();
$('apk').onchange = () => { const f = $('apk').files[0]; $('apk').value = ''; if (f) arrancar(f); };
marco.ondragover = e => e.preventDefault();
marco.ondrop = e => { e.preventDefault(); const f = e.dataTransfer.files[0]; if (f && !ocupado) arrancar(f); };
$('reiniciar').onclick = () => { if (ultimo) arrancar(ultimo); };
$('cerrar').onclick = () => {
  detenerReloj(); epoca++; ocupado = false; host.cerrar(); modelo = null; ultimo = null; desplazamiento = 0;
  cerrarCampo(); pintar(); status('Sin APK. Abre o arrastra un archivo.'); controles();
};
$('completa').onclick = async () => {
  try { if (document.fullscreenElement) await document.exitFullscreen(); else await document.documentElement.requestFullscreen(); }
  catch (e) { status('Pantalla completa no disponible: ' + e.message); }
};
// Sin launcher ni reloj sintético: el único dibujo activo viene del pintor de Studio.
document.addEventListener('visibilitychange', () => { if (document.hidden) detenerReloj(); else programarReloj(); });
window.addEventListener('pagehide', () => { detenerReloj(); epoca++; host.cerrar('Página cerrada'); });
ajustarMarco(); controles();
