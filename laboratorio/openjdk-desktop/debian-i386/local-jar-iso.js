/* Browser-only ISO-9660 disc staging. The file's name never becomes a path.
 * Its sole byte range is copied into the virtual optical drive's own memory. */
const BLOCK = 2048;
const DATA = 21;

export const MAX_LOCAL_JAR = 1024 * 1024;

export function localJarIso(bytes) {
  if (!(bytes instanceof Uint8Array) || bytes.length < 4 || bytes.length > MAX_LOCAL_JAR ||
      bytes[0] !== 80 || bytes[1] !== 75 || bytes[2] !== 3 || bytes[3] !== 4) {
    throw new Error("Selecciona un JAR ZIP de hasta 1 MiB.");
  }
  return localDisc(bytes, "APP.JAR;1", "APKC_LOCAL_JAR");
}

// Gate the sole experimental native profile before any guest is created.
export async function localPinnedElfIso(bytes, expected, cryptoApi = globalThis.crypto) {
  if (!(bytes instanceof Uint8Array) || bytes.length < 52 || bytes.length > MAX_LOCAL_JAR ||
      !/^[0-9a-f]{64}$/.test(expected)) throw new Error("Ejecutable i386 no válido.");
  const view = new DataView(bytes.buffer, bytes.byteOffset, bytes.byteLength);
  if (view.getUint32(0,false) !== 0x7f454c46 || bytes[4] !== 1 || bytes[5] !== 1 || bytes[6] !== 1 ||
      view.getUint16(16,true) !== 2 || view.getUint16(18,true) !== 3 || view.getUint32(20,true) !== 1) {
    throw new Error("Solo se admite el ejecutable ELF i386 de la prueba.");
  }
  const hash = Array.from(new Uint8Array(await cryptoApi.subtle.digest("SHA-256", bytes)),
    x=>x.toString(16).padStart(2,"0")).join("");
  if (hash !== expected) throw new Error("El ELF no coincide con el binario aprobado para este laboratorio.");
  return localDisc(bytes, "APP.ELF;1", "APKC_LOCAL_ELF");
}

function localDisc(bytes, fixedName, discName) {
  const total = DATA + Math.ceil(bytes.length / BLOCK);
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
  record(directory, txt.encode(fixedName), DATA, bytes.length, false);
  out.set(bytes, DATA * BLOCK);
  return out.buffer;
}
