// iTerm2 inline PNG and baseline JPEG; never interpret OSC as a file transfer.
// https://iterm2.com/documentation-images.html and https://www.w3.org/TR/png-3/
const MAX_BYTES = 128 * 1024;
const MAX_HEADER = 1024;
const MAX_SIDE = 1024;
const MAX_PIXELS = 512 * 512;
const MAX_CHUNKS = 128;
export const MAX_ITERM_OSC_CHARS = MAX_HEADER + 4 * Math.ceil(MAX_BYTES / 3);

const pngSignature = Uint8Array.of(137,80,78,71,13,10,26,10);
const alphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/";
const crcTable = Uint32Array.from({length:256},(_,index)=>{
  let value=index;
  for(let bit=0;bit<8;bit++)value=(value>>>1)^((value&1)?0xedb88320:0);
  return value>>>0;
});
function crc32(bytes,start,end) {
  let n=0xffffffff;
  for(let p=start;p<end;p++)n=crcTable[(n^bytes[p])&255]^(n>>>8);
  return (n^0xffffffff)>>>0;
}
function canonicalBase64(encoded) {
  if(encoded.length<4||encoded.length%4!==0||!/^[A-Za-z0-9+/]+={0,2}$/.test(encoded))return false;
  const pad = encoded.endsWith("==") ? 2 : encoded.endsWith("=") ? 1 : 0;
  const sextet=alphabet.indexOf(encoded[encoded.length-pad-1]);
  return (sextet&(pad===2?15:pad===1?3:0))===0;
}
function decodeBase64(encoded) {
  if(encoded.length>4*Math.ceil(MAX_BYTES/3)||!canonicalBase64(encoded))return null;
  const raw=atob(encoded);
  if(raw.length>MAX_BYTES)return null;
  return Uint8Array.from(raw,c=>c.charCodeAt(0));
}
function dimension(s) {
  if(s==="auto")return null;
  const match=/^([1-9][0-9]{0,3})(px|%)?$/.exec(s);
  if(!match)return false;
  const value=Number(match[1]),unit=match[2]??"cells";
  if(value>(unit==="%"?100:MAX_SIDE))return false;
  return {value,unit};
}
const depths=new Map([[0,[1,2,4,8,16]],[2,[8,16]],[3,[1,2,4,8]],[4,[8,16]],[6,[8,16]]]);
export function safeTerminalPng(bytes) {
  if(!(bytes instanceof Uint8Array)||bytes.length>MAX_BYTES||bytes.length<45||!pngSignature.every((value,i)=>bytes[i]===value))return null;
  const view=new DataView(bytes.buffer,bytes.byteOffset,bytes.byteLength);
  let p=8,count=0,width=0,height=0,color=-1,depth=0,palette=0,transparency=false;
  let seenData=false,closedData=false,dataBytes=0,decodedBytes=8;
  const kept=[];
  while(p+12<=bytes.length&&++count<=MAX_CHUNKS){
    const len=view.getUint32(p), typeAt=p+4, start=p+8, end=start+len;
    if(end+4>bytes.length)return null;
    const type=String.fromCharCode(...bytes.subarray(typeAt,start));
    if(!/^[A-Za-z]{2}[A-Z][A-Za-z]$/.test(type)||crc32(bytes,typeAt,end)!==view.getUint32(end))return null;
    let keep=true;
    if(type==="IHDR"){
      if(count!==1||len!==13)return null;
      width=view.getUint32(start);height=view.getUint32(start+4);
      depth=bytes[start+8];color=bytes[start+9];
      if(width<1||height<1||width>MAX_SIDE||height>MAX_SIDE||width*height>MAX_PIXELS||
          !depths.get(color)?.includes(depth)||bytes[start+10]!==0||bytes[start+11]!==0||bytes[start+12]>1)return null;
    } else {
      if(count===1)return null;
      if(type==="PLTE"){
        if(seenData||palette||transparency||color===0||color===4||!len||len%3||len>768)return null;
        palette=len/3;
        if(color===3&&palette>2**depth)return null;
      } else if(type==="tRNS"){
        if(transparency||seenData||
            !(color===3?palette&&len>0&&len<=palette:color===0?len===2:color===2&&len===6))return null;
        transparency=true;
      } else if(type==="IDAT"){
        if(closedData||color===3&&!palette)return null;
        seenData=true;dataBytes+=len;
      } else if(type==="IEND"){
        if(len||!dataBytes||end+4!==bytes.length)return null;
        const safe=new Uint8Array(decodedBytes+12);
        safe.set(pngSignature);
        let offset=8;
        for(const chunk of kept){safe.set(chunk,offset);offset+=chunk.length;}
        safe.set(bytes.subarray(p,end+4),offset);
        return {bytes:safe,width,height,mime:"image/png"};
      } else {
        // Animated PNG is deliberately unsupported. Other ancillary metadata
        // is verified and dropped, including compressed text/profile chunks.
        if(["acTL","fcTL","fdAT"].includes(type)||/^[A-Z]/.test(type))return null;
        keep=false;
      }
    }
    if(seenData&&type!=="IDAT")closedData=true;
    const next=end+4;
    if(keep){kept.push(bytes.subarray(p,next));decodedBytes+=next-p;}
    p=next;
  }
  return null;
}

// Bounded subset of ITU-T T.81 (Annex B): one sequential baseline scan.
export function safeTerminalJpeg(bytes) {
  if(!(bytes instanceof Uint8Array)||bytes.length>MAX_BYTES||bytes.length<20||
     bytes[0]!==0xff||bytes[1]!==0xd8)return null;
  const u16=p=>bytes[p]*256+bytes[p+1];
  const quant=new Set(),huff=new Set(),components=new Map(),keep=[bytes.subarray(0,2)];
  let width=0,height=0,p=2,count=0,hasJfif=false;
  while(p+4<=bytes.length&&++count<=MAX_CHUNKS){
    if(bytes[p]!==0xff)return null;
    const tag=bytes[p+1],len=u16(p+2),start=p+4,end=p+2+len;
    if(len<2||end>bytes.length)return null;
    let preserve=true;
    if(tag===0xe0&&len>=7&&String.fromCharCode(...bytes.subarray(start,start+5))==="JFIF\0"){
      if(hasJfif||len!==16||bytes[end-2]||bytes[end-1])return null;
      hasJfif=true;
    }else if(tag===0xee){
      // Adobe APP14 can change the color transform; never silently strip it.
      return null;
    }else if(tag>=0xe0&&tag<=0xef||tag===0xfe)preserve=false;
    else if(tag===0xdb){
      if(len<67||(len-2)%65!==0)return null;
      for(let q=start;q<end;q+=65){
        const id=bytes[q];
        if(id>3||quant.has(id)||bytes.subarray(q+1,q+65).includes(0))return null;
        quant.add(id);
      }
    }else if(tag===0xc4){
      if(len<20)return null;
      for(let q=start;q<end;){
        if(q+17>end)return null;
        const id=bytes[q++];
        if((id&0xec)!==0||huff.has(id))return null;
        let symbols=0,slots=1;
        for(let j=0;j<16;j++){slots=slots*2-bytes[q+j];symbols+=bytes[q+j];if(slots<=0)return null;}
        q+=16;
        if(!symbols||symbols>256||q+symbols>end)return null;
        for(let j=q;j<q+symbols;j++){
          const val=bytes[j];
          if(id<16?val>11:((val&15)>10||((val&15)===0&&val!==0&&val!==240)))return null;
        }
        huff.add(id);q+=symbols;
      }
    }else if(tag===0xc0){
      if(width||len<11||bytes[start]!==8)return null;
      height=u16(start+1);width=u16(start+3);
      const n=bytes[start+5];
      if((n!==1&&n!==3)||len!==8+3*n||!width||!height||width>MAX_SIDE||height>MAX_SIDE||width*height>MAX_PIXELS)return null;
      let blocks=0;
      for(let q=start+6;q<end;q+=3){
        const id=bytes[q],hv=bytes[q+1],h=hv>>>4,v=hv&15,table=bytes[q+2];
        if(components.has(id)||!h||!v||h>4||v>4||table>3)return null;
        components.set(id,table);blocks+=h*v;
      }
      if(blocks>10)return null;
    }else if(tag===0xda){
      if(!width||bytes[start]!==components.size||len!==6+2*components.size||
         bytes[end-3]!==0||bytes[end-2]!==63||bytes[end-1]!==0)return null;
      const found=new Set();
      for(let q=start+1;q<end-3;q+=2){
        const id=bytes[q],pair=bytes[q+1];
        if(found.has(id)||!quant.has(components.get(id))||
           !huff.has(pair>>>4)||!huff.has(0x10|(pair&15)))return null;
        found.add(id);
      }
      for(let q=end;q+1<bytes.length;q++){
        if(bytes[q]!==0xff)continue;
        const marker=bytes[++q];
        if(marker===0)continue;
        if(marker!==0xd9||q+1!==bytes.length||q===end+1)return null;
        keep.push(bytes.subarray(p,q+1));
        const clean=new Uint8Array(keep.reduce((n,c)=>n+c.length,0));
        let offset=0;
        for(const part of keep){clean.set(part,offset);offset+=part.length;}
        return {bytes:clean,width,height,mime:"image/jpeg"};
      }
      return null;
    }else return null;
    if(preserve)keep.push(bytes.subarray(p,end));
    p=end;
  }
  return null;
}

/** Receives the body *after* '1337;', without BEL/ST. No rendering or I/O. */
export function decodeItermImage(payload) {
  if(typeof payload!=="string"||payload.length>MAX_ITERM_OSC_CHARS||!payload.startsWith("File=")||/[^\x21-\x7e]/.test(payload))return null;
  const colon=payload.indexOf(":");
  if(colon<6||colon>=MAX_HEADER)return null;
  const props=new Map();
  for(const field of payload.slice(5,colon).split(";")){
    const eq=field.indexOf("=");
    if(eq<1)return null;
    const key=field.slice(0,eq), value=field.slice(eq+1);
    if(!value||props.has(key))return null;
    switch(key){
      case "inline": if(value!=="1")return null;break;
      case "name": if(value.length>512||!canonicalBase64(value))return null;break;
      case "type": if(!["image/png",".png","image/jpeg",".jpg",".jpeg"].includes(value))return null;break;
      case "size": if(!/^[1-9][0-9]{0,5}$/.test(value)||Number(value)>MAX_BYTES)return null;break;
      case "width": case "height": if(dimension(value)===false)return null;break;
      case "preserveAspectRatio": if(!/^[01]$/.test(value))return null;break;
      default: return null;
    }
    props.set(key,value);
  }
  if(props.get("inline")!=="1")return null;
  let bytes;
  try { bytes=decodeBase64(payload.slice(colon+1)); }
  catch { return null; }
  if(!bytes||props.has("size")&&bytes.length!==Number(props.get("size")))return null;
  const image=bytes[0]===0xff?safeTerminalJpeg(bytes):safeTerminalPng(bytes);
  const declared=props.get("type");
  if(!image||declared&&(declared==="image/png"||declared===".png")!==(image.mime==="image/png"))return null;
  return {...image, displayWidth:dimension(props.get("width")??"auto"),
    displayHeight:dimension(props.get("height")??"auto"), preserveAspectRatio:props.get("preserveAspectRatio")!=="0"};
}
