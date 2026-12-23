import {TerminalModel,DIRECT_COLOR,virtualPaletteColor,MAX_TERMINAL_REPLY_BURST} from "./model.mjs";
import {MAX_TERMINAL_INPUT} from "./wire.mjs";

const ANSI_KEYS={
  ArrowUp:"\x1b[A",ArrowDown:"\x1b[B",ArrowRight:"\x1b[C",ArrowLeft:"\x1b[D",
  Home:"\x1b[H",End:"\x1b[F",PageUp:"\x1b[5~",PageDown:"\x1b[6~",Insert:"\x1b[2~",Delete:"\x1b[3~",
  Enter:"\r",Backspace:"\x7f",Escape:"\x1b",Tab:"\t",
};
const FUNCTION_KEYS=Object.freeze(Array.from({length:24},(_,i)=>"F"+(i+1)));
const FUNCTION_CSI=[15,17,18,19,20,21,23,24];
const APPLICATION_CURSOR={ArrowUp:"A",ArrowDown:"B",ArrowRight:"C",ArrowLeft:"D",Home:"H",End:"F"};
const EDITING_KEY_CODES={Insert:2,Delete:3,PageUp:5,PageDown:6};
const APPLICATION_KEYPAD={
  Numpad0:"p",Numpad1:"q",Numpad2:"r",Numpad3:"s",Numpad4:"t",Numpad5:"u",Numpad6:"v",
  Numpad7:"w",Numpad8:"x",Numpad9:"y",NumpadMultiply:"j",NumpadAdd:"k",NumpadComma:"l",
  NumpadSubtract:"m",NumpadDecimal:"n",NumpadDivide:"o",NumpadEqual:"X",NumpadEnter:"M"
};
const enc=new TextEncoder();
const CTRL_PUNCTUATION=new Map([[" ",0],["@",0],["[",27],["\\",28],["]",29],["^",30],["_",31],["?",127]]);
function usesApplicationKeypad(event,enabled){
  return enabled&&!event.shiftKey&&!event.ctrlKey&&!event.altKey&&!event.metaKey&&
    !event.getModifierState?.("NumLock")&&!event.getModifierState?.("AltGraph")&&
    Object.hasOwn(APPLICATION_KEYPAD,event.code);
}
const SYNC_OUTPUT_LIMIT_MS=200;

// Classic mouse coordinates are encoded as single bytes, not Unicode.
// The six-byte format cannot represent a column above 223.
export function encodeMouseReport(button,cell,release,encoding){
  const [col,row]=cell;
  if(!Number.isInteger(button)||button<0||button>127||
     !Number.isInteger(col)||!Number.isInteger(row)||col<1||row<1||col>240||row>80)return null;
  if(encoding===1006)return enc.encode(`\x1b[<${button};${col};${row}${release?"m":"M"}`);
  const cb=32+(release?(button&~3)|3:button);
  // XTerm 1005 retains the classic button semantics and prefix, but
  // encodes each coordinate (value+32) as a UTF-8 scalar.
  if(encoding===1005){
    if(cb>127)return null; // only supported button/modifier values
    return enc.encode("\x1b[M"+String.fromCodePoint(cb,col+32,row+32));
  }
  if(encoding!==0||col>223||row>223)return null;
  return Uint8Array.of(27,91,77,cb,col+32,row+32);
}
function displayColor(color,fallback,reverse=false,palette=virtualPaletteColor){
  if(color<0)return fallback;
  if(color>=DIRECT_COLOR&&color<2*DIRECT_COLOR)
    return `rgb(${(color>>>16)&255},${(color>>>8)&255},${color&255})`;
  return palette(color,reverse)??fallback;
}
// Inputs come only from displayColor (fixed palette/defaults or bounded RGB).
function faintForeground(fg,bg){
  const channels=color=>{
    if(color.startsWith("rgb("))return color.slice(4,-1).split(",").map(Number);
    const hex=color.slice(1);
    return hex.length===3?[...hex].map(n=>parseInt(n+n,16)):
      [0,2,4].map(i=>parseInt(hex.slice(i,i+2),16));
  };
  const back=channels(bg);
  return "rgb("+channels(fg).map((n,i)=>Math.round((3*n+2*back[i])/5)).join(",")+")";
}
const boundedSize=(n,min,max)=>Number.isFinite(n)?Math.min(max,Math.max(min,Math.trunc(n))):min;

export function encodeTerminalText(text){
  if (typeof text !== "string" || !text.length || text.length > MAX_TERMINAL_INPUT ||
      /[\u0000-\u001f\u007f-\u009f\ud800-\udfff]/u.test(text)) return null;
  const bytes=enc.encode(text);
  return bytes.length <= MAX_TERMINAL_INPUT ? bytes : null;
}

const PASTE_START=enc.encode("\x1b[200~"), PASTE_END=enc.encode("\x1b[201~");
export function encodeTerminalPaste(text,bracketed=false){
  if(!bracketed)return encodeTerminalText(text);
  // A negotiated paste may carry data line breaks, never terminal keys.
  // Check size before normalizing CRLF; reject bare CR and every other control.
  if(typeof text!=="string"||!text.length||text.length>2*MAX_TERMINAL_INPUT)return null;
  const normalized=text.replace(/\r\n/g,"\n");
  if(/[\u0000-\u0009\u000b-\u001f\u007f-\u009f\ud800-\udfff]/u.test(normalized))
    return null;
  const body=enc.encode(normalized);
  const length=PASTE_START.length+body.length+PASTE_END.length;
  if(length>MAX_TERMINAL_INPUT)return null;
  const wire=new Uint8Array(length);
  wire.set(PASTE_START);wire.set(body,PASTE_START.length);
  wire.set(PASTE_END,PASTE_START.length+body.length);
  return wire;
}

// Kitty flag 1 distinguishes control aliases and Escape. No host/global
// hooks: the caller already owns the trusted focused terminal input.
// Browser layout labels are authoritative; only ASCII letters are
// normalized when Caps/Shift changes the case. Alternate layout fields
// (flag 4), event types, and full text reports are not claimed.
const KITTY_DISAMBIGUATED_KEYS=new Map([["Escape",27],["Enter",13],["Tab",9],["Backspace",127]]);
function kittyDisambiguatedKey(event){
  const key=event.key,modified=!!(event.shiftKey||event.ctrlKey||event.altKey);
  const special=KITTY_DISAMBIGUATED_KEYS.get(key);
  let code=null;
  if(special!==undefined&&(modified||key==="Escape"))code=special;
  else if((event.ctrlKey||event.altKey)&&typeof key==="string"&&[...key].length===1&&encodeTerminalText(key))
    code=/^[A-Z]$/.test(key)?key.toLowerCase().codePointAt(0):key.codePointAt(0);
  if(code===null)return null;
  const modifier=1+(event.shiftKey?1:0)+(event.altKey?2:0)+(event.ctrlKey?4:0);
  return enc.encode(`\x1b[${code}${modifier===1?"":";"+modifier}u`);
}

export function encodeKey(event,applicationCursor=false,applicationKeypad=false,newLineMode=false,backarrowSendsBs=false,vt52Mode=false,keyboardFlags=0){
  if(event.isComposing||event.keyCode===229||event.metaKey)return null;
  const key=event.key;
  // Some layouts report AltGraph as Ctrl+Alt as well. Only use the
  // explicitly reported modifier, never infer it from that chord.
  if(event.getModifierState?.("AltGraph"))
    return typeof key==="string"&&[...key].length===1?encodeTerminalText(key):null;
  if(!vt52Mode&&(keyboardFlags&1)){
    // A physical application keypad retains its negotiated legacy codes.
    // Alt+navigation/function keys stay outside the terminal, as before.
    if(!usesApplicationKeypad(event,applicationKeypad)){
      const kitty=kittyDisambiguatedKey(event);
      if(kitty)return kitty;
    }
  }
  if(event.altKey)return null;
  if(vt52Mode){
    // VT52 has unmodified cursor keys and three PF keys. Do not emit
    // ANSI CSI/SS3 for navigation or invented modified-key forms.
    if(usesApplicationKeypad(event,applicationKeypad)&&/^Numpad(?:[0-9]|Decimal|Enter)$/.test(event.code))
      return enc.encode("\x1b?"+APPLICATION_KEYPAD[event.code]);
    if(!event.ctrlKey&&!event.shiftKey){
      if(["ArrowUp","ArrowDown","ArrowLeft","ArrowRight"].includes(key))return enc.encode("\x1b"+APPLICATION_CURSOR[key]);
      if(/^F[1-3]$/.test(key))return enc.encode("\x1b"+"PQR"[Number(key.slice(1))-1]);
    }
    if(event.ctrlKey){
      const c=/^[A-Za-z]$/.test(key)?key.toUpperCase().charCodeAt(0):0;
      const code=c>=65&&c<=90?c-64:CTRL_PUNCTUATION.get(key);
      return code===undefined?null:Uint8Array.of(code);
    }
    if(key==="Backspace")return Uint8Array.of(8);
    if(key==="Delete")return Uint8Array.of(127);
    if(key==="Enter")return Uint8Array.of(13);
    if(key==="Escape")return Uint8Array.of(27); // Shift+Escape still releases frontend focus.
    if(key==="Tab")return event.shiftKey?null:Uint8Array.of(9);
    return typeof key==="string"&&[...key].length===1?encodeTerminalText(key):null;
  }
  const functionIndex=FUNCTION_KEYS.indexOf(key);
  if(functionIndex>=0){
    // xterm terminfo names Shift+F1–F12 as kf13–kf24. A keyboard
    // reporting those bare higher keys can use the same sequences.
    const extended=functionIndex>=12;
    if(extended&&(event.shiftKey||event.ctrlKey))return null;
    const index=extended?functionIndex-12:functionIndex;
    const modifier=1+(event.shiftKey||extended?1:0)+(event.ctrlKey?4:0);
    if(index<4){
      const final="PQRS"[index];
      return enc.encode(modifier===1?"\x1bO"+final:`\x1b[1;${modifier}${final}`);
    }
    return enc.encode(`\x1b[${FUNCTION_CSI[index-4]}${modifier===1?"":";"+modifier}~`);
  }
  if((event.shiftKey||event.ctrlKey)&&!event.code?.startsWith("Numpad")){
    const modifier=1+(event.shiftKey?1:0)+(event.ctrlKey?4:0);
    if(Object.hasOwn(APPLICATION_CURSOR,key))return enc.encode(`\x1b[1;${modifier}${APPLICATION_CURSOR[key]}`);
    if(Object.hasOwn(EDITING_KEY_CODES,key))return enc.encode(`\x1b[${EDITING_KEY_CODES[key]};${modifier}~`);
  }
  if(event.ctrlKey){
    const c=/^[A-Za-z]$/.test(key)?key.toUpperCase().charCodeAt(0):0;
    const code=c>=65&&c<=90?c-64:CTRL_PUNCTUATION.get(key);
    return code===undefined?null:Uint8Array.of(code);
  }
  // Browser reports a physical Numpad code even when Num Lock is off
  // and its key label is a navigation key. Keep main/touch keys separate.
  if(usesApplicationKeypad(event,applicationKeypad))return enc.encode("\x1bO"+APPLICATION_KEYPAD[event.code]);
  if(key==="Backspace"&&backarrowSendsBs)return Uint8Array.of(8);
  if(key==="Enter"&&newLineMode)return enc.encode("\r\n");
  if(key==="Tab"&&event.shiftKey)return enc.encode("\x1b[Z");
  if(applicationCursor&&Object.hasOwn(APPLICATION_CURSOR,key))return enc.encode("\x1bO"+APPLICATION_CURSOR[key]);
  if(Object.hasOwn(ANSI_KEYS,key))return enc.encode(ANSI_KEYS[key]);
  // A browser key label supplies text only; wire controls come from
  // the explicit key and modifier cases above.
  return typeof key==="string"&&[...key].length===1?encodeTerminalText(key):null;
}

// A per-session bucket, independent of parser resets and UART chunk sizes.
// No timers and no retry queue: an abusive stream cannot defer replies past
// finish or grow them without bound. Eight bounded reports share the same input queue ceiling.
export function terminalReplyBudget(now){
  const period=125;
  let tokens=MAX_TERMINAL_REPLY_BURST, last=now();
  return count=>{
    const time=now(), elapsed=time-last;
    if(elapsed>=period){
      const periods=Math.floor(elapsed/period);
      tokens=Math.min(MAX_TERMINAL_REPLY_BURST,tokens+periods);
      last+=periods*period;
    }
    const allowed=Math.min(count,tokens);
    tokens-=allowed;
    return allowed;
  };
}

export function mountTerminal(target,{cols=80,rows=24,onInput=()=>{},onResize=()=>{},directTyping=false,onReleaseFocus=null}={}){
  const doc=target.ownerDocument;
  const win=doc.defaultView;
  const bounded=(c,r)=>[boundedSize(c,16,240),boundedSize(r,8,80)];
  const model=new TerminalModel(...bounded(cols,rows));
  const palette=(index,rev)=>model.paletteColor(index,rev);
  const screen=doc.createElement("div");
  screen.className="apkc-terminal";
  screen.tabIndex=0;
  screen.setAttribute("role","region");
  screen.setAttribute("aria-label","Terminal Java");
  screen.setAttribute("aria-description","Con el foco, el teclado se envía a la terminal. Ctrl+Mayús+C copia la selección. Ctrl+Mayús+V pega. "+
    (typeof onReleaseFocus==="function"?"Mayúsculas+Escape devuelve el foco a los controles.":"Mayúsculas+Escape sale del foco."));
  const display=doc.createElement("pre");
  display.className="apkc-terminal-grid";
  const images=doc.createElement("div");
  images.className="apkc-terminal-images";
  const cellProbe=doc.createElement("span");
  cellProbe.className="apkc-terminal-cell-probe";
  cellProbe.setAttribute("aria-hidden","true");
  images.append(cellProbe);
  const page=doc.createElement("div");
  page.className="apkc-terminal-page";
  page.append(display,images);
  screen.append(page);
  const editor=directTyping?doc.createElement("textarea"):null;
  if(editor){
    editor.className="apkc-terminal-ime";
    editor.setAttribute("aria-label","Teclado de la terminal");
    editor.autocomplete="off";
    editor.autocapitalize="off";
    editor.spellcheck=false;
    editor.enterKeyHint="enter";
    editor.tabIndex=-1;
    screen.append(editor);
  }
  const history=doc.createElement("details");
  history.className="apkc-terminal-history";
  const historyToggle=doc.createElement("summary");
  historyToggle.textContent="Salida anterior";
  const historyText=doc.createElement("pre");
  historyText.tabIndex=0;
  historyText.setAttribute("aria-label","Texto de la salida anterior");
  const clearHistory=doc.createElement("button");
  clearHistory.type="button";
  clearHistory.textContent="Borrar salida anterior";
  history.append(historyToggle,historyText,clearHistory);
  const frameHost=doc.createElement("div");
  frameHost.className="apkc-terminal-frame";
  const bell=doc.createElement("span");
  bell.className="apkc-terminal-bell";
  bell.hidden=true;
  bell.setAttribute("aria-hidden","true");
  bell.textContent="Aviso de terminal";
  frameHost.append(screen,bell);
  target.append(frameHost,history);
  let destroyed=false,finished=false,suspended=false,frame=null,renderEpoch=0;
  let bellTimer=null, bellReadyAt=-Infinity;
  function clearBell(){
    bell.hidden=true;
    if(bellTimer!==null)win.clearTimeout(bellTimer);
    bellTimer=null;
  }
  function signalBell(){
    if(finished||suspended||doc.hidden)return;
    const time=win.performance.now();
    if(time<bellReadyAt)return;
    bellReadyAt=time+3000;
    bell.hidden=false;
    bellTimer=win.setTimeout(clearBell,1000);
  }
  function hideBellOnBackground(){if(doc.hidden)clearBell();}
  doc.addEventListener("visibilitychange",hideBellOnBackground);
  let syncTimeout=null,forcePaint=false;
  let historyRevision=-1, paintedHistory=[];
  const renderHeld=()=>model.synchronizedOutput&&!forcePaint;
  function clearSyncTimer(){
    if(syncTimeout!==null)win.clearTimeout(syncTimeout);
    syncTimeout=null;
  }
  function releaseSync(){
    clearSyncTimer();
    model.synchronizedOutput=false;
    forcePaint=true;
  }
  function applySyncState(){
    if(!model.synchronizedOutput){clearSyncTimer();return;}
    if(suspended||finished||syncTimeout!==null)return;
    if(frame!==null&&!forcePaint){win.cancelAnimationFrame(frame);frame=null;}
    renderEpoch++;
    // Repeated begin requests cannot extend the lifetime of this hold.
    syncTimeout=win.setTimeout(()=>{releaseSync();schedule();},SYNC_OUTPUT_LIMIT_MS);
  }
  function paintHistory(){
    if(suspended||renderHeld()||!history.open||historyRevision===model.historyVersion)return;
    // Bounded, plain text; never interpret the terminal output as markup.
    const rows=model.previousOutput();
    const previous=historyText.firstChild;
    // Preserve native selection handles during ordinary append. A ring
    // eviction or clear replaces the text so removed lines cannot be copied.
    if(previous?.nodeType===3&&paintedHistory.length&&rows.length>paintedHistory.length&&
       paintedHistory.every((row,i)=>row===rows[i]))
      previous.appendData("\n"+rows.slice(paintedHistory.length).join("\n"));
    else historyText.textContent=rows.length?rows.join("\n"):"Todavía no hay salida anterior.";
    paintedHistory=rows;
    clearHistory.disabled=!rows.length;
    historyRevision=model.historyVersion;
  }
  function toggleHistory(){
    historyRevision=-1;
    paintedHistory=[];
    if(suspended)return;
    if(history.open)paintHistory();
    else historyText.textContent="";
  }
  function clearPreviousOutput(){if(!suspended){model.clearScrollback();paintHistory();}}
  history.addEventListener("toggle",toggleHistory);
  clearHistory.addEventListener("click",clearPreviousOutput);
  const replyBudget=terminalReplyBudget(()=>win.performance.now());
  let painted=[], paintedReverse=null, paintedPalette=null, renderedImages=null, renderedGeometry="", renderedNodes=new Map(), bitmapsInFlight=0;
  const requestedBitmap=new WeakSet();
  function pumpBitmaps(){
    if(destroyed||suspended||renderHeld()||typeof win.createImageBitmap!=="function")return;
    for(const [image,canvas] of renderedNodes){
      if(bitmapsInFlight>=2)return;
      if((image.mime!=="image/png"&&image.mime!=="image/jpeg")||requestedBitmap.has(canvas))continue;
      requestedBitmap.add(canvas);
      const context=canvas.getContext("2d");
      if(!context)continue;
      const epoch=renderEpoch;
      const current=()=>!destroyed&&!suspended&&!renderHeld()&&epoch===renderEpoch&&renderedNodes.get(image)===canvas;
      bitmapsInFlight++;
      // Decoding already dispatched may finish while hidden. Close its bitmap
      // without drawing; a fresh visible render is allowed to retry it.
      Promise.resolve().then(()=>current()?win.createImageBitmap(new win.Blob([image.bytes],{type:image.mime})):null).then(bitmap=>{
        if(!bitmap)return;
        try{
          if(current()&&bitmap.width===image.width&&bitmap.height===image.height)
            context.drawImage(bitmap,0,0);
        }finally {bitmap.close();}
      }).catch(()=>{
        if(current())canvas.remove();
      }).finally(()=>{
        if(!current())requestedBitmap.delete(canvas);
        bitmapsInFlight--;
        // Let a queued visible paint reconcile canvases before trying again.
        if(frame===null)pumpBitmaps();
      });
    }
  }
  function paintGraphics(list){
    const rect=cellProbe.getBoundingClientRect();
    model.setImageCellMetrics(rect.width,rect.height);
    const geometry=[model.cols,model.rows,model.cellWidth,model.cellHeight].join("/");
    if(renderedImages===list&&renderedGeometry===geometry){pumpBitmaps();return;}
    renderedImages=list;renderedGeometry=geometry;
    for(const [image,node] of renderedNodes)
      if(!list.includes(image)){node.remove();renderedNodes.delete(image);}
    for(const image of list){
      const size=model.imageGeometry(image);
      if(!size)continue;
      const existing=renderedNodes.get(image);
      if(existing){
        existing.style.width=size.width+"px";
        existing.style.height=size.height+"px";
        continue;
      }
      const canvas=doc.createElement("canvas");
      canvas.className="apkc-terminal-image";
      canvas.setAttribute("role","img");
      canvas.setAttribute("aria-label",image.protocol==="sixel"?"Imagen SIXEL":
        image.protocol==="osc"?"Imagen iTerm2":"Imagen Kitty");
      canvas.width=image.width;
      canvas.height=image.height;
      canvas.style.left=image.x+"ch";
      canvas.style.top=image.y*1.25+"em";
      canvas.style.width=size.width+"px";
      canvas.style.height=size.height+"px";
      renderedNodes.set(image,canvas);
      images.append(canvas);
      const context=canvas.getContext("2d");
      if(!context)continue;
      if(image.rgba){
        const raster=context.createImageData(image.width,image.height);
        raster.data.set(image.rgba);
        context.putImageData(raster,0,0);
      }
    }
    pumpBitmaps();
  }

  function style(a,cursorStyle,reverse){
    const defaultFg=model.defaultColor(true,reverse), defaultBg=model.defaultColor(false,reverse);
    let fg=displayColor(a.fg,defaultFg,reverse,palette),bg=displayColor(a.bg,defaultBg,reverse,palette);
    if(a.inverse)[fg,bg]=[bg,fg];
    if(a.faint)fg=faintForeground(fg,bg);
    const cellFg=fg,cellBg=bg;
    const cursorColor=model.cursorColor(reverse);
    if(cursorStyle===1||cursorStyle===2)[fg,bg]=[defaultBg,cursorColor];
    const underlineColor=!a.conceal&&a.underline&&a.ul>=0?displayColor(a.ul,fg,reverse,palette):"";
    return {fg,bg,cellFg,cellBg,cursorColor,underlineColor,bold:a.bold,italic:a.italic,underline:!a.conceal&&a.underline,strike:!a.conceal&&a.strike,overline:!a.conceal&&a.overline,blink:!a.conceal&&a.blink,cursorStyle};
  }
  function paint(){
    frame=null;
    if(destroyed||suspended||renderHeld())return;
    const data=model.screen, reverse=model.reverseScreen;
    const needsRepaint=paintedReverse!==reverse||paintedPalette!==model.paletteVersion;
    if(needsRepaint){
      screen.style.backgroundColor=model.defaultColor(false,reverse);
      screen.style.color=model.defaultColor(true,reverse);
      paintedReverse=reverse;paintedPalette=model.paletteVersion;
    }
    for(let y=0;y<model.rows;y++){
      const cells=data.grid[y];
      const cursor=model.cursorVisible&&!model.linuxCursorHidden&&y===data.y?data.x:-1;
      const cursorStyle=cursor<0?0:model.cursorStyle;
      const cursorEmphasis=cursor>=0&&model.cursorVeryVisible;
      const old=painted[y];
      if(!needsRepaint&&old?.cursor===cursor&&old.cursorStyle===cursorStyle&&
          old.cursorEmphasis===cursorEmphasis&&old.cells.length===cells.length&&
          cells.every((cell,x)=>cell===old.cells[x]))continue;
      const line=doc.createElement("div");
      line.className="apkc-terminal-row";
      let textSpan=null,previous="",text="";
      for(let x=0;x<model.cols;x++){
        const cell=cells[x];
        if(cell.continuation)continue;
        const wide=Boolean(cell.widePair);
        const look=style(cell,x===cursor||(wide&&x+1===cursor)?cursorStyle:0,reverse);
        const id=[look.fg,look.bg,+look.bold,+look.italic,look.underline||0,look.underlineColor,+look.strike,+look.overline,+look.blink,look.cursorStyle].join("/");
        if(wide||id!==previous){
          if(textSpan)textSpan.textContent=text;
          text="";
          const span=doc.createElement("span");
          let glyph=span;
          if(look.blink){
            // Blink the glyphs and their decorations, not the cell or cursor.
            glyph=doc.createElement("span");
            glyph.className="apkc-terminal-text-blink";
            span.append(glyph);
          }
          textSpan=glyph;
          span.style.color=look.fg;
          span.style.backgroundColor=look.bg;
          if(look.bold)span.style.fontWeight="bold";
          if(look.italic)span.style.fontStyle="italic";
          const separateUnderline=typeof look.underline==="string"||Boolean(look.underlineColor);
          if((look.underline===true&&!separateUnderline)||look.strike||look.overline)
            glyph.style.textDecorationLine=[look.underline===true&&!separateUnderline?"underline":"",look.strike?"line-through":"",look.overline?"overline":""].filter(Boolean).join(" ");
          if(separateUnderline){
            // Underline color/style must not affect strike or overline.
            textSpan=doc.createElement("span");
            textSpan.style.textDecorationLine="underline";
            if(typeof look.underline==="string")textSpan.style.textDecorationStyle=look.underline;
            if(look.underlineColor)textSpan.style.textDecorationColor=look.underlineColor;
            glyph.append(textSpan);
          }
          if(look.cursorStyle){
            span.className="apkc-terminal-cursor";
            span.dataset.cursorStyle=look.cursorStyle;
            if(cursorEmphasis)span.dataset.cursorEmphasis="high";
            if(look.cursorStyle>=3)span.style.setProperty("--apkc-cursor-color",look.cursorColor);
            if(look.cursorStyle===1){
              span.style.setProperty("--apkc-cursor-cell-fg",look.cellFg);
              span.style.setProperty("--apkc-cursor-cell-bg",look.cellBg);
            }
          }
          if(wide){
            // Reserve the same width as two ASCII cells even when Chromium
            // chooses a proportional fallback font for this code point.
            span.classList.add("apkc-terminal-wide");
          }
          line.append(span);
          previous=wide?"":id;
        }
        // Conceal hides only the rendered glyph, not its cell or background.
        // No glyph in the DOM also keeps selections/accessibility from revealing it.
        text+=cells[x].conceal?" ":cells[x].ch;
      }
      if(textSpan)textSpan.textContent=text;
      if(old)old.line.replaceWith(line);
      else display.append(line);
      painted[y]={line,cells:cells.slice(),cursor,cursorStyle,cursorEmphasis};
    }
    while(painted.length>model.rows)painted.pop().line.remove();
    paintGraphics(data.images);
    paintHistory();
    forcePaint=false;
  }
  function schedule(){if(!destroyed&&!suspended&&!renderHeld()&&frame===null)frame=win.requestAnimationFrame(paint);}
  function clipboardChord(event,key){
    return event.ctrlKey&&event.shiftKey&&!event.altKey&&!event.metaKey&&
      !event.isComposing&&event.keyCode!==229&&event.key.toLowerCase()===key;
  }
  function copyShortcut(event){
    if(!clipboardChord(event,"c"))return false;
    event.preventDefault(); // Never turn the copy shortcut into PTY interrupt.
    if(destroyed||suspended||!event.isTrusted||event.repeat)return true;
    const pane=event.currentTarget===screen?display:historyText;
    if(pane===historyText&&!history.open)return true;
    const selection=win.getSelection();
    if(!selection||selection.isCollapsed||selection.rangeCount!==1||
       !pane.contains(selection.anchorNode)||!pane.contains(selection.focusNode))return true;
    const text=selection.toString();
    if(text&&win.navigator.clipboard?.writeText)
      void win.navigator.clipboard.writeText(text).catch(()=>{});
    return true;
  }
  const canType=()=>!destroyed&&!finished&&!suspended;
  const ownsKeyboard=()=>doc.activeElement===screen||Boolean(editor&&doc.activeElement===editor);
  let composing=false,compositionCommit=null,compositionText="",touchStart=null,editorSubmitted=false;
  function resetEditor(){
    if(!editor)return;
    composing=false;editorSubmitted=false;
    if(compositionCommit!==null)win.clearTimeout(compositionCommit);
    compositionCommit=null;compositionText="";
    editor.value="";
  }
  function openKeyboard(){
    if(!editor||!canType())return false;
    editor.focus({preventScroll:true});
    return doc.activeElement===editor;
  }
  function commitEditorText(fallback=""){
    if(!editor||!canType()||doc.activeElement!==editor){resetEditor();return;}
    const bytes=encodeTerminalText(editor.value||fallback);
    editor.value="";
    if(bytes)onInput(bytes);
  }
  function editorInput(event){
    if(!event.isTrusted||composing||event.isComposing||compositionCommit!==null)return;
    commitEditorText();
  }
  function editorBeforeInput(event){
    if(!event.isTrusted||composing||event.isComposing||!canType())return;
    const key={insertLineBreak:"Enter",insertParagraph:"Enter",deleteContentBackward:"Backspace",deleteContentForward:"Delete"}[event.inputType];
    if(!key)return;
    event.preventDefault();
    flushComposition();
    const bytes=encodeKey({key},model.applicationCursor,false,model.newLineMode,model.backarrowSendsBs,model.vt52Mode,model.keyboardFlags);
    if(bytes&&onInput(bytes)!==false&&key==="Enter")editorSubmitted=true;
  }
  function editorCompositionStart(){resetEditor();composing=true;}
  function takeConfirmedComposition(){
    // Send only the completed native composition confirmed by the editor,
    // never an unfinished candidate or a canceled composition.
    const bytes=editor&&canType()&&compositionCommit!==null&&editor.value===compositionText
      ?encodeTerminalText(compositionText):null;
    resetEditor();
    return bytes;
  }
  function editorBlur(){
    const bytes=takeConfirmedComposition();
    if(bytes)onInput(bytes);
  }
  function flushComposition(){
    if(compositionCommit===null)return;
    win.clearTimeout(compositionCommit);
    compositionCommit=null;
    const text=compositionText;
    compositionText="";
    commitEditorText(text);
  }
  function editorCompositionEnd(event){
    if(!composing)return;
    composing=false;
    // Some IMEs expose the final input before compositionend, others after it.
    // Let that event settle without sending the candidate or commit twice.
    compositionText=event.data;
    compositionCommit=win.setTimeout(flushComposition,0);
  }
  function startTouchTyping(event){
    if(editor&&canType()&&event.isTrusted&&event.isPrimary&&event.pointerType==="touch"){
      touchStart={x:event.clientX,y:event.clientY,time:event.timeStamp,
        afterSubmit:editorSubmitted&&doc.activeElement===editor&&win.getSelection()?.isCollapsed===true};
      editorSubmitted=false;
    }
  }
  function openOnTouch(event){
    const start=touchStart;
    touchStart=null;
    if(!editor||!event.isTrusted||event.pointerType!=="touch"||!start||model.mouseTracking||
       event.timeStamp-start.time>500||Math.abs(event.clientX-start.x)>8||
       Math.abs(event.clientY-start.y)>8)return;
    const selection=win.getSelection();
    if(!selection)return;
    // Chromium can still count this as a second tap even though Enter
    // submitted text between taps. It selects a grid word and steals the
    // keyboard before click. Recover only from that newly created range;
    // ordinary double taps or a selection already present are untouched.
    const interruptedClick=event.detail===2&&start.afterSubmit&&
      display.contains(selection.anchorNode)&&display.contains(selection.focusNode);
    if(!selection.isCollapsed&&!interruptedClick)return;
    if(openKeyboard()){
      if(interruptedClick&&!selection.isCollapsed)selection.removeAllRanges();
      event.preventDefault();
    }
  }
  function input(event){
    if(destroyed||suspended||!ownsKeyboard())return;
    // Normally the editor owns printable text (including IME). A physical
    // keypad key with a negotiated escape must bypass native text insertion.
    if(event.target===editor&&
       (composing||event.isComposing||event.keyCode===229||
         (!event.ctrlKey&&!event.altKey&&!event.metaKey&&[...event.key].length===1&&
           !usesApplicationKeypad(event,model.applicationKeypad))))return;
    if(copyShortcut(event)||finished)return;
    if(event.target===editor)flushComposition();
    // Keep Ctrl+V as a terminal key; Ctrl+Shift+V may invoke the browser's
    // explicit paste command, whose trusted event supplies plain text.
    if(clipboardChord(event,"v"))return;
    const bytes=encodeKey(event,model.applicationCursor,model.applicationKeypad,model.newLineMode,model.backarrowSendsBs,model.vt52Mode,model.keyboardFlags);
    if(!bytes)return;
    // Tab continues the terminal's own interaction; Escape provides a focus exit via Shift+Escape.
    if(event.key==="Escape"&&event.shiftKey){
      event.preventDefault();
      // The standalone terminal retains its blur-only contract. In a
      // hosted view, a trusted release can restore a visible host control
      // instead of leaving keyboard navigation at BODY (notably a dialog).
      if(event.isTrusted&&typeof onReleaseFocus==="function")onReleaseFocus();
      if(ownsKeyboard())doc.activeElement.blur();
      return;
    }
    event.preventDefault();
    if(onInput(bytes)!==false&&event.target===editor&&event.key==="Enter")editorSubmitted=true;
  }
  function pasteText(text){
    if(destroyed||finished||suspended)return "not-ready";
    const bytes=encodeTerminalPaste(text,model.bracketedPaste);
    if(!bytes)return "invalid";
    return onInput(bytes)===false?"not-ready":"sent";
  }
  function paste(event){
    if(suspended||!event.isTrusted||!ownsKeyboard()||!event.clipboardData)return;
    event.preventDefault();
    pasteText(event.clipboardData.getData("text/plain"));
  }
  let mousePress=null,lastHover=null,hoverAt=-Infinity;
  function mouseCell(event){
    const box=display.getBoundingClientRect(), cell=cellProbe.getBoundingClientRect();
    if(!cell.width||!cell.height)return null;
    const col=1+Math.floor((event.clientX-box.left)/cell.width);
    const row=1+Math.floor((event.clientY-box.top)/cell.height);
    return col>=1&&col<=model.cols&&row>=1&&row<=model.rows&&(!model.classicMouseButtons||col<=223)?[col,row]:null;
  }
  function mouseWire(button,cell,release){return encodeMouseReport(button,cell,release,model.mouseEncoding);}
  function onPointerDown(event){
    if(destroyed||finished||suspended||!model.mouseButtons||!event.isTrusted||
       !event.isPrimary||event.shiftKey||event.metaKey||mousePress||event.button<0||event.button>2)return;
    const cell=mouseCell(event);
    if(!cell)return;
    const touch=event.pointerType==="touch";
    const button=event.button|(event.altKey?8:0)|(event.ctrlKey?16:0);
    mousePress={id:event.pointerId,version:model.mouseModeVersion,cell,button,touch,x:event.clientX,y:event.clientY};
    if(touch)return; // Let the browser scroll a touch drag. Only send completed taps.
    event.preventDefault();
    screen.focus({preventScroll:true});
    const claim=mousePress;
    if(!claim||claim.version!==model.mouseModeVersion)return;
    claim.sent=true;
    if(onInput(mouseWire(button,cell,false))===false){mousePress=null;return;}
    if(mousePress!==claim)return;
    try{display.setPointerCapture(event.pointerId);}
    catch{ // Ownership disappeared during dispatch; do not leave a press pending.
      if(mousePress===claim){
        mousePress=null;
        if(!destroyed&&!finished&&!suspended&&claim.version===model.mouseModeVersion)
          onInput(mouseWire(button,cell,true));
      }
    }
  }
  function onPointerMove(event){
    const press=mousePress;
    if(!event.isTrusted)return;
    if(!press){
      if(destroyed||finished||suspended||!model.mouseHover||doc.activeElement!==screen||
         !event.isPrimary||(event.pointerType!=="mouse"&&event.pointerType!=="pen")||
         event.buttons!==0||event.shiftKey||event.metaKey)return;
      const cell=mouseCell(event), prev=lastHover;
      if(!cell||event.timeStamp-hoverAt<25||
         prev?.version===model.mouseModeVersion&&prev.page===model.alternateMode&&
         prev.cell[0]===cell[0]&&prev.cell[1]===cell[1])return;
      hoverAt=event.timeStamp;
      const button=35|(event.altKey?8:0)|(event.ctrlKey?16:0);
      if(onInput(mouseWire(button,cell,false))!==false)
        lastHover={cell,version:model.mouseModeVersion,page:model.alternateMode};
      return;
    }
    if(press.id!==event.pointerId)return;
    if(press.touch){
      if(Math.abs(event.clientX-press.x)>8||Math.abs(event.clientY-press.y)>8)mousePress=null;
      return; // Keep touch drag/pan local; never send a synthetic guest press.
    }
    if(!press.sent||destroyed||finished||suspended||!model.mouseDrag||
       press.version!==model.mouseModeVersion||event.shiftKey||event.metaKey)return;
    const kind=press.button&3, mask=kind===0?1:kind===1?4:2;
    if(!(event.buttons&mask))return;
    const cell=mouseCell(event), prev=press.lastCell??press.cell;
    if(!cell||(prev[0]===cell[0]&&prev[1]===cell[1]))return;
    // Bound terminal input even if a high-frequency device crosses many cells.
    if(press.sampledAt!==undefined&&event.timeStamp-press.sampledAt<25)return;
    press.sampledAt=event.timeStamp;
    const button=kind|32|(event.altKey?8:0)|(event.ctrlKey?16:0);
    if(onInput(mouseWire(button,cell,false))!==false)press.lastCell=cell;
  }
  function onPointerEnd(event){
    const press=mousePress;
    if(!press||press.id!==event.pointerId||!event.isTrusted)return;
    mousePress=null;
    if(destroyed||finished||suspended||!model.mouseButtons||press.version!==model.mouseModeVersion)return;
    const up=event.type==="pointerup", cell=up?mouseCell(event):null;
    if(press.touch){
      if(cell&&cell[0]===press.cell[0]&&cell[1]===press.cell[1]){
        screen.focus({preventScroll:true});
        if(!finished&&!destroyed&&!suspended&&press.version===model.mouseModeVersion)
          onInput(Uint8Array.from([...mouseWire(press.button,cell,false),...mouseWire(press.button,cell,true)]));
      }
    }else onInput(mouseWire(press.button,cell??press.lastCell??press.cell,true));
  }
  function onWheel(event){
    if(destroyed||finished||suspended||!event.isTrusted||
       event.shiftKey||event.ctrlKey||event.metaKey||!Number.isFinite(event.deltaY)||
       Math.abs(event.deltaY)<=Math.abs(event.deltaX))return;
    const cell=mouseCell(event);
    if(!cell)return;
    if(!model.mouseButtons){
      if(!model.alternateScroll||!model.alternateMode||model.mouseTracking||event.altKey)return;
      const bytes=encodeKey({key:event.deltaY<0?"ArrowUp":"ArrowDown"},model.applicationCursor,false,false,false,model.vt52Mode,model.keyboardFlags);
      if(onInput(bytes)!==false)event.preventDefault();
      return;
    }
    // Wheel movement is a press-only mouse event in both supported encodings. Send one bounded pulse per
    // browser event without exposing magnitude, pixel position or device kind.
    const button=(event.deltaY<0?64:65)|(event.altKey?8:0);
    if(onInput(mouseWire(button,cell,false))!==false)event.preventDefault();
  }
  function onMouseMenu(event){
    if(!destroyed&&!finished&&!suspended&&model.mouseButtons&&event.isTrusted&&!event.shiftKey&&mouseCell(event))event.preventDefault();
  }
  function cancelMultiTouch(event){
    // A pinch can start outside the grid while its first contact is still
    // captured here. Once it becomes multi-touch, it is never a guest tap.
    if(event.isTrusted&&event.touches.length>1&&mousePress?.touch)mousePress=null;
  }
  doc.addEventListener("touchstart",cancelMultiTouch,{capture:true,passive:true});
  display.addEventListener("pointerdown",onPointerDown);
  display.addEventListener("pointermove",onPointerMove);
  display.addEventListener("pointerup",onPointerEnd);
  display.addEventListener("pointercancel",onPointerEnd);
  display.addEventListener("lostpointercapture",onPointerEnd);
  display.addEventListener("contextmenu",onMouseMenu);
  function onPointerLeave(){lastHover=null;}
  display.addEventListener("pointerleave",onPointerLeave);
  display.addEventListener("wheel",onWheel,{passive:false});
  function reportFocus(event){
    // Limit reporting to changes on this terminal's input surface. Do not
    // expose window focus/visibility, relatedTarget or unsolicited state.
    if(destroyed||finished||suspended||!model.focusReporting||!event.isTrusted||
       (event.target!==screen&&event.target!==editor)||
       event.relatedTarget===screen||(editor&&event.relatedTarget===editor))return;
    const focused=event.type==="focus";
    // Capture runs before editorBlur. A confirmed IME commit belongs to the
    // focused session and must reach it before the negotiated focus-out.
    if(!focused&&event.target===editor)editorBlur();
    if(!destroyed&&!finished&&!suspended)
      onInput(enc.encode(focused?"\x1b[I":"\x1b[O"));
  }
  function suspend(){
    if(destroyed||suspended)return false;
    // A GUI switch can suspend the terminal before the DOM blur occurs.
    const committed=doc.activeElement===editor?takeConfirmedComposition():null;
    suspended=true;
    touchStart=null;resetEditor();
    if(committed)onInput(committed);
    clearBell();
    releaseSync();
    renderEpoch++;
    if(frame!==null){win.cancelAnimationFrame(frame);frame=null;}
    const press=mousePress;
    mousePress=null;
    if(press&&display.hasPointerCapture(press.id))display.releasePointerCapture(press.id);
    // Finish an already sent pointer press; an uncommitted touch has no
    // corresponding input to cancel. Clearing ownership prevents a stale up.
    if(press?.sent&&!finished&&model.mouseButtons&&press.version===model.mouseModeVersion)
      onInput(mouseWire(press.button,press.lastCell??press.cell,true));
    // Close the opted-in focus before hiding a still-focused terminal.
    // The ensuing DOM blur is deliberately ignored while suspended.
    if(!finished&&model.focusReporting&&ownsKeyboard())
      onInput(enc.encode("\x1b[O"));
    if(screen.contains(doc.activeElement)||history.contains(doc.activeElement))doc.activeElement.blur();
    screen.hidden=true;history.hidden=true;
    return true;
  }
  function resume(){
    if(destroyed||!suspended)return false;
    suspended=false;
    releaseSync();
    screen.hidden=false;history.hidden=false;
    if(!history.open&&historyText.textContent)historyText.textContent="";
    schedule();
    return true;
  }
  screen.addEventListener("focus",reportFocus,true);
  screen.addEventListener("blur",reportFocus,true);
  screen.addEventListener("paste",paste);
  screen.addEventListener("keydown",input);
  if(editor){
    screen.addEventListener("pointerdown",startTouchTyping);
    screen.addEventListener("click",openOnTouch);
    editor.addEventListener("beforeinput",editorBeforeInput);
    editor.addEventListener("input",editorInput);
    editor.addEventListener("compositionstart",editorCompositionStart);
    editor.addEventListener("compositionend",editorCompositionEnd);
    editor.addEventListener("blur",editorBlur);
  }
  historyText.addEventListener("keydown",copyShortcut);
  win.addEventListener("resize",schedule);
  paint();
  function resize(newCols,newRows){
    if(destroyed||!model.resize(...bounded(newCols,newRows)))return false;
    onResize({cols:model.cols,rows:model.rows});schedule();return true;
  }
  function fitWidth(){
    if(destroyed||finished||suspended)return null;
    const {width:cell}=cellProbe.getBoundingClientRect();
    const style=win.getComputedStyle(screen);
    // clientWidth excludes borders and scrollbar, but includes padding.
    // Reserve one pixel for rounding at fractional widths.
    const inner=screen.clientWidth-parseFloat(style.paddingLeft)-parseFloat(style.paddingRight);
    if(!(cell>0)||!(inner>1))return null;
    const [cols]=bounded(Math.floor((inner-1)/cell),model.rows);
    resize(cols,model.rows);
    screen.scrollLeft=0;
    return {cols,rows:model.rows};
  }
  return {
    element:screen,
    pasteText,suspend,resume,openKeyboard,
    keepKeyboardFocus(event){
      // PTY accessory buttons are keys, not an invitation to move focus.
      // Cancel only the pointer's focus-changing default before blur happens;
      // click still sends the key and keyboard navigation remains available.
      if(event.isTrusted&&event.isPrimary&&event.button===0&&canType()&&ownsKeyboard())
        event.preventDefault();
    },
    pressKey(key,ctrlKey=false){
      if(!canType())return;
      const editorEnter=key==="Enter"&&editor&&doc.activeElement===editor;
      if(editorEnter){
        if(composing)return; // Don't submit an IME candidate as a separate PTY Enter.
        flushComposition();
      }
      const bytes=encodeKey({key,ctrlKey},model.applicationCursor,false,model.newLineMode,model.backarrowSendsBs,model.vt52Mode,model.keyboardFlags);
      if(bytes&&onInput(bytes)!==false&&editorEnter)editorSubmitted=true;
    },
    output(bytes){
      if(destroyed)return;
      const replies=model.write(bytes);
      if(model.bell)signalBell();
      applySyncState();
      if(mousePress&&mousePress.version!==model.mouseModeVersion)mousePress=null;
      if(!finished&&replies.length){
        const limit=replyBudget(replies.length);
        let count=0, bytesUsed=0;
        for(;count<limit;count++){
          const n=enc.encode(replies[count]).length;
          if(bytesUsed+n>MAX_TERMINAL_INPUT)break;
          bytesUsed+=n;
        }
        if(count)onInput(enc.encode(replies.slice(0,count).join("")));
      }
      schedule();
    },
    resize,fitWidth,
    finish(){if(!destroyed){finished=true;resetEditor();if(editor&&doc.activeElement===editor)editor.blur();clearBell();mousePress=null;model.finish();releaseSync();schedule();}},
    focus(){if(!destroyed&&!suspended)screen.focus();},
    destroy(){
      if(destroyed)return;
      destroyed=true;
      resetEditor();touchStart=null;
      clearBell();
      doc.removeEventListener("visibilitychange",hideBellOnBackground);
      clearSyncTimer();
      if(frame!==null)win.cancelAnimationFrame(frame);
      painted=[];
      renderedNodes.clear();renderedImages=null;
      mousePress=null;
      doc.removeEventListener("touchstart",cancelMultiTouch,true);
      display.removeEventListener("pointerdown",onPointerDown);
      display.removeEventListener("pointermove",onPointerMove);
      display.removeEventListener("pointerup",onPointerEnd);
      display.removeEventListener("pointercancel",onPointerEnd);
      display.removeEventListener("lostpointercapture",onPointerEnd);
      display.removeEventListener("contextmenu",onMouseMenu);
      display.removeEventListener("pointerleave",onPointerLeave);
      display.removeEventListener("wheel",onWheel);
      screen.removeEventListener("keydown",input);
      historyText.removeEventListener("keydown",copyShortcut);
      screen.removeEventListener("paste",paste);
      screen.removeEventListener("focus",reportFocus,true);
      screen.removeEventListener("blur",reportFocus,true);
      win.removeEventListener("resize",schedule);
      history.removeEventListener("toggle",toggleHistory);
      clearHistory.removeEventListener("click",clearPreviousOutput);
      model.clearScrollback();
      history.remove();
      frameHost.remove();
    },
  };
}
