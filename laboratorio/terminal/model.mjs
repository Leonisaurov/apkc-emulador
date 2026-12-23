import {decodeSixel,SIXEL_MAX_BYTES,SIXEL_MAX_DIMENSION,SIXEL_COLOR_REGISTERS} from "./sixel.mjs";
import {decodeItermImage,MAX_ITERM_OSC_CHARS} from "./iterm-image.mjs";
import {MAX_KITTY_APC_CHARS,decodeKittyDelete} from "./kitty-image.mjs";
import {ItermMultipart} from "./iterm-multipart.mjs";
import {createKittyAssembler} from "./kitty-multipart.mjs";
import {terminalImageGeometry} from "./image-geometry.mjs";
import {MAX_TERMINAL_INPUT} from "./wire.mjs";

export const MAX_TERMINAL_CHUNK=65536;
export const DIRECT_COLOR=0x1000000;
const colorFields=new Map([["38","fg"],["48","bg"],["58","ul"]]);
const sample=s=>/^[0-9]{1,3}$/.test(s)&&Number(s)<=255?Number(s):null;
function directColor(rgb){
  if(rgb.length!==3)return null;
  const [r,g,b]=rgb.map(sample);
  return r===null||g===null||b===null?null:DIRECT_COLOR+((r<<16)|(g<<8)|b);
}
const MAX_COLUMNS=240, MAX_ROWS=80, MAX_CSI_CHARS=48, MAX_SGR_CHARS=96, MAX_PARAMS=16;
// Default virtual pane colors; no host theme, clipboard or CSS reads.
export const DEFAULT_TERMINAL_FG="#e4e9f0",DEFAULT_TERMINAL_BG="#10151d";
const PALETTE16=["#161b22","#e05b62","#7ccb7e","#d8b46a","#6a9be0","#c580da","#56c5c9","#cbd5df",
  "#69778a","#ff8086","#a4e5a6","#f8d991","#9abaff","#e9aafa","#87efec","#ffffff"];
const LEVELS=[0,95,135,175,215,255];
const hexByte=n=>n.toString(16).padStart(2,"0");
const fixedRgb=(...channels)=>"#"+channels.map(hexByte).join("");
const PALETTE=[...PALETTE16,...Array.from({length:216},(_,i)=>
  fixedRgb(LEVELS[Math.floor(i/36)],LEVELS[Math.floor(i/6)%6],LEVELS[i%6])
),...Array.from({length:24},(_,i)=>fixedRgb(...Array(3).fill(8+i*10)))];
const INVERSE_NEUTRALS=new Map([[0,7],[7,0],[8,15],[15,8]]);
const paletteSlot=(index,reverse)=>(reverse?INVERSE_NEUTRALS.get(index):undefined)??index;
export function virtualPaletteColor(index,reverse=false,overrides=null){
  const slot=paletteSlot(index,reverse);
  return overrides?.get(slot)??PALETTE[slot];
}
// XTerm RGB color specs with a bounded 1–4 digit hex component. Render
// channels as 8-bit and report the same quantized values. No named color
// lookup, CSS parser, URLs, or host palette access.
function paletteSpec(value){
  if(/^#[0-9a-fA-F]{6}$/.test(value))return value.toLowerCase();
  const match=/^rgb:([0-9a-fA-F]{1,4})\/([0-9a-fA-F]{1,4})\/([0-9a-fA-F]{1,4})$/.exec(value);
  if(!match)return null;
  return fixedRgb(...match.slice(1).map(c=>Math.round(Number.parseInt(c,16)*255/(16**c.length-1))));
}
const MAX_PALETTE_PAIRS=8,MAX_PALETTE_CHANGES=32;
const paletteIndex=value=>/^\d{1,3}$/.test(value)&&Number(value)<256?Number(value):null;
const oscRgb=hex=>hex.slice(1).match(/../g).map(c=>c+c).join("/");
export const MAX_TERMINAL_REPLY_BURST=8;
export const MAX_DSR_BURST=MAX_TERMINAL_REPLY_BURST; // existing status-report test/API alias
// XTGETTCAP returns a bounded static subset of apkc-256color.ti. These
// are virtual capabilities, not the system terminfo, browser or guest env.
const capEntries=[
  [["Co","colors"],"256"],[["pa","pairs"],"65536"],
  [["ku","kcuu1"],"\x1bOA"],[["kd","kcud1"],"\x1bOB"],
  [["kr","kcuf1"],"\x1bOC"],[["kl","kcub1"],"\x1bOD"],
  [["kh","khome"],"\x1bOH"],[["@7","kend"],"\x1bOF"],
  [["kP","kpp"],"\x1b[5~"],[["kN","knp"],"\x1b[6~"],
  [["kI","kich1"],"\x1b[2~"],[["kD","kdch1"],"\x1b[3~"],
  [["kb","kbs"],"\x7f"],[["kB","kcbt"],"\x1b[Z"],[["@8","kent"],"\x1bOM"],
  [["kf1","k1"],"\x1bOP"],[["kf2","k2"],"\x1bOQ"],
  [["kf3","k3"],"\x1bOR"],[["kf4","k4"],"\x1bOS"],
  [["kf5","k5"],"\x1b[15~"],[["kf6","k6"],"\x1b[17~"],
  [["kf7","k7"],"\x1b[18~"],[["kf8","k8"],"\x1b[19~"],
  [["kf9","k9"],"\x1b[20~"],[["kf10","k;"],"\x1b[21~"],
  [["kf11","F1"],"\x1b[23~"],[["kf12","F2"],"\x1b[24~"],
];
const virtualCaps=new Map(capEntries.flatMap(([names,value])=>names.map(name=>[name,value])));
const MAX_CAP_NAME_BYTES=32, MAX_CAP_NAMES=8;
const hexAscii=value=>Array.from(value,c=>hexByte(c.charCodeAt(0))).join("").toUpperCase();
function terminalCapReplies(payload,replies){
  if(!replies)return;
  const names=payload.split(";");
  // Do not answer a partial malformed batch, even if an early name exists.
  if(names.length>MAX_CAP_NAMES||names.some(n=>n.length>2*MAX_CAP_NAME_BYTES||!/^(?:[\da-fA-F]{2})+$/.test(n)))return;
  const decoded=names.map(n=>String.fromCharCode(...n.match(/../g).map(c=>Number.parseInt(c,16))));
  if(decoded.some(n=>/[^\x20-\x7e]/.test(n)))return;
  for(let i=0;i<names.length&&replies.length<MAX_TERMINAL_REPLY_BURST;i++){
    const name=hexAscii(decoded[i]),value=virtualCaps.get(decoded[i]);
    replies.push(value===undefined?`\x1bP0+r${name}\x1b\\`:`\x1bP1+r${name}=${hexAscii(value)}\x1b\\`);
  }
}
const BASIC_DEVICE_ATTRIBUTES="\x1b[?1;0c"; // VT100 class, no optional hardware/extensions.
const MAX_IMAGES=4, MAX_IMAGE_PIXELS=262144;
// Unicode 15.0 East Asian Width W/F for assigned, non-mark scalars.
// Rebuild from UCD 15.0 (for example Python unicodedata 15.0.0):
// union and coalesce code points where east_asian_width is W/F and
// category[0] is neither C nor M. Ambiguous width stays single-cell.
// The limited already-wide emoji cluster path below does not change this table.
const doubleCellRanges=[
  0x1100,0x115f,0x231a,0x231b,0x2329,0x232a,0x23e9,0x23ec,0x23f0,0x23f0,0x23f3,0x23f3,
  0x25fd,0x25fe,0x2614,0x2615,0x2648,0x2653,0x267f,0x267f,0x2693,0x2693,0x26a1,0x26a1,
  0x26aa,0x26ab,0x26bd,0x26be,0x26c4,0x26c5,0x26ce,0x26ce,0x26d4,0x26d4,0x26ea,0x26ea,
  0x26f2,0x26f3,0x26f5,0x26f5,0x26fa,0x26fa,0x26fd,0x26fd,0x2705,0x2705,0x270a,0x270b,
  0x2728,0x2728,0x274c,0x274c,0x274e,0x274e,0x2753,0x2755,0x2757,0x2757,0x2795,0x2797,
  0x27b0,0x27b0,0x27bf,0x27bf,0x2b1b,0x2b1c,0x2b50,0x2b50,0x2b55,0x2b55,0x2e80,0x2e99,
  0x2e9b,0x2ef3,0x2f00,0x2fd5,0x2ff0,0x2ffb,0x3000,0x3029,0x3030,0x303e,0x3041,0x3096,
  0x309b,0x30ff,0x3105,0x312f,0x3131,0x318e,0x3190,0x31e3,0x31f0,0x321e,0x3220,0x3247,
  0x3250,0x4dbf,0x4e00,0xa48c,0xa490,0xa4c6,0xa960,0xa97c,0xac00,0xd7a3,0xf900,0xfa6d,
  0xfa70,0xfad9,0xfe10,0xfe19,0xfe30,0xfe52,0xfe54,0xfe66,0xfe68,0xfe6b,0xff01,0xff60,
  0xffe0,0xffe6,0x16fe0,0x16fe3,0x17000,0x187f7,0x18800,0x18cd5,0x18d00,0x18d08,0x1aff0,0x1aff3,
  0x1aff5,0x1affb,0x1affd,0x1affe,0x1b000,0x1b122,0x1b132,0x1b132,0x1b150,0x1b152,0x1b155,0x1b155,
  0x1b164,0x1b167,0x1b170,0x1b2fb,0x1f004,0x1f004,0x1f0cf,0x1f0cf,0x1f18e,0x1f18e,0x1f191,0x1f19a,
  0x1f200,0x1f202,0x1f210,0x1f23b,0x1f240,0x1f248,0x1f250,0x1f251,0x1f260,0x1f265,0x1f300,0x1f320,
  0x1f32d,0x1f335,0x1f337,0x1f37c,0x1f37e,0x1f393,0x1f3a0,0x1f3ca,0x1f3cf,0x1f3d3,0x1f3e0,0x1f3f0,
  0x1f3f4,0x1f3f4,0x1f3f8,0x1f43e,0x1f440,0x1f440,0x1f442,0x1f4fc,0x1f4ff,0x1f53d,0x1f54b,0x1f54e,
  0x1f550,0x1f567,0x1f57a,0x1f57a,0x1f595,0x1f596,0x1f5a4,0x1f5a4,0x1f5fb,0x1f64f,0x1f680,0x1f6c5,
  0x1f6cc,0x1f6cc,0x1f6d0,0x1f6d2,0x1f6d5,0x1f6d7,0x1f6dc,0x1f6df,0x1f6eb,0x1f6ec,0x1f6f4,0x1f6fc,
  0x1f7e0,0x1f7eb,0x1f7f0,0x1f7f0,0x1f90c,0x1f93a,0x1f93c,0x1f945,0x1f947,0x1f9ff,0x1fa70,0x1fa7c,
  0x1fa80,0x1fa88,0x1fa90,0x1fabd,0x1fabf,0x1fac5,0x1face,0x1fadb,0x1fae0,0x1fae8,0x1faf0,0x1faf8,
  0x20000,0x2a6df,0x2a700,0x2b739,0x2b740,0x2b81d,0x2b820,0x2cea1,0x2ceb0,0x2ebe0,0x2f800,0x2fa1d,
  0x30000,0x3134a,0x31350,0x323af,
];
function doubleCell(ch){
  const code=ch.codePointAt(0);
  let a=0,b=doubleCellRanges.length/2;
  while(a<b){
    const m=(a+b)>>>1;
    if(code<doubleCellRanges[2*m])b=m;
    else if(code>doubleCellRanges[2*m+1])a=m+1;
    else return true;
  }
  return false;
}
function repairWideEdge(row,x,cell){
  const glyph=row[x];
  if(!glyph?.widePair)return;
  const other=row[x+(glyph.continuation?-1:1)];
  if(other?.widePair!==glyph.widePair||other.continuation===glyph.continuation)row[x]=cell;
}
function fillCells(row,cell,x0,x1,neighbor=cell){
  row.fill(cell,x0,x1);
  repairWideEdge(row,x0-1,neighbor);
  repairWideEdge(row,x1,neighbor);
}
const blank=Object.freeze({ch:" ",fg:-1,bg:-1,ul:-1,bold:false,faint:false,inverse:false,italic:false,underline:false,strike:false,overline:false,blink:false,conceal:false});
const normal=Object.freeze({fg:-1,bg:-1,ul:-1,bold:false,faint:false,inverse:false,italic:false,underline:false,strike:false,overline:false,blink:false,conceal:false});
const MAX_STYLE_STACK=10, MAX_SCROLLBACK=160;
const KEYBOARD_STACK_LIMIT=16,KEYBOARD_SUPPORTED_FLAGS=1;
const UNDERLINE_STYLES=Object.freeze([false,true,"double","wavy","dotted","dashed"]);
function renditionStatus(attr){
  const params=["0"];
  for(const [key,code] of [["bold",1],["faint",2],["italic",3],["blink",5],
                           ["inverse",7],["conceal",8],["strike",9],["overline",53]])
    if(attr[key])params.push(String(code));
  if(attr.underline===true)params.push("4");
  else if(attr.underline)params.push("4:"+UNDERLINE_STYLES.indexOf(attr.underline));
  for(const [code,key] of colorFields){
    const value=attr[key];
    if(value<0)continue;
    if(value>=DIRECT_COLOR)
      params.push(code+":2:"+[(value>>>16)&255,(value>>>8)&255,value&255].join(":"));
    else if(key!=="ul"&&value<16)
      params.push(String((key==="fg"?(value<8?30:82):(value<8?40:92))+value));
    else params.push(code+":5:"+value);
  }
  return params.join(";")+"m";
}

const styleFields=new Map([[1,"bold"],[2,"faint"],[3,"italic"],[4,"underline"],[5,"blink"],[6,"blink"],[7,"inverse"],[8,"conceal"],[9,"strike"],[30,"fg"],[31,"bg"]]);
// A cell can absorb marks but can never accumulate an unbounded string.
const MAX_COMBINING_MARKS=4,MAX_CLUSTER_CODEPOINTS=16;
// UAX #29 GB11 / UTS #51: the bounded subset below only joins components
// whose existing East Asian Width is already two cells. Narrow-to-wide
// presentation, regional-indicator pairs and keycaps remain outside it.
const wideEmojiTail=/^\p{Extended_Pictographic}\ufe0f?[\u{1f3fb}-\u{1f3ff}]?$/u;
const wideModifierBase=/^\p{Emoji_Modifier_Base}\ufe0f?$/u;
const extendedPictographic=/^\p{Extended_Pictographic}$/u;
const emojiModifier=code=>code>=0x1f3fb&&code<=0x1f3ff;
const combiningMark=/^[\p{Mn}\p{Me}]$/u;
const emojiVariation=code=>code===0x20e3||(code>=0xfe00&&code<=0xfe0f)||(code>=0xe0100&&code<=0xe01ef);
// DEC VT52 special graphics positions used by the vt52 ACS entry.
const vt52Graphics=new Map([["h","→"],["k","↓"],["a","█"],["f","°"],["g","±"],
  ["l","⎺"],["n","⎻"],["p","─"],["r","⎼"],["s","⎽"]]);
const specialGraphics=Array.from("◆▒␉␌␍␊°±␤␋┘┐┌└┼⎺⎻─⎼⎽├┤┴┬│≤≥π≠£·");
const clamp=(n,min,max)=>Math.min(max,Math.max(min,n));
const dim=(n,max)=>Number.isFinite(n)?clamp(Math.trunc(n),1,max):1;

// Only independent virtual toggles, never window actions, mouse/focus
// reporting or alternate-buffer transitions.
const SAVABLE_DEC_MODES=new Map([
  [1,"applicationCursor"],[5,"reverseScreen"],[7,"autoWrap"],
  [25,"cursorVisible"],[45,"reverseWrap"],[66,"applicationKeypad"],[67,"backarrowSendsBs"],
  [2004,"bracketedPaste"],
]);

export class TerminalModel {
  constructor(cols=80,rows=24){
    this.cellWidth=8;this.cellHeight=18;
    this.cols=dim(cols,MAX_COLUMNS);
    this.rows=dim(rows,MAX_ROWS);
    this.main=this.newScreen();this.clearWrapLinks();
    this.clearAlternate();
    this.historyVersion=0;this.clearScrollback();
    this.paletteOverrides=new Map();this.defaultColors=[DEFAULT_TERMINAL_FG,DEFAULT_TERMINAL_BG];this.cursorOverride=null;this.paletteVersion=0;
    this.attr=normal;this.attributeExtent=1;this.leftRightMarginMode=false;this.vt52Mode=false;this.vt52Graphics=false;this.ansiBeforeVt52=null;
    this.styleStack=[];this.styleOverflow=0;this.savedDecModes=new Map();
    this.cursorVisible=true;this.cursorVeryVisible=false;this.cursorStyle=2;this.linuxCursorHidden=false;this.applicationCursor=false;this.applicationKeypad=false;this.bracketedPaste=false;this.focusReporting=false;this.synchronizedOutput=false;this.alternateScroll=false;this.autoWrap=true;this.reverseWrap=false;this.insertMode=false;this.newLineMode=false;this.backarrowSendsBs=false;this.reverseScreen=false;
    this.bell=false;this.mouseModeVersion=0;this.resetMouseModes();
    this.resetTabs();
    this.decoder=new TextDecoder("utf-8");
    this.itermMultipart=new ItermMultipart();
    this.kittyMultipart=createKittyAssembler();
    this.resetParser();
  }
  resetMouseModes(){
    this.mouseTracking=0;this.mouseEncoding=0;this.mouseModeVersion++;
  }
  get mouseSgr(){return this.mouseEncoding===1006;}
  get mouseUtf8(){return this.mouseEncoding===1005;}
  get sgrMouseButtons(){return this.mouseTracking!==0&&this.mouseSgr;}
  get utf8MouseButtons(){return this.mouseTracking!==0&&this.mouseUtf8;}
  // Normal tracking with no negotiated extended encoding uses single
  // bytes. Classic motion remains unimplemented in this profile.
  get classicMouseButtons(){return this.mouseTracking===1000&&this.mouseEncoding===0;}
  get mouseButtons(){return this.sgrMouseButtons||this.utf8MouseButtons||this.classicMouseButtons;}
  get sgrMouseDrag(){return (this.mouseTracking===1002||this.mouseTracking===1003)&&this.mouseSgr;}
  get sgrMouseHover(){return this.mouseTracking===1003&&this.mouseSgr;}
  get mouseDrag(){return (this.mouseTracking===1002||this.mouseTracking===1003)&&(this.mouseSgr||this.mouseUtf8);}
  get mouseHover(){return this.mouseTracking===1003&&(this.mouseSgr||this.mouseUtf8);}
  clearScrollback(){
    this.history=new Array(MAX_SCROLLBACK);
    this.historyStart=0;this.historyLength=0;this.historyVersion++;
  }
  previousOutput(){
    return Array.from({length:this.historyLength},(_,i)=>this.history[(this.historyStart+i)%MAX_SCROLLBACK]);
  }
  archiveLine(row){
    // Only text as seen in the terminal. Concealed characters never enter history.
    const text=row.map(cell=>cell.conceal?" ":cell.ch).join("").replace(/ +$/,"");
    const at=(this.historyStart+this.historyLength)%MAX_SCROLLBACK;
    this.history[at]=text;
    if(this.historyLength===MAX_SCROLLBACK)this.historyStart=(this.historyStart+1)%MAX_SCROLLBACK;
    else this.historyLength++;
    this.historyVersion++;
  }
  newRow(cell=blank){return Array(this.cols).fill(cell);}
  eraseCell(){
    // BCE keeps the active background, without adding decoration to erased cells.
    return this.attr===normal?blank:{ch:" ",...this.attr,italic:false,underline:false,ul:-1,strike:false,overline:false,blink:false};
  }
  newScreen(){return {grid:Array.from({length:this.rows},()=>this.newRow()),x:0,y:0,wrap:false,saved:null,top:0,bottom:this.rows-1,left:0,right:this.cols-1,origin:false,g0:false,g1:false,g2:false,g3:false,gl:0,singleShift:null,protectedText:false,keyboardFlags:0,keyboardStack:[],images:[]};}
  get screen(){return this.alt??this.main;}
  // Kitty progressive keyboard enhancement: only flag 1 (disambiguate
  // escape codes) is implemented. Each screen owns an independent stack.
  get keyboardFlags(){return this.vt52Mode?0:this.screen.keyboardFlags;}
  keyboardControl(seq,replies){
    const b=this.screen;
    if(seq==="?"){
      if(replies&&replies.length<MAX_TERMINAL_REPLY_BURST)replies.push(`\x1b[?${this.keyboardFlags}u`);
      return true;
    }
    if(/^>[0-9]{0,4}$/.test(seq)){
      const flags=Number(seq.slice(1))&KEYBOARD_SUPPORTED_FLAGS;
      if(b.keyboardStack.length===KEYBOARD_STACK_LIMIT)b.keyboardStack.shift();
      b.keyboardStack.push(b.keyboardFlags);b.keyboardFlags=flags;
      return true;
    }
    if(/^<[0-9]{0,4}$/.test(seq)){
      const count=Number(seq.slice(1))||1;
      if(count>b.keyboardStack.length){b.keyboardStack.length=0;b.keyboardFlags=0;}
      else{
        const at=b.keyboardStack.length-count;
        b.keyboardFlags=b.keyboardStack[at];b.keyboardStack.length=at;
      }
      return true;
    }
    if(/^=[0-9]{1,4}(?:;[123])?$/.test(seq)){
      const [requested,mode=1]=seq.slice(1).split(";").map(Number),flags=requested&KEYBOARD_SUPPORTED_FLAGS;
      b.keyboardFlags=mode===1?flags:mode===2?b.keyboardFlags|flags:b.keyboardFlags&~flags;
      return true;
    }
    return false;
  }
  clearWrapLinks(){
    // Row identity is private metadata, not a new screen/cell property.
    // Weak keys and numeric targets cannot keep removed rows alive.
    this.wrapLinks=new WeakMap();this.rowIds=new WeakMap();this.nextRowId=0;
  }
  rowId(row){
    let id=this.rowIds.get(row);
    if(id===undefined){
      if(this.nextRowId===Number.MAX_SAFE_INTEGER)this.clearWrapLinks();
      id=++this.nextRowId;this.rowIds.set(row,id);
    }
    return id;
  }
  recordWrap(b,y,left,right){
    if(y<0||y+1>=b.grid.length)return;
    const row=b.grid[y],target=this.rowId(b.grid[y+1]);
    this.wrapLinks.set(row,{target,left,right});
  }
  wrapContinues(b,y,left,right){
    if(y<0||y+1>=b.grid.length)return false;
    const row=b.grid[y],link=this.wrapLinks.get(row);
    return !!link&&link.left===left&&link.right===right&&
      link.target===this.rowIds.get(b.grid[y+1]);
  }
  invalidateWrapRange(b,y,x0,x1){
    // Explicit destructive painting/edits break continuation affecting
    // either the source or target row of this horizontal segment.
    const current=b.grid[y],prior=b.grid[y-1];
    // A destructive range can repair the other half of a wide glyph
    // outside its nominal rectangle. Invalidate that boundary as well.
    if(current?.[x0]?.continuation)x0=Math.max(0,x0-1);
    if(current?.[x1]?.continuation)x1=Math.min(this.cols,x1+1);
    for(const row of [current,prior]){
      if(!row)continue;
      const link=this.wrapLinks.get(row);
      if(link&&x0<=link.right&&x1>link.left&&
         (row===current||link.target===this.rowIds.get(current)))this.wrapLinks.delete(row);
    }
  }
  insideHorizontal(b=this.screen,x=b.x){return x>=b.left&&x<=b.right;}
  horizontalBounds(b=this.screen,x=b.x){
    return this.insideHorizontal(b,x)?[b.left,b.right]:[0,this.cols-1];
  }
  horizontalLimit(back,b=this.screen){
    return back?(b.x>=b.left?b.left:0):(b.x<=b.right?b.right:this.cols-1);
  }
  carriageColumn(b=this.screen){return b.x>=b.left?b.left:0;}
  setLeftRightMode(enabled){
    this.leftRightMarginMode=enabled;
    if(!enabled)for(const b of [this.main,this.alt,this.parkedAlternate]){
      if(!b)continue;
      b.left=0;b.right=this.cols-1;b.wrap=false;
    }
  }
  setHorizontalMargins(params){
    const b=this.screen,left=(params[0]||1)-1,right=(params[1]||this.cols)-1;
    if(params.length>2||left>=right||right>=this.cols)return;
    b.left=left;b.right=right;
    this.addressCursor(0,0);
  }
  horizontalCursor(delta){
    const b=this.screen,limit=this.horizontalLimit(delta<0);
    if(delta>=0||!this.reverseWrap||!this.autoWrap||!this.insideHorizontal(b)||b.y<b.top||b.y>b.bottom){
      this.cursor(delta<0?Math.max(b.x+delta,limit):Math.min(b.x+delta,limit),b.y);return;
    }
    let count=-delta,x=b.x,y=b.y;
    // Delayed autowrap represents a virtual position after the last cell.
    // The first backward step lands on that cell and cancels the wrap.
    if(b.wrap&&count){count--;b.wrap=false;}
    while(count){
      const step=Math.min(count,x-b.left);x-=step;count-=step;
      if(!count||y<=b.top||!this.wrapContinues(b,y-1,b.left,b.right))break;
      y--;x=b.right;count--;
    }
    this.cursor(x,y);
  }
  enterVt52(){
    if(this.vt52Mode)return;
    const b=this.screen;
    this.ansiBeforeVt52={attr:this.attr,autoWrap:this.autoWrap,reverseWrap:this.reverseWrap,insertMode:this.insertMode,
      newLineMode:this.newLineMode,applicationCursor:this.applicationCursor,applicationKeypad:this.applicationKeypad,
      cursorVisible:this.cursorVisible,linuxCursorHidden:this.linuxCursorHidden,
      origin:b.origin,top:b.top,bottom:b.bottom,left:b.left,right:b.right};
    this.vt52Mode=true;this.vt52Graphics=false;
    this.attr=normal;this.autoWrap=false;this.reverseWrap=false;this.insertMode=false;this.newLineMode=false;
    this.applicationCursor=false;this.applicationKeypad=false;this.cursorVisible=true;this.linuxCursorHidden=false;
    // No ANSI mouse/focus, bracketed paste or synchronization is negotiated
    // in VT52; do not retain those wire actions across the explicit switch.
    this.resetMouseModes();this.focusReporting=false;this.bracketedPaste=false;
    this.synchronizedOutput=false;this.alternateScroll=false;
    b.origin=false;b.top=0;b.bottom=this.rows-1;b.left=0;b.right=this.cols-1;b.wrap=false;
  }
  leaveVt52(){
    if(!this.vt52Mode)return;
    const b=this.screen,s=this.ansiBeforeVt52;
    this.vt52Mode=false;this.vt52Graphics=false;this.ansiBeforeVt52=null;
    if(s){
      const {origin,top,bottom,left,right,...modes}=s;
      Object.assign(this,modes);
      b.top=top;b.bottom=bottom;b.left=left;b.right=right;b.origin=origin;
      this.cursor(b.x,b.y);
    }
  }
  vt52Control(ch,replies){
    const b=this.screen;
    this.resetParser();
    switch(ch){
      case "A":this.cursor(b.x,b.y-1);break;
      case "B":this.cursor(b.x,b.y+1);break;
      case "C":this.cursor(b.x+1,b.y);break;
      case "D":this.cursor(b.x-1,b.y);break;
      case "H":this.cursor(0,0);break;
      case "I":this.reverseIndex();break;
      case "J":this.erase(0,true);break;
      case "K":this.erase(0,false);break;
      case "Y":this.state="vt52Row";break;
      case "F":this.vt52Graphics=true;break;
      case "G":this.vt52Graphics=false;break;
      case "=":this.applicationKeypad=true;break;
      case ">":this.applicationKeypad=false;break;
      case "<":this.leaveVt52();break;
      case "Z":
        // VT52 without a copier. Do not identify the physical browser.
        if(replies&&replies.length<MAX_TERMINAL_REPLY_BURST)replies.push("\x1b/K");
        break;
    }
  }
  resetTabs(){
    this.tabs=new Uint8Array(MAX_COLUMNS);
    for(let x=8;x<this.tabs.length;x+=8)this.tabs[x]=1;
  }
  tab(count,forward){
    const b=this.screen, edge=this.horizontalLimit(!forward), step=forward?1:-1;
    let x=b.x;
    while(x!==edge&&count>0){
      x+=step;
      if(this.vt52Mode?x>0&&x%8===0:this.tabs[x])count--;
    }
    this.cursor(x,b.y);
  }
  resetParser(){
    this.state="text";this.sequence="";this.osc=false;this.designation=null;this.lastGraphic=null;this.lastCell=null;
    this.graphicMode=null;this.graphicFamily=null;this.graphicHead="";this.graphicPayload="";
  }
  resetGraphicTransfers(){
    this.itermMultipart.reset();
    this.kittyMultipart.reset();
  }
  paletteColor(index,reverse=this.reverseScreen){
    return virtualPaletteColor(index,reverse,this.paletteOverrides);
  }
  defaultColor(foreground,reverse=this.reverseScreen){
    return this.defaultColors[foreground!==reverse?0:1];
  }
  setDefaultColor(foreground,value){
    // Address the same effective foreground/background as paint/query,
    // including reverse video, without changing any indexed/RGB color.
    const slot=foreground!==this.reverseScreen?0:1;
    if(this.defaultColors[slot]===value)return;
    this.defaultColors[slot]=value;this.paletteVersion++;
  }
  cursorColor(reverse=this.reverseScreen){
    return this.cursorOverride??this.defaultColor(true,reverse);
  }
  setCursorColor(value){
    if(this.cursorOverride===value)return;
    this.cursorOverride=value;this.paletteVersion++;
  }
  resetDefaultColors(){
    if(this.defaultColors[0]===DEFAULT_TERMINAL_FG&&this.defaultColors[1]===DEFAULT_TERMINAL_BG&&this.cursorOverride===null)return;
    this.defaultColors=[DEFAULT_TERMINAL_FG,DEFAULT_TERMINAL_BG];this.cursorOverride=null;this.paletteVersion++;
  }
  defaultColorOsc(payload,first,replies,terminator){
    const specs=payload.split(";");
    // OSC 10–12 may address consecutive foreground/background/cursor
    // slots. Every further dynamic color remains unsupported. A malformed
    // batch is never partial, and the cursor does not alter text colors.
    if(specs.length>13-first)return;
    const values=specs.map(s=>s==="?"?"?":paletteSpec(s));
    if(values.some(value=>value===null))return;
    const changes=values.filter(value=>value!=="?").length;
    if(changes>this.remainingPaletteChanges)return;
    this.remainingPaletteChanges-=changes;
    for(let i=0;i<values.length;i++){
      const selector=first+i,fg=selector===10,value=values[i];
      if(value==="?"&&replies&&replies.length<MAX_TERMINAL_REPLY_BURST)
        replies.push(`\x1b]${selector};rgb:${oscRgb(selector===12?this.cursorColor():this.defaultColor(fg))}${terminator}`);
      else if(value!=="?"){
        if(selector===12)this.setCursorColor(value);else this.setDefaultColor(fg,value);
      }
    }
  }
  defaultColorResetOsc(foreground){
    if(this.remainingPaletteChanges<1)return;
    this.remainingPaletteChanges--;
    const value=foreground!==this.reverseScreen?DEFAULT_TERMINAL_FG:DEFAULT_TERMINAL_BG;
    this.setDefaultColor(foreground,value);
  }
  resetPalette(){
    if(!this.paletteOverrides.size)return;
    this.paletteOverrides.clear();this.paletteVersion++;
  }
  setPaletteSlot(index,value){
    // Use the same slot transformation as paint/query in reverse video.
    // Only this model owns the map, which never exceeds 256 entries.
    const slot=paletteSlot(index,this.reverseScreen),old=this.paletteOverrides.get(slot)??PALETTE[slot];
    if(value===old)return;
    if(value===PALETTE[slot])this.paletteOverrides.delete(slot);
    else this.paletteOverrides.set(slot,value);
    this.paletteVersion++;
  }
  paletteOsc(payload,replies,terminator){
    const fields=payload.split(";");
    if(fields.length<2||fields.length%2||fields.length>2*MAX_PALETTE_PAIRS)return;
    const ops=[];
    for(let i=0;i<fields.length;i+=2){
      const index=paletteIndex(fields[i]),value=fields[i+1]==="?"?"?":paletteSpec(fields[i+1]);
      if(index===null||value===null)return; // malformed lists are atomic
      ops.push({index,value});
    }
    const changes=ops.filter(op=>op.value!=="?").length;
    if(changes>this.remainingPaletteChanges)return;
    this.remainingPaletteChanges-=changes;
    for(const {index,value} of ops){
      if(value==="?"&&replies&&replies.length<MAX_TERMINAL_REPLY_BURST)
        replies.push(`\x1b]4;${index};rgb:${oscRgb(this.paletteColor(index))}${terminator}`);
      else if(value!=="?")this.setPaletteSlot(index,value);
    }
  }
  paletteResetOsc(payload){
    if(payload===""){
      if(this.remainingPaletteChanges<1)return;
      this.remainingPaletteChanges--;this.resetPalette();return;
    }
    const indices=payload.split(";").map(paletteIndex);
    if(indices.length>MAX_PALETTE_PAIRS||indices.some(i=>i===null)||indices.length>this.remainingPaletteChanges)return;
    this.remainingPaletteChanges-=indices.length;
    for(const index of indices){
      if(this.paletteOverrides.delete(paletteSlot(index,this.reverseScreen)))this.paletteVersion++;
    }
  }
  startString(mode){
    this.state="string";
    this.osc=mode==="osc";
    this.graphicMode=mode;this.graphicFamily=mode;
    this.graphicHead="";
    this.graphicPayload="";
  }
  appendGraphic(ch,code){
    if(!this.graphicMode)return;
    if(code<32||code>126){this.graphicMode=null;this.graphicPayload="";return;}
    const mode=this.graphicMode;
    if(mode==="osc"&&!this.graphicHead.endsWith(";")){
      this.graphicHead+=ch;
      if(!["1337;","10;","11;","12;","4;","104;","110","111","112"].some(prefix=>prefix.startsWith(this.graphicHead)))this.graphicMode=null;
      else if(this.graphicHead==="10;"||this.graphicHead==="11;"||this.graphicHead==="12;")this.graphicMode="defaultColor";
      else if(this.graphicHead==="4;")this.graphicMode="palette";
      else if(this.graphicHead==="104;")this.graphicMode="paletteReset";
      return;
    }
    if(mode==="apc"){
      if(!this.graphicHead){
        this.graphicHead=ch;
        if(ch!=="G")this.graphicMode=null;
        return;
      }
    }else if(mode==="dcs"){
      if(this.graphicHead==="+"){
        this.graphicMode=ch==="q"?"capQuery":null;
        return;
      }
      if(ch==="+"&&this.graphicHead===""){this.graphicHead="+";return;}
      if(this.graphicHead==="$"){
        this.graphicMode=ch==="q"?"status":null;
        return;
      }
      if(this.graphicHead==="2$"){
        this.graphicMode=ch==="t"?"tabRestore":null;
        return;
      }
      if(ch==="$"&&(this.graphicHead===""||this.graphicHead==="2")){this.graphicHead+="$";return;}
      if(ch==="q"){this.graphicMode="sixel";return;}
      if(!/^[0-9;]$/.test(ch)||this.graphicHead.length>=24)this.graphicMode=null;
      else this.graphicHead+=ch;
      return;
    }
    const cap=mode==="defaultColor"?56:mode==="palette"?MAX_PALETTE_PAIRS*23-1:mode==="paletteReset"?MAX_PALETTE_PAIRS*4-1:mode==="status"?12:mode==="capQuery"?MAX_CAP_NAMES*(2*MAX_CAP_NAME_BYTES+1)-1:mode==="tabRestore"?MAX_TERMINAL_INPUT-7:mode==="sixel"?SIXEL_MAX_BYTES:mode==="osc"?MAX_ITERM_OSC_CHARS:MAX_KITTY_APC_CHARS;
    if(this.graphicPayload.length>=cap){this.graphicMode=null;this.graphicPayload="";return;}
    this.graphicPayload+=ch;
  }
  finishGraphic(replies,terminator="\x1b\\"){
    const mode=this.graphicMode;
    if(mode==="tabRestore"){
      // Restore a saved DECTABSR list only when it fits the same limit as
      // our report. Reject an invalid list atomically instead of half-applying it.
      const next=new Uint8Array(MAX_COLUMNS);
      let prev=0;
      for(const item of this.graphicPayload===""?[]:this.graphicPayload.split("/")){
        if(!/^[1-9][0-9]{0,2}$/.test(item))return;
        const col=Number(item);
        if(col<=prev||col>this.cols)return;
        next[col-1]=1;
        prev=col;
      }
      this.tabs=next;
      return;
    }
    if(mode==="defaultColor"){
      this.defaultColorOsc(this.graphicPayload,Number(this.graphicHead.slice(0,-1)),replies,terminator);return;
    }
    if(mode==="osc"&&this.graphicHead==="112"){
      if(this.remainingPaletteChanges>0){this.remainingPaletteChanges--;this.setCursorColor(null);}
      return;
    }
    if(mode==="osc"&&(this.graphicHead==="110"||this.graphicHead==="111")){
      this.defaultColorResetOsc(this.graphicHead==="110");return;
    }
    if(mode==="palette"){this.paletteOsc(this.graphicPayload,replies,terminator);return;}
    if(mode==="paletteReset"||(mode==="osc"&&this.graphicHead==="104")){
      this.paletteResetOsc(this.graphicPayload);return;
    }
    // DECRQSS uses a separate bounded string, never an image decode slot.
    // Format each reply from virtual state only; don't echo request bytes.
    if(mode==="capQuery"){terminalCapReplies(this.graphicPayload,replies);return;}
    if(mode==="status"){
      if(!replies||replies.length>=MAX_TERMINAL_REPLY_BURST)return;
      const b=this.screen;
      let setting=null;
      if(this.graphicPayload===" q")setting=`${this.cursorStyle} q`;
      else if(this.graphicPayload==='"q')setting=`${b.protectedText?1:0}"q`;
      else if(this.graphicPayload==="m")setting=renditionStatus(this.attr);
      else if(this.graphicPayload==="s")setting=`${b.left+1};${b.right+1}s`;
      else if(this.graphicPayload==="r")setting=`${b.top+1};${b.bottom+1}r`;
      replies.push(setting===null?"\x1bP0$r\x1b\\":`\x1bP1$r${setting}\x1b\\`);
      return;
    }
    if(!this.graphicPayload||mode===null){
      if(this.graphicFamily==="osc")this.itermMultipart.reset();
      if(this.graphicFamily==="apc")this.kittyMultipart.reset();
      return;
    }
    const payload=this.graphicPayload;
    const deletion=mode==="apc"?decodeKittyDelete(payload):null;
    if(deletion){
      // A different now-complete graphics action cannot publish an older
      // multipart transfer. Deleting Kitty placements cannot affect OSC/DCS.
      this.kittyMultipart.reset();
      if(this.remainingKittyDeletes===0)return;
      this.remainingKittyDeletes--;
      const b=this.screen;
      const x=deletion.mode==="c"?b.x:deletion.x;
      const y=deletion.mode==="c"?b.y:deletion.y;
      if(deletion.mode!=="a"&&(x>=this.cols||y>=this.rows))return;
      const survivors=b.images.filter(i=>i.protocol!=="apc"||deletion.mode!=="a"&&
        (x<i.x||x>=i.x+this.imageCols(i)||y<i.y||y>=i.y+this.imageRows(i)));
      if(survivors.length!==b.images.length)b.images=survivors;
      return;
    }
    // Parts don't decode an image. Spend a decode allowance only on an
    // atomic record or a terminator that can publish an entire raster.
    const piece=mode==="osc"?payload.startsWith("MultipartFile=")||payload.startsWith("FilePart="):
      mode==="apc"&&/(?:^|,)m=1(?:[,;]|$)/.test(payload.slice(0,payload.indexOf(";")+1));
    if(!piece&&this.remainingGraphics===0){this.resetGraphicTransfers();return;}
    if(!piece)this.remainingGraphics--;
    let decoded=null;
    if(mode==="sixel")decoded=decodeSixel(this.graphicHead,payload);
    else if(mode==="osc")decoded=this.itermMultipart.record(payload)??(payload.startsWith("File=")?decodeItermImage(payload):null);
    else if(mode==="apc")decoded=this.kittyMultipart.push(payload);
    if(!decoded)return;
    const {width,height}=decoded, pixels=width*height;
    if(!Number.isSafeInteger(pixels)||pixels<1||pixels>MAX_IMAGE_PIXELS)return;
    const b=this.screen;
    const old=b.images.slice();
    let total=old.reduce((sum,i)=>sum+i.width*i.height,0);
    while(old.length>=MAX_IMAGES||total+pixels>MAX_IMAGE_PIXELS){
      const dropped=old.shift();
      total-=dropped.width*dropped.height;
    }
    b.images=[...old,{...decoded,protocol:mode,x:b.x,y:b.y}];
  }
  setImageCellMetrics(width,height){
    if(Number.isFinite(width)&&width>=1&&width<=64)this.cellWidth=width;
    if(Number.isFinite(height)&&height>=1&&height<=64)this.cellHeight=height;
  }
  imageGeometry(image){
    return terminalImageGeometry(image,{width:(this.cols-image.x)*this.cellWidth,
      height:(this.rows-image.y)*this.cellHeight,cellWidth:this.cellWidth,cellHeight:this.cellHeight,
      percentWidth:this.cols*this.cellWidth,percentHeight:this.rows*this.cellHeight});
  }
  imageCols(image){return Math.ceil((this.imageGeometry(image)?.width??0)/this.cellWidth);}
  imageRows(image){return Math.ceil((this.imageGeometry(image)?.height??0)/this.cellHeight);}
  eraseImages(x0,x1,y0,y1,full=false){
    const b=this.screen;
    const survivors=full?[]:b.images.filter(i=>i.protocol==="apc"||
      i.x>=x1||i.x+this.imageCols(i)<=x0||i.y>=y1||i.y+this.imageRows(i)<=y0);
    if(survivors.length!==b.images.length)b.images=survivors;
  }
  eraseTextRowImages(x0,x1,y){
    const row=this.screen.grid[y];
    // Text edit repairs a double-cell glyph as a unit. Erase text-coupled
    // graphics in the actual touched cells, before that repair loses the pair.
    if(row[x0]?.continuation)x0--;
    if(row[x1]?.continuation)x1++;
    this.eraseImages(x0,x1,y,y+1);
  }
  reset(){
    this.bell=false;
    this.resetPalette();this.resetDefaultColors();
    this.clearScrollback();
    this.main=this.newScreen();this.clearWrapLinks();
    this.clearAlternate();
    this.attr=normal;this.attributeExtent=1;this.leftRightMarginMode=false;this.vt52Mode=false;this.vt52Graphics=false;this.ansiBeforeVt52=null;
    this.styleStack=[];this.styleOverflow=0;this.savedDecModes=new Map();
    this.cursorVisible=true;this.cursorVeryVisible=false;this.cursorStyle=2;this.linuxCursorHidden=false;this.applicationCursor=false;this.applicationKeypad=false;this.bracketedPaste=false;this.focusReporting=false;this.synchronizedOutput=false;this.resetMouseModes();this.alternateScroll=false;this.autoWrap=true;this.reverseWrap=false;this.insertMode=false;this.newLineMode=false;this.backarrowSendsBs=false;this.reverseScreen=false;
    this.resetTabs();
    this.resetGraphicTransfers();
    this.decoder=new TextDecoder("utf-8");
    this.resetParser();
  }
  clearAlternate(){
    this.alt=null;this.alternateMode=0;this.parkedAlternate=null;
    this.mainAltAttr=null;this.parkedAltAttr=null;
  }
  setAlternate(mode,enabled){
    if(enabled){
      if(this.alt)return;
      this.resetGraphicTransfers();
      this.mainAltAttr=this.attr;
      this.alt=(mode!==1049?this.parkedAlternate:null)??this.newScreen();
      this.attr=(mode!==1049?this.parkedAltAttr:null)??normal;
      this.alternateMode=mode;
      this.parkedAlternate=null;this.parkedAltAttr=null;
    }else if(this.alternateMode===mode){
      this.resetGraphicTransfers();
      if(mode===47){
        this.parkedAlternate=this.alt;
        this.parkedAltAttr=this.attr;
      }
      this.alt=null;this.alternateMode=0;
      this.attr=this.mainAltAttr??normal;this.mainAltAttr=null;
    }
  }
  resize(cols,rows){
    cols=dim(cols,MAX_COLUMNS);rows=dim(rows,MAX_ROWS);
    if(cols===this.cols&&rows===this.rows)return false;
    this.lastCell=null;this.clearWrapLinks();
    const heightChanged=rows!==this.rows,widthChanged=cols!==this.cols;
    this.cols=cols;this.rows=rows;
    if(this.ansiBeforeVt52){
      if(widthChanged){this.ansiBeforeVt52.left=0;this.ansiBeforeVt52.right=cols-1;}
      if(heightChanged){this.ansiBeforeVt52.top=0;this.ansiBeforeVt52.bottom=rows-1;}
    }
    for(const b of [this.main,this.alt,this.parkedAlternate]){
      if(!b)continue;
      b.grid=b.grid.slice(0,rows).map(row=>{
        const resized=row.slice(0,cols).concat(Array(Math.max(0,cols-row.length)).fill(blank));
        repairWideEdge(resized,cols-1,blank);
        return resized;
      });
      while(b.grid.length<rows)b.grid.push(this.newRow());
      b.images=b.images.filter(i=>i.x<cols&&i.y<rows);
      b.x=clamp(b.x,0,cols-1);b.y=clamp(b.y,0,rows-1);b.wrap=false;
      if(heightChanged){b.top=0;b.bottom=rows-1;}
      if(widthChanged){b.left=0;b.right=cols-1;}
      if(b.saved){
        b.saved.x=clamp(b.saved.x,0,cols-1);b.saved.y=clamp(b.saved.y,0,rows-1);b.saved.wrap=false;
      }
    }
    return true;
  }
  write(bytes){
    if(!(bytes instanceof Uint8Array)||bytes.byteLength>MAX_TERMINAL_CHUNK)
      throw new TypeError("Expected a Uint8Array of at most 64 KiB.");
    this.bell=false;
    this.remainingGraphics=8;
    this.remainingKittyDeletes=8;
    this.remainingPaletteChanges=MAX_PALETTE_CHANGES;
    this.rectangleWork=4*MAX_COLUMNS*MAX_ROWS;
    this.selectiveEraseWork=4*MAX_COLUMNS*MAX_ROWS;
    this.explicitScrollWork=8*MAX_COLUMNS*MAX_ROWS;
    const replies=[];
    const output=this.decoder.decode(bytes,{stream:true});
    let offset=0;
    for(const ch of output){
      offset+=ch.length;
      // ncurses flash emits paired DECSCNM changes. If the UART coalesces
      // both, the renderer never observes the inverted state. Recognize the
      // exact adjacent reset only after a real (non-string) set was parsed.
      const flash=ch==="h"&&this.state==="csi"&&this.sequence==="?5"&&!this.reverseScreen&&
        output.startsWith("\x1b[?5l",offset);
      this.consume(ch,replies);
      if(flash)this.bell=true;
    }
    return replies;
  }
  finish(){
    for(const ch of this.decoder.decode())this.consume(ch);
    this.resetGraphicTransfers();
    this.resetParser();
  }
  mapGraphic(ch,set){
    const code=ch.codePointAt(0);
    const designated=this.screen["g"+set];
    if(designated==="uk")return ch==="#"?"£":ch;
    return designated===true&&code>=0x5f&&code<=0x7e
      ? code===0x5f?" ":specialGraphics[code-0x60]
      :ch;
  }
  put(ch){
    const b=this.screen;
    let wide=doubleCell(ch),[left,right]=this.horizontalBounds(b),continuation=null;
    if(b.wrap||(wide&&this.autoWrap&&right>left&&b.x===right)){
      const scroll=this.insideHorizontal(b),sourceY=b.y;
      b.x=left;
      const moved=this.linefeed(scroll,true);
      // After a natural scroll the source's content is in the preceding
      // row; after ordinary LF it is still sourceY. Never link history.
      if(moved&&b.y>0&&(b.y!==sourceY||b.y>b.top))continuation={y:b.y-1,left,right};
      [left,right]=this.horizontalBounds(b);
    }
    if(wide&&b.x===right){ch="\ufffd";wide=false;}
    const count=wide?2:1, row=b.grid[b.y],link=this.wrapLinks.get(row);
    // A replacement of the boundary cell is a new line ending until
    // another real autowrap takes place. Style-only changes do not break it.
    if(link){
      const x0=b.x-(row[b.x]?.continuation?1:0),x1=b.x+count+(row[b.x+count]?.continuation?1:0);
      if(x0<=link.right&&x1>link.right)this.wrapLinks.delete(row);
    }
    if(this.insertMode)this.editCharacters("@",count);
    else if(b.images.length)this.eraseTextRowImages(b.x,b.x+count,b.y);
    const cell=this.printCell(ch);
    if(wide)cell.widePair={};
    if(row[b.x].continuation||row[b.x+count-1].widePair&&!row[b.x+count-1].continuation)
      fillCells(row,cell,b.x,b.x+count,this.eraseCell());
    else row[b.x]=cell;
    if(wide)row[b.x+1]={...cell,ch:"",continuation:true};
    // Only REP of an already-composed string needs to count retained marks.
    const marks=ch.length===1||ch.length===2&&ch.codePointAt(0)>0xffff?0:
      [...ch].filter(c=>combiningMark.test(c)&&!emojiVariation(c.codePointAt(0))).length;
    this.lastCell={screen:b,x:b.x,y:b.y,cell,marks,join:false};
    if(continuation)this.recordWrap(b,continuation.y,continuation.left,continuation.right);
    if(b.x+count<=right)b.x+=count;
    else{b.x=right;b.wrap=this.autoWrap;}
  }
  emojiCombine(ch,code){
    const a=this.lastCell,b=this.screen;
    if(code!==0x200d&&code!==0xfe0f&&!emojiModifier(code)&&!a?.join)return false;
    const valid=a&&a.screen===b&&b.grid[a.y]?.[a.x]===a.cell&&a.cell.widePair&&
      b.grid[a.y]?.[a.x+1]?.widePair===a.cell.widePair&&b.grid[a.y][a.x+1].continuation;
    const tail=valid?a.cell.ch.split("\u200d").at(-1):"";
    const eligible=valid&&wideEmojiTail.test(tail)&&doubleCell(tail);
    const append=part=>{
      if([...a.cell.ch].length+[...part].length>MAX_CLUSTER_CODEPOINTS)return false;
      const cell={...a.cell,ch:a.cell.ch+part};
      b.grid[a.y][a.x]=cell;
      a.cell=cell;
      this.lastGraphic=cell.ch;
      return true;
    };
    if(code===0x200d){
      // Do not put an invisible format character in a physical cell.
      // A joiner stays pending only until the next printable scalar;
      // controls, screen switches and ordinary cursor moves clear it.
      if(!eligible||a.join)this.lastCell=null;
      else a.join=true;
      return true;
    }
    if(a?.join){
      a.join=false;
      if(eligible&&extendedPictographic.test(ch)&&doubleCell(ch)&&append("\u200d"+ch))return true;
      // The pending joiner was not a supported complete pair.
      // Do not append it to an unrelated glyph; fall through normally.
      return false;
    }
    if(eligible&&code===0xfe0f&&extendedPictographic.test(tail)){
      append(ch);
      return true;
    }
    if(valid&&emojiModifier(code)&&wideModifierBase.test(tail)&&doubleCell(tail)&&append(ch))return true;
    return false;
  }
  combine(ch,code){
    // These marks change emoji presentation or width. They never get
    // their own cell in the bounded nonspacing-mark path.
    if(emojiVariation(code))return;
    const last=this.lastCell, b=this.screen;
    if(!last||last.screen!==b||b.grid[last.y][last.x]!==last.cell||
        /^\s|[\p{Cf}]/u.test(last.cell.ch)){
      this.lastGraphic=null;
      return;
    }
    if(last.marks>=MAX_COMBINING_MARKS||[...last.cell.ch].length>=MAX_CLUSTER_CODEPOINTS)return;
    const next={...last.cell,ch:last.cell.ch+ch};
    b.grid[last.y][last.x]=next;
    last.cell=next;last.marks++;
    this.lastGraphic=next.ch;
  }
  printCell(ch){
    const cell={ch,...this.attr};
    if(this.screen.protectedText)cell.protectedText=true;
    return cell;
  }
  linefeed(scroll=this.insideHorizontal(),soft=false){
    const b=this.screen;
    if(!soft)this.wrapLinks.delete(b.grid[b.y]);
    b.wrap=false;
    if(b.y===b.bottom&&scroll){
      // LF, VT, FF, IND and NEL all take the same output-scroll path.
      // Programmatic edits and CSI scrolling call shiftLines directly.
      if(b===this.main&&b.top===0&&b.bottom===this.rows-1&&b.left===0&&b.right===this.cols-1)this.archiveLine(b.grid[0]);
      return this.shiftLines(b.top,b.bottom,1,false);
    }
    if(b.y<this.rows-1){b.y++;return true;}
    return false;
  }
  reverseIndex(){
    const b=this.screen;
    b.wrap=false;
    if(b.y===b.top&&this.insideHorizontal(b))this.shiftLines(b.top,b.bottom,1,true);
    else if(b.y>0)b.y--;
  }
  shiftImagesInRegion(left,right,top,bottom,dx,dy){
    const b=this.screen,moved=[];
    for(const image of b.images){
      const w=this.imageCols(image),h=this.imageRows(image);
      if(image.x>right||image.x+w<=left||image.y>bottom||image.y+h<=top){moved.push(image);continue;}
      if(image.x<left||image.x+w-1>right||image.y<top||image.y+h-1>bottom)continue;
      const x=image.x+dx,y=image.y+dy;
      const destination={...image,x,y};
      // Geometry can grow when a placement moves away from a page edge.
      // Check both footprints so a previously clipped image cannot overflow
      // a neighbouring pane after scrolling.
      if(x>=left&&x+w-1<=right&&y>=top&&y+h-1<=bottom&&
          x+this.imageCols(destination)-1<=right&&y+this.imageRows(destination)-1<=bottom)
        moved.push(destination);
    }
    b.images=moved;
  }
  shiftLines(top,bottom,count,down,alreadyCharged=false){
    const b=this.screen, grid=b.grid, n=Math.min(count,bottom-top+1);
    const left=b.left,right=b.right,width=right-left+1;
    if(left!==0||right!==this.cols-1){
      const cost=(bottom-top+1)*width;
      if(!alreadyCharged){
        if(cost>this.explicitScrollWork)return false;
        this.explicitScrollWork-=cost;
      }
      // Copy region only: neighboring pane cells are not reordered.
      const wrapped=Array.from({length:bottom-top+1},(_,i)=>this.wrapContinues(b,top+i,left,right));
      const fill=this.eraseCell(),source=grid.slice(top,bottom+1).map(row=>{
        const part=row.slice(left,right+1);
        repairWideEdge(part,0,fill);repairWideEdge(part,width-1,fill);
        return part;
      });
      for(let y=top;y<=bottom;y++){
        const from=y-top+(down?-n:n),row=grid[y];
        this.invalidateWrapRange(b,y,left,right+1);
        fillCells(row,fill,left,right+1);
        if(from>=0&&from<source.length)for(let x=0;x<width;x++)row[left+x]=source[from][x];
      }
      for(let y=top;y<bottom;y++){
        const from=y-top+(down?-n:n);
        if(from>=0&&from+1<source.length&&wrapped[from])this.recordWrap(b,y,left,right);
      }
      this.shiftImagesInRegion(left,right,top,bottom,0,down?n:-n);
      return true;
    }
    if(b.images.some(i=>i.y<=bottom&&i.y+this.imageRows(i)>top)){
      const moved=[];
      for(const i of b.images){
        if(i.y>bottom||i.y+this.imageRows(i)<=top)moved.push(i);
        else if(i.y>=top&&i.y+this.imageRows(i)-1<=bottom){
          const y=i.y+(down?n:-n);
          const destination={...i,y};
          if(y>=top&&y+this.imageRows(i)-1<=bottom&&
              y+this.imageRows(destination)-1<=bottom)moved.push(destination);
        }
      }
      b.images=moved;
    }
    // xterm advertises BCE: program-driven scrolling erases the vacated
    // rows with the current rendition, just like an explicit line erase.
    const cell=this.eraseCell();
    const replacement=Array.from({length:n},()=>this.newRow(cell));
    if(down){
      grid.splice(bottom-n+1,n);
      grid.splice(top,0,...replacement);
    }else{
      grid.splice(top,n);
      grid.splice(bottom-n+1,0,...replacement);
    }
    return true;
  }
  horizontalIndex(back){
    const b=this.screen, edge=this.horizontalLimit(back);
    if(b.x!==edge){this.cursor(b.x+(back?-1:1),b.y);return;}
    // Only the active rectangular scrolling region may shift.
    // DEC index inserts an unstyled blank column.
    b.wrap=false;
    if(b.y>=b.top&&b.y<=b.bottom&&this.insideHorizontal(b))this.shiftColumns(1,back,blank);
  }
  shiftColumns(count,right,fill=this.eraseCell()){
    const b=this.screen, cost=(b.bottom-b.top+1)*(b.right-b.left+1);
    if(cost>this.explicitScrollWork)return;
    this.explicitScrollWork-=cost;
    const width=b.right-b.left+1,n=Math.min(count,width), shift=right?n:-n;
    const erased=Array(n).fill(fill);
    if(width!==this.cols){
      for(let y=b.top;y<=b.bottom;y++){
        const row=b.grid[y],part=row.slice(b.left,b.right+1);
        this.invalidateWrapRange(b,y,b.left,b.right+1);
        const moved=right?erased.concat(part.slice(0,width-n)):part.slice(n).concat(erased);
        repairWideEdge(moved,0,fill);repairWideEdge(moved,width-1,fill);
        fillCells(row,fill,b.left,b.right+1);
        for(let x=0;x<width;x++)row[b.left+x]=moved[x];
      }
      this.shiftImagesInRegion(b.left,b.right,b.top,b.bottom,shift,0);
      return;
    }
    for(let y=b.top;y<=b.bottom;y++){
      const row=b.grid[y];
      b.grid[y]=right?erased.concat(row.slice(0,this.cols-n)):row.slice(n).concat(erased);
      repairWideEdge(b.grid[y],right?this.cols-1:0,erased[0]);
    }
    // Keep whole images inside the shifted region only when they remain
    // whole. Drop partial overlaps, as for vertical scrolling.
    const moved=[];
    for(const i of b.images){
      const rows=this.imageRows(i);
      if(i.y>b.bottom||i.y+rows<=b.top)moved.push(i);
      else if(i.y>=b.top&&i.y+rows-1<=b.bottom){
        const x=i.x+shift;
        const destination={...i,x};
        if(x>=0&&x+this.imageCols(i)<=this.cols&&
            i.y+this.imageRows(destination)-1<=b.bottom)moved.push(destination);
      }
    }
    b.images=moved;
  }
  setMargins(params){
    const b=this.screen, top=(params[0]||1)-1,bottom=(params[1]||this.rows)-1;
    if(params.length>2||top>=bottom||bottom>=this.rows)return;
    b.top=top;b.bottom=bottom;
    this.addressCursor(0,0);
  }
  addressCursor(x,y){
    const b=this.screen;
    this.cursor(x+(b.origin?b.left:0),y+(b.origin?b.top:0));
  }
  cursor(x,y){
    const b=this.screen;
    b.x=clamp(x,b.origin?b.left:0,b.origin?b.right:this.cols-1);b.y=clamp(y,b.origin?b.top:0,b.origin?b.bottom:this.rows-1);b.wrap=false;
  }
  verticalCursor(delta,lineStart=false){
    // A relative cursor command cannot cross the far scrolling margin
    // in its direction of travel, even with absolute addressing (DECOM off).
    const b=this.screen, row=b.y+delta;
    const limit=delta<0?(b.y>=b.top?b.top:0):(b.y<=b.bottom?b.bottom:this.rows-1);
    this.cursor(lineStart?this.carriageColumn(b):b.x,delta<0?Math.max(row,limit):Math.min(row,limit));
  }
  save(dec=false){
    const b=this.screen;
    b.saved={x:b.x,y:b.y,attr:this.attr,g0:b.g0,g1:b.g1,g2:b.g2,g3:b.g3,gl:b.gl,origin:dec?b.origin:null,protectedText:dec?b.protectedText:null,wrap:dec&&b.wrap};
  }
  restore(dec=false){
    const b=this.screen,v=b.saved;
    if(v){
      if(dec&&v.origin!==null){b.origin=v.origin;b.protectedText=v.protectedText;}
      this.cursor(v.x,v.y);
      // DEC save/restore (including ?1048) retains delayed autowrap, as
      // xterm does. SCO CSI s/u remains positional for wrapping.
      b.wrap=dec&&v.wrap===true&&this.autoWrap&&b.x===this.horizontalBounds(b)[1];
      this.attr=v.attr;b.g0=v.g0;b.g1=v.g1;b.g2=v.g2;b.g3=v.g3;b.gl=v.gl;
    }
  }
  editColumns(count,insert){
    const b=this.screen;
    if(b.y<b.top||b.y>b.bottom||!this.insideHorizontal(b))return;
    const end=b.right+1,n=Math.min(count,end-b.x),cost=(b.bottom-b.top+1)*(b.right-b.left+1);
    if(cost>this.explicitScrollWork)return;
    this.explicitScrollWork-=cost;
    if(b.images.length)this.eraseImages(b.x,end,b.top,b.bottom+1);
    for(let y=b.top;y<=b.bottom;y++){
      const row=b.grid[y];
      this.invalidateWrapRange(b,y,b.x,end);
      if(insert){
        row.copyWithin(b.x+n,b.x,end-n);
        row.fill(blank,b.x,b.x+n);
      }else{
        row.copyWithin(b.x,b.x+n,end);
        row.fill(blank,end-n,end);
      }
      for(let x=Math.max(0,b.x-1);x<=Math.min(end,this.cols-1);x++)repairWideEdge(row,x,blank);
    }
  }
  editCharacters(command,count){
    const b=this.screen;
    // DEC insert/delete cannot shift a neighboring pane from a cursor
    // outside the horizontal scrolling margins. ECH remains a text erase.
    if(command!=="X"&&!this.insideHorizontal(b))return;
    const row=b.grid[b.y], end=this.horizontalBounds(b)[1]+1, remaining=end-b.x;
    const n=Math.min(count,remaining), cell=this.eraseCell();
    this.invalidateWrapRange(b,b.y,b.x,command==="X"?b.x+n:end);
    if(b.images.length)this.eraseTextRowImages(b.x,command==="X"?b.x+n:end,b.y);
    if(command==="@"){
      row.copyWithin(b.x+n,b.x,end-n);
      row.fill(cell,b.x,b.x+n);
    }else if(command==="P"){
      row.copyWithin(b.x,b.x+n,end);
      row.fill(cell,end-n,end);
    }else fillCells(row,cell,b.x,b.x+n);
    if(command!=="X"){
      for(let x=Math.max(0,b.x-1);x<=Math.min(end,this.cols-1);x++)repairWideEdge(row,x,cell);
    }
    b.wrap=false;
  }
  erase(mode,screen){
    const b=this.screen;
    const cell=this.eraseCell();
    if(!screen){
      const range=mode===0?[b.x,this.cols]:mode===1?[0,b.x+1]:mode===2?[0,this.cols]:null;
      if(range){
        this.invalidateWrapRange(b,b.y,...range);
        if(b.images.length)this.eraseTextRowImages(...range,b.y);
        fillCells(b.grid[b.y],cell,...range);
      }
    }else if(mode===0||mode===1||mode===2){
      if(mode===2)this.resetGraphicTransfers();
      if(b.images.length){
        if(mode===2)this.eraseImages(0,this.cols,0,this.rows,true);
        else if(mode===0){
          this.eraseTextRowImages(b.x,this.cols,b.y);
          this.eraseImages(0,this.cols,b.y+1,this.rows);
        }else{
          this.eraseTextRowImages(0,b.x+1,b.y);
          this.eraseImages(0,this.cols,0,b.y);
        }
      }
      for(let y=0;y<this.rows;y++){
        if(mode===2||(mode===0&&y>b.y)||(mode===1&&y<b.y)){
          this.invalidateWrapRange(b,y,0,this.cols);b.grid[y].fill(cell);
        }else if(y===b.y){
          const x0=mode===0?b.x:0,x1=mode===1?b.x+1:this.cols;
          this.invalidateWrapRange(b,y,x0,x1);fillCells(b.grid[y],cell,x0,x1);
        }
      }
    }
    b.wrap=false;
  }
  selectiveErase(mode,display){
    const b=this.screen;
    const y0=display&&mode!==0?0:b.y, y1=display&&mode!==1?this.rows:b.y+1;
    const cost=(y1-y0)*this.cols;
    if(cost>this.selectiveEraseWork)return;
    this.selectiveEraseWork-=cost;
    for(let y=y0;y<y1;y++){
      const x0=y===b.y&&mode===0?b.x:0, x1=y===b.y&&mode===1?b.x+1:this.cols;
      this.invalidateWrapRange(b,y,x0,x1);this.eraseUnprotected(b.grid[y],x0,x1);
    }
    // Selective erase is a text operation. Graphics protocols keep their own lifecycle.
    b.wrap=false;
  }
  eraseUnprotected(row,x0,x1){
    for(let x=x0;x<x1;x++){
      const cell=row[x];
      // DEC's selective erase preserves the old attributes, not the current SGR.
      if(!cell.protectedText&&cell.ch!==" "){
        const {widePair,continuation,...rest}=cell, erased={...rest,ch:" "};
        row[x]=erased;
        if(widePair)row[x+(continuation?-1:1)]=erased;
      }
    }
  }
  sgr(params,parts){
    let attr={...this.attr};
    for(let i=0;i<params.length;i++){
      const p=params[i];
      if(parts[i].includes(":")){
        const field=parts[i].split(":");
        const code=field[0];
        // tmux's Setulc extension emits 58::2::r:g:b.
        if(code==="58"&&field.length===7&&field[1]===""&&field[2]==="2"&&field[3]==="")field.splice(1,1);
        const [,mode,first]=field;
        if(code==="4"){
          const value=field.length===2?mode:field.length===3&&mode===""?first:null;
          if(value!==null&&/^[0-5]$/.test(value))attr.underline=UNDERLINE_STYLES[Number(value)];
          continue;
        }
        const colorField=colorFields.get(code);
        if(!colorField)continue;
        let color=null;
        if(mode==="5"&&field.length===3)color=sample(first);
        if(mode==="2"){
          if(field.length===5)color=directColor(field.slice(2));
          else if(field.length===6&&(first===""||first==="0"))color=directColor(field.slice(3));
        }
        if(color!==null)attr[colorField]=color;
        continue;
      }
      if(p===0)attr={...normal};
      else if(p===1)attr.bold=true;
      else if(p===2)attr.faint=true;
      else if(p===22){attr.bold=false;attr.faint=false;}
      else if(p===3||p===23)attr.italic=p===3;
      else if(p===4||p===21||p===24)attr.underline=p===21?"double":p===4;
      // Both blinking renditions use the same safe frontend cadence.
      else if(p===5||p===6||p===25)attr.blink=p!==25;
      else if(p===7)attr.inverse=true;
      else if(p===27)attr.inverse=false;
      else if(p===8||p===28)attr.conceal=p===8;
      else if(p===9||p===29)attr.strike=p===9;
      else if(p===53||p===55)attr.overline=p===53;
      else if(p===39)attr.fg=-1;
      else if(p===49)attr.bg=-1;
      else if(p===59)attr.ul=-1;
      else if(p>=30&&p<=37)attr.fg=p-30;
      else if(p>=40&&p<=47)attr.bg=p-40;
      else if(p>=90&&p<=97)attr.fg=p-82;
      else if(p>=100&&p<=107)attr.bg=p-92;
      else if(p===38||p===48||p===58){
        const colorField=colorFields.get(String(p));
        // Consume the entire color group even when invalid/unsupported; its
        // operands are not separate renditions (e.g. 3 is not italic).
        if(params[i+1]===5){
          const index=sample(parts[i+2]??"");
          if(index!==null)attr[colorField]=index;
          i+=2;
        }else if(params[i+1]===2){
          const color=directColor(parts.slice(i+2,i+5));
          if(color!==null)attr[colorField]=color;
          i+=4;
        }else break;
      }
    }
    this.attr=attr;
  }
  rectText(seq,fill,selective=false){
    if(!/^[0-9]{0,4}(?:;[0-9]{0,4}){0,4}\$$/.test(seq))return;
    const params=seq.slice(0,-1).split(";").map(Number), screen=this.screen;
    let cell=blank;
    if(fill){
      const code=params.shift();
      if(code<32||code>126)return; // the implemented GL character sets only
      cell=this.printCell(this.mapGraphic(String.fromCharCode(code),screen.gl));
    }
    if(params.length>4)return;
    const [pt,pl,pb,pr]=params, oy=screen.origin?screen.top:0,ox=screen.origin?screen.left:0;
    const maxY=this.rows-1,maxX=this.cols-1; // DECERA/DECFRA clip to the page, not scrolling margins.
    const top=(pt||1)-1+oy,left=(pl||1)-1+ox,bottom=(pb||maxY-oy+1)-1+oy,right=(pr||maxX-ox+1)-1+ox;
    if(top>bottom||left>right)return;
    const y1=Math.min(top,maxY),y2=Math.min(bottom,maxY)+1,x1=Math.min(left,maxX),x2=Math.min(right,maxX)+1;
    const cost=(x2-x1)*(y2-y1);
    if(cost>this.rectangleWork)return;
    this.rectangleWork-=cost;
    if(!selective&&screen.images.length)this.eraseImages(x1,x2,y1,y2);
    for(let y=y1;y<y2;y++){
      this.invalidateWrapRange(screen,y,x1,x2);
      if(selective)this.eraseUnprotected(screen.grid[y],x1,x2);
      else fillCells(screen.grid[y],cell,x1,x2,blank);
    }
    // DECERA/DECFRA leave cursor, margins and wrap-pending untouched.
  }
  changeAreaAttributes(seq,reverse){
    // DECCARA / DECRARA operate on existing cells, not future SGR. This
    // bounded subset supports the four original DEC rendition fields.
    if(!/^[0-9]{0,4}(?:;[0-9]{0,4}){0,15}\$$/.test(seq))return;
    const p=seq.slice(0,-1).split(";").map(Number);
    const [pt,pl,pb,pr]=p, codes=p.slice(4);
    if(!codes.length)codes.push(0);
    const fields=new Map([[1,"bold"],[4,"underline"],[5,"blink"],[7,"inverse"]]);
    const clear=new Map([[22,"bold"],[24,"underline"],[25,"blink"],[27,"inverse"]]);
    if(codes.some(code=>code!==0&&!fields.has(code)&&(reverse||!clear.has(code))))return;
    const b=this.screen,oy=b.origin?b.top:0,ox=b.origin?b.left:0;
    const maxY=b.origin?b.bottom:this.rows-1,maxX=b.origin?b.right:this.cols-1;
    const top=(pt||1)-1+oy,left=(pl||1)-1+ox;
    const bottom=Math.min((pb||maxY-oy+1)-1+oy,maxY),right=Math.min((pr||maxX-ox+1)-1+ox,maxX);
    const rectangular=this.attributeExtent===2;
    if(top>bottom||left>maxX||((rectangular||top===bottom)&&left>right))return;
    const spans=[];
    let cost=0;
    for(let y=top;y<=bottom;y++){
      const row=b.grid[y];
      let x0=rectangular||y===top?left:ox,x1=(rectangular||y===bottom?right:maxX)+1;
      // A rendered wide character has one style; include its partner when
      // a boundary falls between the halves, without changing its glyph.
      if(row[x0]?.continuation)x0--;
      if(row[x1-1]?.widePair&&!row[x1-1].continuation)x1=Math.min(x1+1,this.cols);
      cost+=x1-x0;spans.push({row,x0,x1});
    }
    // Treat the command atomically if the shared rectangular work budget
    // is exhausted. Cursor, wrap, active SGR and images stay untouched.
    if(cost>this.rectangleWork)return;
    this.rectangleWork-=cost;
    for(const {row,x0,x1} of spans)for(let x=x0;x<x1;x++){
      const next={...row[x]};
      for(const code of codes){
        if(code===0){
          for(const field of fields.values())next[field]=reverse?!next[field]:false;
        }else if(fields.has(code)){
          const field=fields.get(code);next[field]=reverse?!next[field]:true;
        }else next[clear.get(code)]=false;
      }
      row[x]=next;
    }
  }
  copyRectText(seq){
    if(!/^[0-9]{0,4}(?:;[0-9]{0,4}){0,7}\$$/.test(seq))return;
    const [pt,pl,pb,pr,source,dt,dl,target]=seq.slice(0,-1).split(";").map(Number);
    // Only the current screen is exposed. Do not interpret page parameters
    // as another terminal buffer or as a browser surface/resource.
    if((source||1)!==1||(target||1)!==1)return;
    const b=this.screen,oy=b.origin?b.top:0,ox=b.origin?b.left:0;
    const maxY=this.rows-1,maxX=this.cols-1;
    const top=(pt||1)-1+oy,left=(pl||1)-1+ox,bottom=(pb||maxY-oy+1)-1+oy,right=(pr||maxX-ox+1)-1+ox;
    if(top>bottom||left>right)return;
    const sy=Math.min(top,maxY),sx=Math.min(left,maxX);
    const ty=(dt||1)-1+oy,tx=(dl||1)-1+ox;
    if(ty>maxY||tx>maxX)return;
    const h=Math.min(Math.min(bottom,maxY)-sy+1,maxY-ty+1);
    const w=Math.min(Math.min(right,maxX)-sx+1,maxX-tx+1);
    const cost=2*w*h;
    if(cost>this.rectangleWork)return;
    this.rectangleWork-=cost;
    const rows=[];
    for(let y=0;y<h;y++){
      const row=b.grid[sy+y].slice(sx,sx+w);
      repairWideEdge(row,0,blank);
      repairWideEdge(row,w-1,blank);
      rows.push(row);
    }
    if(b.images.length)this.eraseImages(tx,tx+w,ty,ty+h);
    for(let y=0;y<h;y++){
      const row=b.grid[ty+y];
      this.invalidateWrapRange(b,ty+y,tx,tx+w);
      fillCells(row,blank,tx,tx+w);
      for(let x=0;x<w;x++)row[tx+x]=rows[y][x];
    }
    // Read all source cells before writing any target cell to support overlap.
  }
  softReset(){
    // Reset the supported VT controls to this terminal's defaults without
    // replacing the active page, its text/images, custom tabs or live cursor.
    const b=this.screen;
    this.attr=normal;this.attributeExtent=1;this.setLeftRightMode(false);this.cursorVisible=true;this.cursorVeryVisible=false;this.cursorStyle=2;this.linuxCursorHidden=false;
    this.applicationCursor=false;this.applicationKeypad=false;
    this.insertMode=false;this.autoWrap=true;this.reverseWrap=false;
    b.origin=false;b.top=0;b.bottom=this.rows-1;b.wrap=false;
    b.g0=false;b.g1=false;b.g2=false;b.g3=false;b.gl=0;b.singleShift=null;b.protectedText=false;
    b.saved={x:0,y:0,attr:normal,g0:false,g1:false,g2:false,g3:false,gl:0,origin:false,protectedText:false};
  }
  pushStyle(seq){
    if(!/^\d{1,4}(;\d{1,4}){0,15}$/.test(seq)&&seq!=="")return;
    if(this.styleStack.length===MAX_STYLE_STACK){
      // Track extra pushes without allocating frames, so they balance pops.
      this.styleOverflow=Math.min(Number.MAX_SAFE_INTEGER,this.styleOverflow+1);
      return;
    }
    const fields=seq===""?Object.keys(normal):seq.split(";").map(p=>styleFields.get(Number(p))).filter(Boolean);
    const frame=Object.fromEntries(fields.map(key=>[key,this.attr[key]]));
    this.styleStack.push(frame);
  }
  popStyle(){
    if(this.styleOverflow){this.styleOverflow--;return;}
    const frame=this.styleStack.pop();
    if(frame)this.attr={...this.attr,...frame};
  }
  alignmentPattern(){
    // DECALN is a full-screen write, so charge the same bounded work
    // budget as other rectangular drawing operations.
    const cost=this.cols*this.rows;
    if(cost>this.rectangleWork)return;
    this.rectangleWork-=cost;
    const b=this.screen;
    const letter=Object.freeze({...blank,ch:"E"});
    b.grid=Array.from({length:this.rows},()=>Array(this.cols).fill(letter));
    b.top=0;b.bottom=this.rows-1;b.origin=false;b.protectedText=false;
    b.images=[];this.resetGraphicTransfers();
    this.attr=normal;
    this.cursor(0,0);
  }
  reportDeviceAttributes(replies){
    if(replies&&replies.length<MAX_TERMINAL_REPLY_BURST)replies.push(BASIC_DEVICE_ATTRIBUTES);
  }
  csi(final,replies){
    const seq=this.sequence;
    if(seq.length>MAX_CSI_CHARS&&final!=="m")return;
    // ECMA-48 SL/SR have a single space intermediate, unlike ICH/CUU.
    if((final==="@"||final==="A")&&/^[0-9]{0,4} $/.test(seq)){
      this.shiftColumns(Number(seq.trim())||1,final==="A");
      return;
    }
    // DECIC/DECDC edit columns in the existing vertical margins. The
    // apostrophe intermediate distinguishes them from other CSI commands.
    if((final==="}"||final==="~")&&/^[0-9]{0,4}'$/.test(seq)){
      this.editColumns(Number(seq.slice(0,-1))||1,final==="}");
      return;
    }
    if(final==="u"&&this.keyboardControl(seq,replies))return;
    if(final==="c"&&(seq===""||seq==="0")){this.reportDeviceAttributes(replies);return;}
    if(final==="p"&&seq==="!"){this.softReset();return;}
    if((final==="{"||final==="p")&&seq.endsWith("#")){
      this.pushStyle(seq.slice(0,-1));
      return;
    }
    if((final==="}"||final==="q")&&seq==="#"){this.popStyle();return;}
    if(final==="q"&&/^[0-2]?"$/.test(seq)){
      this.screen.protectedText=seq==='1"'; // DECSCA is separate from SGR.
      return;
    }
    if((final==="J"||final==="K")&&/^\?[0-2]?$/.test(seq)){
      this.selectiveErase(Number(seq.slice(1)),final==="J");
      return;
    }
    if(final==="x"&&/^[0-2]?\*$/.test(seq)){ // DECSACE (intermediate *)
      this.attributeExtent=Number(seq.slice(0,-1))===2?2:1;
      return;
    }
    if((final==="r"||final==="t")&&seq.endsWith("$")){
      this.changeAreaAttributes(seq,final==="t");
      return;
    }
    if(final==="v"&&seq.endsWith("$")){
      this.copyRectText(seq);
      return;
    }
    if((final==="x"||final==="z"||final==="{")&&seq.endsWith("$")){
      this.rectText(seq,final==="x",final==="{");
      return;
    }
    // DECRQDE and the tab-stop subset of DECRQPSR expose only the
    // active logical page. The reports cannot resize or mutate the terminal.
    if(final==="v"&&seq==='"'){
      if(replies&&replies.length<MAX_TERMINAL_REPLY_BURST)
        replies.push(`\x1b[${this.rows};${this.cols};1;1;1"w`);
      return;
    }
    if(final==="w"&&seq==="2$"){
      if(replies&&replies.length<MAX_TERMINAL_REPLY_BURST){
        const stops=[];
        for(let x=0;x<this.cols;x++)if(this.tabs[x])stops.push(x+1);
        const reply=`\x1bP2$u${stops.join("/")}\x1b\\`;
        // A truncated report implies a different set of stops. Don't send it.
        if(reply.length<=MAX_TERMINAL_INPUT)replies.push(reply);
      }
      return;
    }
    // XTerm/VT520 DECSCUSR has exactly one SP intermediate before q.
    if(final==="q"&&/^[0-6]? $/.test(seq)){
      this.cursorStyle=Number(seq.trim())||1;
      this.linuxCursorHidden=false;
      return;
    }
    // DECRQM: report only virtual model state through the shared reply budget.
    if(final==="p"&&/^\??[0-9]{1,4}\$$/.test(seq)){
      if(!replies||replies.length>=MAX_TERMINAL_REPLY_BURST)return;
      const dec=seq.startsWith("?"),code=Number(seq.slice(dec?1:0,-1));
      let mode;
      if(!dec){
        if(code===4)mode=this.insertMode;
        else if(code===20)mode=this.newLineMode;
        else if(code===34)mode=!this.cursorVeryVisible;
      }
      if(dec)switch(code){
        case 1:mode=this.applicationCursor;break;
        case 2:mode=!this.vt52Mode;break;
        case 5:mode=this.reverseScreen;break;
        case 6:mode=this.screen.origin;break;
        case 7:mode=this.autoWrap;break;
        case 12:mode=(this.cursorStyle%2)===1;break;
        case 25:mode=this.cursorVisible;break;
        case 45:mode=this.reverseWrap;break;
        case 66:mode=this.applicationKeypad;break;
        case 67:mode=this.backarrowSendsBs;break;
        case 69:mode=this.leftRightMarginMode;break;
        case 47:case 1047:case 1049:mode=this.alternateMode===code;break;
        case 1000:case 1002:case 1003:mode=this.mouseTracking===code;break;
        case 1004:mode=this.focusReporting;break;
        case 1005:mode=this.mouseUtf8;break;
        case 1006:mode=this.mouseSgr;break;
        case 1007:mode=this.alternateScroll;break;
        case 2004:mode=this.bracketedPaste;break;
        case 2026:mode=this.synchronizedOutput;break;
      }
      replies.push(`\x1b[${dec?"?":""}${code};${mode===undefined?0:mode?1:2}$y`);
      return;
    }
    if(!/^\??[0-9;:]*$/.test(seq))return;
    const priv=seq.startsWith("?");
    if(seq.includes(":")&&(priv||final!=="m"))return;
    const parts=(priv?seq.slice(1):seq).split(";");
    if(parts.length>MAX_PARAMS)return;
    const p=parts.map(x=>clamp(Number(x),0,9999));
    if(priv){
      // Linux ncurses cnorm/civis/cvvis send these VGA cursor controls
      // in addition to DECTCEM. Use only their virtual shape/visibility.
      if(final==="c"&&/^\?[018]$/.test(seq)){
        this.linuxCursorHidden=seq==="?1";
        if(!this.linuxCursorHidden)this.cursorStyle=seq==="?0"?4:2;
        return;
      }
      if(final==="W"&&seq==="?5"){this.resetTabs();return;} // DECST8C
      if(final==="n"&&seq==="?6"){
        if(replies&&replies.length<MAX_TERMINAL_REPLY_BURST){
          const b=this.screen;
          replies.push(`\x1b[?${b.y-(b.origin?b.top:0)+1};${b.x-(b.origin?b.left:0)+1}R`);
        }
        return;
      }
      // XTSMGRAPHICS: reply with local SIXEL capability only, never mutate
      // registers, size, viewport, images, or budget from the guest.
      if(final==="S"){
        if(!replies||replies.length>=MAX_TERMINAL_REPLY_BURST||
            !/^\?[0-9]{1,2};[0-9]{1,2}(?:;[0-9]{0,4}){0,2}$/.test(seq))return;
        const [item,action]=p;
        let status=0, value="";
        if(item!==1&&item!==2)status=1;
        else if(action!==1&&action!==4)status=2;
        else if(item===1)value=`;${SIXEL_COLOR_REGISTERS}`;
        else{
          const w=action===4?SIXEL_MAX_DIMENSION:Math.min(SIXEL_MAX_DIMENSION,Math.floor(this.cols*this.cellWidth));
          const h=action===4?SIXEL_MAX_DIMENSION:Math.min(SIXEL_MAX_DIMENSION,Math.floor(this.rows*this.cellHeight));
          value=`;${w};${h}`;
        }
        replies.push(`\x1b[?${item};${status}${value}S`);
        return;
      }
      if(final==="s"||final==="r"){
        if(!/^\?[0-9]{1,4}(?:;[0-9]{1,4})*$/.test(seq))return;
        if(final==="s"){
          for(const code of p){
            const field=SAVABLE_DEC_MODES.get(code);
            if(field!==undefined)this.savedDecModes.set(code,this[field]);
          }
          return;
        }
      }else if(!"hl".includes(final))return;
      for(const code of p){
        if(final==="r"&&!this.savedDecModes.has(code))continue;
        const enabled=final==="r"?this.savedDecModes.get(code):final==="h";
        if(code===2&&!enabled){this.enterVt52();break;}
        if(code===1)this.applicationCursor=enabled;
        else if(code===5)this.reverseScreen=enabled;
        else if(code===6){
          this.screen.origin=enabled;
          this.addressCursor(0,0);
        }else if(code===7){
          this.autoWrap=enabled;
          if(!enabled){
            this.main.wrap=false;
            if(this.alt)this.alt.wrap=false;
            if(this.parkedAlternate)this.parkedAlternate.wrap=false;
          }
        }else if(code===12){
          // AT&T 610 cursor blink: preserve its DECSCUSR shape and DECTCEM visibility.
          const steady=this.cursorStyle+(this.cursorStyle%2);
          this.cursorStyle=steady-(enabled?1:0);
        }else if(code===25)this.cursorVisible=enabled;
        else if(code===45)this.reverseWrap=enabled;
        else if(code===66)this.applicationKeypad=enabled;
        else if(code===67)this.backarrowSendsBs=enabled;
        else if(code===69)this.setLeftRightMode(enabled);
        else if(code===1000||code===1002||code===1003){
          const tracking=enabled?code:this.mouseTracking===code?0:this.mouseTracking;
          if(this.mouseTracking!==tracking){this.mouseTracking=tracking;this.mouseModeVersion++;}
        }else if([1005,1006,1015,1016].includes(code)){
          // The latest selected coordinate encoding is exclusive; reset
          // only affects that selection. Remember unsupported urxvt/pixel
          // modes so they cannot accidentally fall back to another wire.
          const encoding=enabled?code:this.mouseEncoding===code?0:this.mouseEncoding;
          if(encoding!==this.mouseEncoding){this.mouseEncoding=encoding;this.mouseModeVersion++;}
        }else if(enabled&&[9,1001].includes(code)&&this.mouseTracking){
          this.mouseTracking=0;this.mouseModeVersion++;
        }else if(code===1004)this.focusReporting=enabled;
        else if(code===1007)this.alternateScroll=enabled;
        else if(code===2004)this.bracketedPaste=enabled;
        else if(code===2026)this.synchronizedOutput=enabled;
        else if(code===1048){if(enabled)this.save(true);else this.restore(true);}
        // ?47 retains the alternate page, ?1047 clears on exit, and
        // ?1049 starts fresh. Only the matching reset closes this session.
        else if(code===47||code===1047||code===1049)this.setAlternate(code,enabled);
      }
      return;
    }
    const b=this.screen, n=p[0]||1, x=b.x, y=b.y;
    switch(final){
      case "h":case "l":
        // ANSI SM/RM; their DEC-private ? counterparts are other modes.
        if(/^\d{1,4}(?:;\d{1,4})*$/.test(seq)){
          if(p.includes(4))this.insertMode=final==="h";
          if(p.includes(20))this.newLineMode=final==="h";
          // GNU Screen terminfo cnorm/cvvis use ANSI SM/RM 34.
          // Emphasis does not reveal the cursor or replace its shape or blink.
          if(p.includes(34))this.cursorVeryVisible=final==="l";
        }
        break;
      case "t":
        // Read-only geometry of the virtual terminal, not the browser window
        // or the physical screen. Never service xterm's window actions.
        if(replies&&replies.length<MAX_TERMINAL_REPLY_BURST){
          if(seq==="14")replies.push(`\x1b[4;${Math.round(this.rows*this.cellHeight)};${Math.round(this.cols*this.cellWidth)}t`);
          if(seq==="16")replies.push(`\x1b[6;${Math.round(this.cellHeight)};${Math.round(this.cellWidth)}t`);
          if(seq==="18")replies.push(`\x1b[8;${this.rows};${this.cols}t`);
        }
        break;
      case "n":
        // Only standard status/position requests (ECMA-48 8.3.35). Form the
        // reply here so later output from the same UART chunk cannot change it.
        if(replies&&replies.length<MAX_TERMINAL_REPLY_BURST&&p.length===1){
          if(p[0]===5)replies.push("\x1b[0n");
          if(p[0]===6)replies.push(`\x1b[${y-(b.origin?b.top:0)+1};${x-(b.origin?b.left:0)+1}R`);
        }
        break;
      case "b":
        // REP expands at most one maximum-width row per command. Keep the
        // terminal's current attributes, wrapping and scroll; the saved glyph
        // is already mapped, even if it arrived under a one-character shift.
        if(p.length===1&&this.lastGraphic!==null)
          for(let i=0;i<Math.min(n,MAX_COLUMNS);i++)this.put(this.lastGraphic);
        break;
      case "A":this.verticalCursor(-n);break;
      case "e":if(p.length===1)this.cursor(x,y+n);break; // VPR uses addressing, not CUD margins.
      case "B":this.verticalCursor(n);break;
      case "a":if(p.length===1)this.cursor(x+n,y);break; // HPR
      case "C":this.horizontalCursor(n);break;
      case "D":this.horizontalCursor(-n);break;
      case "j":if(p.length===1)this.cursor(x-n,y);break; // ECMA-48 HPB
      case "k":if(p.length===1)this.cursor(x,y-n);break; // ECMA-48 VPB
      case "E":this.verticalCursor(n,true);break;
      case "F":this.verticalCursor(-n,true);break;
      case "I":case "Z":if(p.length===1)this.tab(n,final==="I");break;
      case "W":
        // ECMA-48 CTC: this horizontal terminal exposes character stops
        // shared by all rows. Line tabulation and per-line stops are not
        // implemented; reject lists mixing them before changing anything.
        if(seq===""||/^[025](?:;[025])*$/.test(seq)){
          for(const op of p){
            if(op===5)this.tabs.fill(0);
            else this.tabs[x]=op===0?1:0;
          }
        }
        break;
      case "g":
        if(p.length===1&&p[0]===0)this.tabs[x]=0;
        if(p.length===1&&p[0]===3)this.tabs.fill(0);
        break;
      case "`":if(p.length!==1)break; // HPA
      case "G":this.cursor(n-1+(b.origin?b.left:0),y);break;
      case "d":this.cursor(x,n-1+(b.origin?b.top:0));break;
      case "H":case "f":this.addressCursor((p[1]||1)-1,n-1);break;
      case "r":this.setMargins(p);break;
      case "S":case "T":case "^":{
        // SU/SD operate on the active scrolling region, not at the cursor.
        // In particular, xterm's five-parameter CSI T is not a scroll.
        if(p.length!==1)break;
        const cost=(b.bottom-b.top+1)*(b.right-b.left+1);
        if(cost>this.explicitScrollWork)break;
        this.explicitScrollWork-=cost;
        this.shiftLines(b.top,b.bottom,n,final!=="S",true);
        break;
      }
      case "L":case "M":
        if(y>=b.top&&y<=b.bottom&&this.insideHorizontal(b)){this.shiftLines(y,b.bottom,n,final==="L");b.wrap=false;}
        break;
      case "@":case "P":case "X":
        if(p.length===1)this.editCharacters(final,n);
        break;
      case "J":
        if(p.length===1&&p[0]===3){if(this.screen===this.main)this.clearScrollback();}
        else this.erase(p[0],true);
        break;
      case "K":this.erase(p[0],false);break;
      case "m":this.sgr(p,parts);break;
      case "s":if(this.leftRightMarginMode)this.setHorizontalMargins(p);else if(seq==="")this.save();break;
      case "u":this.restore();break;
    }
  }
  singleShiftControl(code){
    if(code!==0x8e&&code!==0x8f)return false;
    this.screen.singleShift=code-0x8c;
    return true;
  }
  indexControl(code){
    if(code===0x84)this.linefeed();                   // IND ignores LNM.
    else if(code===0x85){this.cursor(this.carriageColumn(),this.screen.y);this.linefeed();}
    else if(code===0x88)this.tabs[this.screen.x]=1;   // HTS
    else if(code===0x8d)this.reverseIndex();
    else return false;
    return true;
  }
  c0(n){
    if(n===7){this.bell=true;return;}
    if(n===14||n===15){if(!this.vt52Mode)this.screen.gl=n===14?1:0;}
    else if(n===13)this.cursor(this.carriageColumn(),this.screen.y);
    else if(n===10||n===11||n===12){
      if(this.newLineMode)this.cursor(this.carriageColumn(),this.screen.y);
      this.linefeed();
    }
    else if(n===8)this.horizontalCursor(-1);
    else if(n===9)this.tab(1,true);
  }
  consume(ch,replies=null){
    const n=ch.codePointAt(0);
    if(n===0x18||n===0x1a){
      // CAN / SUB abort, never publish, and stop swallowing ordinary text.
      // Drop pending fragments of the interrupted image family as well.
      if(this.graphicFamily==="osc")this.itermMultipart.reset();
      if(this.graphicFamily==="apc")this.kittyMultipart.reset();
      this.resetParser();return;
    }
    if(this.vt52Mode){
      if(n===27){
        this.resetParser();this.state="vt52Esc";return;
      }
      // VT52 direct addresses are two single 7-bit graphic bytes, offset
      // by 32. DEL (127) is a legal coordinate byte only in this state.
      if(this.state==="vt52Row"||this.state==="vt52Col"){
        if(n>=32&&n<=127){
          if(this.state==="vt52Row"){this.sequence=String(n-32);this.state="vt52Col";}
          else{const row=Number(this.sequence);this.resetParser();this.cursor(n-32,row);}
        }else if(n<32){
          this.lastCell=null;this.c0(n);
        }else this.resetParser();
        return;
      }
      if(n<32){this.lastCell=null;this.lastGraphic=null;this.c0(n);return;}
      if(this.state==="vt52Esc"){this.vt52Control(ch,replies);return;}
      if(n===127||n>=128&&n<160)return;
      // Use the same bounded Unicode model for ordinary output; only
      // the VT52 graphics bank differs from the ANSI G0/G1 designations.
      if(this.emojiCombine(ch,n))return;
      if(combiningMark.test(ch)){this.combine(ch,n);return;}
      const graphic=this.vt52Graphics?vt52Graphics.get(ch)??ch:ch;
      this.put(graphic);this.lastGraphic=graphic;return;
    }
    // Linux console (ncurses linux initc/oc) uses OSC P + seven hex
    // digits or OSC R, with no BEL/ST. Drain these fixed-length controls
    // so they cannot swallow later TUI output. The Linux-specific commands remain inert.
    if(this.state==="string"&&this.graphicMode==="osc"&&!this.graphicHead){
      if(ch==="R"){this.resetParser();return;}
      if(ch==="P"){this.state="linuxPalette";return;}
    }
    if(this.state==="linuxPalette"&&n>=32){
      if(!/^[0-9a-fA-F]$/.test(ch)||this.graphicPayload.length===6)this.resetParser();
      else this.graphicPayload+=ch;
      return;
    }
    if(this.state==="string"||this.state==="stringEsc"){
      if(n===0x9c||(this.osc&&n===7)||(this.state==="stringEsc"&&ch==="\\")){
        if(this.state!=="stringEsc"||ch==="\\")this.finishGraphic(replies,n===7?"\x07":"\x1b\\");
        else this.resetGraphicTransfers();
        this.resetParser();return;
      }
      if(this.state==="stringEsc"){this.graphicMode=null;this.graphicPayload="";}
      else if(n!==27)this.appendGraphic(ch,n);
      this.state=n===27?"stringEsc":"string";
      return;
    }
    if(n===27){
      this.lastCell=null;
      if(this.state!=="text")this.lastGraphic=null;
      this.state="esc";this.sequence="";this.designation=null;return;
    }
    // VT100 executes embedded C0 controls without consuming the ESC/CSI.
    // Strings, CAN/SUB and ESC restart are handled above, and DEL is inert.
    if(n===127)return;
    if(n<32){
      this.lastCell=null;
      if(n>=8&&n<=15)this.lastGraphic=null;
      this.c0(n);
      return;
    }
    // UTF-8 C1 CSI restarts a partial escape just like ESC [, including CSI
    // discard. String/graphics handling above still owns its payload bytes.
    if(n===0x9b){
      const graphic=this.state==="text"?this.lastGraphic:null;
      this.resetParser();
      this.state="csi";this.lastGraphic=graphic;
      return;
    }
    if(this.state==="esc"||this.state==="escIntermediate"){
      if(n>=32&&n<=47){
        this.designation=this.state==="esc"&&"()*+#".includes(ch)?ch:null;
        this.state="escIntermediate";return;
      }
      const direct=this.state==="esc", designation=this.designation, graphic=this.lastGraphic;
      this.resetParser();
      if(designation==="#"){
        if(ch==="8")this.alignmentPattern();
        return;
      }
      if(designation&&"0AB".includes(ch))
        this.screen["g"+"()*+".indexOf(designation)]=ch==="A"?"uk":ch==="0";
      if(!direct)return;
      if(ch==="["){this.state="csi";this.lastGraphic=graphic;return;}
      if("]P_^X".includes(ch)){this.startString({"]":"osc",P:"dcs",_:"apc"}[ch]??null);return;}
      if(ch==="Z")this.reportDeviceAttributes(replies); // legacy DECID (vt100 u9)
      else if(ch==="7")this.save(true);
      else if(ch==="8")this.restore(true);
      else if(ch==="6"||ch==="9")this.horizontalIndex(ch==="6");
      // GNU Screen advertises ESC g as its visual bell. Keep the same
      // bounded local notice as BEL; do not invert the page or mutate SGR.
      else if(ch==="g"){this.bell=true;this.lastGraphic=graphic;}
      else if(ch==="="||ch===">")this.applicationKeypad=ch==="=";
      else if(ch==="n"||ch==="o")this.screen.gl=ch==="n"?2:3;
      else if(this.singleShiftControl(n+64)||this.indexControl(n+64))return;
      else if(ch==="c"){this.resetPalette();this.resetDefaultColors();this.clearScrollback();this.resetGraphicTransfers();this.resetTabs();this.main=this.newScreen();this.clearWrapLinks();this.clearAlternate();this.attr=normal;this.attributeExtent=1;this.leftRightMarginMode=false;this.vt52Mode=false;this.vt52Graphics=false;this.ansiBeforeVt52=null;this.styleStack=[];this.styleOverflow=0;this.savedDecModes=new Map();this.cursorVisible=true;this.cursorVeryVisible=false;this.cursorStyle=2;this.linuxCursorHidden=false;this.applicationCursor=false;this.applicationKeypad=false;this.bracketedPaste=false;this.focusReporting=false;this.synchronizedOutput=false;this.resetMouseModes();this.alternateScroll=false;this.autoWrap=true;this.reverseWrap=false;this.insertMode=false;this.newLineMode=false;this.backarrowSendsBs=false;this.reverseScreen=false;}
      return;
    }
    if(this.state==="csi"||this.state==="csiDiscard"){
      if(n>=64&&n<=126){
        if(this.state==="csi")this.csi(ch,replies);
        this.resetParser();
      }else if(this.state==="csi"){
        if(n<32||n>63||this.sequence.length>=MAX_SGR_CHARS)this.state="csiDiscard";
        else this.sequence+=ch;
      }
      return;
    }
    if(n>=32&&(n<127||n>=160)){
      if(this.emojiCombine(ch,n))return;
      if(combiningMark.test(ch)){this.combine(ch,n);return;}
      const b=this.screen;
      const graphic=this.mapGraphic(ch,b.singleShift??b.gl);
      b.singleShift=null;
      this.put(graphic);this.lastGraphic=graphic;return;
    }
    this.lastGraphic=null;this.lastCell=null;
    if(this.singleShiftControl(n)||this.indexControl(n))return;
    if([0x90,0x98,0x9d,0x9e,0x9f].includes(n)){this.startString({0x90:"dcs",0x9d:"osc",0x9f:"apc"}[n]??null);return;}
  }
}
