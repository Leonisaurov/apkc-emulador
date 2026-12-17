// APK files and metadata commit together through OPFS; Studio owns a different directory.
const carpeta = 'apkc-emulador-pages-instaladas-v1';
const bloqueo = carpeta + ':escritura';
const paqueteValido = /^[A-Za-z0-9_]+(?:\.[A-Za-z0-9_]+)+$/;
const actividadValida = /^[A-Za-z0-9_.$]+$/;
const sumaValida = /^[0-9a-f]{64}$/;
const maxAPK = 128 * 1024 * 1024;
const maxCabecera = 4096;
const maxApps = 64;
const te = new TextEncoder(), td = new TextDecoder('utf-8', {fatal: true});
let raiz;
const digest = async b => Array.from(new Uint8Array(await crypto.subtle.digest('SHA-256', b)),
  x => x.toString(16).padStart(2, '0')).join('');

export function identidadInstalada(modelo, archivo) {
  const { paquete, actividad } = modelo;
  if (typeof paquete !== 'string' || paquete.length > 220 || !paqueteValido.test(paquete) ||
      typeof actividad !== 'string' || actividad.length > 300 || !actividadValida.test(actividad)) {
    throw Error('El APK no declara un paquete y una actividad compatibles.');
  }
  const nombre = (typeof modelo.nombre === 'string' && modelo.nombre.trim()) || paquete;
  return { paquete, actividad, etiqueta: nombre.slice(0, 220),
    archivo: String(archivo || paquete + '.apk').replace(/[\x00-\x1f\x7f]/g, '').slice(0, 220) || paquete + '.apk' };
}

async function directorio() {
  raiz ||= navigator.storage.getDirectory().then(d => d.getDirectoryHandle(carpeta, {create:true}));
  try { return await raiz; } catch (e) { raiz = null; throw e; }
}

async function fichaDe(archivo, nombre) {
  const cab = new Uint8Array(await archivo.slice(0, 4).arrayBuffer());
  if (cab.length !== 4) throw Error('Cabecera truncada');
  const longitud = new DataView(cab.buffer).getUint32(0);
  if (!longitud || longitud > maxCabecera) throw Error('Cabecera inválida');
  const f = JSON.parse(td.decode(await archivo.slice(4, 4 + longitud).arrayBuffer()));
  identidadInstalada(f, f.archivo);
  if (f.version !== 1 || nombre !== f.sha256 + '.apkpack' || !sumaValida.test(f.sha256) || !Number.isSafeInteger(f.instalada) ||
      typeof f.etiqueta !== 'string' || !f.etiqueta.trim() || f.etiqueta.length > 220 ||
      typeof f.archivo !== 'string' || !f.archivo || f.archivo.length > 220 ||
      !Number.isInteger(f.bytes) || f.bytes < 4 || f.bytes > maxAPK ||
      archivo.size !== 4 + longitud + f.bytes) throw Error('Ficha inválida');
  return { ...f, inicio: 4 + longitud };
}

export async function listarInstaladas() {
  const d = await directorio();
  const fichas = [];
  for await (const [nombre, h] of d.entries()) {
    if (h.kind !== 'file' || !nombre.endsWith('.apkpack')) continue;
    try { fichas.push(await fichaDe(await h.getFile(), nombre)); }
    catch (e) {
      // Another tab may have removed a damaged/empty entry. Do not advertise unreadable APKs.
      if (!(e instanceof SyntaxError || e instanceof TypeError ||
            ['Error', 'NotFoundError'].includes(e.name))) throw e;
    }
  }
  return fichas.sort((a,b) => a.paquete < b.paquete ? -1 : a.paquete > b.paquete ? 1 :
    a.instalada - b.instalada || (a.sha256 < b.sha256 ? -1 : 1));
}

export async function guardarInstalada(datos, identidad, suma) {
  if (!(datos instanceof Uint8Array) || datos.length < 4 || datos.length > maxAPK ||
      !sumaValida.test(suma) || !navigator.locks?.request) throw Error('No se puede guardar el APK localmente.');
  const comprobada = identidadInstalada({ ...identidad, nombre: identidad.etiqueta }, identidad.archivo);
  const ficha = { ...comprobada, version:1, sha256:suma, bytes:datos.length, instalada:Date.now() };
  const cab = te.encode(JSON.stringify(ficha));
  if (cab.length > maxCabecera) throw Error('Ficha demasiado grande');
  const prefijo = new Uint8Array(4);
  new DataView(prefijo.buffer).setUint32(0, cab.length);
  await navigator.locks.request(bloqueo, async () => {
    const fichas = await listarInstaladas();
    if (fichas.some(f => f.sha256 === suma)) return;
    if (fichas.length >= maxApps) throw Error('La biblioteca local admite hasta 64 APKs.');
    const d = await directorio();
    const h = await d.getFileHandle(suma + '.apkpack',{create:true});
    const w = await h.createWritable();
    try {
      await w.write(new Blob([prefijo, cab, datos]));
      await w.close();
    } catch (e) {
      await w.abort().catch(() => {});
      throw e;
    }
  });
}

export async function abrirInstalada(suma, esperada = null) {
  if (typeof suma !== 'string' || !sumaValida.test(suma)) throw Error('Identificador de APK no válido');
  const nombre = suma + '.apkpack';
  const archivo = await (await (await directorio()).getFileHandle(nombre)).getFile();
  const ficha = await fichaDe(archivo, nombre);
  if (esperada && (ficha.bytes !== esperada.bytes || ficha.paquete !== esperada.paquete))
    throw Error("La ficha local cambió desde la selección.");
  const bytes = archivo.slice(ficha.inicio);
  if (await digest(await bytes.arrayBuffer()) !== ficha.sha256) throw Error('El APK guardado no coincide con su SHA-256.');
  return new File([bytes], ficha.archivo, {type:'application/vnd.android.package-archive'});
}

export function conInventario(rom, fichas, actual, iconos = []) {
  // Always override data captured by an older launcher; the rest of the saved guest remains intact.
  const apps = new Map();
  for (const f of fichas) apps.set(f.paquete, {paquete:f.paquete, actividad:f.actividad, etiqueta:f.etiqueta});
  if (actual) apps.set(actual.paquete, {paquete:actual.paquete, actividad:actual.actividad, etiqueta:actual.etiqueta});
  for (const i of iconos) {
    const fila = apps.get(i.paquete);
    if (fila && sumaValida.test(i.sha256)) fila.iconoSha256 = i.sha256;
  }
  return { ...rom, apps:[...apps.values()] };
}

// Choose the same version as the inventory for each package, preferring the
// active APK. Reopen saved bytes through the existing SHA-verifying entry point.
export async function iconosDeInventario(fichas, actual, cargar = abrirInstalada) {
  const limite = 4 * 1024 * 1024, candidatos = new Map(), iconos = [];
  for (const f of fichas) candidatos.set(f.paquete, f);
  if (actual) candidatos.set(actual.paquete, actual);
  let restante = limite, intentos = 0;
  for (const f of candidatos.values()) {
    if (intentos >= 8 || restante < 4) break;
    if (!sumaValida.test(f.sha256) || !Number.isInteger(f.bytes) || f.bytes < 4 || f.bytes > restante) continue;
    intentos++;
    try {
      const datos = f.datos ?? new Uint8Array(await (await cargar(f.sha256, f)).arrayBuffer());
      if (!(datos instanceof Uint8Array) || datos.length !== f.bytes || datos.length > restante) continue;
      restante -= datos.length;
      iconos.push({paquete:f.paquete, sha256:f.sha256, datos});
    } catch { /* An unusable saved entry is not a reason to block startup. */ }
  }
  return iconos;
}
