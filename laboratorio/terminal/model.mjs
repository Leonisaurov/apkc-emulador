import {decodeSixel,SIXEL_MAX_BYTES,SIXEL_MAX_DIMENSION,SIXEL_COLOR_REGISTERS} from "./sixel.mjs";
import {decodeItermImage,MAX_ITERM_OSC_CHARS} from "./iterm-image.mjs";
import {MAX_KITTY_APC_CHARS} from "./kitty-image.mjs";
import {ItermMultipart} from "./iterm-multipart.mjs";
import {createKittyAssembler} from "./kitty-multipart.mjs";
import {terminalImageGeometry} from "./image-geometry.mjs";

export const MAX_TERMINAL_CHUNK=65536;
export const DIRECT_COLOR=0x1000000;
const colorFields=new Map([["38","fg"],["48","bg"],["58","ul"]]);
const sample=s=>/^[0-9]{1,3}$/.test(s)&&Number(s)<=255?Number(s):null;
function directColor(rgb){
  if(rgb.length!==3)return null;
  const [r,g,b]=rgb.map(sample);
  return r===null||g===null||b===null?null:DIRECT_COLOR+((r<<16)|(g<<8)|b);
}
const MAX_COLUMNS=240, MAX_ROWS=80, MAX_CSI_CHARS=48, MAX_PARAMS=16;
export const MAX_TERMINAL_REPLY_BURST=8;
export const MAX_DSR_BURST=MAX_TERMINAL_REPLY_BURST; // existing status-report test/API alias
const BASIC_DEVICE_ATTRIBUTES="\x1b[?1;0c"; // VT100 class, no optional hardware/extensions.
const MAX_IMAGES=4, MAX_IMAGE_PIXELS=262144;
const blank=Object.freeze({ch:" ",fg:-1,bg:-1,ul:-1,bold:false,faint:false,inverse:false,italic:false,underline:false,strike:false,overline:false,blink:false,conceal:false});
const normal=Object.freeze({fg:-1,bg:-1,ul:-1,bold:false,faint:false,inverse:false,italic:false,underline:false,strike:false,overline:false,blink:false,conceal:false});
const MAX_STYLE_STACK=10, MAX_SCROLLBACK=160;
const UNDERLINE_STYLES=Object.freeze([false,true,"double","wavy","dotted","dashed"]);
const styleFields=new Map([[1,"bold"],[2,"faint"],[3,"italic"],[4,"underline"],[5,"blink"],[6,"blink"],[7,"inverse"],[8,"conceal"],[9,"strike"],[30,"fg"],[31,"bg"]]);
// A cell can absorb marks but can never accumulate an unbounded string.
const MAX_COMBINING_MARKS=4;
const combiningMark=/^[\p{Mn}\p{Me}]$/u;
const emojiVariation=code=>code===0x20e3||(code>=0xfe00&&code<=0xfe0f)||(code>=0xe0100&&code<=0xe01ef);
const specialGraphics=Array.from("◆▒␉␌␍␊°±␤␋┘┐┌└┼⎺⎻─⎼⎽├┤┴┬│≤≥π≠£·");
const clamp=(n,min,max)=>Math.min(max,Math.max(min,n));
const dim=(n,max)=>Number.isFinite(n)?clamp(Math.trunc(n),1,max):1;

export class TerminalModel {
  constructor(cols=80,rows=24){
    this.cellWidth=8;this.cellHeight=18;
    this.cols=dim(cols,MAX_COLUMNS);
    this.rows=dim(rows,MAX_ROWS);
    this.main=this.newScreen();
    this.clearAlternate();
    this.historyVersion=0;this.clearScrollback();
    this.attr=normal;
    this.styleStack=[];this.styleOverflow=0;
    this.cursorVisible=true;this.cursorStyle=2;this.applicationCursor=false;this.applicationKeypad=false;this.bracketedPaste=false;this.focusReporting=false;this.alternateScroll=false;this.autoWrap=true;this.insertMode=false;this.newLineMode=false;this.backarrowSendsBs=false;this.reverseScreen=false;
    this.mouseModeVersion=0;this.resetMouseModes();
    this.resetTabs();
    this.decoder=new TextDecoder("utf-8");
    this.itermMultipart=new ItermMultipart();
    this.kittyMultipart=createKittyAssembler();
    this.resetParser();
  }
  resetMouseModes(){
    this.mouseTracking=0;this.mouseSgr=false;this.mouseModeVersion++;
  }
  get sgrMouseButtons(){return this.mouseTracking!==0&&this.mouseSgr;}
  get sgrMouseDrag(){return this.mouseTracking===1002&&this.mouseSgr;}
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
  newScreen(){return {grid:Array.from({length:this.rows},()=>this.newRow()),x:0,y:0,wrap:false,saved:null,top:0,bottom:this.rows-1,origin:false,g0:false,g1:false,g2:false,g3:false,gl:0,singleShift:null,protectedText:false,images:[]};}
  get screen(){return this.alt??this.main;}
  resetTabs(){
    this.tabs=new Uint8Array(MAX_COLUMNS);
    for(let x=8;x<this.tabs.length;x+=8)this.tabs[x]=1;
  }
  tab(count,forward){
    const b=this.screen, edge=forward?this.cols-1:0, step=forward?1:-1;
    let x=b.x;
    while(x!==edge&&count>0){
      x+=step;
      if(this.tabs[x])count--;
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
    if(mode==="osc"||mode==="apc"){
      const expected=mode==="osc"?"1337;":"G";
      if(this.graphicHead.length<expected.length){
        this.graphicHead+=ch;
        if(!expected.startsWith(this.graphicHead))this.graphicMode=null;
        return;
      }
    }else if(mode==="dcs"){
      if(this.graphicHead==="$"){
        this.graphicMode=ch==="q"?"status":null;
        return;
      }
      if(ch==="$"&&!this.graphicHead){this.graphicHead="$";return;}
      if(ch==="q"){this.graphicMode="sixel";return;}
      if(!/^[0-9;]$/.test(ch)||this.graphicHead.length>=24)this.graphicMode=null;
      else this.graphicHead+=ch;
      return;
    }
    const cap=mode==="status"?12:mode==="sixel"?SIXEL_MAX_BYTES:mode==="osc"?MAX_ITERM_OSC_CHARS:MAX_KITTY_APC_CHARS;
    if(this.graphicPayload.length>=cap){this.graphicMode=null;this.graphicPayload="";return;}
    this.graphicPayload+=ch;
  }
  finishGraphic(replies){
    const mode=this.graphicMode;
    // DECRQSS uses a separate bounded string, never an image decode slot.
    // Format each reply from virtual state only; don't echo request bytes.
    if(mode==="status"){
      if(!replies||replies.length>=MAX_TERMINAL_REPLY_BURST)return;
      const b=this.screen;
      let setting=null;
      if(this.graphicPayload===" q")setting=`${this.cursorStyle} q`;
      else if(this.graphicPayload==='"q')setting=`${b.protectedText?1:0}"q`;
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
  reset(){
    this.clearScrollback();
    this.main=this.newScreen();
    this.clearAlternate();
    this.attr=normal;
    this.styleStack=[];this.styleOverflow=0;
    this.cursorVisible=true;this.cursorStyle=2;this.applicationCursor=false;this.applicationKeypad=false;this.bracketedPaste=false;this.focusReporting=false;this.resetMouseModes();this.alternateScroll=false;this.autoWrap=true;this.insertMode=false;this.newLineMode=false;this.backarrowSendsBs=false;this.reverseScreen=false;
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
    this.lastCell=null;
    const heightChanged=rows!==this.rows;
    this.cols=cols;this.rows=rows;
    for(const b of [this.main,this.alt,this.parkedAlternate]){
      if(!b)continue;
      b.grid=b.grid.slice(0,rows).map(row=>row.slice(0,cols).concat(Array(Math.max(0,cols-row.length)).fill(blank)));
      while(b.grid.length<rows)b.grid.push(this.newRow());
      b.images=b.images.filter(i=>i.x<cols&&i.y<rows);
      b.x=clamp(b.x,0,cols-1);b.y=clamp(b.y,0,rows-1);b.wrap=false;
      if(heightChanged){b.top=0;b.bottom=rows-1;}
      if(b.saved){b.saved.x=clamp(b.saved.x,0,cols-1);b.saved.y=clamp(b.saved.y,0,rows-1);}
    }
    return true;
  }
  write(bytes){
    if(!(bytes instanceof Uint8Array)||bytes.byteLength>MAX_TERMINAL_CHUNK)
      throw new TypeError("Expected a Uint8Array of at most 64 KiB.");
    this.remainingGraphics=8;
    this.rectangleWork=4*MAX_COLUMNS*MAX_ROWS;
    this.selectiveEraseWork=4*MAX_COLUMNS*MAX_ROWS;
    this.explicitScrollWork=8*MAX_COLUMNS*MAX_ROWS;
    const replies=[];
    for(const ch of this.decoder.decode(bytes,{stream:true}))this.consume(ch,replies);
    return replies;
  }
  finish(){
    for(const ch of this.decoder.decode())this.consume(ch);
    this.resetGraphicTransfers();
    this.resetParser();
  }
  mapGraphic(ch,set){
    const code=ch.codePointAt(0);
    return this.screen["g"+set]&&code>=0x5f&&code<=0x7e
      ? code===0x5f?" ":specialGraphics[code-0x60]
      :ch;
  }
  put(ch){
    const b=this.screen;
    if(b.wrap){b.x=0;this.linefeed(true);}
    if(this.insertMode)this.editCharacters("@",1);
    else if(b.images.length)this.eraseImages(b.x,b.x+1,b.y,b.y+1);
    const cell=this.printCell(ch);
    b.grid[b.y][b.x]=cell;
    this.lastCell={screen:b,x:b.x,y:b.y,cell,marks:0};
    if(b.x<this.cols-1)b.x++;
    else b.wrap=this.autoWrap;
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
    if(last.marks===MAX_COMBINING_MARKS)return;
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
  linefeed(natural=false){
    const b=this.screen;
    b.wrap=false;
    if(b.y===b.bottom){
      if(natural&&b===this.main&&b.top===0&&b.bottom===this.rows-1)this.archiveLine(b.grid[0]);
      this.shiftLines(b.top,b.bottom,1,false);
    }
    else if(b.y<this.rows-1)b.y++;
  }
  reverseIndex(){
    const b=this.screen;
    b.wrap=false;
    if(b.y===b.top)this.shiftLines(b.top,b.bottom,1,true);
    else if(b.y>0)b.y--;
  }
  shiftLines(top,bottom,count,down){
    const b=this.screen, grid=b.grid, n=Math.min(count,bottom-top+1);
    if(b.images.some(i=>i.y<=bottom&&i.y+this.imageRows(i)>top)){
      const moved=[];
      for(const i of b.images){
        if(i.y>bottom||i.y+this.imageRows(i)<=top)moved.push(i);
        else if(i.y>=top&&i.y+this.imageRows(i)-1<=bottom){
          const y=i.y+(down?n:-n);
          if(y>=top&&y+this.imageRows(i)-1<=bottom)moved.push({...i,y});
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
  }
  shiftColumns(count,right){
    const b=this.screen, cost=(b.bottom-b.top+1)*this.cols;
    if(cost>this.explicitScrollWork)return;
    this.explicitScrollWork-=cost;
    const n=Math.min(count,this.cols), shift=right?n:-n;
    const erased=Array(n).fill(this.eraseCell());
    for(let y=b.top;y<=b.bottom;y++){
      const row=b.grid[y];
      b.grid[y]=right?erased.concat(row.slice(0,this.cols-n)):row.slice(n).concat(erased);
    }
    // Keep whole images inside the shifted region only when they remain
    // whole. Drop partial overlaps, as for vertical scrolling.
    const moved=[];
    for(const i of b.images){
      const rows=this.imageRows(i);
      if(i.y>b.bottom||i.y+rows<=b.top)moved.push(i);
      else if(i.y>=b.top&&i.y+rows-1<=b.bottom){
        const x=i.x+shift;
        if(x>=0&&x+this.imageCols(i)<=this.cols)moved.push({...i,x});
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
    this.cursor(x,y+(b.origin?b.top:0));
  }
  cursor(x,y){
    const b=this.screen;
    b.x=clamp(x,0,this.cols-1);b.y=clamp(y,b.origin?b.top:0,b.origin?b.bottom:this.rows-1);b.wrap=false;
  }
  save(dec=false){
    const b=this.screen;
    b.saved={x:b.x,y:b.y,attr:this.attr,g0:b.g0,g1:b.g1,g2:b.g2,g3:b.g3,gl:b.gl,origin:dec?b.origin:null,protectedText:dec?b.protectedText:null};
  }
  restore(dec=false){
    const b=this.screen,v=b.saved;
    if(v){
      if(dec&&v.origin!==null){b.origin=v.origin;b.protectedText=v.protectedText;}
      this.cursor(v.x,v.y);this.attr=v.attr;b.g0=v.g0;b.g1=v.g1;b.g2=v.g2;b.g3=v.g3;b.gl=v.gl;
    }
  }
  editCharacters(command,count){
    const b=this.screen, row=b.grid[b.y], remaining=this.cols-b.x;
    const n=Math.min(count,remaining), cell=this.eraseCell();
    if(b.images.length)this.eraseImages(b.x,command==="X"?b.x+n:this.cols,b.y,b.y+1);
    if(command==="@"){
      row.copyWithin(b.x+n,b.x,this.cols-n);
      row.fill(cell,b.x,b.x+n);
    }else if(command==="P"){
      row.copyWithin(b.x,b.x+n);
      row.fill(cell,this.cols-n);
    }else row.fill(cell,b.x,b.x+n);
    b.wrap=false;
  }
  erase(mode,screen){
    const b=this.screen;
    const cell=this.eraseCell();
    if(!screen){
      const range=mode===0?[b.x,this.cols]:mode===1?[0,b.x+1]:mode===2?[0,this.cols]:null;
      if(range){
        b.grid[b.y].fill(cell,...range);
        if(b.images.length)this.eraseImages(range[0],range[1],b.y,b.y+1);
      }
    }else if(mode===0||mode===1||mode===2){
      if(mode===2)this.resetGraphicTransfers();
      if(b.images.length){
        if(mode===2)this.eraseImages(0,this.cols,0,this.rows,true);
        else if(mode===0){
          this.eraseImages(b.x,this.cols,b.y,b.y+1);
          this.eraseImages(0,this.cols,b.y+1,this.rows);
        }else{
          this.eraseImages(0,b.x+1,b.y,b.y+1);
          this.eraseImages(0,this.cols,0,b.y);
        }
      }
      for(let y=0;y<this.rows;y++){
        if(mode===2||(mode===0&&y>b.y)||(mode===1&&y<b.y))b.grid[y].fill(cell);
        else if(y===b.y)b.grid[y].fill(cell,mode===0?b.x:0,mode===1?b.x+1:this.cols);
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
      this.eraseUnprotected(b.grid[y],x0,x1);
    }
    // Selective erase is a text operation. Graphics protocols keep their own lifecycle.
    b.wrap=false;
  }
  eraseUnprotected(row,x0,x1){
    for(let x=x0;x<x1;x++){
      const cell=row[x];
      // DEC's selective erase preserves the old attributes, not the current SGR.
      if(!cell.protectedText&&cell.ch!==" ")row[x]={...cell,ch:" "};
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
    const [pt,pl,pb,pr]=params, origin=screen.origin?screen.top:0;
    const top=(pt||1)-1,left=(pl||1)-1,bottom=(pb||this.rows-origin)-1,right=(pr||this.cols)-1;
    if(top>bottom||left>right)return;
    const y1=Math.min(top+origin,this.rows-1),y2=Math.min(bottom+origin,this.rows-1)+1;
    const x1=Math.min(left,this.cols-1),x2=Math.min(right,this.cols-1)+1;
    const cost=(x2-x1)*(y2-y1);
    if(cost>this.rectangleWork)return;
    this.rectangleWork-=cost;
    if(!selective&&screen.images.length)this.eraseImages(x1,x2,y1,y2);
    for(let y=y1;y<y2;y++){
      if(selective)this.eraseUnprotected(screen.grid[y],x1,x2);
      else screen.grid[y].fill(cell,x1,x2);
    }
    // DECERA/DECFRA leave cursor, margins and wrap-pending untouched.
  }
  copyRectText(seq){
    if(!/^[0-9]{0,4}(?:;[0-9]{0,4}){0,7}\$$/.test(seq))return;
    const [pt,pl,pb,pr,source,dt,dl,target]=seq.slice(0,-1).split(";").map(Number);
    // Only the current screen is exposed. Do not interpret page parameters
    // as another terminal buffer or as a browser surface/resource.
    if((source||1)!==1||(target||1)!==1)return;
    const b=this.screen,origin=b.origin?b.top:0;
    const top=(pt||1)-1,left=(pl||1)-1,bottom=(pb||this.rows-origin)-1,right=(pr||this.cols)-1;
    if(top>bottom||left>right)return;
    const sy=Math.min(top+origin,this.rows-1),sx=Math.min(left,this.cols-1);
    const ty=(dt||1)-1+origin,tx=(dl||1)-1;
    if(ty>=this.rows||tx>=this.cols)return;
    const h=Math.min(Math.min(bottom+origin+1,this.rows)-sy,this.rows-ty);
    const w=Math.min(Math.min(right+1,this.cols)-sx,this.cols-tx);
    const cost=2*w*h;
    if(cost>this.rectangleWork)return;
    this.rectangleWork-=cost;
    const rows=[];
    for(let y=0;y<h;y++)rows.push(b.grid[sy+y].slice(sx,sx+w));
    if(b.images.length)this.eraseImages(tx,tx+w,ty,ty+h);
    for(let y=0;y<h;y++)for(let x=0;x<w;x++)b.grid[ty+y][tx+x]=rows[y][x];
    // Read all source cells before writing any target cell to support overlap.
  }
  softReset(){
    // Reset the supported VT controls to this terminal's defaults without
    // replacing the active page, its text/images, custom tabs or live cursor.
    const b=this.screen;
    this.attr=normal;this.cursorVisible=true;this.cursorStyle=2;
    this.applicationCursor=false;this.applicationKeypad=false;
    this.insertMode=false;this.autoWrap=true;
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
  reportDeviceAttributes(replies){
    if(replies&&replies.length<MAX_TERMINAL_REPLY_BURST)replies.push(BASIC_DEVICE_ATTRIBUTES);
  }
  csi(final,replies){
    const seq=this.sequence;
    // ECMA-48 SL/SR have a single space intermediate, unlike ICH/CUU.
    if((final==="@"||final==="A")&&/^[0-9]{0,4} $/.test(seq)){
      this.shiftColumns(Number(seq.trim())||1,final==="A");
      return;
    }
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
    if(final==="v"&&seq.endsWith("$")){
      this.copyRectText(seq);
      return;
    }
    if((final==="x"||final==="z"||final==="{")&&seq.endsWith("$")){
      this.rectText(seq,final==="x",final==="{");
      return;
    }
    // XTerm/VT520 DECSCUSR has exactly one SP intermediate before q.
    if(final==="q"&&/^[0-6]? $/.test(seq)){
      this.cursorStyle=Number(seq.trim())||1;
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
      }
      if(dec)switch(code){
        case 1:mode=this.applicationCursor;break;
        case 5:mode=this.reverseScreen;break;
        case 6:mode=this.screen.origin;break;
        case 7:mode=this.autoWrap;break;
        case 12:mode=(this.cursorStyle%2)===1;break;
        case 25:mode=this.cursorVisible;break;
        case 66:mode=this.applicationKeypad;break;
        case 67:mode=this.backarrowSendsBs;break;
        case 47:case 1047:case 1049:mode=this.alternateMode===code;break;
        case 1000:case 1002:mode=this.mouseTracking===code;break;
        case 1004:mode=this.focusReporting;break;
        case 1006:mode=this.mouseSgr;break;
        case 1007:mode=this.alternateScroll;break;
        case 2004:mode=this.bracketedPaste;break;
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
      if(final==="W"&&seq==="?5"){this.resetTabs();return;} // DECST8C
      if(final==="n"&&seq==="?6"){
        if(replies&&replies.length<MAX_TERMINAL_REPLY_BURST){
          const b=this.screen;
          replies.push(`\x1b[?${b.y-(b.origin?b.top:0)+1};${b.x+1}R`);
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
      if(!"hl".includes(final))return;
      const enabled=final==="h";
      for(const code of p){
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
        else if(code===66)this.applicationKeypad=enabled;
        else if(code===67)this.backarrowSendsBs=enabled;
        else if(code===1000||code===1002){
          const tracking=enabled?code:this.mouseTracking===code?0:this.mouseTracking;
          if(this.mouseTracking!==tracking){this.mouseTracking=tracking;this.mouseModeVersion++;}
        }else if(code===1006){
          if(this.mouseSgr!==enabled){this.mouseSgr=enabled;this.mouseModeVersion++;}
        }else if(enabled&&[9,1001,1003].includes(code)&&this.mouseTracking){
          this.mouseTracking=0;this.mouseModeVersion++;
        }else if(enabled&&[1005,1015,1016].includes(code)&&this.mouseSgr){
          this.mouseSgr=false;this.mouseModeVersion++;
        }else if(code===1004)this.focusReporting=enabled;
        else if(code===1007)this.alternateScroll=enabled;
        else if(code===2004)this.bracketedPaste=enabled;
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
          if(p[0]===6)replies.push(`\x1b[${y-(b.origin?b.top:0)+1};${x+1}R`);
        }
        break;
      case "b":
        // REP expands at most one maximum-width row per command. Keep the
        // terminal's current attributes, wrapping and scroll; the saved glyph
        // is already mapped, even if it arrived under a one-character shift.
        if(p.length===1&&this.lastGraphic!==null)
          for(let i=0;i<Math.min(n,MAX_COLUMNS);i++)this.put(this.lastGraphic);
        break;
      case "A":this.cursor(x,y-n);break;
      case "e":if(p.length!==1)break; // VPR
      case "B":this.cursor(x,y+n);break;
      case "a":if(p.length!==1)break; // HPR
      case "C":this.cursor(x+n,y);break;
      case "D":this.cursor(x-n,y);break;
      case "j":if(p.length===1)this.cursor(x-n,y);break; // ECMA-48 HPB
      case "k":if(p.length===1)this.cursor(x,y-n);break; // ECMA-48 VPB
      case "E":this.cursor(0,y+n);break;
      case "F":this.cursor(0,y-n);break;
      case "I":case "Z":if(p.length===1)this.tab(n,final==="I");break;
      case "g":
        if(p.length===1&&p[0]===0)this.tabs[x]=0;
        if(p.length===1&&p[0]===3)this.tabs.fill(0);
        break;
      case "`":if(p.length!==1)break; // HPA
      case "G":this.cursor(n-1,y);break;
      case "d":this.addressCursor(x,n-1);break;
      case "H":case "f":this.addressCursor((p[1]||1)-1,n-1);break;
      case "r":this.setMargins(p);break;
      case "S":case "T":case "^":{
        // SU/SD operate on the active scrolling region, not at the cursor.
        // In particular, xterm's five-parameter CSI T is not a scroll.
        if(p.length!==1)break;
        const cost=(b.bottom-b.top+1)*this.cols;
        if(cost>this.explicitScrollWork)break;
        this.explicitScrollWork-=cost;
        this.shiftLines(b.top,b.bottom,n,final!=="S");
        break;
      }
      case "L":case "M":
        if(y>=b.top&&y<=b.bottom){this.shiftLines(y,b.bottom,n,final==="L");b.wrap=false;}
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
      case "s":this.save();break;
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
    else if(code===0x85){this.cursor(0,this.screen.y);this.linefeed();}
    else if(code===0x88)this.tabs[this.screen.x]=1;   // HTS
    else if(code===0x8d)this.reverseIndex();
    else return false;
    return true;
  }
  c0(n){
    if(n===14||n===15)this.screen.gl=n===14?1:0;
    else if(n===13)this.cursor(0,this.screen.y);
    else if(n===10||n===11||n===12){
      if(this.newLineMode)this.cursor(0,this.screen.y);
      this.linefeed(n===10);
    }
    else if(n===8)this.cursor(this.screen.x-1,this.screen.y);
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
    if(this.state==="string"||this.state==="stringEsc"){
      if(n===0x9c||(this.osc&&n===7)||(this.state==="stringEsc"&&ch==="\\")){
        if(this.state!=="stringEsc"||ch==="\\")this.finishGraphic(replies);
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
    if(this.state==="esc"||this.state==="escIntermediate"){
      if(n>=32&&n<=47){
        this.designation=this.state==="esc"&&"()*+".includes(ch)?ch:null;
        this.state="escIntermediate";return;
      }
      const direct=this.state==="esc", designation=this.designation, graphic=this.lastGraphic;
      this.resetParser();
      if(designation&&(ch==="0"||ch==="B"))this.screen["g"+"()*+".indexOf(designation)]=ch==="0";
      if(!direct)return;
      if(ch==="["){this.state="csi";this.lastGraphic=graphic;return;}
      if("]P_^X".includes(ch)){this.startString({"]":"osc",P:"dcs",_:"apc"}[ch]??null);return;}
      if(ch==="Z")this.reportDeviceAttributes(replies); // legacy DECID (vt100 u9)
      else if(ch==="7")this.save(true);
      else if(ch==="8")this.restore(true);
      else if(ch==="="||ch===">")this.applicationKeypad=ch==="=";
      else if(ch==="n"||ch==="o")this.screen.gl=ch==="n"?2:3;
      else if(this.singleShiftControl(n+64)||this.indexControl(n+64))return;
      else if(ch==="c"){this.clearScrollback();this.resetGraphicTransfers();this.resetTabs();this.main=this.newScreen();this.clearAlternate();this.attr=normal;this.styleStack=[];this.styleOverflow=0;this.cursorVisible=true;this.cursorStyle=2;this.applicationCursor=false;this.applicationKeypad=false;this.bracketedPaste=false;this.focusReporting=false;this.resetMouseModes();this.alternateScroll=false;this.autoWrap=true;this.insertMode=false;this.newLineMode=false;this.backarrowSendsBs=false;this.reverseScreen=false;}
      return;
    }
    if(this.state==="csi"||this.state==="csiDiscard"){
      if(n>=64&&n<=126){
        if(this.state==="csi")this.csi(ch,replies);
        this.resetParser();
      }else if(this.state==="csi"){
        if(n<32||n>63||this.sequence.length>=MAX_CSI_CHARS)this.state="csiDiscard";
        else this.sequence+=ch;
      }
      return;
    }
    if(n===0x9b){this.lastCell=null;this.state="csi";return;}
    if(n>=32&&(n<127||n>=160)){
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
