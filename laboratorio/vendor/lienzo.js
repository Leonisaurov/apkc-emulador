// Apoyo del lienzo del emulador para los recursos que publica `apkc preview` dentro del propio
// JSON: un drawable o un icono viaja como `{ancho, alto, pixeles:[...]}` con cada píxel en
// `#rrggbbaa`, y el color del tema se deriva del icono de la app. No hay rutas fijas ni imágenes
// inventadas: todo lo que se pinta sale del modelo. Las funciones son puras salvo
// `imagenDePixeles`, que solo crea un canvas cuando hay `document` (en node devuelve null).

const PIXELES_MAXIMOS = 65536; // cota para que un JSON hostil no cuelgue la pestaña

// Un píxel del modelo (`#rrggbbaa` o `#rrggbb`) como color que entiende el canvas. Se devuelve
// `null` para cualquier cadena que no sea un hex válido, nunca una cadencia que el canvas descarta
// en silencio. El alfa se pasa a `rgba()` con tres decimales, igual que `colorDeOperacion`.
export function colorDePixel(valor) {
  const texto = typeof valor === "string" ? valor.trim() : "";
  const m = /^#([0-9a-fA-F]{6})([0-9a-fA-F]{2})?$/.exec(texto);
  if (!m) return null;
  const rojo = parseInt(m[1].slice(0, 2), 16);
  const verde = parseInt(m[1].slice(2, 4), 16);
  const azul = parseInt(m[1].slice(4, 6), 16);
  if (!m[2]) return "#" + m[1].toLowerCase();
  const alfa = parseInt(m[2], 16) / 255;
  if (alfa >= 1) return "#" + m[1].toLowerCase();
  return "rgba(" + rojo + ", " + verde + ", " + azul + ", " + (Math.round(alfa * 1000) / 1000) + ")";
}

// ¿Es un mapa de bits en línea del modelo, y no un ImageBitmap que ya decodificó el panel?
export function esImagenEnLinea(imagen) {
  return !!imagen && typeof imagen === "object" && Array.isArray(imagen.pixeles);
}

// Convierte los píxeles en línea en un canvas listo para `ctx.drawImage`. Cada píxel se escribe
// con su alfa: una transparencia del modelo sigue siendo transparencia en el lienzo. Sin
// `document` (pruebas de node) o con medidas que no se pueden usar, devuelve null.
export function imagenDePixeles(imagen) {
  if (!esImagenEnLinea(imagen) || typeof document === "undefined") return null;
  let ancho = Number(imagen.ancho), alto = Number(imagen.alto);
  const longitud = imagen.pixeles.length;
  // Sampling dimensions are distinct from intrinsic bitmap dimensions.
  if (imagen.muestraAncho !== undefined || imagen.muestraAlto !== undefined) {
    const sw = Number(imagen.muestraAncho), sh = Number(imagen.muestraAlto);
    if (!Number.isInteger(sw) || !Number.isInteger(sh) || sw <= 0 || sh <= 0 || sw * sh !== longitud) return null;
    ancho = sw; alto = sh;
  }
  // `apkc preview` publica el ancho y el alto ya escalados a la densidad de la APK, pero el array
  // de píxeles llega en la rejilla original del drawable (el `drawable/folder` del Gestor declara
  // 128x128 y trae 4096 píxeles, que es una rejilla de 64x64). Exigir que coincidan descartaba el
  // recurso entero y dejaba en su sitio el marcador punteado de «recurso sin decodificar». Cuando
  // el número de píxeles es cuadrado perfecto, esa raíz es la rejilla real que el modelo entregó:
  // se usa para construir el bitmap y la densidad declarada sigue fijando su tamaño en dp.
  if (longitud !== ancho * alto) {
    const lado = Math.round(Math.sqrt(longitud));
    if (!Number.isInteger(ancho) || !Number.isInteger(alto) || lado * lado !== longitud) return null;
    ancho = lado;
    alto = lado;
  }
  if (!Number.isInteger(ancho) || !Number.isInteger(alto) || ancho <= 0 || alto <= 0 ||
      ancho * alto > PIXELES_MAXIMOS) return null;
  const lienzo = document.createElement("canvas");
  lienzo.width = ancho;
  lienzo.height = alto;
  const ctx = lienzo.getContext && lienzo.getContext("2d");
  if (!ctx || !ctx.createImageData || !ctx.putImageData) return null;
  const datos = ctx.createImageData(ancho, alto);
  for (let i = 0; i < imagen.pixeles.length; i++) {
    const raw = imagen.pixeles[i];
    if (typeof raw !== "string") continue;
    const color = raw.trim();
    if (color.length !== 7 && color.length !== 9 || color[0] !== "#") continue;
    // Decode the same RGBA bytes directly; avoid a CSS string and a second regex per pixel.
    let value = 0, valid = true;
    for (let j = 1; j < color.length; j++) {
      const c = color.charCodeAt(j);
      const n = c >= 48 && c <= 57 ? c - 48 : c >= 65 && c <= 70 ? c - 55 : c >= 97 && c <= 102 ? c - 87 : -1;
      if (n < 0) { valid = false; break; }
      value = (value << 4) | n;
    }
    if (!valid) continue;
    if (color.length === 7) value = (value << 8) | 255;
    const destino = i * 4;
    datos.data[destino] = (value >>> 24) & 255;
    datos.data[destino + 1] = (value >>> 16) & 255;
    datos.data[destino + 2] = (value >>> 8) & 255;
    datos.data[destino + 3] = value & 255;
  }
  ctx.putImageData(datos, 0, 0);
  return lienzo;
}

// El color opaco más frecuente del icono de la app. Los píxeles transparentes no cuentan: un
// icono con forma recortada no debe teñir la pantalla con el color del hueco. Devuelve null si el
// recurso no trae píxeles o todos son transparentes; el llamante conserva su respaldo.
export function colorDominante(imagen) {
  if (!esImagenEnLinea(imagen)) return null;
  const cuentas = new Map();
  for (const pixel of imagen.pixeles) {
    if (typeof pixel !== "string") continue;
    const m = /^#([0-9a-fA-F]{6})([0-9a-fA-F]{2})$/.exec(pixel.trim());
    if (!m || parseInt(m[2], 16) < 128) continue;
    const clave = m[1].toLowerCase();
    cuentas.set(clave, (cuentas.get(clave) || 0) + 1);
  }
  let mejor = null, maxima = 0;
  for (const [clave, cuenta] of cuentas) {
    if (cuenta > maxima) { mejor = "#" + clave; maxima = cuenta; }
  }
  return mejor;
}

// Tamaño intrínseco en dp de un recurso con densidad. La referencia es mdpi (160): un icono de
// 48 px a densidad 160 mide 48dp; a 320 mide 24dp. Es la cuenta que evita agrandar un icono de
// alta densidad como si fuera mdpi. Sin densidad usable se respeta la de la app.
export function medidaDp(imagen, densidadRespaldo) {
  const ancho = Number(imagen && imagen.ancho), alto = Number(imagen && imagen.alto);
  const densidad = Number((imagen && imagen.densidad) || densidadRespaldo);
  if (!Number.isFinite(ancho) || !Number.isFinite(alto) || !(densidad > 0)) return null;
  return { ancho: ancho * 160 / densidad, alto: alto * 160 / densidad };
}
