import {montarDialogoPermisosAndroid} from "./shared-emulator.mjs";

// The package and every enabled permission are supplied by the same live
// preview model. Host capability does not convey any Android/browser access.
const ALCANCE_STORAGE = new Set([
  'android.permission.READ_EXTERNAL_STORAGE',
  'android.permission.WRITE_EXTERNAL_STORAGE',
]);

export function argumentosPermisosAlAbrir(paquete, modelo, elegidos = null) {
  if (!paquete || modelo?.paquete !== paquete || !Array.isArray(modelo.declarados)) return [];
  const declarados = modelo.declarados.filter(p => p?.editable === true && ALCANCE_STORAGE.has(p.nombre));
  return [...new Set(declarados.map(p => p.nombre))]
    .filter(nombre => elegidos === null || elegidos.includes(nombre))
    .flatMap(nombre => ['--permiso', nombre]);
}

export function permisoVirtualEditable(paquete, modelo, nombre) {
  return typeof nombre === 'string' && ALCANCE_STORAGE.has(nombre) &&
    !!paquete && modelo?.paquete === paquete && Array.isArray(modelo.declarados) &&
    modelo.declarados.some(p => p?.nombre === nombre && p.editable === true);
}

// Traducir una única decisión sobre almacenamiento INVITADO a la orden
// que acepta preview. El hospedador debe comprobar además su concesión y
// revisión. No se acepta argv ni se toca Permissions API, USB u OPFS.
export function ordenPermisoVirtualGuardado(modelo,{paquete,nombre,conceder,esperado}={}) {
  const permisos=modelo?.ejecucion?.permisosSimulados;
  if(!paquete||modelo?.paquete!==paquete||
     typeof conceder!=="boolean"||typeof esperado!=="boolean"||conceder===esperado||
     !permisoVirtualEditable(paquete,permisos,nombre))return null;
  const filas=permisos.declarados.filter(p=>p?.nombre===nombre);
  if(filas.length!==1||filas[0].explicito!==esperado)return null;
  // El paquete procede del modelo vivo; tampoco puede alterar el delimitador.
  if(typeof paquete!=="string"||! /^[A-Za-z0-9_]+(?:\.[A-Za-z0-9_]+)+$/.test(paquete))return null;
  return ["--permiso-virtual",paquete+":"+nombre+"="+(conceder?"1":"0")];
}

const clavePermisosGuardados = sha => /^[a-f0-9]{64}$/.test(sha || '')
  ? 'apkc-emulador:permisos-virtuales-v1:' + sha : null;

export function guardarPermisosVirtuales(storage, sha, paquete, modelo) {
  const clave = clavePermisosGuardados(sha);
  if (!clave || !paquete || modelo?.paquete !== paquete || !Array.isArray(modelo.declarados)) return false;
  const concedidos = modelo.declarados.filter(p => p?.explicito === true &&
    permisoVirtualEditable(paquete, modelo, p.nombre)).map(p => p.nombre);
  try {
    storage.setItem(clave, JSON.stringify({ paquete, concedidos: [...new Set(concedidos)] }));
    return true;
  } catch { return false; }
}

export function olvidarPermisosVirtuales(storage, sha, paquete) {
  const clave = clavePermisosGuardados(sha);
  if (!clave || !paquete) return false;
  try {
    const ficha = JSON.parse(storage.getItem(clave));
    if (ficha?.paquete !== paquete) return false;
    storage.removeItem(clave);
    return true;
  } catch { return false; }
}

export function restaurarPermisosVirtuales(storage, sha, paquete, modelo) {
  const clave = clavePermisosGuardados(sha);
  if (!clave || !paquete) return [];
  try {
    const ficha = JSON.parse(storage.getItem(clave));
    if (ficha?.paquete !== paquete || !Array.isArray(ficha.concedidos) ||
        ficha.concedidos.length > ALCANCE_STORAGE.size || !ficha.concedidos.every(p => ALCANCE_STORAGE.has(p))) return [];
    return argumentosPermisosAlAbrir(paquete, modelo, ficha.concedidos);
  } catch { return []; }
}

export function crearControlPermisosSimulados(montaje, cambiar, {contenedor, clave='standalone'} = {}) {
  if (!montaje) return { actualizar() {}, dispose() {} };
  const document = montaje.ownerDocument;
  const boton = document.createElement('button');
  boton.className = 'previa-control';
  boton.type = 'button';
  boton.textContent = 'Permisos de la app';
  boton.disabled = true;
  montaje.append(boton);

  const dialogo = document.createElement('dialog');
  dialogo.id = 'permisos-simulados-' + clave;
  const titulo = document.createElement('h2');
  titulo.id = 'permisos-simulados-titulo-' + clave;
  titulo.textContent = 'Permisos simulados';
  dialogo.setAttribute('aria-labelledby', titulo.id);
  const nota = document.createElement('p');
  nota.textContent = 'Solo archivos virtuales. Los cambios valen hasta cerrar o reiniciar esta APK. No cambian permisos de tu dispositivo.';
  const paquete = document.createElement('p');
  const lista = document.createElement('fieldset');
  lista.style.maxHeight = 'min(45vh, 22rem)';
  lista.style.overflowY = 'auto';
  const salir = document.createElement('button');
  salir.className = 'previa-control';
  salir.type = 'button';
  salir.textContent = 'Cerrar';
  dialogo.append(titulo, nota, paquete, lista, salir);
  (contenedor ?? document.body).append(dialogo);

  let vivo = null, abierto = null, clavePintada = null, ocupado = false;
  const misma = (a, b) => Boolean(a && b && a.sesion === b.sesion && a.paquete === b.paquete);
  const pinta = () => {
    if (!misma(vivo, abierto)) return;
    const nueva = JSON.stringify([vivo.declarados, vivo.escrituraImplicaLectura]);
    if (nueva === clavePintada) return;
    clavePintada = nueva;
    paquete.textContent = vivo.paquete;
    const leyenda = document.createElement('legend');
    leyenda.textContent = 'Permisos declarados';
    // Un cambio confirmado repinta la declaración, no la navegación del
    // usuario. Solo recuperar el foco si seguía en esa fila y sesión.
    const foco = lista.contains(document.activeElement) ? document.activeElement.dataset.permisoVirtual : null;
    let restaurarFoco = null;
    lista.replaceChildren(leyenda);
    if (!vivo.declarados.length) {
      const vacio = document.createElement('p');
      vacio.textContent = 'Esta APK no declara permisos.';
      lista.append(vacio);
    }
    for (const permiso of vivo.declarados) {
      const fila = document.createElement('p');
      const codigo = document.createElement('code');
      codigo.textContent = permiso.nombre;
      let estado;
      if (permiso.editable) {
        const cambiarUno = document.createElement('button');
        cambiarUno.type = 'button';
        cambiarUno.className = 'previa-control';
        cambiarUno.dataset.permisoVirtual = permiso.nombre;
        if (foco === permiso.nombre) restaurarFoco = cambiarUno;
        cambiarUno.textContent = permiso.explicito ? 'Revocar' : 'Conceder';
        cambiarUno.setAttribute('aria-label', cambiarUno.textContent + ' ' + permiso.nombre);
        const ficha = abierto;
        cambiarUno.addEventListener('click', evento => {
          if (evento.isTrusted && !ocupado && cambiarUno.isConnected && dialogo.open && misma(ficha, vivo) && misma(ficha, abierto)) {
            void cambiar(ficha, permiso.nombre, !permiso.explicito);
          }
        });
        estado = document.createElement('span');
        estado.textContent = permiso.efectivo
          ? permiso.explicito ? 'Concedido' : 'Concedido por escritura (compatibilidad antigua)'
          : 'Denegado';
        fila.append(codigo, document.createTextNode(' '), estado, document.createTextNode(' '), cambiarUno);
      } else {
        estado = document.createElement('span');
        estado.textContent = 'No configurable en esta simulación';
        fila.append(codigo, document.createTextNode(' '), estado);
      }
      lista.append(fila);
    }
    if (vivo.escrituraImplicaLectura) {
      const legacy = document.createElement('p');
      legacy.textContent = 'En esta APK antigua, conceder escritura también concede lectura.';
      lista.append(legacy);
    }
    if (dialogo.open) restaurarFoco?.focus({preventScroll:true});
  };
  const modal = montarDialogoPermisosAndroid(boton, dialogo, {
    preparar() {
      if (ocupado || !vivo) return false;
      abierto = {sesion: vivo.sesion, paquete: vivo.paquete};
      clavePintada = null;
      pinta();
      return true;
    },
    alCerrar() { abierto = null; },
  });
  salir.addEventListener('click', modal.cerrar);

  return {
    dispose() { vivo = null; modal.dispose(); dialogo.remove(); boton.remove(); },
    actualizar(sesion, paqueteActual, modelo, enVuelo) {
      ocupado = enVuelo;
      let siguiente = null;
      if (modelo?.paquete === paqueteActual && paqueteActual && Array.isArray(modelo.declarados)) {
        siguiente = { ...modelo, sesion };
      }
      vivo = siguiente;
      boton.disabled = ocupado || !vivo;
      // No deshabilitar nativamente el fieldset: tiraría el foco antes
      // del repintado. El manejador ya rechaza interacciones con ocupado.
      lista.setAttribute('aria-busy', String(ocupado));
      lista.setAttribute('aria-disabled', String(ocupado));
      if (abierto && !misma(abierto, vivo)) { abierto = null; modal.cerrar(); }
      else if (dialogo.open) pinta();
    },
  };
}
