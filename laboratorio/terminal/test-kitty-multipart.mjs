import assert from "node:assert/strict";
import {createKittyAssembler,MAX_KITTY_IMAGE_BYTES,MAX_KITTY_CHUNKS} from "./kitty-multipart.mjs";
const base64=buffer=>Buffer.from(buffer).toString("base64");
const small="a=T,f=24,s=2,v=1,m=1;";
const packet=(flags,data=[])=>flags+";"+base64(data);
const color=[2,3,4,5,6,7], expected={width:2,height:1,rgba:Uint8ClampedArray.from([2,3,4,255,5,6,7,255])};
for(const quiet of ["",",q=2"]){
  const a=createKittyAssembler();
  assert.equal(a.push(small+base64(color.slice(0,3))),null);
  assert.deepEqual(a.push(packet("m=0"+quiet,color.slice(3))),expected);
  assert.equal(a.push(packet("m=0",color.slice(3))),null);
}
{
  // A first/last boundary splits an RGBA pixel after its B channel.
  const a=createKittyAssembler();
  assert.equal(a.push(packet("a=T,s=1,v=2,m=1,t=d",[1,2,3])),null);
  assert.deepEqual(a.push(packet("m=0",[4,5,6,7,8])),
    {width:1,height:2,rgba:Uint8ClampedArray.from([1,2,3,4,5,6,7,8])});
}
{
  const a=createKittyAssembler();
  assert.equal(a.push(small+base64(color)),null);
  assert.deepEqual(a.push("m=0;"),expected); // full chunks followed by empty end
  assert.deepEqual(a.push(packet("a=T,f=24,s=2,v=1,m=0",color)),expected); // old exact route
  const data=Uint8Array.from({length:MAX_KITTY_IMAGE_BYTES},(_,i)=>(i*111+7)&255);
  const b=base64(data);
  for(let z=0;z<b.length;z+=4096){
    const last=z+4096>=b.length;
    const image=a.push((z===0?"a=T,s=256,v=128,":"")+(last?"m=0;":"m=1;")+b.slice(z,z+4096));
    if(!last)assert.equal(image,null);
    else assert.deepEqual(image,{width:256,height:128,rgba:new Uint8ClampedArray(data)});
  }
}
for(const bad of [
  "m=1;AQI=", "m=1;","m=0;BQY", "m=0;BQY=", "m=0;AAAAAQ==",
  "m=0,q=1;AAA=", "m=0,q=2,q=2;AAA=", "m=0,t=d;AAAA",
  "m=0,s=1;AAAA", "m=0;%%%%", "m=0;AAAA\x1b","m=2;AAAA",
  packet("a=T,f=24,s=2,v=1,m=0",color),packet("a=T,f=24,s=2,v=1,m=1",color),
  "m=1;"+"A".repeat(4100), "m=0;AAB=", "q=2;AAAA",
]){
  const a=createKittyAssembler();
  assert.equal(a.push(small+base64(color.slice(0,3))),null);
  assert.equal(a.push(bad),null);
  assert.equal(a.push(packet("m=0",color.slice(3))),null,"bad chunk must discard pending image");
  assert.deepEqual(a.push(packet("a=T,f=24,s=2,v=1",color)),expected,"next independent image recovers");
}
for(const bad of [
  "a=T,s=256,v=129,m=1;AAAA","a=T,s=513,v=1,m=1;AAAA","a=T,s=1,v=1,m=1,q=1;AAAA",
  "a=T,s=1,v=1,m=1,t=f;AAAA","a=T,s=1,v=1,m=1,o=z;AAAA","a=T,s=1,v=1,m=1,f=100;AAAA",
  "a=T,s=1,v=1,m=1,i=7;AAAA","a=q,s=1,v=1,m=1;AAAA",
]){
  const a=createKittyAssembler();
  assert.equal(a.push(bad),null);
  assert.equal(a.push("m=0;AA=="),null);
}
{
  const a=createKittyAssembler(), group="AQID";
  assert.equal(a.push("a=T,f=24,s=129,v=1,m=1;"+group),null);
  for(let i=1;i<MAX_KITTY_CHUNKS;i++)assert.equal(a.push("m=1;"+group),null);
  assert.equal(a.push("m=0;"+group),null,"129th frame must not complete");
  assert.equal(a.push(small+base64(color.slice(0,3))),null);
  a.reset();
  assert.equal(a.push(packet("m=0",color.slice(3))),null);
}
console.log("APKC_KITTY_MULTIPART_EXACT_PIXELS_BYTE_COUNT_AND_RESET_OK");

{
  const a=createKittyAssembler();
  assert.equal(a.push(packet("a=T,f=24,s=2,v=1,c=3,r=2,m=1",color.slice(0,3))),null);
  assert.deepEqual(a.push(packet("m=0",color.slice(3))),{...expected,displayWidth:{unit:"cells",value:3},displayHeight:{unit:"cells",value:2},preserveAspectRatio:false});
  assert.equal(a.push(packet("a=T,f=24,s=2,v=1,c=3,m=1",color.slice(0,3))),null);
  assert.equal(a.push(packet("m=0,c=2",color.slice(3))),null);
  assert.equal(a.push(packet("m=0",color.slice(3))),null);
}
console.log("APKC_KITTY_CELL_PLACEMENT_MULTIPART_FIRST_ONLY_OK");
