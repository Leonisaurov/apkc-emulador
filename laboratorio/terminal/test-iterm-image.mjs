import assert from "node:assert/strict";
import {deflateSync,inflateSync} from "node:zlib";
import {crc32} from "node:zlib";
import {decodeItermImage,MAX_ITERM_OSC_CHARS} from "./iterm-image.mjs";

const sig=Buffer.from([137,80,78,71,13,10,26,10]);
function chunk(type,data) {
  data=Buffer.from(data);
  const out=Buffer.alloc(12+data.length);
  out.writeUInt32BE(data.length);
  out.write(type,4);
  data.copy(out,8);
  out.writeUInt32BE(crc32(out.subarray(4,out.length-4)),out.length-4);
  return out;
}
function header(w=2,h=1,depth=8,color=6) {
  const head=Buffer.alloc(13);
  head.writeUInt32BE(w);head.writeUInt32BE(h,4);head[8]=depth;head[9]=color;
  return chunk("IHDR",head);
}
const a=header(), raster=Buffer.from([0,255,0,0,255,0,0,255,127]);
const idat=chunk("IDAT",deflateSync(raster)), end=chunk("IEND",[]);
const png=Buffer.concat([sig,a,idat,end]);
const ask=(image=png,attrs="inline=1")=>`File=${attrs}:${image.toString("base64")}`;
const open=decodeItermImage(ask(png,`inline=1;type=image/png;name=ZGVtby5wbmc=;size=${png.length};width=40%;height=16px;preserveAspectRatio=0`));
assert.deepEqual([open.width,open.height,open.mime,open.displayWidth,open.displayHeight,open.preserveAspectRatio],
  [2,1,"image/png",{value:40,unit:"%"},{value:16,unit:"px"},false]);
assert.deepEqual(Buffer.from(open.bytes),png);
assert.deepEqual(inflateSync(Buffer.from(open.bytes).subarray(sig.length+a.length+8,png.length-end.length-4)),raster);
const profiles=Buffer.concat([sig,a,chunk("tEXt",Buffer.from("Comment\x00data")),chunk("iCCP",Buffer.from([1,2,3])),idat,end]);
assert.deepEqual(Buffer.from(decodeItermImage(ask(profiles)).bytes),png);
const palette=Buffer.concat([sig,header(2,1,1,3),chunk("PLTE",[255,0,0,0,0,255]),
    chunk("tRNS",[255,127]),chunk("IDAT",deflateSync(Buffer.from([0,64]))),end]);
assert.deepEqual(Buffer.from(decodeItermImage(ask(palette)).bytes),palette);
const corrupt=Buffer.from(png);corrupt[33]^=1;
const badMeta=[
  "name=ZGVtbw==","inline=0","inline=1;inline=1","inline=1;width=0","inline=1;height=101%",
  "inline=1;width=1.5px","inline=1;name=Zh==","inline=1;size=999",
  "inline=1;preserveAspectRatio=2","inline=1;type=image/svg+xml","inline=1;download=1","inline=1;href=https://example.invalid",
  "inline=1;width=1\n","inline=1;name=ZGVtbw==\u001b]52"
];
for(const meta of badMeta)assert.equal(decodeItermImage(ask(png,meta)),null,meta);
for(const candidate of [
  ask(corrupt),ask(png.subarray(0,png.length-1)),ask(Buffer.concat([png,Buffer.from([0])])),
  ask(Buffer.concat([sig,header(1025),idat,end])),
  ask(Buffer.concat([sig,header(1024,1024),idat,end])),
  ask(Buffer.concat([sig,header(2,1,2,6),idat,end])),
  ask(Buffer.concat([sig,header(2,1,8,3),idat,end])),
  ask(Buffer.concat([sig,a,chunk("MYSY",[]),idat,end])),
  ask(Buffer.concat([sig,a,chunk("acTL",Buffer.alloc(8)),idat,end])),
  ask(Buffer.concat([sig,a,idat,chunk("tEXt",[0]),idat,end])),
  ask(Buffer.concat([sig,a,chunk("IDAT",[]),end])),
  ask(Buffer.from("<svg xmlns='http://www.w3.org/2000/svg'/>")),
  ask(Buffer.alloc(128*1024+1)),
  "File=inline=1:AAAA\n", "File=inline=1:AA-=", "File=inline=1:YQ== ",
  "MultipartFile=inline=1", "FilePart=aGVsbG8=", "FileEnd", "SetUserVar=x=aA==",
  "a".repeat(MAX_ITERM_OSC_CHARS+1), null,
])assert.equal(decodeItermImage(candidate),null,String(candidate).slice(0,70));
console.log("APKC_ITERM_INLINE_PNG_TYPED_BOUNDS_CRC_AND_METADATA_ISOLATION_OK");
