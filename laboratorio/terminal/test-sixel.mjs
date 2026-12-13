import assert from "node:assert/strict";
import {spawnSync} from "node:child_process";
import {decodeSixel,SIXEL_MAX_BYTES,SIXEL_MAX_DIMENSION} from "./sixel.mjs";
function pixel(image,x,y) {
  const n=(y*image.width+x)*4;
  return Array.from(image.rgba.slice(n,n+4));
}
const red=[255,0,0,255], blue=[0,0,255,255], green=[0,255,0,255], transparent=[0,0,0,0];
const raster=decodeSixel("0;1;0",'"1;1;4;7#11;2;100;0;0!3@$#12;2;0;0;100??A-#11?@-');
assert.deepEqual([raster.width,raster.height,raster.pixelAspect],[4,7,[1,1]]);
assert.deepEqual(pixel(raster,0,0),red);
assert.deepEqual(pixel(raster,2,0),red); // zero bits in the second pass don't erase the first
assert.deepEqual(pixel(raster,2,1),blue);
assert.deepEqual(pixel(raster,1,6),red);
assert.deepEqual(pixel(raster,3,6),transparent);
const opaque=decodeSixel("0;2",'"1;2;1;2@',{foreground:[123,45,6],background:[4,5,6]});
assert.deepEqual(opaque.pixelAspect,[1,2]);
assert.deepEqual(pixel(opaque,0,0),[123,45,6,255]);
assert.deepEqual(pixel(opaque,0,1),[4,5,6,255]);
assert.deepEqual(decodeSixel("2", "@").pixelAspect,[5,1]);
assert.deepEqual(decodeSixel("", "@").pixelAspect,[2,1]);
const decHue=decodeSixel("7;1","#1;1;0;50;100@#2;1;120;50;100@#3;1;240;50;100@");
assert.deepEqual([0,1,2].map(x=>pixel(decHue,x,0)),[blue,red,green]);
const extended=decodeSixel("7;1",'"1;1;1;1#255;2;100;0;0!5@-~');
assert.deepEqual([extended.width,extended.height],[5,12]); // the declared minimum never clips
assert.deepEqual(pixel(extended,0,11),red);
const edge=decodeSixel("7;1",'"1;1;512;512'+ "!512~-".repeat(85) + "!512B");
assert.deepEqual([edge.width,edge.height],[512,512]);
assert.deepEqual(pixel(edge,511,511),[255,255,255,255]);

for (const [parameters,payload] of [
  ["",""], [":","@"], ["0;3","@"], ["0;1;0;0","@"], ["","!0@"], ["","!4$"], ["","!3"],
  ["","!999999~"], ["","!513@"], ["","!512@@"], ["","@\x1b"], ["","☃"], ["","!2;0@"], ["","#1;2;100;0@"],
  ["","#256;2;100;0;0@"], ["","#1;3;100;0;0@"], ["","#1;2;101;0;0@"], ["","#1;1;361;50;100@"],
  ["",'"0;1;4;3@'], ["",'"1;1;513;1@'], ["",'@"1;1;3;3'], ["","-".repeat(86)+"@"],
  ["","!512~$".repeat(513)], ["","@".repeat(SIXEL_MAX_BYTES+1)], ["","@\n\x07"],
]) assert.equal(decodeSixel(parameters,payload),null,"reject malformed/bomb SIXEL");

assert.equal(SIXEL_MAX_DIMENSION,512);
console.log("APKC_SIXEL_RASTER_RGBA_RGB_HLS_TRANSPARENCY_LIMITS_OK");

// Optional independent encoder differential; baseline unit suite does not
// depend on ImageMagick. Known colors avoid its palette quantization.
if (process.argv.includes("--imagemagick")) {
  const width=27,height=13, source=Buffer.alloc(width*height*3);
  const colors=[[255,0,0],[0,255,0],[0,0,255],[255,255,255],[0,0,0]];
  for(let y=0;y<height;y++)for(let x=0;x<width;x++){
    const n=(y*width+x)*3;
    source.set(colors[(x<12?y%5:(x*x+3*y)%5)],n);
  }
  const ppm=Buffer.concat([Buffer.from(`P6\n${width} ${height}\n255\n`),source]);
  const generated=spawnSync("convert",["ppm:-","sixel:-"],{input:ppm,maxBuffer:10240});
  assert.equal(generated.status,0,String(generated.stderr));
  const m=/^\x1bP([0-9;]*)q([\s\S]*)\x1b\\$/.exec(generated.stdout.toString("ascii"));
  assert.ok(m,"real ImageMagick emitted complete SIXEL DCS");
  assert.ok(m[2].includes("!")&&m[2].includes("$")&&m[2].includes("-"),"encoder exercised compressed runs, overprint and bands");
  const live=decodeSixel(m[1],m[2]);
  assert.deepEqual([live.width,live.height,live.pixelAspect],[width,height,[1,1]]);
  for(let y=0;y<height;y++)for(let x=0;x<width;x++){
    const i=(y*width+x)*3;
    assert.deepEqual(pixel(live,x,y),[...source.subarray(i,i+3),255],`pixel ${x},${y}`);
  }
  console.log("APKC_SIXEL_REAL_IMAGEMAGICK_351_PIXELS_EXACT");
}
