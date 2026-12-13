// iTerm2 inline single-record images; never interpret OSC as a file transfer.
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
      case "type": if(value!=="image/png"&&value!==".png")return null;break;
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
  const image=safeTerminalPng(bytes);
  if(!image)return null;
  return {...image, displayWidth:dimension(props.get("width")??"auto"),
    displayHeight:dimension(props.get("height")??"auto"), preserveAspectRatio:props.get("preserveAspectRatio")!=="0"};
}
