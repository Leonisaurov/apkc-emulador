import assert from "node:assert/strict";
import {decodeKittyImage,MAX_KITTY_APC_CHARS} from "./kitty-image.mjs";

const encoded=bytes=>Buffer.from(bytes).toString("base64");
const packet=(fields,bytes)=>fields+";"+encoded(bytes);
const check=(fields,data,width,height,rgba)=>assert.deepEqual(
  decodeKittyImage(packet(fields,data)),{width,height,rgba:new Uint8ClampedArray(rgba)});

check("a=T,f=24,s=2,v=1,q=2,C=1", [255,0,0,3,4,255],2,1,[255,0,0,255,3,4,255,255]);
check("s=1,v=2,a=T,m=0,t=d", [3,4,5,0,6,7,8,127],1,2,[3,4,5,0,6,7,8,127]);
const maxRGB=new Uint8Array(3072).fill(47);
assert.equal(decodeKittyImage(packet("a=T,f=24,s=32,v=32",maxRGB)).rgba.length,4096);

for(const body of [
  "G"+packet("a=T,s=1,v=1",[1,2,3,4]),
  packet("a=T,s=0,v=1",[1,2,3,4]),packet("a=T,s=513,v=1",[1,2,3,4]),
  packet("a=T,s=01,v=1",[1,2,3,4]),packet("a=T,s=1.0,v=1",[1,2,3,4]),
  packet("a=T,s=1,v=1,s=1",[1,2,3,4]),packet("a=T,s=1,v=1,",[1,2,3,4]),
  packet("a=T,s=1,v=1,f=100",[1,2,3,4]),packet("a=T,s=1,v=1,f=8",[1]),
  packet("a=T,s=1,v=1,t=f",[1,2,3,4]),packet("a=T,s=1,v=1,t=t",[1,2,3,4]),
  packet("a=T,s=1,v=1,t=s",[1,2,3,4]),packet("a=T,s=1,v=1,o=z",[1,2,3,4]),
  packet("a=T,s=1,v=1,m=1",[1,2,3,4]),packet("a=T,s=1,v=1,c=0",[1,2,3,4]),
  packet("a=T,s=1,v=1,r=513",[1,2,3,4]),
  packet("a=T,s=1,v=1,q=1",[1,2,3,4]),packet("a=T,s=1,v=1,C=0",[1,2,3,4]),
  packet("a=t,s=1,v=1",[1,2,3,4]),packet("a=q,s=1,v=1",[1,2,3,4]),
  packet("a=p,s=1,v=1",[1,2,3,4]),packet("a=d,s=1,v=1",[1,2,3,4]),
  packet("a=T,s=1,v=1",[1,2,3]),packet("a=T,f=24,s=1,v=1",[1,2,3,4]),
  packet("a=T,f=24,s=31,v=34",new Uint8Array(3162)),
  "a=T,s=1,v=1;AQIDBB==", // expected 04 with nonzero non-data bits
  "a=T,s=1,v=1;AQIDBA==\n","a=T,s=1,v=1;AQI\x1bBA==","a=T,s=1,v=1;____BA==",
  "a=T,s=1,v=1;AQIDBA", "a=T,s=1,v=1;AQIDBA==;", "a=T,s=1,v=1;",
  "A".repeat(MAX_KITTY_APC_CHARS+1),null,Uint8Array.of(1)
])assert.equal(decodeKittyImage(body),null);
assert.equal(MAX_KITTY_APC_CHARS,4225);
console.log("APKC_KITTY_DIRECT_RAW_IMAGE_EXACT_AND_REFUSALS_OK");

const sized=decodeKittyImage(packet("a=T,f=24,s=2,v=1,c=3,r=2,C=1",[255,0,0,0,0,255]));
assert.deepEqual(sized,{width:2,height:1,rgba:new Uint8ClampedArray([255,0,0,255,0,0,255,255]),displayWidth:{unit:"cells",value:3},displayHeight:{unit:"cells",value:2},preserveAspectRatio:false});
assert.deepEqual(decodeKittyImage(packet("a=T,f=24,s=2,v=1,r=2",[255,0,0,0,0,255])).displayHeight,{unit:"cells",value:2});
console.log("APKC_KITTY_CELL_PLACEMENT_RAW_OK");
