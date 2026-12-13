import assert from "node:assert/strict";
import {execFileSync} from "node:child_process";
import {decodeItermImage,safeTerminalJpeg} from "./iterm-image.mjs";
import {ItermMultipart} from "./iterm-multipart.mjs";

const args=["-size","16x8","xc:red","-fill","blue","-draw","rectangle 8,0 15,7",
  "-sampling-factor","1x1","-set","comment","PRIVATE_TEST"];
const sample=(...extra)=>execFileSync("convert",[...args,...extra,"jpeg:-"]);
const file=sample(),suffix=file.toString("base64");
const single=(props="",encoded=suffix)=>decodeItermImage(`File=inline=1${props}:${encoded}`);
const sanitized=single(`;size=${file.length};type=image/jpeg`);
assert.equal(sanitized.mime,"image/jpeg");
assert.equal(sanitized.width,16);
assert.equal(sanitized.height,8);
assert.ok(file.includes(Buffer.from("PRIVATE_TEST")));
assert.ok(!Buffer.from(sanitized.bytes).includes(Buffer.from("PRIVATE_TEST")));
assert.ok(safeTerminalJpeg(sample("-colorspace","Gray")));
assert.equal(single(";type=image/png"),null);
assert.equal(single(`;size=${file.length+1}`),null);
assert.equal(single(";type=image/svg+xml"),null);
assert.equal(safeTerminalJpeg(sample("-interlace","Plane")),null);
for(const tail of [file.subarray(0,-2),Buffer.concat([file,Buffer.from([0])]),Buffer.concat([file,file])])
  assert.equal(safeTerminalJpeg(tail),null);
const over=Buffer.from(file),sof=over.indexOf(Buffer.from([0xff,0xc0]));
assert.ok(sof>=0);over.writeUInt16BE(1025,sof+7);
assert.equal(safeTerminalJpeg(over),null);
const a=new ItermMultipart();
assert.equal(a.record(`MultipartFile=inline=1;size=${file.length};type=.jpg`),null);
assert.equal(a.record("FilePart="+suffix.slice(0,80)),null);
assert.equal(a.record("FilePart="+suffix.slice(80)),null);
assert.deepEqual(a.record("FileEnd")?.bytes,sanitized.bytes);
console.log("APKC_TERMINAL_ITERM_BASELINE_JPEG_RGB_GRAY_BOUNDS_ATOMIC_MULTIPART_OK");
