import {argumentosPerfilInvitado,perfilInvitadoValido,modeloConfirmaPerfil} from "./perfil-invitado.mjs";
import {preflightPerfilInvitado} from "./preflight-perfil-invitado.mjs";
import { crearOfertaCompartida, materializarArchivoCompartido, retirarArchivoCompartido } from './archivo-compartido.mjs';
import { montarPanelArchivoCompartido } from './panel-archivo-compartido.mjs';
import { montarCampoEditable, posicionarCampoEditable, campoModeloGuardado, textoGuardadoValido } from './campo-editable.js';
import { modeloDeSalida, pintarModelo, nodosAplanados, maxDesplazamiento,
  modeloConMinimos, autorizaFilaGuardada } from './vendor/vista-previa.js';
import { oyenteEnPunto, editableEnPunto, textoEditableDe } from './interaccion.js';
import { crearHost } from './host.js';
import { crearControlLocaleApp, argumentosLocaleApp, localeAppValido } from './locale-app.js';
import { crearControlMarco } from './pantalla-marco.js';
import { crearControlPermisosSimulados, argumentosPermisosAlAbrir, permisoVirtualEditable, guardarPermisosVirtuales, olvidarPermisosVirtuales, restaurarPermisosVirtuales } from './permisos-simulados.mjs';
import { montarAndroidPredeterminado, actualizarRecursosEnSesion, objetivoDialogoAndroid, montarRegistroInvitadoAndroid, destinoFilaAndroid, dialogoModeloAndroid, dialogoAutorizaAccion } from './shared-emulator.mjs';
import { identidadInstalada, listarInstaladas, guardarInstalada, abrirInstalada, conInventario, iconosDeInventario } from './instaladas.mjs';

import { crearMenuApp, menuAutorizaItem } from './menu-app.js';
import { crearControlMetodoExacto } from './metodo-exacto.js';

import { montarBotonReproductor, montarLienzoReproductor, montarMenuReproductor } from "./android-reproductor.mjs";

const controlesCanonicos = {
  atras: {id: "atrasAndroid", disabled: true},
  reiniciar: {id: "reiniciar", disabled: true},
  energia: {id: "cerrar", idTexto: "energia-texto", etiqueta: "Encender",
    titulo: "Encender el emulador", "aria-pressed": "false", disabled: true},
  ultima: {id: "abrirUltima", disabled: true},
  completa: {id: "completa", idTexto: "completa-texto", "aria-pressed": "false"},
};
for (const ancla of document.querySelectorAll("[data-apkc-control]")) {
  const clave = ancla.dataset.apkcControl;
  ancla.replaceWith(montarBotonReproductor(ancla, clave, controlesCanonicos[clave]));
}
const marcoCanonico = document.getElementById("marco");
montarLienzoReproductor(marcoCanonico, {id: "vista-previa", estado: "estado"});
const menuCanonico = document.querySelector("[data-apkc-menu]");
const {boton: botonMenuCanonico} = montarMenuReproductor(menuCanonico, marcoCanonico, {
  control: "menuAndroid", lista: "menuAndroidItems",
}, {disabled: true});
botonMenuCanonico.setAttribute("aria-label", "Menú de la app Android");
menuCanonico.replaceWith(botonMenuCanonico);

const $ = id => document.getElementById(id);
const parametros = new URLSearchParams(location.search);
const modoCompartido = parametros.get('superficie') === '1';
// Ocultar un iframe no cambia visibilityState de su documento. Solo el
// contenedor Android del espacio de trabajo puede pausar este panel.
const panelTrabajo = parametros.get('panel') === '1' &&
  window.frameElement?.parentElement?.id === 'panel-android' ? window.frameElement.parentElement : null;
const androidVisible = () => !document.hidden && !panelTrabajo?.hidden;
let titularCompartido = null;
const permisoInicial = $('permisoAlmacen'), reusarPermisos = $('reusarPermisos');
const guardarPermisos = $('guardarPermisos'), olvidarPermisos = $('olvidarPermisos');
let permisoProximaApertura = null;
function pintarEleccionPermisos() {
  permisoInicial.checked = permisoProximaApertura === 'todos';
  reusarPermisos.checked = permisoProximaApertura === 'guardados';
}
for (const [caja, tipo] of [[permisoInicial, 'todos'], [reusarPermisos, 'guardados']]) {
  caja.addEventListener('change', evento => {
    if (evento.isTrusted && !ocupado && !ultimo && !modoCompartido)
      permisoProximaApertura = caja.checked ? tipo : null;
    pintarEleccionPermisos();
  });
}
pintarEleccionPermisos();
guardarPermisos.addEventListener('click', evento => {
  if (!evento.isTrusted || modoCompartido || ocupado || !host.activo() || !ultimo || !apkActiva?.hash) return;
  let guardado = false;
  try {
    guardado = guardarPermisosVirtuales(localStorage, apkActiva.hash, modelo?.paquete, modelo?.ejecucion?.permisosSimulados);
  } catch { /* Safari/private mode can deny storage access */ }
  status(guardado ? 'Permisos guardados solo para esta APK. Elige restaurarlos al volver a abrirla.'
    : 'No se pudieron guardar los permisos virtuales de esta APK.');
});
olvidarPermisos.addEventListener('click', evento => {
  if (!evento.isTrusted || modoCompartido || ocupado || !host.activo() || !ultimo || !apkActiva?.hash) return;
  let borrado = false;
  try {
    borrado = olvidarPermisosVirtuales(localStorage, apkActiva.hash, modelo?.paquete);
  } catch { /* Storage can be denied in a restricted browser context. */ }
  status(borrado ? 'Permisos guardados olvidados. Los de esta sesión no cambian.'
    : 'No hay decisión guardada para esta APK o no se pudo borrar.');
});
const localeApp = crearControlLocaleApp($('config-locale'));
const canvas = $('vista-previa'), marco = $('marco'), estado = $('estado'), registro = $('registro');
const registroInvitado = modoCompartido ? null : montarRegistroInvitadoAndroid($('registro-invitado-host'));
const limiteAPK = 128 * 1024 * 1024;
const entradaLocal = globalThis.crypto?.randomUUID?.() || String(Date.now()) + '-' + Math.random().toString(36).slice(2);
const rutaAPK = '/laboratorio/entrada.apk';
const rutaInicio = '/laboratorio/inicio-' + entradaLocal + '.json';
let rutaRom = null; // snapshot separado por SHA-256 de la APK, solo origen seguro
let modelo = null, pintado = null, ocupado = false, sesion = 0, ultimo = null;
let ultimaApertura = null, ultimaInstalada = null, apkActiva = null, consultaBiblioteca = 0;
let verificandoApkActiva = false;
const CLAVE_ULTIMA = 'apkc-emulador:ultima-apk-v1';
let desplazamiento = 0, campo = null, epoca = 0;
const textoAndroid = $('texto');
let esperaEdicion = null;
const intervaloEdicion = 120;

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
let panelArchivo = null, ofertaArchivoActual = null;
let epocaVisibilidadArchivo = 0, selloArchivoRetirado = null;
const host = crearHost(log, () => { limpiarArchivo(); marcarApkActiva(null); });
function revocarOfertaArchivo(oferta) {
  if (!oferta || oferta.selloArchivo === selloArchivoRetirado) return Promise.resolve();
  selloArchivoRetirado = oferta.selloArchivo;
  return retirarArchivoCompartido(oferta,{pedir:host.pedir});
}
function limpiarArchivo(revocar = false) {
  const oferta = ofertaArchivoActual;
  ofertaArchivoActual = null;
  panelArchivo?.limpiar();
  if (revocar && oferta && host.activo())
    void revocarOfertaArchivo(oferta).catch(()=>{});
}
if (!modoCompartido) {
  const portalArchivo = document.createElement('div');
  portalArchivo.className = 'apkc-archivo-anfitrion';
  estado.before(portalArchivo);
  panelArchivo = montarPanelArchivoCompartido(portalArchivo, {
    materializar: (oferta, {signal}) => {
      const epocaVisibilidad = epocaVisibilidadArchivo;
      const vigenteArchivo = () => androidVisible() && epocaVisibilidad === epocaVisibilidadArchivo &&
        ofertaArchivoActual?.selloArchivo === oferta.selloArchivo;
      const exigirVigente = () => { if (!vigenteArchivo()) throw Error('La oferta ya no está disponible.'); };
      return materializarArchivoCompartido(oferta, {signal, pedir: async orden => {
        exigirVigente();
        const respuesta = await host.pedir(orden);
        exigirVigente();
        return respuesta;
      }}).then(archivo => { exigirVigente(); return archivo; });
    },
    retirar: oferta => {
      if (ofertaArchivoActual?.selloArchivo === oferta.selloArchivo) ofertaArchivoActual = null;
      return revocarOfertaArchivo(oferta);
    },
  });
}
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
      limpiarArchivo(true);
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
      status('Método actualizado en esta sesión. Tu APK no cambió.');
    } catch (e) {
      if (turno === epoca) status('No se cambió el método: ' + e.message);
    }
  });
}
const permisosApp = crearControlPermisosSimulados($('config-permisos'), cambiarPermisoApp);
function actualizarPermisosApp() {
  permisosApp.actualizar(sesion, modelo?.paquete, modelo?.ejecucion?.permisosSimulados, ocupado);
}
const menuApp = crearMenuApp($('menuAndroid'), $('menuAndroidItems'), {
  abrir: () => { if (!ocupado) void ordenConGuarda(m => !m?.dialogoVista, '--menu'); },
  cerrar: () => { if (!ocupado) void ordenConGuarda(m => m?.ejecucion?.menu?.abierto === true, '--atras'); },
  pulsar: id => { if (!ocupado) void ordenConGuarda(m => m?.ejecucion?.menu?.abierto === true && menuApp.tiene(id), '--menu-item', id); },
});
// Preserve the resting appearance during transient WASM work, not the
// functionality: native disabled and the session ownership checks stay in force.
function conservarAspectoDuranteTurno(id, disponible) {
  $(id).toggleAttribute('data-turno-android', ocupado && disponible);
}
function disponibilidadBarraAndroid() {
  const activa = !modoCompartido;
  return {
    back: activa && !!modelo && host.activo(),
    restart: activa && !verificandoApkActiva && !!fichaApkActiva(true),
    openLast: activa && (!!ultimaApertura || !!ultimaInstalada),
    reload: activa && !!ultimo && !!modelo?.paquete && host.activo(),
  };
}
function actualizarMenuApp() {
  const puedeAbrir = !modoCompartido && !!modelo && host.activo() && !modelo.dialogoVista;
  conservarAspectoDuranteTurno('menuAndroid', puedeAbrir);
  menuApp.actualizar(modelo?.ejecucion?.menu, puedeAbrir, ocupado);
}
const cambiosControlAndroid = new Set();
function controles() {
  const instaladasDisponibles = $('instaladas').options.length >= 2;
  const instaladaSeleccionada = !!$('instaladas').value;
  const disponible = disponibilidadBarraAndroid();
  conservarAspectoDuranteTurno('abrir', true);
  conservarAspectoDuranteTurno('instaladas', instaladasDisponibles);
  conservarAspectoDuranteTurno('abrirInstalada', instaladaSeleccionada);
  conservarAspectoDuranteTurno('atrasAndroid', disponible.back);
  conservarAspectoDuranteTurno('reiniciar', disponible.restart);
  conservarAspectoDuranteTurno('abrirUltima', disponible.openLast);
  conservarAspectoDuranteTurno('recargarRecursos', disponible.reload);
  $('abrir').disabled = ocupado;
  $('instaladas').disabled = ocupado || !instaladasDisponibles;
  $('abrirInstalada').disabled = ocupado || !instaladaSeleccionada;
  actualizarPermisosApp();
  metodoExacto.actualizar();
  permisoInicial.disabled = reusarPermisos.disabled = modoCompartido || ocupado || !!ultimo;
  olvidarPermisos.disabled = modoCompartido || ocupado || !ultimo || !apkActiva?.hash || !modelo?.paquete;
  guardarPermisos.disabled = modoCompartido || ocupado || !ultimo || !apkActiva?.hash ||
    !modelo?.ejecucion?.permisosSimulados?.declarados?.some(p => permisoVirtualEditable(modelo.paquete,
      modelo.ejecucion.permisosSimulados, p?.nombre));
  actualizarMenuApp();
  const encendido = ocupado || !!ultimo;
  const energia = $('cerrar');
  const etiqueta = encendido ? 'Apagar' : 'Encender';
  $('energia-texto').textContent = etiqueta;
  energia.setAttribute('aria-label', etiqueta + ' el emulador');
  energia.setAttribute('aria-pressed', String(encendido));
  canvas.setAttribute('aria-busy', String(ocupado));
  for (const avisar of cambiosControlAndroid) avisar();
}
function marcarApkActiva(ficha) {
  apkActiva = ficha;
  for (const opcion of $('instaladas').options) {
    if (!opcion.dataset.etiqueta) continue;
    const etiqueta = opcion.value === ficha?.hash ? 'En ejecución · ' + opcion.dataset.etiqueta : opcion.dataset.etiqueta;
    if (opcion.text !== etiqueta) opcion.text = etiqueta;
  }
  const aviso = $('apk-activa');
  const texto = ficha ? 'En ejecución: ' + ficha.archivo + (ficha.hash ? ' · ' + ficha.hash.slice(0, 8) : '') : '';
  if (aviso.textContent !== texto) aviso.textContent = texto;
}
async function refrescarInstaladas() {
  const consulta = ++consultaBiblioteca;
  const fichas = await listarInstaladas();
  if (consulta !== consultaBiblioteca) return;
  const select = $('instaladas'), actual = select.value;
  select.replaceChildren(new Option(fichas.length ? 'Elige una APK' : 'Sin APKs instaladas', ''),
    ...fichas.map(f => {
      const etiqueta = fichas.some(otra => otra !== f && otra.paquete === f.paquete) ?
        `${f.paquete} · ${f.archivo} · ${f.sha256.slice(0, 8)}` : f.etiqueta;
      const opcion = new Option(etiqueta, f.sha256);
      opcion.dataset.etiqueta = etiqueta;
      return opcion;
    }));
  if (fichas.some(f => f.sha256 === actual)) select.value = actual;
  marcarApkActiva(apkActiva);
  let guardado;
  try { guardado = localStorage.getItem(CLAVE_ULTIMA); } catch { /* memoria solo */ }
  ultimaInstalada = fichas.find(f => f.sha256 === guardado)?.sha256 || null;
  controles();
}
function negro() {
  const d = Math.min(2, devicePixelRatio || 1);
  canvas.width = Math.max(1, Math.round(canvas.clientWidth * d));
  canvas.height = Math.max(1, Math.round(canvas.clientHeight * d));
  const ctx = canvas.getContext('2d');
  ctx.fillStyle = '#000'; ctx.fillRect(0, 0, canvas.width, canvas.height);
  canvas.dataset.nodos = ''; delete canvas.dataset.sesion; delete canvas.dataset.instanciasSesion;
  visorAndroid.limpiar();
  pintado = null;
  actualizarMenuApp();
}
function pintar() {
  if (!androidVisible()) return;
  if (!modelo) { negro(); return; }
  pintado = visorAndroid.pintar(modeloConMinimos(modelo), {
    ancho: canvas.clientWidth, alto: canvas.clientHeight, desplazamiento,
  });
  colocarCampo();
}
const pantallaMarco = crearControlMarco($('config-pantalla'), ajustarMarco);
function ajustarMarco() {
  if (!androidVisible()) return;
  // Solo cambia la superficie de pintura: el worker y el modelo Android no se reinician.
  const {ancho, alto} = pantallaMarco.medida();
  const disponible = marco.parentElement.getBoundingClientRect();
  const estilo = getComputedStyle(marco);
  const dx = parseFloat(estilo.paddingLeft) + parseFloat(estilo.paddingRight) + 2;
  const dy = parseFloat(estilo.paddingTop) + parseFloat(estilo.paddingBottom) + 2;
  const factor = Math.max(0.01, Math.min((disponible.width - dx - 2) / ancho,
    (disponible.height - dy - 2) / alto));
  marco.style.width = `${Math.floor(ancho * factor + dx)}px`;
  marco.style.height = `${Math.floor(alto * factor + dy)}px`;
  pintar();
}
new ResizeObserver(ajustarMarco).observe(marco.parentElement);
function vigente(turno) { if (turno !== epoca) throw Error('Operación cancelada'); }
async function ejecutar(argv, turno, {menuOpcional=false}={}) {
  const esOrdenViva = argv[0] === 'preview' && argv.includes('--sesion');
  // El volcado se produce desde la misma máquina viva; no se repiten los clics.
  if (esOrdenViva && rutaRom && !argv.includes('--avanzar') && !argv.includes('--permiso-virtual')) argv = [...argv,'--guardar-rom',rutaRom];
  const epocaVisibilidad = epocaVisibilidadArchivo, androidVisibleAlEnviar = androidVisible();
  const r = await host.pedir({ tipo: 'ejecutar', argv });
  vigente(turno);
  const m = modeloDeSalida(r.consola);
  if (r.codigo !== 0) {
    // A missing guest callback is an explicit, non-fatal answer.
    if (menuOpcional && r.codigo === 2 && m?.actividad && m.paquete === modelo?.paquete &&
        m.actividad === modelo?.actividad &&
        m.ejecucion?.error === m.actividad+' no tiene onCreateOptionsMenu(Menu): no hay menú de opciones que abrir')
      return null;
    throw Error('APKC devolvió ' + r.codigo + ': ' + String(r.consola || r.error || '').slice(0, 1000));
  }
  if (!m) throw Error('La ejecución no devolvió un modelo de pantalla compatible');
  if (esOrdenViva && panelArchivo) {
    const visibleParaArchivo = androidVisibleAlEnviar && androidVisible() && epocaVisibilidad === epocaVisibilidadArchivo;
    const oferta = m.ejecucion?.archivoCompartido?.id === r.ofertaArchivo?.id &&
      crearOfertaCompartida(r.ofertaArchivo, {
      sesion:String(sesion), selloArchivo:r.selloArchivo,
    });
    if (!visibleParaArchivo) {
      limpiarArchivo(true);
      if (oferta && host.activo()) void revocarOfertaArchivo(oferta).catch(()=>{});
    } else if (oferta && oferta.selloArchivo !== selloArchivoRetirado) {
      ofertaArchivoActual = oferta;
      panelArchivo.ofrecer(oferta);
    } else limpiarArchivo();
  }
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
  if (modoCompartido) return; // la superficie optativa no ofrece reloj ni gestos de sesión
  if (pulso !== null || avanceReloj || ocupado || visorAndroid.puntero.actual()?.datos?.tactil || !androidVisible() || relojSuspendido ||
      !host.activo() || modelo?.ejecucion?.relojPendiente !== true) {
    if (!avanceReloj && pulso === null) marcaReloj = null;
    return;
  }
  if (marcaReloj === null) marcaReloj = performance.now();
  pulso = setTimeout(() => {
    pulso = null;
    if (ocupado || !androidVisible() || !host.activo() || modelo?.ejecucion?.relojPendiente !== true) { marcaReloj = null; return; }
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
async function trabajo(fn, titular = null) {
  if (modoCompartido && !titular) return;
  if (modoCompartido && (titular !== titularCompartido || ocupado))
    throw Error('La superficie compartida no tiene el turno Android.');
  if (ocupado) return;
  ocupado = true; controles(); detenerReloj();
  const anterior = epoca;
  // No perder una pulsación por un latido en curso; esperar esa única orden antes de enviar otra.
  if (avanceReloj) await avanceReloj;
  if (anterior !== epoca) return; // apagado/cancelación durante la espera
  const turno = ++epoca;
  relojSuspendido = false;
  try { return await fn(turno); }
  catch (e) {
    if (turno === epoca) {
      relojSuspendido = true;
      status('Error: ' + e.message);
      if (!host.activo()) { modelo = null; pintar(); }
    }
    if (titular) throw e;
  } finally { if (turno === epoca) { ocupado = false; controles(); programarReloj(); } }
}
function presentar(m, silencioso = false) {
  const cambiaActividad = modelo?.actividad !== m.actividad;
  if (modelo && cambiaActividad) { desplazamiento = 0; visorAndroid.puntero.cancelar(); cerrarCampo(); }
  // El lienzo del laboratorio representa el área cliente, no un SystemUI simulado.
  modelo = { ...m, decorSistema: false };
  registroInvitado?.actualizar({sesion:String(sesion),modelo});
  actualizarPermisosApp(); actualizarMenuApp();
  desplazamiento = Math.min(desplazamiento, maxDesplazamiento(modelo));
  pintar();
  if (!silencioso || cambiaActividad) status(`${m.paquete || 'APK'} · ${m.aproximado === false ? 'modelo' : 'modelo aproximado'} · ${m.actividad || ''}`);
  canvas.dataset.sesion = String(sesion);
}
// La entrada HTML es el mismo campo que se ve dibujado, no un formulario al lado.
function colocarCampo() {
  if (!campo) return false;
  const visible = posicionarCampoEditable(textoAndroid, canvas, pintado, campo);
  textoAndroid.style.visibility = visible ? '' : 'hidden';
  return visible;
}
function cerrarCampo() {
  clearTimeout(esperaEdicion);
  esperaEdicion = null;
  campo = null;
  editorTexto.cerrar();
}
function extraerTexto() {
  const actual=campo, valor=actual?.borrador;
  cerrarCampo();
  return actual && actual.sesion === sesion && actual.actividad === modelo?.actividad && valor !== actual.valor
    ? ['--escribir',actual.id+'/'+valor] : [];
}
function abrirCampo(r, valor, dialogo = false, origenX) {
  const id=dialogo ? r.id : r.idRef;
  if (campo?.id === id && campo.dialogo === dialogo) { textoAndroid.focus({preventScroll:true}); return; }
  campo={id,valor,borrador:valor,dialogo,tipo:r.tipo,recurso:r.id,sesion,actividad:modelo?.actividad};
  if (!colocarCampo()) { cerrarCampo(); return; }
  editorTexto.abrir({valor, pista:r.pista, etiqueta:r.pista || 'Editar texto del APK', origenX});
}
function cambiarCampo(valor) {
  const actual = campo;
  if (!actual) return;
  actual.borrador = valor;
  clearTimeout(esperaEdicion);
  esperaEdicion = setTimeout(() => {
    esperaEdicion = null;
    void entregarEdicionEnVivo(actual,valor);
  },intervaloEdicion);
}
async function entregarEdicionEnVivo(actual, valor) {
  // Comparte la única ranura de operaciones de fondo con el reloj. Una
  // pulsación espera esta ESCRITURA en trabajo() y manda el último borrador
  // antes del botón, sin cerrar o deshabilitar el control nativo mientras se teclea.
  while (avanceReloj) await avanceReloj;
  if (modoCompartido || !androidVisible() || ocupado || !host.activo() ||
      campo !== actual || actual.borrador !== valor || actual.valor === valor ||
      actual.sesion !== sesion || actual.actividad !== modelo?.actividad) return;
  const turno = epoca;
  avanceReloj = (async () => {
    try {
      presentar(await ejecutar(['preview','--sesion',String(sesion),'--escribir',actual.id+'/'+valor],turno),true);
      if (campo === actual) actual.valor = valor;
    } catch(e) {
      if (turno === epoca) status('Error: '+e.message);
    } finally {
      avanceReloj = null;
      programarReloj();
    }
  })();
}
const editorTexto = montarCampoEditable(textoAndroid, {
  activo: () => !!campo,
  cambiar: cambiarCampo,
  confirmar: () => { void orden(); canvas.focus({preventScroll:true}); },
  cancelar: () => { cerrarCampo(); canvas.focus({preventScroll:true}); },
  perderFoco: () => { if (!ocupado) void orden(); },
});
window.addEventListener('scroll',()=>{if(campo)colocarCampo();},true);
window.visualViewport?.addEventListener('resize',()=>{if(campo)colocarCampo();});
window.visualViewport?.addEventListener('scroll',()=>{if(campo)colocarCampo();});
async function arrancar(file, yaInstalada = false, titular = null, bytesComprobados = null) {
  const idiomaArranque = titular?argumentosLocaleApp(titular.locale):localeApp.argumentos();
  const perfilArranque=argumentosPerfilInvitado(titular?.perfil||"");
  return trabajo(async turno => {
    // Capturar una elección explícita antes de cualquier await y consumirla incluso si la APK falla.
    const modoPermisosAlAbrir = modoCompartido ? null
      : permisoProximaApertura === 'guardados' && reusarPermisos.checked ? 'guardados'
      : permisoProximaApertura === 'todos' && permisoInicial.checked ? 'todos' : null;
    permisoProximaApertura = null;
    pintarEleccionPermisos();

    limpiarArchivo(true);
    // No conserva una pantalla que pertenezca a otro APK, tampoco si el nuevo es inválido.
    marcarApkActiva(null); modelo = null; desplazamiento = 0; ultimo = null; rutaRom = null; observadas.clear(); pendientesEntrada.clear(); cerrarCampo(); pintar();
    if (typeof file === 'function') {
      try { file = await file(); }
      catch (e) { if (turno === epoca) host.cerrar(e.message); throw e; }
    }
    vigente(turno);
    status('Abriendo ' + file.name + '…');
    if (!/\.apk$/i.test(file.name) || file.size === 0 || file.size > limiteAPK) {
      host.cerrar(); throw Error('Selecciona un APK de hasta 128 MiB');
    }
    const bytes = bytesComprobados ?? new Uint8Array(await file.arrayBuffer()); vigente(turno);
    if (bytes[0] !== 0x50 || bytes[1] !== 0x4b || bytes[2] !== 3 || bytes[3] !== 4) {
      host.cerrar(); throw Error('El archivo no contiene una cabecera ZIP válida');
    }
    let nonceIconos = "";
    try {
      await host.abrir(); vigente(turno);
      await host.pedir({ tipo: 'cerrar-sesion' }); vigente(turno);
      await host.pedir({ tipo: 'montar', ruta: rutaAPK, datos: bytes }); vigente(turno);
      // El worker de Studio recuerda la ruta en preview clásico y abre la sesión
      // persistente en la primera orden. El primer modelo se publica desde esa sesión.
      let rom = [], romGuardada = {}, hash = null, identidad = null, avisoBiblioteca = '';
      let permisosIniciales = [];
      if (globalThis.isSecureContext && globalThis.crossOriginIsolated && globalThis.crypto?.subtle) {
        hash = Array.from(new Uint8Array(await crypto.subtle.digest('SHA-256',bytes)),b=>b.toString(16).padStart(2,'0')).join('');
        rutaRom = '/laboratorio/rom-' + hash + '.json';
        const guardada = await host.pedir({tipo:'leer',ruta:rutaRom}); vigente(turno);
        if (guardada.bytes?.length) {
          romGuardada = JSON.parse(new TextDecoder().decode(guardada.bytes));
          if (!romGuardada || typeof romGuardada !== 'object' || Array.isArray(romGuardada))
            throw Error('El estado guardado del APK no es válido.');
        }
        const estatico = await ejecutar(['preview', '--sin-ejecutar', ...perfilArranque, rutaAPK], turno);
        if (modoPermisosAlAbrir === 'todos') {
          permisosIniciales = argumentosPermisosAlAbrir(estatico.paquete, estatico.permisosSimulados);
          if (!permisosIniciales.length) avisoBiblioteca = 'Esta APK no declara almacenamiento virtual configurable';
        } else if (modoPermisosAlAbrir === 'guardados') {
          try {
            permisosIniciales = restaurarPermisosVirtuales(localStorage, hash, estatico.paquete, estatico.permisosSimulados);
          } catch { /* Default to no grant if storage is unavailable. */ }
        }
        try { identidad = identidadInstalada(estatico, file.name); }
        catch (e) { avisoBiblioteca = e.message; }
        let fichas = [];
        try { fichas = await listarInstaladas(); }
        catch (e) { avisoBiblioteca = 'Biblioteca local no disponible: ' + e.message; }
        vigente(turno);
        let iconos = [];
        if (!perfilArranque.length && typeof crypto.randomUUID === 'function') {
          const candidatos = await iconosDeInventario(fichas,
            identidad && {...identidad, sha256:hash, bytes:bytes.length, datos:bytes});
          vigente(turno);
          if (candidatos.length) {
            nonceIconos = crypto.randomUUID().replaceAll('-', '');
            try {
              await host.pedir({tipo:'iconos-locales-preparar', nonce:nonceIconos,
                iconos:candidatos.map(({sha256, datos}) => ({sha256, datos}))});
              iconos = candidatos;
            } catch { /* An unavailable icon transport leaves the catalog usable. */ }
            vigente(turno);
          }
        }
        await host.pedir({tipo:'montar', ruta:rutaInicio, datos:new TextEncoder().encode(
          JSON.stringify(conInventario(romGuardada, fichas, identidad, iconos)))});
        vigente(turno);
        rom = ['--rom', rutaInicio];
        if (iconos.length) rom.push('--iconos-locales', nonceIconos);
      }
      await ejecutar(['preview', ...permisosIniciales, ...idiomaArranque, ...perfilArranque, ...rom, rutaAPK], turno);
      sesion++;
      const m = await ejecutar(['preview', '--sesion', String(sesion)], turno);
      ultimo = file; presentar(m); marcarApkActiva({hash, archivo: file.name});
      ultimaApertura = {file, yaInstalada, idioma: idiomaArranque[1] || ""};
      if (identidad && hash && !yaInstalada) {
        try {
          await guardarInstalada(bytes, identidad, hash);
          vigente(turno);
          yaInstalada = true;
        }
        catch (e) { avisoBiblioteca ||= 'No se pudo guardar en la biblioteca local: ' + e.message; }
      }
      if (turno === epoca && identidad && hash && yaInstalada) {
        ultimaApertura.yaInstalada = true;
        try { localStorage.setItem(CLAVE_ULTIMA, hash); } catch { /* disponible en memoria */ }
        try { await refrescarInstaladas(); }
        catch (e) { avisoBiblioteca ||= 'Biblioteca local no disponible: ' + e.message; }
      }
      if (turno === epoca && avisoBiblioteca) status(estado.textContent + ' · ' + avisoBiblioteca);
      if (turno === epoca && rom.length)
        await host.pedir({tipo:'limpiar', ruta:rutaInicio}).catch(e => log(e.message));
    } catch (e) { if (turno === epoca) host.cerrar(e.message); throw e; }
    finally {
      if (nonceIconos && host.activo() && turno === epoca)
        await host.pedir({tipo:'iconos-locales-limpiar', nonce:nonceIconos}).catch(() => {});
    }
  }, titular);
}
async function aplicarPermisoVirtual(ficha,nombre,conceder,turno,vigente) {
  if (!vigente() || !host.activo() || ficha.sesion !== sesion || ficha.paquete !== modelo?.paquete ||
    typeof conceder !== 'boolean' ||
    !permisoVirtualEditable(ficha.paquete,modelo.ejecucion?.permisosSimulados,nombre))
    throw Error('El permiso no pertenece a la sesión Android activa.');
  const ordenVirtual = ficha.paquete + ':' + nombre + '=' + (conceder ? '1' : '0');
  const nuevo = await ejecutar(['preview', '--sesion', String(ficha.sesion), '--permiso-virtual', ordenVirtual], turno);
  if (!vigente() || ficha.sesion !== sesion || nuevo?.paquete !== ficha.paquete)
    throw Error('La sesión Android cambió durante el permiso.');
  presentar(nuevo,true);
  return modelo;
}
async function cambiarPermisoApp(ficha,nombre,conceder) {
  await trabajo(turno=>aplicarPermisoVirtual(ficha,nombre,conceder,turno,()=>turno===epoca));
}
function orden(...args) { return ordenConGuarda(() => true, ...args); }
async function ordenConGuarda(permitida, ...args) {
  const origen = modelo?.actividad;
  await trabajo(async turno => {
    if (!modelo || modelo.actividad !== origen || !permitida(modelo)) return;
    const tipos = [...pendientesEntrada];
    const texto = extraerTexto();
    const entradas = comandosEntrada();
    if (!texto.length && !entradas.length && !args.length) return;
    presentar(await ejecutar(['preview', '--sesion', String(sesion), ...entradas, ...texto, ...args], turno));
    for (const tipo of tipos) { observadas.add(tipo); pendientesEntrada.delete(tipo); }
    if (args[0] === '--menu' && !menuApp.visible()) status('La app no publicó un menú de opciones.');
  });
}
async function elegir(e) {
  if (!pintado?.valida || ocupado) return;
  if (menuApp.visible()) { void ordenConGuarda(m => m?.ejecucion?.menu?.abierto === true, '--atras'); return; }
  const punto = visorAndroid.punto(e);
  if (!punto) return;
  const x = punto.x;
  let y = punto.y;
  const modal = objetivoDialogoAndroid(pintado, punto);
  if (modal) {
    const z = modal.zona;
    if (z?.editable) {
      if (campo && (campo.id !== z.id || !campo.dialogo)) await orden();
      abrirCampo(z,z.texto || '',true,e.clientX);
    } else if(z) await orden('--pulsar',z.id);
    else if(modal.cancelar) await orden('--pulsar',modal.cancelar);
    else if(campo) await orden();
    return; // modal: nunca atraviesa la capa hacia vistas de la actividad
  }
  if (y >= pintado.alto - (pintado.decor?.abajo || 0)) return;
  y -= pintado.decor?.arriba || 0;
  let r = editableEnPunto(pintado.modelo, pintado.ancho, pintado.alto, x, y, desplazamiento, 0, pintado.rects);
  if (r) {
    if (campo && (campo.id !== r.idRef || campo.dialogo)) await orden();
    const n = nodosAplanados(pintado?.modelo).map(v => v.nodo).find(n => n?.idRef === r.idRef && n.tipo === r.tipo && n.id === r.id);
    const capturas = (modelo.ejecucion?.capturas || []).filter(c =>
      ['TextView.setText', 'usuario.escribir'].includes(c.origen) && (c.idRef || c.id) === r.idRef && typeof c.texto === 'string');
    abrirCampo(r,capturas.length ? capturas.at(-1).texto : textoEditableDe(r,n),false,e.clientX);
    return;
  }
  r = oyenteEnPunto(pintado.modelo, pintado.ancho, pintado.alto, x, y, desplazamiento, 0, pintado.rects);
  if (r) await orden('--pulsar', r.idRef);
  else if (campo) await orden();
}
const gestosAndroid = {
  admite: e => !!modelo && !ocupado && e.isPrimary,
  admiteMover: () => !ocupado,
  preparar(e) {
    // Evita que el blur inicie otra orden antes del toque al botón Android.
    if (campo) e.preventDefault();
    const datos = {base:desplazamiento};
    if (!menuApp.visible() && pintado?.valida && !pintado.modelo?.dialogoVista) {
      const bounds=canvas.getBoundingClientRect();
      const px=(e.clientX-bounds.left)*pintado.ancho/bounds.width;
      const py=(e.clientY-bounds.top)*pintado.alto/bounds.height-(pintado.decor?.arriba||0);
      const r=oyenteEnPunto(pintado.modelo,pintado.ancho,pintado.alto,px,py,desplazamiento,0,pintado.rects);
      const n=r && nodosAplanados(pintado.modelo).map(v=>v.nodo).find(n=>n?.idRef===r.idRef);
      if(n?.tactil && (r.idRef.startsWith('vista-dinamica-') || r.idRef.startsWith('vista-codigo-'))) {
        datos.tactil={ref:r.idRef, fx:Math.max(0,Math.min(1,(px-r.x)/r.ancho)), fy:Math.max(0,Math.min(1,(py-r.y)/r.alto)), sx:pintado.ancho/bounds.width/pintado.escala,sy:pintado.alto/bounds.height/pintado.escala};
        detenerReloj();
      }
    }
    return datos;
  },
  mover(_e, g, _dx, dy) {
    if (!menuApp.visible() && !g.datos.tactil && !pintado?.modelo?.dialogoVista) {
      desplazamiento = Math.max(0, Math.min(maxDesplazamiento(modelo), g.datos.base - dy / (pintado?.escala || 1)));
      pintar();
    }
  },
  soltar(e) { observarEntrada(e.pointerType,e); },
  arrastrar(e, g) {
    const t = g.datos.tactil;
    if (!t) return false;
    orden('--arrastrar',`${t.ref}:${(e.clientX-g.x)*t.sx}:${(e.clientY-g.y)*t.sy}:${t.fx}:${t.fy}:${Math.max(1,Math.min(10000,Math.round(e.timeStamp-g.inicio)))}`);
    return true;
  },
  pulsar: elegir,
  despues() {
    if (!ocupado && !campo && pendientesEntrada.size) void orden();
    programarReloj();
  },
  cancelar: programarReloj,
  tecla(e) {
    // Solo se anuncia la fuente si el teclado llegó al canvas. No se fabrica KeyEvent.
    if (e.key === 'Tab' || menuApp.visible()) return;
    observarEntrada('keyboard',e);
    if (!ocupado && pendientesEntrada.size) orden();
  },
  admiteRueda: () => !!modelo && !ocupado,
  rueda(e) {
    if (menuApp.visible() || pintado?.modelo?.dialogoVista) return;
    desplazamiento = Math.max(0, Math.min(maxDesplazamiento(modelo), desplazamiento + e.deltaY / (pintado?.escala || 1)));
    pintar();
  },
};
const entradaApk = $('apk');
function abrirArchivoElegido() {
  const archivo = entradaApk.files[0];
  if (!archivo) return;
  entradaApk.value = '';
  void arrancar(archivo);
}
$('abrir').onclick = () => entradaApk.click();
entradaApk.onchange = abrirArchivoElegido;
$('instaladas').onchange = controles;
$('abrirInstalada').onclick = () => {
  const hash = $('instaladas').value;
  if (!ocupado && hash) arrancar(() => abrirInstalada(hash), true);
};
marco.ondragover = e => e.preventDefault();
marco.ondrop = e => { e.preventDefault(); const f = e.dataTransfer.files[0]; if (f && !ocupado) arrancar(f); };
function abrirUltima() {
  if (ocupado) return;
  if (ultimaApertura) return arrancar(ultimaApertura.file, ultimaApertura.yaInstalada);
  else if (ultimaInstalada) {
    const hash = ultimaInstalada;
    return arrancar(() => abrirInstalada(hash), true);
  }
}
function fichaApkActiva(soloApariencia = false) {
  if (modoCompartido || (!soloApariencia && ocupado) || !host.activo() || !modelo?.paquete ||
      !ultimo || ultimaApertura?.file !== ultimo || !/^[a-f0-9]{64}$/.test(apkActiva?.hash || '')) return null;
  return {sesion, generacion:host.generacion(), paquete:modelo.paquete, hash:apkActiva.hash,
    file:ultimo, yaInstalada:ultimaApertura.yaInstalada, idiomaEnUso:ultimaApertura.idioma};
}
function fichaIdiomaActivo() {
  const ficha = fichaApkActiva(), idioma = localeApp.argumentos()[1] || '';
  return ficha && ficha.idiomaEnUso !== idioma ? {...ficha, idioma} : null;
}
async function conBytesActivos(obtenerFicha, motivo, alAbrir) {
  const ficha = obtenerFicha();
  if (!ficha || verificandoApkActiva) return;
  verificandoApkActiva = true;
  controles();
  const vigente = () => {
    const actual = obtenerFicha();
    return actual && Object.keys(ficha).every(k => ficha[k] === actual[k]);
  };
  try {
    const bytes = new Uint8Array(await ficha.file.arrayBuffer());
    if (!vigente()) return;
    const digest = Array.from(new Uint8Array(await crypto.subtle.digest('SHA-256', bytes)),
      b=>b.toString(16).padStart(2,'0')).join('');
    if (!vigente()) return;
    if (digest !== ficha.hash) throw Error('El archivo original ya no coincide con la APK activa.');
    alAbrir?.();
    await arrancar(ficha.file, ficha.yaInstalada, null, bytes);
  } catch (e) {
    if (vigente()) status(motivo + ': ' + e.message);
  } finally {
    verificandoApkActiva = false;
    controles();
  }
}
function aplicarIdiomaActivo() {
  return conBytesActivos(fichaIdiomaActivo, 'No se cambió el idioma', () => { opciones.open = false; });
}
function reiniciarActivo() {
  return conBytesActivos(fichaApkActiva, 'No se reinició');
}
function apagarActivo() {
  detenerReloj(); epoca++; ocupado = false; host.cerrar(); modelo = null; ultimo = null; desplazamiento = 0;
  cerrarCampo(); pintar();
  status(ultimaApertura || ultimaInstalada ? 'Emulador apagado. Puedes volver a abrir la última APK.' : 'Emulador apagado. Abre o arrastra un archivo.');
  controles();
}
function alternarEnergia() {
  if (modoCompartido) return;
  if (!ocupado && !ultimo) return abrirUltima();
  return apagarActivo();
}
const opciones = $('opciones'), resumenOpciones = opciones.querySelector('summary');
// The settings panel is positioned below the whole toolbar, which can wrap
// at any viewport width. Bound the panel, not the document or the canvas.
const barraOpciones = opciones.closest('.previa-controles');
function ajustarOpciones() {
  if (!opciones.open || !barraOpciones) return;
  const abajo = barraOpciones.getBoundingClientRect().bottom;
  opciones.style.setProperty('--previa-opciones-alto', Math.max(32, Math.floor(innerHeight - abajo - 8)) + 'px');
}
opciones.addEventListener('toggle', ajustarOpciones);
$('config-locale').addEventListener('change', controles);
window.addEventListener('resize', ajustarOpciones);
if (barraOpciones) new ResizeObserver(ajustarOpciones).observe(barraOpciones);
async function aplicarRecargaLocal(f,permiso,turno,misma) {
  if (!misma()) throw Error('La sesión cambió.');
  if (!f || !/\.apk$/i.test(f.name) || f.size === 0 || f.size > 16 * 1024 * 1024)
    throw Error('Selecciona una APK reconstruida de hasta 16 MiB.');
  return actualizarRecursosEnSesion(permiso, {vigente: misma, obtener: () => f.arrayBuffer(),
    aplicar: async (ficha, datos, comprobar) => {
      vigente(turno);
      const r = await host.pedir({tipo:'recarga-recursos-local', sesion:ficha.sesion, paquete:ficha.paquete, datos});
      vigente(turno);
      const m = modeloDeSalida(r.consola);
      if (r.codigo !== 0 || m?.paquete !== permiso.paquete ||
          Number(r.instanciasSesion) !== Number(canvas.dataset.instanciasSesion)) {
        let detalle = '';
        try { detalle = JSON.parse(String(r.consola || '').trim().split('\n').at(-1)).error; } catch {}
        throw Error(detalle || 'El emulador no confirmó el cambio en la misma sesión.');
      }
      comprobar();
      presentar(m, true);
      return modelo;
    },
  });
}
function elegirApkDeRecursos(raiz) {
  // This chooser belongs to the host; the shared toolbar never reads OPFS.
  return new Promise(resolve => {
    const input=raiz.ownerDocument.createElement('input');
    input.type='file';
    input.accept='.apk,application/vnd.android.package-archive';
    input.hidden=true;
    const terminar=()=>{const archivo=input.files[0]??null;input.remove();resolve(archivo);};
    input.addEventListener('change',terminar,{once:true});
    input.addEventListener('cancel',terminar,{once:true});
    raiz.append(input);
    try {input.click();} catch {terminar();}
  });
}
let permisoRecarga = null;
function pedirRecargaLocal() {
  if (!modelo?.paquete || !ultimo || ocupado || !host.activo()) return;
  // Opening a chooser is not authorization for a different APK/session.
  permisoRecarga = {sesion, paquete:modelo.paquete, archivo:ultimo};
  $('apkRecursos').click();
}
$('apkRecursos').onchange = () => {
  const input = $('apkRecursos'), f = input.files[0], permiso = permisoRecarga;
  input.value = '';
  permisoRecarga = null;
  if (!f || !permiso) return;
  const misma = () => permiso.sesion === sesion && permiso.paquete === modelo?.paquete &&
    permiso.archivo === ultimo && host.activo();
  if (!misma()) { status('No se actualizaron los recursos: la sesión cambió.'); return; }
  opciones.open = false;
  void trabajo(async turno => {
    if (!misma()) return;
    try {
      limpiarArchivo(true);
      await aplicarRecargaLocal(f,permiso,turno,misma);
      status('Recursos actualizados sin reiniciar. La APK de la biblioteca no se reemplazó.');
    } catch (e) {
      if (turno === epoca) status('No se actualizaron los recursos: ' + e.message);
    }
  });
};
$('verRegistro').onclick = () => {
  const panel = $('registro-panel');
  opciones.open = false;
  panel.hidden = false;
  panel.open = true;
  panel.querySelector('summary').focus();
};
$('registro-panel').addEventListener('toggle', e => { if (!e.target.open) e.target.hidden = true; });
document.addEventListener('pointerdown', e => { if (!opciones.contains(e.target)) opciones.open = false; });
document.addEventListener('keydown', e => {
  if (e.key !== 'Escape') return;
  if (opciones.open) { opciones.open = false; resumenOpciones.focus(); }
  else if (menuApp.visible()) {
    e.preventDefault();
    if (!ocupado) void ordenConGuarda(m => m?.ejecucion?.menu?.abierto === true, '--atras');
  }
  else if ($('registro-panel').open) { $('registro-panel').open = false; resumenOpciones.focus(); }
  else if (!document.fullscreenElement && document.body.classList.contains('previa-expandida')) {
    document.body.classList.remove('previa-expandida'); sincronizarCompleta();
  }
});
function sincronizarCompleta() {
  const activa = !!document.fullscreenElement || document.body.classList.contains('previa-expandida');
  const etiqueta = activa ? 'Salir de pantalla completa' : 'Pantalla completa';
  $('completa').setAttribute('aria-pressed', String(activa));
  $('completa').setAttribute('aria-label', etiqueta);
  $('completa-texto').textContent = etiqueta;
}
document.addEventListener('fullscreenchange', sincronizarCompleta);
async function alternarCompleta() {
  if (document.fullscreenElement) {
    try { await document.exitFullscreen(); } catch { log('El navegador no pudo salir de pantalla completa.'); }
  } else if (document.body.classList.contains('previa-expandida')) {
    document.body.classList.remove('previa-expandida');
  } else {
    try { await document.documentElement.requestFullscreen(); }
    catch { document.body.classList.add('previa-expandida'); log('Vista expandida dentro de la página.'); }
  }
  sincronizarCompleta();
}
// Both hosts use the same toolbar, but only this host owns the session.
const fullscreen = $('completa');
const visorAndroid = montarAndroidPredeterminado({canvas, visor:{pintar:pintarModelo}, gestos:gestosAndroid,
  raizControles:fullscreen.parentElement, controles:{
    state: {
      read: () => {
        const disponible = disponibilidadBarraAndroid();
        const reabrible = !!ultimaApertura || !!ultimaInstalada;
        return {enabled: {
          back: !ocupado && disponible.back,
          restart: !ocupado && disponible.restart,
          openLast: !ocupado && disponible.openLast,
          power: !modoCompartido && (ocupado || !!ultimo || reabrible),
          fullscreen: !modoCompartido,
          reload: !ocupado && disponible.reload,
          locale: !verificandoApkActiva && !!fichaIdiomaActivo(),
        }};
      },
      subscribe(avisar) {
        cambiosControlAndroid.add(avisar);
        return () => cambiosControlAndroid.delete(avisar);
      },
    },
    actions: {back: () => orden('--atras'), restart: reiniciarActivo, openLast: abrirUltima,
      power: alternarEnergia, fullscreen: alternarCompleta, reload: pedirRecargaLocal, locale: aplicarIdiomaActivo},
  }, interfaz:{existing: {back: $('atrasAndroid'), restart: $('reiniciar'), openLast: $('abrirUltima'),
  power: $('cerrar'), fullscreen, reload: $('recargarRecursos'), locale: $('aplicarIdiomaActivo')}, reportStatus: status, interruptPower:true},
});
// El único dibujo activo viene del pintor de Studio.
let androidEstabaVisible = androidVisible();
function sincronizarVisibilidadAndroid() {
  const visible = androidVisible();
  if (visible === androidEstabaVisible) return;
  androidEstabaVisible = visible;
  if (visible) { ajustarMarco(); programarReloj(); }
  else {
    epocaVisibilidadArchivo++;
    limpiarArchivo(true);
    if(campo && !ocupado) void orden();
    detenerReloj();
  }
}
document.addEventListener('visibilitychange', sincronizarVisibilidadAndroid);
const visibilidadPanel = panelTrabajo && new MutationObserver(sincronizarVisibilidadAndroid);
visibilidadPanel?.observe(panelTrabajo, {attributes:true, attributeFilter:['hidden']});
window.addEventListener('pagehide', () => {
  visibilidadPanel?.disconnect(); detenerReloj(); epoca++; host.cerrar('Página cerrada');
});
ajustarMarco(); controles();
refrescarInstaladas().catch(e => log('Biblioteca local no disponible: ' + e.message));
if (modoCompartido) void prepararSuperficieCompartida();
// Después de la recarga de aislamiento, el documento puede recibir un archivo
// antes de que termine de evaluar este módulo. El gesto no se vuelve a emitir.
else abrirArchivoElegido();

async function prepararSuperficieCompartida() {
  for (const id of ['abrir','abrirInstalada','abrirUltima','atrasAndroid','cerrar','reiniciar','menuAndroid','completa','opciones','marco']) {
    const pieza = $(id);
    pieza.hidden = true;
    pieza.inert = true;
  }
  const root = $('superficie-compartida');
  root.hidden = false;
  const propia = ficha => ficha === titularCompartido && ficha.identidad &&
    host.activo() && ficha.identidad.generacion === host.generacion() &&
    ficha.identidad.sesion === sesion && apkActiva?.hash === ficha.hash && ultimo?.name === ficha.identidad.archivo;
  const exige = ficha => {
    if (!propia(ficha)) throw Error('No se pudo verificar la sesión de esta APK.');
  };
  // The token binds the selected immutable bytes, profile and current APK.
  // Neither the live Worker nor its OPFS is used during preflight.
  const preparados=new WeakMap();
  async function prepararPerfil({referencia,perfil,sesion:control,modelo:vista,signal}){
    const ficha=titularCompartido;
    if(!perfilInvitadoValido(perfil)||!ficha||ficha.control!==control||
       !propia(ficha)||referencia?.hash!==ficha.hash||modelo!==vista||
       modelo?.configuracion?.locale!=="default")throw Error("APK o idioma obsoleto.");
    const archivo=ultimo,bytes=new Uint8Array(await archivo.arrayBuffer());
    signal.throwIfAborted();
    const hash=Array.from(new Uint8Array(await crypto.subtle.digest("SHA-256",bytes)),b=>b.toString(16).padStart(2,"0")).join("");
    if(!propia(ficha)||hash!==ficha.hash||modelo!==vista)throw Error("Los bytes activos cambiaron.");
    await preflightPerfilInvitado(bytes,perfil,vista.paquete,signal);
    signal.throwIfAborted();
    if(!propia(ficha)||modelo!==vista)throw Error("La sesión Android cambió durante la comprobación.");
    const prueba=Object.freeze({});
    preparados.set(prueba,{hash,perfil,archivo,bytes,paquete:vista.paquete});
    return Object.freeze({hash,perfil,prueba});
  }
  function capaSinPulsos(dibujo,x,y) {
    if (!dibujo?.valida || dibujo.modelo?.dialogoVista || dibujo.modelo?.ejecucion?.menu?.abierto) return null;
    const arriba = dibujo.decor?.arriba || 0, abajo = dibujo.decor?.abajo || 0;
    if (y < arriba || y >= dibujo.alto-abajo) return null;
    const {modelo:m,ancho,alto,rects} = dibujo;
    if (editableEnPunto(m,ancho,alto,x,y-arriba,0,0,rects)) return null;
    return oyenteEnPunto(m,ancho,alto,x,y-arriba,0,0,rects)?.idRef ?? null;
  }
  try {
    const {montarSuperficieAndroid} = await import('./android-superficie.mjs');
    const panel = montarSuperficieAndroid($('montaje-compartido'), {
      clave:'laboratorio-compartido',
      prepararPerfil,
      locale:true,
      marcoFijo:true,
      pantallaCompleta:true,
      edicionTexto:true,
      dialogos:true,
      adaptarMenu:crearMenuApp,
      adaptarPermisos:crearControlPermisosSimulados,
      elegirRecursos:()=>elegirApkDeRecursos($('montaje-compartido')),
      obtenerReferencia:()=>({hash:$('instaladas').value || ultimaInstalada}),
      // An installed digest identifies immutable bytes. Never reopen a newly
      // selected APK or an alias to whatever was built after this session.
      referenciaReinicio:ref=>/^[0-9a-f]{64}$/.test(ref?.hash ?? '')?Object.freeze({hash:ref.hash}):null,
      pintar:(c,m,tam)=>pintarModelo(c,modeloConMinimos({...m,decorSistema:false}),tam),
      vistaEnPunto:capaSinPulsos,
      transporte:{
        abrir({sesion:control,referencia,signal}) {
          const hash = referencia?.hash;
          if (titularCompartido || ocupado || ultimo || host.activo() || !/^[0-9a-f]{64}$/.test(hash ?? ''))
            throw Error('Selecciona una APK instalada o cierra la sesión anterior.');
          const locale=referencia?.locale;
          if(!localeAppValido(locale))throw Error('Idioma Android no admitido.');
          const perfil=referencia?.perfil??"";
          if(!perfilInvitadoValido(perfil)||perfil&&locale)throw Error('Perfil/idioma Android no admitido.');
          const preparada=referencia?.prueba?preparados.get(referencia.prueba):null;
          if((perfil||referencia?.prueba)&&(!preparada||preparada.hash!==hash||preparada.perfil!==perfil))
            throw Error('Falta comprobación de los mismos bytes.');
          const ficha = {control,hash,locale,perfil,identidad:null,apertura:null};
          titularCompartido = ficha;
          ficha.apertura = (async()=>{
            try {
              signal.throwIfAborted();
              if(preparada)await arrancar(preparada.archivo,true,ficha,preparada.bytes);
              else await arrancar(()=>abrirInstalada(hash),true,ficha);
            } finally {
              if (host.activo() && ultimo && apkActiva?.hash === hash)
                ficha.identidad = {generacion:host.generacion(),sesion,archivo:ultimo.name};
            }
            exige(ficha);
            if(modelo?.configuracion?.locale!==(locale||"default"))throw Error('El invitado no confirmó el idioma.');
            if(perfil&&!modeloConfirmaPerfil(modelo,perfil))throw Error('El invitado no confirmó el perfil.');
            return modelo;
          })();
          return ficha.apertura;
        },
        orden({sesion:control,accion,datos,signal}) {
          const ficha = titularCompartido;
          if (!ficha || ficha.control !== control) throw Error('Control Android ajeno.');
          const vista = datos?.vista, origen = modelo;
          return trabajo(async turno => {
            signal.throwIfAborted();
            exige(ficha);
            if (accion === 'modelo') return modelo;
            if (!modelo || origen!==modelo) throw Error('El modelo Android cambió.');
            if (accion === 'permiso-virtual') {
              const permiso={sesion:ficha.identidad.sesion,paquete:modelo?.paquete};
              return aplicarPermisoVirtual(permiso,datos?.nombre,datos?.conceder,turno,
                ()=>!signal.aborted&&propia(ficha));
            }
            if (accion === 'recursos' && modelo?.paquete) {
              const permiso={sesion:ficha.identidad.sesion,paquete:modelo.paquete};
              const misma=()=>!signal.aborted&&propia(ficha)&&modelo?.paquete===permiso.paquete;
              return aplicarRecargaLocal(datos?.archivo,permiso,turno,misma);
            }
            let args;
            if (accion === 'atras') args=['--atras'];
            else if (accion === 'dialogo') {
              if (datos?.paquete!==modelo.paquete || datos?.actividad!==modelo.actividad ||
                  !dialogoAutorizaAccion(modelo,vista)) throw Error('El diálogo Android cambió.');
              args=['--pulsar',vista];
            }
            else if (accion === 'escribir') {
              const c=!dialogoModeloAndroid(modelo)&&campoModeloGuardado(modelo,vista);
              if(!c||c.actividad!==datos?.actividad||c.tipo!==datos?.tipo||c.recurso!==datos?.recurso||
                 c.valor!==datos?.esperado||!textoGuardadoValido(datos?.texto))throw Error('El campo Android cambió.');
              args=['--escribir',c.vista+'/'+datos.texto];
            }
            else if (accion === 'menu' && !dialogoModeloAndroid(modelo) && !modelo.ejecucion?.menu?.abierto)
              args=['--menu'];
            else if (accion === 'menu-item' && !dialogoModeloAndroid(modelo) && menuAutorizaItem(modelo.ejecucion?.menu,vista))
              args=['--menu-item',vista];
            else if (accion === 'pulsar-fila' && !dialogoModeloAndroid(modelo) && !modelo.ejecucion?.menu?.abierto &&
              datos.modelo===modelo && datos.actividad===modelo.actividad && datos.paquete===modelo.paquete &&
              destinoFilaAndroid(vista) && autorizaFilaGuardada(modelo,vista)) args=['--pulsar',vista];
            else if (accion === 'pulsar' && !destinoFilaAndroid(vista) && !dialogoModeloAndroid(modelo) && !modelo.ejecucion?.menu?.abierto &&
              typeof vista === 'string' && vista.length>0 && vista.length<=160 && !vista.startsWith('dialogo/') &&
              nodosAplanados(modelo).some(v=>v.nodo?.idRef===vista)) args=['--pulsar',vista];
            else throw Error('Acción no disponible en la superficie compartida.');
            const nuevo = await ejecutar(['preview','--sesion',String(ficha.identidad.sesion),...args],turno,
              {menuOpcional:accion === 'menu'});
            exige(ficha);
            if (nuevo) presentar(nuevo,true);
            return modelo;
          },ficha);
        },
        async cerrar({sesion:control}) {
          const ficha = titularCompartido;
          if (!ficha || ficha.control !== control) return;
          await ficha.apertura?.catch(()=>{});
          if (titularCompartido !== ficha) return;
          if (propia(ficha)) apagarActivo();
          else if (host.activo()) throw Error('No se confirmó qué sesión se puede cerrar.');
          else if (ultimo) apagarActivo(); // caída del dueño; no queda Worker que cerrar
          titularCompartido = null;
        },
      },
    });
    const comunicarVisibilidad = () => panel.visible(androidVisible());
    document.addEventListener('visibilitychange',comunicarVisibilidad);
    if (panelTrabajo) {
      const visibilidad = new MutationObserver(comunicarVisibilidad);
      visibilidad.observe(panelTrabajo, {attributes:true, attributeFilter:['hidden']});
      window.addEventListener('pagehide', () => visibilidad.disconnect(), {once:true});
    }
    panel.visible(androidVisible());
    window.addEventListener('pagehide',e=>{if (!e.persisted) void panel.dispose().catch(()=>{});});
  } catch (error) {status(error.message);}
}
