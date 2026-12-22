import {decodeKittyImage,MAX_KITTY_APC_CHARS,kittyPlacement} from "./kitty-image.mjs";
import {safeTerminalPng} from "./iterm-image.mjs";

// kitty §Remote client: each direct chunk has up to 4096 encoded bytes;
// only the first carries dimensions, and only the final chunk completes it.
const MAX_DATA_CHARS=4096,MAX_CONTROL_CHARS=128,MAX_AXIS=512;
export const MAX_KITTY_IMAGE_BYTES=128*1024; // applies to the aggregate payload, and to raw RGBA expansion
export const MAX_KITTY_CHUNKS=128;

function split(body){
  if(typeof body!=="string"||body.length>MAX_KITTY_APC_CHARS)return null;
  const sep=body.indexOf(";");
  if(sep<1||sep>MAX_CONTROL_CHARS||body.length-sep-1>MAX_DATA_CHARS)return null;
  const flags=new Map();
  for(const pair of body.slice(0,sep).split(",")){
    if(!/^[afmqtCsvcr]=[A-Za-z0-9]{1,3}$/.test(pair)||flags.has(pair[0]))return null;
    flags.set(pair[0],pair.slice(2));
  }
  return {flags,data:body.slice(sep+1)};
}

function geometry(flags){
  const placement=kittyPlacement(flags);
  if(!placement)return null;
  const f=flags.get("f")??"32",s=flags.get("s"),v=flags.get("v");
  if(flags.get("a")!=="T"||(flags.get("t")??"d")!=="d"||(flags.get("C")??"1")!=="1")return null;
  if(f==="100")return s===undefined&&v===undefined
      ?{placement,png:true,total:MAX_KITTY_IMAGE_BYTES,count:0,received:0,parts:[]}:null;
  if((f!=="24"&&f!=="32")||!/^[1-9][0-9]{0,2}$/.test(s??"")
      ||!/^[1-9][0-9]{0,2}$/.test(v??""))return null;
  const width=Number(s),height=Number(v),channels=Number(f)/8;
  if(width>MAX_AXIS||height>MAX_AXIS||width*height*4>MAX_KITTY_IMAGE_BYTES)return null;
  return {placement,width,height,channels,total:width*height*channels,count:0,received:0,parts:[]};
}

function bytes(data,final){
  if(!data.length)return final?"":null; // official sender permits an empty trailing m=0
  if(data.length%4||!(final?/^[A-Za-z0-9+/]+={0,2}$/:/^[A-Za-z0-9+/]+$/).test(data))return null;
  try{
    const result=atob(data);
    return btoa(result)===data?result:null; // canonical padding; do not guess missing bytes
  }catch{return null;}
}

function expand(state){
  const {width,height,channels,parts}=state;
  const rgba=new Uint8ClampedArray(width*height*4);
  if(channels===3)for(let i=3;i<rgba.length;i+=4)rgba[i]=255;
  let index=0,component=0;
  for(const part of parts){
    for(let i=0;i<part.length;i++){
      rgba[index++]=part.charCodeAt(i);
      if(++component===channels){index+=4-channels;component=0;}
    }
  }
  return {width,height,rgba,...state.placement};
}

/** Each instance owns at most one in-flight image. Nothing is rendered before m=0. */
export function createKittyAssembler(){
  let pending=null;
  function reset(){pending=null;}
  return {
    reset,
    push(payload){
      const frame=split(payload);
      if(!frame){reset();return null;}
      const {flags,data}=frame,mode=flags.get("m");
      if((flags.get("q")??"2")!=="2"){reset();return null;}
      if(!pending){
        if(mode===undefined||mode==="0")return decodeKittyImage(payload);
        if(mode!=="1")return null;
        pending=geometry(flags);
        if(!pending)return null;
      }else if((mode!=="1"&&mode!=="0")||Array.from(flags.keys()).some(k=>k!=="m"&&k!=="q")){
        reset();
        return null;
      }
      const final=mode==="0",chunk=bytes(data,final);
      if(chunk===null||++pending.count>MAX_KITTY_CHUNKS
          ||pending.received+chunk.length>pending.total){
        reset();return null;
      }
      pending.received+=chunk.length;
      pending.parts.push(chunk);
      if(!final)return null;
      const completed=pending;
      reset();
      if(completed.png){
        const data=new Uint8Array(completed.received);
        let offset=0;
        for(const part of completed.parts)for(let i=0;i<part.length;i++)data[offset++]=part.charCodeAt(i);
        const decoded=safeTerminalPng(data);
        return decoded?{...decoded,...completed.placement}:null;
      }
      return completed.received===completed.total?expand(completed):null;
    }
  };
}
