import {safeTerminalPng} from "./iterm-image.mjs";

// kitty graphics protocol: https://sw.kovidgoyal.net/kitty/graphics-protocol/
// Strict subset: inline, one direct chunk, transmit+display raw sRGB(A) or validated static PNG.
// Does not process filesystem paths, transport compression, animation or replies.
const CONTROL_LIMIT=128, BASE64_LIMIT=4096, MAX_AXIS=512;
export const MAX_KITTY_APC_CHARS=CONTROL_LIMIT+1+BASE64_LIMIT;

export function kittyPlacement(flags){
  // The protocol sizes a placement in terminal cells, not source pixels.
  const placement={};
  for(const [key,property] of [["c","displayWidth"],["r","displayHeight"]]){
    if(!flags.has(key))continue;
    const value=dimension(flags.get(key));
    if(!value)return null;
    placement[property]={unit:"cells",value};
  }
  if(placement.displayWidth&&placement.displayHeight)placement.preserveAspectRatio=false;
  return placement;
}

function dimension(value){
  if(typeof value!=="string"||!(/^[1-9][0-9]{0,2}$/.test(value)))return 0;
  const n=Number(value);
  return n<=MAX_AXIS?n:0;
}

/** Input is the APC body after the initial G, without its final ST. */
export function decodeKittyImage(payload){
  if(typeof payload!=="string"||payload.length>MAX_KITTY_APC_CHARS)return null;
  const end=payload.indexOf(";");
  if(end<1||end>CONTROL_LIMIT)return null;
  const p=new Map();
  for(const field of payload.slice(0,end).split(",")){
    if(!/^[afmqtCsvcr]=[A-Za-z0-9]{1,3}$/.test(field)||p.has(field[0]))return null;
    p.set(field[0],field.slice(2));
  }
  if(p.get("a")!=="T"||(p.get("t")??"d")!=="d"||(p.get("m")??"0")!=="0"
      ||(p.has("q")&&p.get("q")!=="2")||(p.has("C")&&p.get("C")!=="1"))return null;
  const placement=kittyPlacement(p);
  if(!placement)return null;
  const format=p.get("f")??"32";
  if(format==="100"){
    // For PNG the dimensions come from IHDR, not the raw pixel parameters.
    if(p.has("s")||p.has("v"))return null;
    const encoded=payload.slice(end+1);
    if(encoded.length>BASE64_LIMIT||encoded.length%4||!/^[A-Za-z0-9+/]+={0,2}$/.test(encoded))return null;
    try{
      const raw=atob(encoded);
      const decoded=btoa(raw)===encoded?safeTerminalPng(Uint8Array.from(raw,c=>c.charCodeAt(0))):null;
      return decoded?{...decoded,...placement}:null;
    }catch{return null;}
  }
  if(format!=="24"&&format!=="32")return null;
  const width=dimension(p.get("s")),height=dimension(p.get("v")),channels=Number(format)/8;
  const byteCount=width*height*channels;
  const encoded=payload.slice(end+1);
  if(!width||!height||encoded.length>BASE64_LIMIT||encoded.length!==4*Math.ceil(byteCount/3)
      ||!/^[A-Za-z0-9+/]+={0,2}$/.test(encoded))return null;
  let raw;
  try{raw=atob(encoded);}catch{return null;}
  if(raw.length!==byteCount||btoa(raw)!==encoded)return null; // exact length, canonical padding/bits
  const rgba=new Uint8ClampedArray(width*height*4);
  for(let i=0,j=0;i<byteCount;i+=channels,j+=4){
    rgba[j]=raw.charCodeAt(i);
    rgba[j+1]=raw.charCodeAt(i+1);
    rgba[j+2]=raw.charCodeAt(i+2);
    rgba[j+3]=channels===4?raw.charCodeAt(i+3):255;
  }
  return {width,height,rgba,...placement};
}

/** Deletion subset for visible anonymous placements only (no image store). */
export function decodeKittyDelete(body){
  if(typeof body!=="string"||body.length>48)return null;
  const control=body.endsWith(";")?body.slice(0,-1):body;
  const params=new Map();
  for(const pair of control.split(",")){
    if(!/^(?:a=d|d=[aAcCpP]|q=[012]|[xy]=[1-9][0-9]{0,2})$/.test(pair)||params.has(pair[0]))return null;
    params.set(pair[0],pair.slice(2));
  }
  if(params.get("a")!=="d")return null;
  const mode=(params.get("d")??"a").toLowerCase(),x=Number(params.get("x")),y=Number(params.get("y"));
  if(mode==="p")return Number.isInteger(x)&&Number.isInteger(y)?{mode,x:x-1,y:y-1}:null;
  return params.has("x")||params.has("y")?null:{mode};
}
