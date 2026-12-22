import assert from "node:assert/strict";
import {readFileSync} from "node:fs";
import {crc32,deflateSync} from "node:zlib";
import {decodeKittyImage} from "./kitty-image.mjs";
import {createKittyAssembler,MAX_KITTY_IMAGE_BYTES} from "./kitty-multipart.mjs";
import {safeTerminalPng} from "./iterm-image.mjs";

const sig=Buffer.from([137,80,78,71,13,10,26,10]);
const chunk=(name,data)=>{
  const p=Buffer.alloc(12+data.length);
  p.writeUInt32BE(data.length);p.write(name,4);Buffer.from(data).copy(p,8);
  p.writeUInt32BE(crc32(p.subarray(4,p.length-4)),p.length-4);return p;
};
const ihdr=(w,h)=>{
  const p=Buffer.alloc(13);p.writeUInt32BE(w);p.writeUInt32BE(h,4);p[8]=8;p[9]=6;return chunk("IHDR",p);
};
const idat=chunk("IDAT",deflateSync(Buffer.from([0,255,0,0,255,0,0,255,127]))), end=chunk("IEND",[]);
const one=Buffer.concat([sig,ihdr(2,1),idat,end]);
const props="a=T,f=100,t=d,q=2,C=1";
const packet=(flags,data)=>flags+";"+Buffer.from(data).toString("base64");
const verify=(image,w,h)=>{
  assert.deepEqual([image.width,image.height,image.mime],[w,h,"image/png"]);
  assert.equal("rgba" in image,false);
  return Buffer.from(image.bytes);
};
assert.deepEqual(verify(decodeKittyImage(packet(props,one)),2,1),one);
assert.deepEqual(verify(createKittyAssembler().push(packet(props+",m=0",one)),2,1),one);
const withMeta=Buffer.concat([sig,ihdr(2,1),chunk("tEXt",Buffer.from("Demo\0Text only")),idat,end]);
assert.deepEqual(verify(decodeKittyImage(packet(props,withMeta)),2,1),one);
const corrupt=Buffer.from(one);corrupt[33]^=1;
const blocked=[
  corrupt,one.subarray(0,one.length-1),Buffer.concat([one,Buffer.from([0])]),
  Buffer.concat([sig,ihdr(1024,1024),idat,end]),
  Buffer.concat([sig,ihdr(2,1),chunk("acTL",Buffer.alloc(8)),idat,end]),
  Buffer.from("<svg/>")
];
for(const data of blocked){
  assert.equal(decodeKittyImage(packet(props,data)),null);
  const receiver=createKittyAssembler();
  assert.equal(receiver.push(packet(props+",m=1",data.subarray(0,3))),null);
  assert.equal(receiver.push(packet("m=0",data.subarray(3))),null);
}
for(const extra of [",o=z",",s=2",",v=1",",t=f",",t=s",",i=1",",a=q",",p=1"])
  assert.equal(decodeKittyImage(packet(props+extra,one)),null);

const a=createKittyAssembler();
assert.equal(a.push(packet(props+",m=1",one.subarray(0,9))),null);
a.reset();
assert.equal(a.push(packet("m=0",one.subarray(9))),null);

function transfer(bytes){
  const b=bytes.toString("base64"), r=createKittyAssembler();
  let got=null;
  for(let i=0;i<b.length;i+=4096){
    assert.equal(got,null);
    const final=i+4096>=b.length;
    got=r.push((i===0?props+",":"")+(final?"m=0;":"m=1;")+b.slice(i,i+4096));
  }
  return got;
}
const largeMeta=chunk("tEXt",Buffer.alloc(65500,97));
const multi=Buffer.concat([sig,ihdr(2,1),largeMeta,idat,end]);
assert.deepEqual(verify(transfer(multi),2,1),one);
const over=Buffer.concat([sig,ihdr(2,1),largeMeta,largeMeta,largeMeta,idat,end]);
assert(over.length>MAX_KITTY_IMAGE_BYTES);
assert.equal(transfer(over),null);
const exact=Buffer.concat([sig,ihdr(2,1),chunk("tEXt",Buffer.alloc(MAX_KITTY_IMAGE_BYTES-one.length-12)),idat,end]);
assert.equal(exact.length,MAX_KITTY_IMAGE_BYTES);
assert.deepEqual(verify(transfer(exact),2,1),one);
console.log("APKC_KITTY_SINGLE_AND_MULTIPART_STATIC_PNG_ATOMIC_OK");

// Optional primary encoder witness, no browser: convert an original noisy fixture to PNG,
// run node test-kitty-png.mjs FILE WIDTH HEIGHT; expect enough IDAT to exceed a frame.
if(process.argv.length===5){
  const generated=readFileSync(process.argv[2]);
  assert(generated.toString("base64").length>4096&&generated.length<=MAX_KITTY_IMAGE_BYTES);
  const w=Number(process.argv[3]),h=Number(process.argv[4]);
  assert.deepEqual(verify(transfer(generated),w,h),Buffer.from(safeTerminalPng(generated).bytes));
  console.log("APKC_KITTY_MULTIPART_ENCODER_PNG_ADMISSION_OK",w,h,generated.length);
}

{
  const a=createKittyAssembler();
  const field={displayWidth:{unit:"cells",value:3},displayHeight:{unit:"cells",value:2},preserveAspectRatio:false};
  const props2=props+",c=3,r=2",plain=safeTerminalPng(one);
  assert.deepEqual(decodeKittyImage(packet(props2,one)),{...plain,...field});
  assert.equal(a.push(packet(props2+",m=1",one.subarray(0,9))),null);
  assert.deepEqual(a.push(packet("m=0",one.subarray(9))),{...plain,...field});
}
console.log("APKC_KITTY_CELL_PLACEMENT_PNG_OK");
