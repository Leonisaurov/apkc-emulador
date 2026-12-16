const PREFIX="APKC_TTY_";
const MAX_LINE=400;
const OUTPUT_MAX=256;
export const MAX_TERMINAL_INPUT=192;
const sizes=(rows,cols)=>Number.isInteger(rows)&&rows>=8&&rows<=80&&Number.isInteger(cols)&&cols>=16&&cols<=240;
const encode=bytes=>btoa(String.fromCharCode(...bytes));
function decode(encoded){
  if(encoded.length>344||!/^([A-Za-z0-9+/]{4})*([A-Za-z0-9+/]{3}=|[A-Za-z0-9+/]{2}==)?$/.test(encoded))
    throw new TypeError("Invalid terminal payload.");
  const s=atob(encoded),bytes=Uint8Array.from(s,c=>c.charCodeAt(0));
  if(bytes.length<1||bytes.length>OUTPUT_MAX||encode(bytes)!==encoded)throw new TypeError("Invalid terminal payload.");
  return bytes;
}

/** A single isolated UART terminal session; do not expose a host shell here. */
export function createTerminalWire({sendLine,onReady=()=>{},onData=()=>{},onExit=()=>{},onError=()=>{}}){
  let state="boot",line="",overflow=false,closing=false;
  function fail(reason){state="closed";onError(reason);}
  function receive(text){
    if(!text.startsWith(PREFIX)||state==="closed")return;
    if(state==="boot"){
      const match=/^APKC_TTY_READY ([1-9][0-9]?) ([1-9][0-9]{0,2})$/.exec(text);
      if(match&&sizes(Number(match[1]),Number(match[2]))){
        state="ready";onReady({rows:Number(match[1]),cols:Number(match[2])});
        return;
      }
    }
    const error=/^APKC_TTY_ERROR ([A-Za-z0-9_-]{1,48})$/.exec(text);
    if(error){fail(error[1]);return;}
    if(state==="ready"){
      const out=/^APKC_TTY_DATA (.+)$/.exec(text);
      if(out){
        let bytes;
        try{bytes=decode(out[1]);}catch{fail("PROTOCOL_DATA");return;}
        onData(bytes);return;
      }
      const exit=/^APKC_TTY_EXIT (0|[1-9][0-9]{0,2})$/.exec(text);
      if(exit&&Number(exit[1])<=255){state="closed";onExit(Number(exit[1]));return;}
    }
    fail("PROTOCOL_ORDER");
  }

  return {
    byte(byte){
      if(state==="closed")return;
      if(!Number.isInteger(byte)||byte<0||byte>255){fail("PROTOCOL_BYTE");return;}
      if(byte===10){
        const value=line;
        const tooLong=overflow;
        line="";overflow=false;
        if(tooLong){if(value.startsWith(PREFIX))fail("PROTOCOL_LIMIT");return;}
        receive(value.endsWith("\r")?value.slice(0,-1):value);
      }else if(!overflow){
        if(line.length===MAX_LINE)overflow=true;
        else line+=String.fromCharCode(byte);
      }
    },
    input(bytes){
      if(state!=="ready"||closing||!(bytes instanceof Uint8Array)||bytes.byteLength<1||bytes.byteLength>MAX_TERMINAL_INPUT)return false;
      sendLine("I "+encode(bytes)+"\n");return true;
    },
    resize({cols,rows}){
      if(state!=="ready"||closing||!sizes(rows,cols))return false;
      sendLine("R "+rows+" "+cols+"\n");return true;
    },
    close(){
      if(state!=="ready"||closing)return false;
      closing=true;
      sendLine("C\n");return true;
    },
    end(){
      if(state!=="closed")fail("CONNECTION_ENDED");
    },
  };
}
