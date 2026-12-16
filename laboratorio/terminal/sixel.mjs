// DEC VT330/VT340 Programmer Pocket Guide, §2.14:
// https://vt100.net/dec/ek-vt3xx-hr-002.pdf#page=105
// Isolated picture decoder. No terminal state, persistence, I/O or markup.
export const SIXEL_MAX_BYTES = 256 * 1024;
export const SIXEL_MAX_DIMENSION = 512;
export const SIXEL_COLOR_REGISTERS = 256;
const DRAW_BUDGET = 1_572_864; // at most one full 512² raster of dense sixel columns, plus overprinting
const MACRO_VERTICAL = [2,2,5,3,3,2,2,1,1,1];
const percent = n => Math.round(n * 255 / 100);
const DEFAULT_COLORS = [
  [0,0,0], [20,20,80], [80,13,13], [20,80,20], [80,20,80], [20,80,80],
  [80,80,20], [53,53,53], [26,26,26], [33,33,60], [60,26,26], [33,60,33],
  [60,33,60], [33,60,60], [60,60,33], [80,80,80],
].map(c => c.map(percent));

function colorOption(rgb) {
  return Array.isArray(rgb) && rgb.length === 3 &&
    rgb.every(n => Number.isInteger(n) && n >= 0 && n <= 255);
}

// DEC hue 0 = blue, 120 = red, 240 = green. Standard HSL starts at red.
function hls(hue, light, saturation) {
  const h = ((hue + 240) % 360) / 60, l = light / 100, s = saturation / 100;
  const c = (1 - Math.abs(2 * l - 1)) * s, x = c * (1 - Math.abs(h % 2 - 1));
  const rgb = [[c,x,0],[x,c,0],[0,c,x],[0,x,c],[x,0,c],[c,0,x]][Math.floor(h)];
  return rgb.map(channel => Math.round((channel + l - c / 2) * 255));
}

function scan(payload, initialAspect, draw) {
  let i = 0, x = 0, y = 0, width = 0, paintedHeight = 0, lastBand = 0,
    rasterWidth = 0, rasterHeight = 0, rasterSeen = false, drawSeen = false;
  let pixelAspect = initialAspect, register = -1, work = 0;
  const palette = draw ? DEFAULT_COLORS.slice() : null;
  function fields(limit) {
    const a = [];
    do {
      let value = 0, digits = 0, n;
      while ((n = payload.charCodeAt(i) - 48) >= 0 && n <= 9) {
        i++;
        if (++digits > 5) return null;
        value = 10 * value + n;
      }
      a.push(digits ? value : null);
      if (payload[i] !== ";") return a;
      i++;
    } while (a.length < limit);
    return null;
  }
  while (i < payload.length) {
    let code = payload.charCodeAt(i++), repeat = 1;
    if (code === 0x23) { // # color index or definition
      const f = fields(5);
      if (!f || ![1,5].includes(f.length) || f.some(n => n === null) || f[0] >= SIXEL_COLOR_REGISTERS) return null;
      register = f[0];
      if (f.length === 5) {
        const [,space,a,b,c] = f;
        if (![1,2].includes(space) || a > (space === 1 ? 360 : 100) || b > 100 || c > 100) return null;
        if (draw) palette[register] = space === 1 ? hls(a,b,c) : [a,b,c].map(percent);
      }
      continue;
    }
    if (code === 0x22) { // " raster aspect and optional minimum geometry
      const f = fields(4);
      if (!f || f.length < 2 || rasterSeen || drawSeen || !f[0] || !f[1]) return null;
      if (f[0] > SIXEL_MAX_DIMENSION || f[1] > SIXEL_MAX_DIMENSION ||
          (f[2] ?? 0) > SIXEL_MAX_DIMENSION || (f[3] ?? 0) > SIXEL_MAX_DIMENSION) return null;
      rasterSeen = true; pixelAspect = [f[0],f[1]];
      rasterWidth = f[2] ?? 0; rasterHeight = f[3] ?? 0;
      continue;
    }
    if (code === 0x20 || code === 9 || code === 10 || code === 13) continue;
    if (code === 0x24 || code === 0x2d) { // $ returns in band; - starts next band
      x = 0;
      if (code === 0x2d && (y += 6) > SIXEL_MAX_DIMENSION + 5) return null;
      continue;
    }
    if (code === 0x21) { // ! repeat count and sixel column
      const f = fields(1);
      if (!f || !f[0] || f[0] > SIXEL_MAX_DIMENSION) return null;
      repeat = f[0]; code = payload.charCodeAt(i++);
    }
    if (!(code >= 0x3f && code <= 0x7e) || x + repeat > SIXEL_MAX_DIMENSION || y >= SIXEL_MAX_DIMENSION) return null;
    if ((work += repeat * 6) > DRAW_BUDGET) return null;
    drawSeen = true;
    width = Math.max(width, x + repeat);
    lastBand = Math.max(lastBand,Math.min(y + 6,SIXEL_MAX_DIMENSION));
    const mask = code - 0x3f;
    if (mask) {
      const end = y + (32 - Math.clz32(mask));
      if (end > SIXEL_MAX_DIMENSION) return null;
      paintedHeight = Math.max(paintedHeight,end);
      if (draw) draw(x,y,repeat,mask,palette[register]);
    }
    x += repeat;
  }
  width = Math.max(width,rasterWidth);
  // Raster dimensions are minimums, not a clip rectangle. A partial final band
  // does not pad an explicit raster or extend it beyond the last painted dot.
  const height = Math.max(paintedHeight,rasterHeight || (!paintedHeight ? lastBand : 0));
  return width && height ? {width,height,pixelAspect} : null;
}

export function decodeSixel(parameters, payload, options={}) {
  if (typeof parameters !== "string" || parameters.length > 15 ||
      !/^\d{0,1}(?:;\d{0,1})?(?:;\d{0,5})?$/.test(parameters) ||
      typeof payload !== "string" || payload.length > SIXEL_MAX_BYTES ||
      !options || typeof options !== "object") return null;
  const [p1=0,p2=0] = parameters.split(";").map(x => Number(x));
  if (p2 > 2) return null;
  const {foreground=[255,255,255],background=[0,0,0]} = options;
  if (!colorOption(foreground) || !colorOption(background)) return null;
  const initialAspect = [MACRO_VERTICAL[p1],1], info = scan(payload,initialAspect);
  if (!info) return null;
  const {width,height} = info, rgba = new Uint8ClampedArray(width * height * 4);
  if (p2 !== 1) {
    for (let at = 0; at < rgba.length; at += 4) {
      rgba[at] = background[0]; rgba[at+1] = background[1]; rgba[at+2] = background[2]; rgba[at+3] = 255;
    }
  }
  scan(payload,initialAspect,(x,y,repeat,mask,color=foreground) => {
    for (let bit = 0; bit < 6; bit++) if (mask & 1 << bit) {
      let at = ((y + bit) * width + x) * 4;
      for (let n = 0; n < repeat; n++, at += 4) {
        rgba[at] = color[0]; rgba[at+1] = color[1]; rgba[at+2] = color[2]; rgba[at+3] = 255;
      }
    }
  });
  return {...info,rgba};
}
