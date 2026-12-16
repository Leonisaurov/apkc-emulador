/* Browser-only ISO-9660 disc staging. The file's name never becomes a path.
 * Every selected byte range is copied into the virtual optical drive's own memory. */
const BLOCK = 2048;
const DATA = 21;

export const MAX_LOCAL_JAR = 1024 * 1024;  // libraries and the legacy main archive
export const MAX_MAIN_JAR_V2 = 2 * MAX_LOCAL_JAR;
export const MAX_LOCAL_COMPRESSED = 13 * MAX_LOCAL_JAR;

export const MAX_LOCAL_DEPENDENCIES = 12;
const dependencyName = /^[a-z0-9][a-z0-9._-]{0,22}\.jar$/;
// Host and guest independently enforce a fixed bounded UTF-8 protocol. Each
// record is one literal app argument, never code or a Java launcher option.
export function terminalArgvBytes(args) {
  if (!Array.isArray(args) || !args.length || args.length > 8)
    throw new Error("Añade entre 1 y 8 argumentos de consola.");
  const encoder = new TextEncoder();
  const records = args.map(arg => {
    if (typeof arg !== "string" || arg.length > 192 || /[\x00-\x1f\x7f-\x9f\ud800-\udfff]/u.test(arg))
      throw new Error("Cada argumento debe tener hasta 192 bytes UTF-8, sin caracteres de control.");
    const bytes = encoder.encode(arg);
    if (bytes.length > 192)
      throw new Error("Cada argumento debe tener hasta 192 bytes UTF-8.");
    return bytes;
  });
  const length = records.reduce((n, record) => n + 2 + record.length, 6);
  if (length > 1024) throw new Error("Los argumentos de consola no pueden superar 1 KiB en total.");
  const out = new Uint8Array(length);
  out.set(encoder.encode("ARGV1"));
  out[5] = records.length;
  let at = 6;
  for (const bytes of records) {
    out[at++] = bytes.length >>> 8;
    out[at++] = bytes.length & 255;
    out.set(bytes, at);
    at += bytes.length;
  }
  return out;
}
export function localJarIso(bytes, dependencies = [], wideMain = false, argv = null) {
  const mainCap = wideMain === true ? MAX_MAIN_JAR_V2 : MAX_LOCAL_JAR;
  function validateZip(zip, cap) {
    if (!(zip instanceof Uint8Array) || zip.length < 4 || zip.length > cap ||
        zip[0] !== 80 || zip[1] !== 75 || zip[2] !== 3 || zip[3] !== 4) {
      throw new Error("El archivo no es un JAR ZIP válido o excede su límite.");
    }
  }
  validateZip(bytes, mainCap);
  let compressed = bytes.length;
  if (!Array.isArray(dependencies) || dependencies.length > MAX_LOCAL_DEPENDENCIES)
    throw new Error("Selecciona como máximo 12 bibliotecas JAR.");
  const entries = [{bytes, id:"APP.JAR;1"}], known = new Set(["app.jar"]);
  for (const dep of dependencies) {
    if (!dep || typeof dep.name !== "string" || !dependencyName.test(dep.name) ||
        dep.name.includes("..") || known.has(dep.name)) {
      throw new Error("Usa nombres únicos de JAR en minúsculas, sin rutas ni espacios.");
    }
    validateZip(dep.bytes, MAX_LOCAL_JAR);
    compressed += dep.bytes.length;
    if (compressed > MAX_LOCAL_COMPRESSED) throw new Error("Todos los JAR juntos deben ocupar hasta 13 MiB.");
    known.add(dep.name);
    entries.push({bytes:dep.bytes, id:dep.name.toUpperCase()+";1"});
  }
  if (argv !== null) entries.push({bytes:terminalArgvBytes(argv), id:"APKCARGV.BIN;1"});
  return localDisc(entries, "APKC_LOCAL_JAR");
}

export const XCALC_I386_SHA256 = "da07d780ffa8bd651d7ccfb3b8523233f7fd636c7bd9f121c8646ce7ab325362";
// Only the approved XCalc bytes may use the PIE (ET_DYN) format.
export async function localPinnedElfIso(bytes, expected, cryptoApi = globalThis.crypto) {
  if (!(bytes instanceof Uint8Array) || bytes.length < 52 || bytes.length > MAX_LOCAL_JAR ||
      !/^[0-9a-f]{64}$/.test(expected)) throw new Error("Ejecutable i386 no válido.");
  const view = new DataView(bytes.buffer, bytes.byteOffset, bytes.byteLength);
  if (view.getUint32(0,false) !== 0x7f454c46 || bytes[4] !== 1 || bytes[5] !== 1 || bytes[6] !== 1 ||
      view.getUint16(16,true) !== (expected === XCALC_I386_SHA256 ? 3 : 2) || view.getUint16(18,true) !== 3 || view.getUint32(20,true) !== 1) {
    throw new Error("Solo se admite el ejecutable ELF i386 de la prueba.");
  }
  const hash = Array.from(new Uint8Array(await cryptoApi.subtle.digest("SHA-256", bytes)),
    x=>x.toString(16).padStart(2,"0")).join("");
  if (hash !== expected) throw new Error("El ELF no coincide con el binario aprobado para este laboratorio.");
  return localDisc([{bytes, id:"APP.ELF;1"}], "APKC_LOCAL_ELF");
}

function localDisc(entries, discName) {
  const total = entries.reduce((n,x)=>n+Math.ceil(x.bytes.length / BLOCK), DATA);
  const out = new Uint8Array(total * BLOCK);
  const v = new DataView(out.buffer);
  const txt = new TextEncoder();
  const write = (offset, s) => out.set(txt.encode(s), offset);
  const n16 = (p, n) => { v.setUint16(p, n, true); v.setUint16(p + 2, n, false); };
  const n32 = (p, n) => { v.setUint32(p, n, true); v.setUint32(p + 4, n, false); };
  const byte = (p, n) => { out[p] = n; };

  function record(p, id, sector, size, dir) {
    const length = 33 + id.length + (id.length % 2 ? 0 : 1);
    byte(p, length);
    n32(p + 2, sector);
    n32(p + 10, size);
    out.set([126,12,12,0,0,0,0], p + 18);
    byte(p + 25, dir ? 2 : 0);
    n16(p + 28, 1);
    byte(p + 32, id.length);
    out.set(id, p + 33);
    return length;
  }

  const p = 16 * BLOCK;
  byte(p, 1);
  write(p + 1, "CD001");
  byte(p + 6, 1);
  write(p + 8, "APKC".padEnd(32, " "));
  write(p + 40, discName.padEnd(32, " "));
  n32(p + 80, total);
  n16(p + 120, 1);
  n16(p + 124, 1);
  n16(p + 128, BLOCK);
  n32(p + 132, 10);
  v.setUint32(p + 140, 18, true);
  v.setUint32(p + 148, 19, false);
  record(p + 156, [0], 20, BLOCK, true);
  out.fill(32, p + 190, p + 813);
  for (const n of [813, 830, 847, 864]) write(p + n, "2026121200000000");
  byte(p + 881, 1);

  byte(17 * BLOCK, 255);
  write(17 * BLOCK + 1, "CD001");
  byte(17 * BLOCK + 6, 1);
  for (const [sector, little] of [[18,true],[19,false]]) {
    const path = sector * BLOCK;
    byte(path, 1);
    v.setUint32(path + 2, 20, little);
    v.setUint16(path + 6, 1, little);
  }
  let directory = 20 * BLOCK;
  directory += record(directory, [0], 20, BLOCK, true);
  directory += record(directory, [1], 20, BLOCK, true);
  let sector = DATA;
  for (const {bytes,id} of entries) {
    directory += record(directory, txt.encode(id), sector, bytes.length, false);
    out.set(bytes, sector * BLOCK);
    sector += Math.ceil(bytes.length / BLOCK);
  }
  if (directory > DATA * BLOCK) throw new Error("Demasiados archivos para el disco local.");
  return out.buffer;
}
