import {execFileSync} from "node:child_process";
import assert from "node:assert/strict";
import {TerminalModel,MAX_TERMINAL_CHUNK,DIRECT_COLOR,MAX_DSR_BURST} from "./model.mjs";
import {encodeKey,encodeTerminalText,encodeTerminalPaste,terminalReplyBudget,encodeMouseReport} from "./view.mjs";
const e=new TextEncoder(), m=new TerminalModel(8,4);
const send=(value,terminal=m)=>terminal.write(e.encode(value));
const row=(y=0,terminal=m)=>terminal.screen.grid[y].map(c=>c.ch).join("");

const screenCursor=new TerminalModel(10,4);
const screenCap=cap=>execFileSync("tput",["-T","screen-256color",cap]).toString();
const [screenNormal,screenHidden,screenVery]=["cnorm","civis","cvvis"].map(screenCap);
assert.deepEqual([screenNormal,screenHidden,screenVery],["\x1b[34h\x1b[?25h","\x1b[?25l","\x1b[34l"]);
send("KEEP\x1b[6 q"+screenHidden,screenCursor);
for(const byte of screenVery)send(byte,screenCursor);
assert.equal(screenCursor.cursorVeryVisible,true,"ncurses cvvis selects emphasis");
assert.equal(screenCursor.cursorVisible,false,"cvvis cannot unhide the cursor");
assert.equal(screenCursor.cursorStyle,6,"cvvis cannot replace DECSCUSR shape or blink");
send("\x1b[?34h",screenCursor);
assert.equal(screenCursor.cursorVeryVisible,true,"DEC-private 34 is not Screen cursor emphasis");
assert.deepEqual(send("\x1b[34$p\x1b[?34$p",screenCursor),["\x1b[34;2$y","\x1b[?34;0$y"]);
send("\x1b[?25h",screenCursor);
assert.equal(screenCursor.cursorVisible,true);
assert.equal(screenCursor.cursorVeryVisible,true);
send(screenNormal,screenCursor);
assert.equal(screenCursor.cursorVeryVisible,false);
assert.equal(screenCursor.cursorStyle,6);
send(screenVery+"\x1b[!p",screenCursor);
assert.equal(screenCursor.cursorVeryVisible,false);
send(screenVery+"\x1bc",screenCursor);
assert.equal(screenCursor.cursorVeryVisible,false);
console.log("APKC_TERMINAL_SCREEN_NCURSES_VERY_VISIBLE_CURSOR_MODE_OK");

const bellModel=new TerminalModel(8,4);
const bell=execFileSync("tput",["-T","xterm-256color","bel"]).toString();
assert.equal(bell,"\x07");
assert.deepEqual(send("A"+bell.repeat(100)+"B",bellModel),[]);
assert.equal(bellModel.bell,true);
assert.equal(row(0,bellModel),"AB      ");
assert.deepEqual(send("\x1b]0;no aviso"+bell+"C\x1bP"+bell+"\x1b\\D",bellModel),[]);
assert.equal(bellModel.bell,false);
assert.equal(row(0,bellModel),"ABCD    ");
send("\x1b[2;"+bell+"3H!",bellModel);
assert.equal(bellModel.bell,true);
assert.equal(row(1,bellModel),"  !     ");
send("",bellModel);
assert.equal(bellModel.bell,false);
console.log("APKC_TERMINAL_NCURSES_BEL_IS_CHUNK_LOCAL_AND_NOT_OSC_TERMINATOR_OK");

const flashModel=new TerminalModel(12,4);
const flash=execFileSync("tput",["-T","xterm-256color","flash"]).toString();
assert.equal(flash,"\x1b[?5h\x1b[?5l");
assert.deepEqual(send("KEEP"+flash+"\x1b[?5$p",flashModel),["\x1b[?5;2$y"]);
assert.equal(flashModel.bell,true,"coalesced ncurses flash should still be noticed");
assert.equal(flashModel.reverseScreen,false);
assert.equal(row(0,flashModel),"KEEP        ");
for(const seq of ["\x1b[?5h","\x1b[?5l","\x1b[?5hX\x1b[?5l","\x1b]0;"+flash+"\x07"]){
  send(seq,flashModel);
  assert.equal(flashModel.bell,false,"no alert for a display mode, unrelated output or terminal strings");
}
send("\x1b[?5h",flashModel);
send(flash,flashModel);
assert.equal(flashModel.bell,false,"persistent reverse only returning to normal is not a pulse");
console.log("APKC_TERMINAL_COALESCED_NCURSES_FLASH_NOTICE_OK");
const screenFlash=execFileSync("tput",["-T","screen","flash"]);
assert.deepEqual(screenFlash,Buffer.from("\x1bg"));
const nativeScreenFlash=execFileSync("python3",["-c",`
import curses, sys, os
w=curses.initscr()
w.refresh()
curses.flash()
sys.stdout.flush()
os._exit(0)
`],{env:{...process.env,TERM:"screen",LC_ALL:"C",LINES:"24",COLUMNS:"80"}});
assert.deepEqual(nativeScreenFlash.subarray(-2),screenFlash);
const screenFlashModel=new TerminalModel(12,4);
screenFlashModel.write(nativeScreenFlash.subarray(0,-2));
send("\x1b[1;1H\x1b[31;44mKEEP\x1b[?5h",screenFlashModel);
const flashScreenBefore=JSON.stringify(screenFlashModel.screen);
const flashAttrBefore=screenFlashModel.attr;
assert.deepEqual(screenFlashModel.write(screenFlash.subarray(0,1)),[]);
assert.equal(screenFlashModel.bell,false);
assert.deepEqual(screenFlashModel.write(screenFlash.subarray(1)),[]);
assert.equal(screenFlashModel.bell,true,"screen visual bell activates the existing bounded bell");
assert.equal(JSON.stringify(screenFlashModel.screen),flashScreenBefore,"screen flash leaves page/cursor/margins untouched");
assert.equal(screenFlashModel.attr,flashAttrBefore);
assert.equal(screenFlashModel.reverseScreen,true);
assert.deepEqual(send("\x1b[6n\x1b[?5$p",screenFlashModel),["\x1b[1;5R","\x1b[?5;1$y"]);
for(const seq of ["\x1b]0;\x1bg\x07","\x1bP\x1bg\x1b\\","\x1b_\x1bg\x1b\\","\x1b g","\x1b[1g","\x1b\x18g","\x1b[?2l\x1bg\x1b<"]){
  const inert=new TerminalModel(12,4);
  send(seq,inert);assert.equal(inert.bell,false,"Screen bell only applies to a direct ANSI ESC g");
}
const repeatFlash=new TerminalModel(12,4);
send("A\x1bg\x1b[2b",repeatFlash);
assert.equal(row(0,repeatFlash),"AAA         ","visual bell does not consume REP's graphic");
console.log("APKC_TERMINAL_REAL_NCURSES_SCREEN_FLASH_BOUNDED_NOTICE_OK");


// Linux-console terminfo uses fixed-length OSC palette commands with no ST/BEL.
const linuxPalette=new TerminalModel(12,4);
const linuxCap=(...args)=>execFileSync("tput",["-T","linux",...args]).toString();
const initColor=linuxCap("initc","2","1000","0","500"), resetColor=linuxCap("oc");
assert.match(initColor,/^\x1b\]P2[fF][fF]007[fF]$/);assert.equal(resetColor,"\x1b]R");
const oldColor=send("\x1b]4;2;?\x07",linuxPalette);
send(initColor.slice(0,-2),linuxPalette);
assert.equal(row(0,linuxPalette),"            ");
send(initColor.slice(-2)+"READY"+resetColor+"NEXT",linuxPalette);
assert.equal(row(0,linuxPalette),"READYNEXT   ","fixed Linux controls must not eat later text");
assert.deepEqual(send("\x1b]4;2;?\x07",linuxPalette),oldColor,"Linux-specific palette writes stay inert");
send("\r\n\x1b]P23?OK\x1b]P123\x18Y\x1b]P12\x1b[31mZ",linuxPalette);
assert.equal(row(1,linuxPalette),"OKYZ        ","bad digits, CAN and ESC resume normal parsing");
assert.equal(linuxPalette.screen.grid[1][3].fg,1);
send("\r\n\x1b]1337;R ignored\x07DONE",linuxPalette);
assert.equal(row(2,linuxPalette),"DONE        ","ordinary numeric OSC still waits for its terminator");
console.log("APKC_TERMINAL_NCURSES_LINUX_PALETTE_DRAIN_PRESERVES_TEXT_OK");

const aligned=new TerminalModel(8,4);
const alignOut=value=>send(value,aligned);
alignOut("BASE\x1b[?1049h\x1b[2;3r\x1b[?6h\x1b[31;44;1m\x1b[1\"q\x1b(0q");
alignOut("\x1b#");
assert.notEqual(row(0,aligned),"EEEEEEEE","partial DECALN is inert");
assert.deepEqual(alignOut("8\x1b[6n"),["\x1b[1;1R"]);
for(const cells of aligned.screen.grid)
  assert(cells.every(cell=>cell.ch==="E"&&cell.fg===-1&&cell.bg===-1&&!cell.bold&&!cell.protectedText));
assert.deepEqual([aligned.screen.top,aligned.screen.bottom,aligned.screen.origin,aligned.screen.wrap],[0,3,false,false]);
alignOut("\x1b##8\x1b#\x188");
assert.equal(row(0,aligned),"8EEEEEEE","malformed/cancelled DECALN is inert");
alignOut("\x1b[?1049l");
assert.equal(row(0,aligned),"BASE    ","alignment only affects the current page");
assert.deepEqual(aligned.previousOutput(),[]);
const alignFlood=new TerminalModel(240,80);
send("\x1b#8".repeat(4)+"X\x1b#8",alignFlood);
assert.equal(alignFlood.screen.grid[0][0].ch,"X","DECALN uses the existing per-chunk rectangle work budget");
console.log("APKC_TERMINAL_DECALN_ALIGNMENT_PATTERN_HOME_AND_WORK_BOUND_OK");

const c=new TerminalModel(8,4);
assert.equal(c.cursorStyle,2);
for(const i of [1,2,3,4,5,6,0]){
  send(`\x1b[${i} `,c);send("q",c);
  assert.equal(c.cursorStyle,i||1);
}
send("\x1b[6 q\x1b[2q\x1b[7 q\x1b[2;1 q\x1b[?2 q\x1b[2  q",c);
assert.equal(c.cursorStyle,6);
send("\x1b[ q",c);assert.equal(c.cursorStyle,1);
send("\x1b[4 q\x1b[?25l",c);assert.equal(c.cursorStyle,4);assert.equal(c.cursorVisible,false);
send("\x1bc",c);assert.equal(c.cursorStyle,2);assert.equal(c.cursorVisible,true);
send("\x1b[6 q",c);c.reset();assert.equal(c.cursorStyle,2);
console.log("APKC_TERMINAL_DECSCUSR_BOUNDED_SPLIT_MODES_AND_RESET_OK");

for(const [steady,blinking] of [[2,1],[4,3],[6,5]]){
  send(`\x1b[${steady} q\x1b[?25l\x1b[?12;2`,c);send("5h",c);
  assert.equal(c.cursorStyle,blinking);assert.equal(c.cursorVisible,true);
  assert.deepEqual(send("\x1b[?12$p",c),["\x1b[?12;1$y"]);
  send("\x1b[?25l\x1b[?12l",c);
  assert.equal(c.cursorStyle,steady);assert.equal(c.cursorVisible,false);
  assert.deepEqual(send("\x1b[?12$p",c),["\x1b[?12;2$y"]);
}
send("\x1b[?12h\x1b[!p",c);
assert.equal(c.cursorStyle,2);assert.equal(c.cursorVisible,true);
console.log("APKC_TERMINAL_ATT610_CURSOR_BLINK_PRESERVES_SHAPE_AND_VISIBILITY_OK");

send("red\x1b[31");
send(";44;1m!\x1b[0m\r\nsecond");
assert.deepEqual(m.screen.grid[0][3],{ch:"!",fg:1,bg:4,ul:-1,bold:true,faint:false,inverse:false,italic:false,underline:false,strike:false,overline:false,blink:false,conceal:false});
assert.equal(row(1),"second  ");
send("\x1b[2D?\x1b[K");
assert.equal(row(1),"seco?   ");
send("\x1b[1;2H\x1b[J");
assert.equal(row(),"r       ");
assert.equal(row(1),"        ");

send("\x1b[2;3H\x1b[s\x1b[?1049h\x1b[?25lOTHER");
assert.equal(row(),"OTHER   ");
assert.equal(m.cursorVisible,false);
send("\x1b[?1049l\x1b[?25h\x1b[uZ");
assert.equal(row(),"r       ");
assert.equal(row(1),"  Z     ");
assert.equal(m.cursorVisible,true);

m.reset();
const token=e.encode("á🙂");
for(const byte of token)m.write(Uint8Array.of(byte));
assert.equal(row(),"á🙂     ");
send("\x1b]8;;https://evil.invalid/a");
send("\x1b\\L\x1bP\x1b[2J");
send("do_not_render\x1b\\!");
send("\x1b]52;c;secret\x07K");
assert.equal(row(),"á🙂L!K  ");
send("\x1b["+"9".repeat(180)+"J?");
assert.equal(row(),"á🙂L!K? ");
m.write(Uint8Array.of(0xff));
assert.equal(row(),"á🙂L!K?\ufffd");
m.resize(1000,1000);
assert.equal(m.cols,240);
assert.equal(m.rows,80);
assert.equal(m.screen.grid.length,80);
assert.equal(m.screen.grid[0].length,240);
assert.throws(()=>m.write(new Uint8Array(MAX_TERMINAL_CHUNK+1)),TypeError);
assert.throws(()=>m.write("string"),TypeError);

const scroll=new TerminalModel(3,2);
send("abcdefg",scroll);
assert.equal(row(0,scroll),"def");
assert.equal(row(1,scroll),"g  ");
scroll.resize(1,1);
assert.equal(row(0,scroll),"d");

const keys=[
  [{key:"ArrowLeft"},[27,91,68]],[{key:"a",ctrlKey:true},[1]],[{key:"c",ctrlKey:true},[3]],
  [{key:"[",ctrlKey:true},[27]],[{key:"Tab",shiftKey:true},[27,91,90]],
  [{key:"Escape"},[27]],[{key:"Backspace"},[127]],[{key:"é"},[195,169]],
];

const keypad=new TerminalModel(10,4), num=(key,code,extra={})=>
  new TextDecoder().decode(encodeKey({key,code,...extra},keypad.applicationCursor,keypad.applicationKeypad));
assert.equal(num("1","Numpad1"),"1");
send("\x1b[?1h\x1b",keypad);send("=",keypad);
assert.equal(num("End","Numpad1"),"\x1bOq");
assert.equal(num("Enter","NumpadEnter"),"\x1bOM");
assert.equal(num("Enter","Enter"),"\r");
assert.equal(num("ArrowRight","ArrowRight"),"\x1bOC");
assert.equal(num("1","Numpad1",{getModifierState:k=>k==="NumLock"}),"1");
send("\x1b>",keypad);
assert.equal(num("End","Numpad1"),"\x1bOF","keypad reset does not disable cursor mode");
send("\x1b=\x1bc",keypad);
assert.equal(num("End","Numpad1"),"\x1b[F");
send("\x1b=",keypad);keypad.reset();assert.equal(keypad.applicationKeypad,false);
console.log("APKC_TERMINAL_DECKPAM_AND_DECKPNM_INDEPENDENT_MODES_OK");
for(const [input,want] of keys)assert.deepEqual([...encodeKey(input)],want);
assert.equal(encodeKey({key:"c",metaKey:true}),null);
assert.equal(encodeKey({key:"x",isComposing:true}),null);
assert.equal(encodeKey({key:"a",keyCode:229}),null);
assert.equal(encodeKey({key:"ß",ctrlKey:true}),null);
assert.deepEqual(encodeTerminalText("Cafe\u0301 日本🙂"), e.encode("Cafe\u0301 日本🙂"));
assert.equal(encodeTerminalText("🙂".repeat(48)).length,192);
for(const text of ["","🙂".repeat(49),"á".repeat(97),"a".repeat(193),"texto\u001b","a\t","a\u0085","\ud800"])
  assert.equal(encodeTerminalText(text),null,JSON.stringify(text));
console.log("APKC_TERMINAL_BOUNDED_MODEL_KEYS_AND_UTF8_TEXT_OK");

const {createTerminalWire}=await import("./wire.mjs");
const wireEvents=[];
const connect=()=>createTerminalWire({
  sendLine:s=>wireEvents.push(["send",s]),
  onReady:size=>wireEvents.push(["ready",size]),
  onData:bytes=>wireEvents.push(["data",Array.from(bytes)]),
  onExit:code=>wireEvents.push(["exit",code]),
  onError:reason=>wireEvents.push(["error",reason]),
});
const serial=(wire,text)=>{for(const b of e.encode(text))wire.byte(b);};
let wire=connect();
assert.equal(wire.input(Uint8Array.of(1)),false);
serial(wire,"boot "+"x".repeat(1000)+"\nAPKC_TTY_READY 24");
serial(wire," 80\r\nAPKC_TTY_DATA w6k=\n");
assert.deepEqual(wireEvents,[["ready",{rows:24,cols:80}],["data",[195,169]]]);
assert.equal(wire.input(Uint8Array.of(3)),true);
assert.equal(wire.input(new Uint8Array(193)),false);
assert.equal(wire.resize({cols:240,rows:80}),true);
assert.equal(wire.resize({cols:241,rows:80}),false);
assert.equal(wire.close(),true);
assert.equal(wire.close(),false);
assert.equal(wire.input(Uint8Array.of(3)),false);
serial(wire,"APKC_TTY_EXIT 130\nAPKC_TTY_DATA AQ==\n");
assert.deepEqual(wireEvents.slice(2),[["send","I Aw==\n"],["send","R 80 240\n"],["send","C\n"],["exit",130]]);
for(const [input,want] of [
  ["APKC_TTY_DATA AQ==\n","PROTOCOL_ORDER"],
  ["APKC_TTY_READY 7 80\n","PROTOCOL_ORDER"],
  ["APKC_TTY_READY 24 80\nAPKC_TTY_READY 24 80\n","PROTOCOL_ORDER"],
  ["APKC_TTY_READY 24 80\nAPKC_TTY_DATA AR==\n","PROTOCOL_DATA"],
  ["APKC_TTY_READY 24 80\nAPKC_TTY_DATA "+btoa("a".repeat(257))+"\n","PROTOCOL_DATA"],
  ["APKC_TTY_READY 24 80\nAPKC_TTY_DATA "+"A".repeat(401)+"\n","PROTOCOL_LIMIT"],
  ["APKC_TTY_READY 24 80\nAPKC_TTY_EXIT 256\n","PROTOCOL_ORDER"],
  ["APKC_TTY_ERROR PTY_UNAVAILABLE\n","PTY_UNAVAILABLE"],
]){
  wire=connect();serial(wire,input);
  assert.deepEqual(wireEvents.at(-1),["error",want]);
  serial(wire,"APKC_TTY_READY 24 80\n");
  assert.deepEqual(wireEvents.at(-1),["error",want]);
}
console.log("APKC_TERMINAL_UART_BOUNDED_ORDER_AND_CLOSE_OK");

const bands = new TerminalModel(5, 5);
const B = str => send(str,bands);
const lines = () => bands.screen.grid.map(rows => rows.map(c => c.ch).join("").trimEnd());
const parts = () => lines().join("/");
B("HEAD\r\n11\r\n22\r\n33\r\nFOOT");
B("\x1b[2;4r\x1b[4;1H\n");
assert.equal(parts(),"HEAD/22/33//FOOT");
B("\x1b[2;1H\x1bM");
assert.equal(parts(),"HEAD//22/33/FOOT");
B("\x1b[3;1H\x1b[L");
assert.equal(parts(),"HEAD///22/FOOT");
B("\x1b[3;1H\x1b[M");
assert.equal(parts(),"HEAD//22//FOOT");
B("\x1b[5;1H\x1b[4L\n");
assert.equal(parts(),"HEAD//22//FOOT");
B("\x1b[4;2r\x1b[1;9000r\x1b[2;4;1r");
assert.deepEqual([bands.screen.top,bands.screen.bottom,bands.screen.y],[1,3,4]);
B("\x1b[?1049h");
assert.deepEqual([bands.screen.top,bands.screen.bottom],[0,4]);
B("\x1b[3;5r\x1b[?1049l");
assert.deepEqual([bands.screen.top,bands.screen.bottom],[1,3]);
bands.resize(6,5);
assert.deepEqual([bands.screen.top,bands.screen.bottom],[1,3]);
bands.resize(6,4);
assert.deepEqual([bands.screen.top,bands.screen.bottom],[0,3]);
B("\x1b[2;3r\x1b[r");
assert.deepEqual([bands.screen.top,bands.screen.bottom,bands.screen.x,bands.screen.y],[0,3,0,0]);

const bounded = new TerminalModel(1,4);
send("ABCD",bounded);
send("\x1b[2;3r\x1b[2;1H\x1b[9999L",bounded);
assert.equal(linesFor(bounded),"A  D");
send("\x1b[3;1Hxy",bounded);
assert.equal(linesFor(bounded),"AxyD");
function linesFor(term){return term.screen.grid.map(r=>r[0].ch).join("");}
console.log("APKC_TERMINAL_BOUNDED_SCROLL_MARGINS_AND_LINE_EDIT_OK");

const edit=new TerminalModel(8,2);
send("abcdefgh\r\nkeep",edit);
send("\x1b[1;3H\x1b[2@",edit);
assert.equal(row(0,edit),"ab  cdef");
assert.equal(edit.screen.x,2);
send("\x1b[44m\x1b[3P",edit);
assert.equal(row(0,edit),"abdef   ");
assert.equal(edit.screen.grid[0][7].bg,4);
send("\x1b[1;4H\x1b[2X",edit);
assert.equal(row(0,edit),"abd     ");
assert.equal(edit.screen.grid[0][3].bg,4);
assert.equal(edit.screen.x,3);
assert.equal(row(1,edit),"keep    ");
send("\x1b[1;8H!\x1b[9999@Z",edit);
assert.equal(row(0,edit),"abd    Z");
assert.equal(row(1,edit),"keep    ");
send("\x1b[1;2H\x1b[1;2P",edit);
assert.equal(row(0,edit),"abd    Z");
send("\x1b[0P",edit);
assert.equal(row(0,edit),"ad    Z ");
send("\x1b[9999X",edit);
assert.equal(row(0,edit),"a       ");
console.log("APKC_TERMINAL_BOUNDED_CHARACTER_EDITS_OK");

const acs=new TerminalModel(8,5);
const ac=(bytes)=>send(bytes,acs);
// Typical curses ACS G1 designation; designation and shifts can span chunks.
ac("\x1b)");
ac("0\x0elqqqk\x0f\r\n\x0ex\x0fabc\x0ex\r\n\x0emqqqj\x0f");
assert.equal(row(0,acs),"┌───┐   ");
assert.equal(row(1,acs),"│abc│   ");
assert.equal(row(2,acs),"└───┘   ");
ac("\x1b[4;1H\x1b(0\x1b7\x1b(Bq\x1b8q");
assert.equal(row(3,acs),"─       ");
ac("\x1b[?1049hq\x1b[?1049lq");
assert.equal(row(3,acs),"──      ");
ac("\x1b[5;1H\x1b(B\x1b(%0q\x1b(λq");
assert.equal(row(4,acs),"qq      ");
ac("\x1b]0;\x1b(0\x0e\x1b\\q\x1bP\x1b(0\x0e\x1b\\q");
assert.equal(row(4,acs),"qqqq    ");
ac("\x1b(0\x1bcq");
assert.equal(row(0,acs),"q       ");
console.log("APKC_TERMINAL_DEC_SPECIAL_GRAPHICS_CURSES_BOX_OK");

const cursorKeys=new TerminalModel(8,4);
const key=(name)=>[...encodeKey({key:name},cursorKeys.applicationCursor)];
assert.deepEqual(key("ArrowUp"),[27,91,65]);
send("\x1b[?1;25h",cursorKeys);
for(const [name,final] of [["ArrowUp",65],["ArrowDown",66],["ArrowRight",67],
    ["ArrowLeft",68],["Home",72],["End",70]])
  assert.deepEqual(key(name),[27,79,final],name);
assert.deepEqual(key("PageDown"),[27,91,54,126]);
send("\x1b[?1049h\x1b[?1049l",cursorKeys);
cursorKeys.resize(6,3);
assert.deepEqual(key("End"),[27,79,70]);
send("\x1b[1l\x1b[?1 l",cursorKeys);
assert.equal(cursorKeys.applicationCursor,true);
send("\x1b[?1;25l",cursorKeys);
assert.deepEqual(key("Home"),[27,91,72]);
send("\x1b[?1h",cursorKeys);
cursorKeys.reset();
assert.deepEqual(key("ArrowUp"),[27,91,65]);
console.log("APKC_TERMINAL_APPLICATION_CURSOR_KEYS_OK");

const bce=new TerminalModel(4,5);
const style=(y)=>bce.screen.grid[y].map(({bg})=>bg);
send("HEAD\r\n1111\r\n2222\r\n3333\r\nFOOT",bce);
send("\x1b[2;4r\x1b[44m\x1b[4;1H\n\x1b[0m",bce);
assert.equal(row(3,bce),"    ");
assert.deepEqual(style(3),[4,4,4,4],"scroll-created row uses background color at LF");
assert.deepEqual(style(2),[-1,-1,-1,-1],"scrolled cells retain original color");
send("\x1b[41m\x1b[2;1H\x1bM\x1b[0m",bce);
assert.deepEqual(style(1),[1,1,1,1],"reverse index uses the active background");
send("\x1b[102m\x1b[3;1H\x1b[L\x1b[0m",bce);
assert.deepEqual(style(2),[10,10,10,10],"inserted rows use active bright background");
send("\x1b[45m\x1b[2;1H\x1b[9999M\x1b[0m",bce);
for(let y=1;y<=3;y++)assert.deepEqual(style(y),[5,5,5,5]);
assert.equal(row(0,bce),"HEAD"); assert.equal(row(4,bce),"FOOT");
assert.deepEqual(style(0),[-1,-1,-1,-1]); assert.deepEqual(style(4),[-1,-1,-1,-1]);
send("\x1b[44m",bce); bce.resize(4,6);
assert.deepEqual(style(5),[-1,-1,-1,-1],"resize is not a program-driven erase");
send("\x1b[?1049h",bce);
assert.deepEqual(style(0),[-1,-1,-1,-1],"opening the alternate buffer is unaffected");
console.log("APKC_TERMINAL_SCROLL_AND_LINE_ERASE_BACKGROUND_OK");

const am=new TerminalModel(4,3);
const amOut=data=>send(data,am);
const amRows=()=>am.screen.grid.map(line=>line.map(c=>c.ch).join(""));
amOut("abcd\x1b[?");
amOut("7lxy");
assert.deepEqual(amRows(),["abcy","    ","    "]);
amOut("\x1b[?7hZW");
assert.deepEqual(amRows(),["abcZ","W   ","    "]);
amOut("\x1b[?7l\x1b[2;3r\x1b[3;4H123");
assert.deepEqual(amRows(),["abcZ","W   ","   3"],"right-margin writes must not scroll");
amOut("\x1b]0;\x1b[?7h\x07\x1bP\x1b[?7h\x1b\\45");
assert.deepEqual(amRows(),["abcZ","W   ","   5"],"OSC and DCS cannot toggle wrap");
amOut("\x1bcabcde");
assert.deepEqual(amRows(),["abcd","e   ","    "],"RIS restores normal wrapping");
amOut("\x1b[?7l");
am.reset();
amOut("abcde");
assert.deepEqual(amRows(),["abcd","e   ","    "]);
console.log("APKC_TERMINAL_DECAWM_RIGHT_MARGIN_AND_RESET_OK");

const origin=new TerminalModel(6,6);
const O=data=>send(data,origin);
const pos=()=>[origin.screen.x,origin.screen.y];
O("\x1b[2;5r\x1b[6;6H");
assert.deepEqual(pos(),[5,5],"CUP outside margins by default");
O("\x1b[?"); O("6h");
assert.deepEqual(pos(),[0,1],"enabling origin homes to the top margin");
O("\x1b[2;3H"); assert.deepEqual(pos(),[2,2]);
O("\x1b[9d"); assert.deepEqual(pos(),[2,4],"VPA clamps to bottom margin");
O("\x1b[99A"); assert.deepEqual(pos(),[2,1]);
O("\x1b[99E"); assert.deepEqual(pos(),[0,4]);
O("\x1b[99F"); assert.deepEqual(pos(),[0,1]);
O("\x1b[3;6r"); assert.deepEqual(pos(),[0,2],"setting margins homes relatively");
O("\x1b[2;2f\x1b7\x1b[?6l"); assert.deepEqual(pos(),[0,0]);
O("\x1b8"); assert.deepEqual(pos(),[1,3],"DECRC restores origin and position");
O("\x1b[1;1H");
assert.deepEqual(pos(),[0,2],"restored origin applies to next address");
O("\x1b[?1049h\x1b[2;4r\x1b[?6l\x1b[?1049l\x1b[1;1H");
assert.deepEqual(pos(),[0,2],"alternate buffer does not alter main origin");
O("\x1b[?6l\x1b[1;6H");
assert.deepEqual(pos(),[5,0],"disabling returns to absolute coordinates");
O("\x1b[?6h\x1bc\x1b[2;4r\x1b[1;1H");
assert.deepEqual(pos(),[0,0],"RIS restores default absolute positioning");
O("\x1b[?6h");
origin.reset();
O("\x1b[2;4r\x1b[1;1H");
assert.deepEqual(pos(),[0,0],"session reset restores default");
console.log("APKC_TERMINAL_DECOM_REGION_RELATIVE_CURSOR_AND_RESET_OK");

const tabModel=new TerminalModel(20,4);
const tabOut=s=>send(s,tabModel);
const tabX=()=>tabModel.screen.x;
tabOut("\t"); assert.equal(tabX(),8);
tabOut("\x1b[3g\x1b[4G\x1b"); tabOut("H\x1b[13G\x1bH");
tabOut("\r\t"); assert.equal(tabX(),3,"HT uses the programmed stop");
tabOut("\x1b[1"); tabOut("I"); assert.equal(tabX(),12);
tabOut("\x1b[2Z"); assert.equal(tabX(),0);
tabOut("\x1b[2I"); assert.equal(tabX(),12);
tabOut("\x1b[g\r\x1b[2I"); assert.equal(tabX(),19,"clearing the current stop leaves the edge as fallback");
tabOut("\x1b[999999Z"); assert.equal(tabX(),0);
tabOut("\x1b[?1049h\t"); assert.equal(tabX(),3,"the VT tabs belong to the terminal, not to one screen");
tabOut("\x1b[?1049l");
tabModel.resize(3,4);
tabOut("\r\t"); assert.equal(tabX(),2);
tabModel.resize(20,4);
tabOut("\r\t"); assert.equal(tabX(),3,"resize cannot reintroduce cleared stops");
tabOut("\x1b[3;0g\x1b]0;\x1b[3g\x07\r\t"); assert.equal(tabX(),3,"malformed and OSC sequences cannot clear tabs");
tabOut("\x1bc\t"); assert.equal(tabX(),8);
tabOut("\x1b[3g");
tabModel.reset();
tabOut("\t"); assert.equal(tabX(),8);
console.log("APKC_TERMINAL_PROGRAMMED_TABS_AND_RESET_OK");

const repModel=new TerminalModel(8,4);
const repOut=s=>send(s,repModel);
const repRow=y=>repModel.screen.grid[y].map(c=>c.ch).join("");
repOut("\x1b[9b\x1b[31mZ\x1b["); repOut("3"); repOut("b");
assert.equal(repRow(0),"ZZZZ    ","REP only repeats the preceding printed character");
assert.deepEqual(repModel.screen.grid[0].slice(0,4).map(c=>c.fg),[1,1,1,1]);
repOut("\x1b[5b"); assert.equal(repRow(0),"ZZZZ    ","REP itself is not a graphic");
repOut("a\x1b[b"); assert.equal(repRow(0),"ZZZZaa  ","omitted count defaults to one");
repOut("b\x1b[0b"); assert.equal(repRow(0),"ZZZZaabb","zero defaults to one");
repOut("\x1b(0q\x1b[2b\x1b(B");
assert.equal(repRow(1),"───     ","ACS repetition honors wrapping and native character mapping");
repOut("\r\x1b[2b\x1b[2;1Hé\u009b2b");
assert.equal(repRow(1),"ééé     ","C1 CSI and UTF-8 scalar repetition");
repOut("Y\x1b[1;3b\x1b[2b\x1b]0;hidden\x07\x1b[5b");
assert.equal(repRow(1),"éééY    ","malformed and hidden output cannot seed or expand REP");
repOut("Q\x1b[\x18\x1b[2b\x1b[?1049h\x1b[3b");
assert.equal(repRow(0)," ".repeat(8),"aborting a command and switching buffers do not retain REP state");
repOut("x\x1bc\x1b[3b"); assert.equal(repRow(0)," ".repeat(8));
repOut("y"); repModel.reset(); repOut("\x1b[3b"); assert.equal(repRow(0)," ".repeat(8));
repModel.resize(240,4); repOut("X\x1b[9999b");
assert.equal(repRow(0),"X".repeat(240));
assert.equal(repRow(1),"X"+" ".repeat(239),"oversized REP uses a bounded 240-print budget");
assert.equal(repRow(2)," ".repeat(240));
console.log("APKC_TERMINAL_REP_FRAGMENTED_GRAPHICS_AND_BOUNDS_OK");

const emphasis=new TerminalModel(16,8), emphasisOut=value=>send(value,emphasis);
const styles=(y,n)=>emphasis.screen.grid[y].slice(0,n).map(c=>[c.ch,c.italic,c.underline,c.bg]);
emphasisOut("\x1b[3;"); emphasisOut("4mA\x1b[23mB\x1b[24mC");
assert.deepEqual(styles(0,3),[["A",true,true,-1],["B",false,true,-1],["C",false,false,-1]]);
emphasisOut("\x1b[3;4;44m\x1b7\x1b[0m\x1b8D\x1b[K");
assert.deepEqual(styles(0,5).slice(3),[["D",true,true,4],[" ",false,false,4]],
  "saved attributes resume; BCE keeps the background without decoration");
emphasisOut("\x1b[?1049hE");
assert.deepEqual(styles(0,1),[["E",false,false,-1]],"alternate buffer begins with normal rendition");
emphasisOut("\x1b[?1049lF\x1b[0mG");
assert.deepEqual(styles(0,6).slice(4),[["F",true,true,4],["G",false,false,-1]]);
emphasisOut("\x1b[38;2;3;4;7mH\x1b[3:4mI\x1b]0;\x1b[4m\x07J");
assert.ok(styles(0,9).slice(6).every(([,i,u,b])=>!i&&!u&&b===-1),
  "extended-color operands, unsupported subparams and hidden strings cannot enable emphasis");
emphasisOut("\x1b[3;4m\x1bcK");
assert.deepEqual(styles(0,1),[["K",false,false,-1]],"RIS clears emphasis");
console.log("APKC_TERMINAL_SGR_EMPHASIS_RESET_AND_ERASE_OK");

const indexed=new TerminalModel(16,4);
const colorOut=s=>indexed.write(new TextEncoder().encode(s));
const colors=(y,n)=>indexed.screen.grid[y].slice(0,n).map(c=>[c.ch,c.fg,c.bg,c.italic,c.underline]);
colorOut("\x1b[38;5;");
colorOut("196;48;5;25mA\x1b[38;5;256;48;5;99999;3mB\x1b[38;5;;48;5mC");
colorOut("\x1b[39mD\x1b[49mE\x1b[0;38;5;255;48;5;0mF\x1b[38;2;0;3;4mG");
assert.deepEqual(colors(0,7),[
  ["A",196,25,false,false],["B",196,25,true,false],["C",196,25,true,false],
  ["D",-1,25,true,false],["E",-1,-1,true,false],["F",255,0,false,false],["G",DIRECT_COLOR+0x0304,0,false,false]
]);
colorOut("\x1b[2;1H\x1b[48;5;232m\x1b[K\x1b[0m\x1b[3;1H");
assert.deepEqual(colors(1,16),Array(16).fill([" ",DIRECT_COLOR+0x0304,232,false,false]));
assert.deepEqual(colors(2,1),[[" ",-1,-1,false,false]]);
console.log("APKC_TERMINAL_INDEXED_COLORS_FRAGMENTED_RESETS_BCE_AND_BOUNDS_OK");

const rgb=new TerminalModel(12,4), rgbOut=s=>send(s,rgb);
rgbOut("\x1b[38;2;3;4;");rgbOut("255mA\x1b[48:2::255:0:13mB\x1b[38:5:196mC");
rgbOut("\x1b[38:2:2:1:2:3mD\x1b[38;2;256;4;4mE\x1b[38;2;;4;0mF");
rgbOut("\x1b[39mG\x1b[49mH");
const paint=rgb.screen.grid[0].slice(0,8).map(c=>[c.fg,c.bg,c.italic,c.underline]);
assert.deepEqual(paint,[
 [DIRECT_COLOR+0x0304ff,-1,false,false],[DIRECT_COLOR+0x0304ff,DIRECT_COLOR+0xff000d,false,false],
 ...Array(4).fill([196,DIRECT_COLOR+0xff000d,false,false]),
 [-1,DIRECT_COLOR+0xff000d,false,false],[-1,-1,false,false]
]);
console.log("APKC_TERMINAL_RGB_EXTENDED_SGR_BOUNDS_AND_RESETS_OK");

const report=new TerminalModel(16,8), reportOut=s=>send(s,report);
assert.deepEqual(reportOut("\x1b[2;4H\x1b["),[],"fragmented request cannot answer early");
assert.deepEqual(reportOut("6n\x1b[5n\x1b[5;16H#\x1b[6n"),
  ["\x1b[2;4R","\x1b[0n","\x1b[5;16R"],"queries retain exact order and the pending-wrap column");
assert.deepEqual(reportOut("\x1b[3;7r\x1b[?6h\x1b[2;8H\x1b[6n\x1b[?6l\x1b[6n"),
  ["\x1b[2;8R","\x1b[1;1R"],"origin mode counts from top margin; resetting homes");
assert.deepEqual(reportOut("\x1b[3;7r\x1b[?6h\x1b[4;2H\x1b[?1049h\x1b[6n\x1b[?1049l\x1b[6n\x1bc\x1b[6n"),
  ["\x1b[1;1R","\x1b[4;2R","\x1b[1;1R"],"alternate screen and RIS use current cursor only");
const silence="\x1b[?6;1n\x1b[?15n\x1b[6;5n\x1b[6:n\x1b[6 n\x1b[1n\x1b[>c\x1b]52;c;?\x07\x1b[6\x18n";
assert.deepEqual(reportOut(silence),[],"reply allowlist excludes other private requests and host state");
assert.equal(reportOut("\x1b[5n".repeat(1000)).length,MAX_DSR_BURST,"bounded single-chunk queue");
let now=0;const replyCredit=terminalReplyBudget(()=>now);
assert.equal(replyCredit(8),8);
assert.equal(replyCredit(1),0);
now=124;assert.equal(replyCredit(1),0);
now=125;assert.equal(replyCredit(9),1);
now=375;assert.equal(replyCredit(9),2);
assert.equal(replyCredit(9),0);
now=5_000;assert.equal(replyCredit(80),8,"refill remains bounded");
console.log("APKC_TERMINAL_STANDARD_DSR_ORDER_DECOM_RESET_AND_LIMITS_OK");

// ECMA-48 §8.3.117: 53 and 55 change only the overline.
const overline=new TerminalModel(12,3);
send("\x1b[4;9;5",overline);
send("3mA\x1b7\x1b[55mB\x1b8\x1b[8mX\x1b[28;24;29mC\x1b[0mD",overline);
assert.deepEqual(overline.screen.grid[0].slice(0,4).map(c=>[
  c.ch,Boolean(c.overline),c.underline,c.strike,c.conceal
]),[["A",true,true,true,false],["X",true,true,true,true],
    ["C",true,false,false,false],["D",false,false,false,false]]);
send("\x1b[53m\x1b[K",overline);
assert(overline.screen.grid[0].slice(4).every(c=>!c.overline),"erase cannot add overlines");
const underlineColors=new TerminalModel(20,2);
for(const byte of e.encode("\x1b[4;32m\x1b[58::2::12:34:56mA\x1b7\x1b[58:5:98mB"+
  "\x1b[58;2;91;92;93mC\x1b[58:2:2:8:9:10mD\x1b[58;5;999mE"+
  "\x1b[59mF\x1b8Z\x1b[0mG\x1b[58;5;25;4mH\x1b[K"))underlineColors.write(Uint8Array.of(byte));
assert.deepEqual(underlineColors.screen.grid[0].slice(0,6).map(c=>[c.ch,c.ul,c.fg,c.underline]),[
  ["A",DIRECT_COLOR+0x0c2238,2,true],["Z",DIRECT_COLOR+0x0c2238,2,true],["G",-1,-1,false],["H",25,-1,true],[" ",-1,-1,false],[" ",-1,-1,false],
]);
const malformedUnderline=new TerminalModel(10,1);
send("\x1b[58:5:11mA\x1b[58:2:1:2:3:4mB\x1b[58;2;256;0;3mC\x1b[58;5;4:2mD\x1b[59mE",malformedUnderline);
assert.deepEqual(malformedUnderline.screen.grid[0].slice(0,5).map(c=>[c.ul,c.italic,c.fg]),[
  [11,false,-1],[11,false,-1],[11,false,-1],[11,false,-1],[-1,false,-1],
]);
const underlineKinds=new TerminalModel(16,3);
for (const byte of new TextEncoder().encode("\x1b[1;9;53;21mA\x1b7\x1b[24mB\x1b8\x1b[4::3mC\x1b[4:2:3mD\x1b[4:9mE\x1b[4:4mF\x1b[4:5mG\x1b[4:0mH\x1b[4:1mI\x1b[0mJ"))
  underlineKinds.write(Uint8Array.of(byte));
assert.deepEqual(underlineKinds.screen.grid[0].slice(0,9).map(c=>[c.ch,c.underline,c.bold,c.strike,c.overline]),[
  ["A","double",true,true,true],["C","wavy",true,true,true],["D","wavy",true,true,true],
  ["E","wavy",true,true,true],["F","dotted",true,true,true],["G","dashed",true,true,true],
  ["H",false,true,true,true],["I",true,true,true,true],["J",false,false,false,false]
]);
send("\x1b[4:2m\x1b[K",underlineKinds);
assert(underlineKinds.screen.grid[0].slice(9).every(c=>!c.underline),"erase doesn't inherit styled underline");
const strike=new TerminalModel(12,3);
strike.write(new TextEncoder().encode("\x1b[1;2;4;9mA\x1b7\x1b[22mB\x1b[29mC\x1b[2K\x1b8D\x1b[0mE"));
const strikeRow=strike.screen.grid[0];
assert.deepEqual(strikeRow.slice(1,3).map(c=>[c.ch,c.bold,c.faint,c.underline,c.strike]),[
  ["D",true,true,true,true],["E",false,false,false,false]
]);
assert(strikeRow.slice(3).every(c=>!c.strike&&!c.underline),"erasure cannot add a strikethrough");
console.log("APKC_TERMINAL_SGR_FAINT_STRIKE_DEC_SAVE_ERASE_OK");

const graphics=new TerminalModel(20,10), graphicsEncode=new TextEncoder();
const queryGraphics=s=>graphics.write(graphicsEncode.encode(s));
assert.deepEqual(queryGraphics("\x1b[?2;"),[]);
assert.deepEqual(queryGraphics("1;0S\x1b[?2;4S\x1b[?1;1;0S\x1b[?1;4S\x1b[5n"),[
  "\x1b[?2;0;160;180S","\x1b[?2;0;512;512S","\x1b[?1;0;256S","\x1b[?1;0;256S","\x1b[0n"
]);
assert.equal(graphics.resize(240,80),true);
assert.deepEqual(queryGraphics("\x1b[?3;1S\x1b[?1;2S\x1b[?2;3;4;8S\x1b[?2;1S"),[
  "\x1b[?3;1S","\x1b[?1;2S","\x1b[?2;2S","\x1b[?2;0;512;512S"
]);
assert.deepEqual(queryGraphics("\x1b[?2:1S\x1b[?;1S\x1b[?2;1;99999S"),[]);
assert.equal(queryGraphics("\x1b[?2;4S\x1b[6n".repeat(40)).length,8);
assert.equal(graphics.screen.images.length,0);
assert.equal(graphics.screen.grid[0][0].ch," ");
console.log("APKC_TERMINAL_SIXEL_GRAPHICS_QUERIES_TRUTHFUL_AND_BOUNDED_OK");

const pane=new TerminalModel(20,10);
pane.setImageCellMetrics(7.5,19.5);
assert.deepEqual(send("\x1b[1",pane),[]);
assert.deepEqual(send("4t\x1b[16t\x1b[18t",pane),["\x1b[4;195;150t","\x1b[6;20;8t","\x1b[8;10;20t"]);
assert.deepEqual(send("\x1b[14;2t\x1b[13t\x1b[15t\x1b[8;40;50t\x1b[21t",pane),[]);
assert.equal(pane.cols,20);assert.equal(pane.rows,10);
assert(pane.resize(32,18));
assert.deepEqual(send("\x1b[18t\x1b[14t\x1b[5n",pane),["\x1b[8;18;32t","\x1b[4;351;240t","\x1b[0n"]);
console.log("APKC_XTERM_VIRTUAL_PANE_GEOMETRY_NO_WINDOW_ACTIONS_OK");

const paste=new TerminalModel();
send("\x1b[?20",paste); assert(!paste.bracketedPaste);
send("04h",paste); assert(paste.bracketedPaste);
assert.deepEqual(encodeTerminalPaste("México🙂",paste.bracketedPaste),e.encode("\x1b[200~México🙂\x1b[201~"));
assert.equal(encodeTerminalPaste("x".repeat(180),true).length,192);
assert.equal(encodeTerminalPaste("x".repeat(181),true),null);
assert.equal(encodeTerminalPaste("a\x1b[201~x",true),null);
assert.equal(encodeTerminalPaste("hola\r",true),null);
assert.deepEqual(encodeTerminalPaste("México\r\n🙂\n",true),e.encode("\x1b[200~México\n🙂\n\x1b[201~"));
assert.equal(encodeTerminalPaste("a\nb",false),null);
assert.equal(encodeTerminalPaste("a\r\nb",false),null);
assert.equal(encodeTerminalText("a\nb"),null,"ordinary typing remains single-line");
for(const control of ["\t","\x03","\x0b","\x7f","\u009b","\ud800"])
  assert.equal(encodeTerminalPaste("safe\n"+control,true),null);
assert.equal(encodeTerminalPaste("é".repeat(89)+"\r\n🙂",true),null);
assert.equal(encodeTerminalPaste("x".repeat(179)+"\r\n",true).length,192);

send("\x1b[?1049h\x1b[?1049l",paste); assert(paste.bracketedPaste);
send("\x1b[?2004l",paste); assert.deepEqual(encodeTerminalPaste("texto",paste.bracketedPaste),e.encode("texto"));
send("\x1b[?2004h\x1bc",paste);assert(!paste.bracketedPaste);
assert.equal(encodeTerminalPaste("a\nb",paste.bracketedPaste),null);
console.log("APKC_TERMINAL_XTERM_BRACKETED_PASTE_EXACT_AND_ATOMIC_OK");

const modes=new TerminalModel(24,8),modeOut=s=>send(s,modes);
assert.deepEqual(modeOut("\x1b[?20"),[]);
assert.deepEqual(modeOut("04$p\x1b[?2004h\x1b[?2004$p\x1b[?2004l\x1b[?2004$p\x1b[4$p\x1b[?1003$p"),
 ["\x1b[?2004;2$y","\x1b[?2004;1$y","\x1b[?2004;2$y","\x1b[4;2$y","\x1b[?1003;2$y"]);
assert.deepEqual(modeOut("\x1b[?1;6h\x1b[?7;25l\x1b[?1$p\x1b[?6$p\x1b[?7$p\x1b[?25$p\x1b[?1049h\x1b[?6$p\x1b[?1049$p\x1b[?1049l\x1b[?6$p\x1b[?1049$p"),
 ["\x1b[?1;1$y","\x1b[?6;1$y","\x1b[?7;2$y","\x1b[?25;2$y","\x1b[?6;2$y","\x1b[?1049;1$y","\x1b[?6;1$y","\x1b[?1049;2$y"]);
assert.deepEqual(modeOut("\x1b[?$p\x1b[?1;25$p\x1b[?1:$p\x1b[?10000$p\x1b[?7$$p\x1b]0;\x1b[?1$p\x07"),[]);
assert.equal(modeOut("\x1b[?1$p\x1b[?2;4S\x1b[6n".repeat(40)).length,MAX_DSR_BURST);
assert.deepEqual(modeOut("\x1bc\x1b[?25$p\x1b[?7$p"),["\x1b[?25;1$y","\x1b[?7;1$y"]);
assert.equal(row(0,modes)," ".repeat(24));
console.log("APKC_TERMINAL_DECRQM_TRACKED_MODES_UNKNOWN_AND_SHARED_LIMIT_OK");

const ins=new TerminalModel(8,4),insOut=s=>send(s,ins);
insOut("AB\x1b[32mC\x1b[0mDEFGH\x1b[1;3H\x1b[4");
assert(!ins.insertMode);
assert.deepEqual(insOut("h\x1b[31mX\x1b[0mY\x1b[4$p"),["\x1b[4;1$y"]);
assert.equal(row(0,ins),"ABXYCDEF");
assert.equal(ins.screen.grid[0][2].fg,1);
assert.equal(ins.screen.grid[0][4].fg,2,"insertion moves the entire cell, including style");
assert.deepEqual(insOut("\x1b[?4l\x1b[4;h\x1b[4$p\x1b[4lZ\x1b[4$p"),
 ["\x1b[4;1$y","\x1b[4;2$y"]);
assert.equal(row(0,ins),"ABXYZDEF","reset returns to overwrite");
insOut("\x1b[4h\x1b[1;8H!\x1b[2b");
assert.equal(row(0,ins),"ABXYZDE!");
assert.equal(row(1,ins),"!!      ","honor pending wrap in insert mode");
insOut("\x1b[?1049h123\x1b[1;2HA");
assert.equal(row(0,ins),"1A23    ","insert mode applies after entering the alternate buffer");
insOut("\x1b[?1049l\x1bc");
assert(!ins.insertMode);
assert.equal(row(0,ins),"        ");
console.log("APKC_TERMINAL_ANSI_IRM_TRUE_INSERT_DECRQM_WRAP_AND_RESET_OK");

const lnm=new TerminalModel(8,6),lnmOut=s=>send(s,lnm);
lnmOut("AB\nC\x1b[20");assert.equal(row(1,lnm),"  C     ");assert.equal(lnm.newLineMode,false);
assert.deepEqual(lnmOut("h\nD\vE\fF\x1b[20$p"),["\x1b[20;1$y"]);
assert.deepEqual([2,3,4].map(y=>row(y,lnm)),["D       ","E       ","F       "]);
assert.deepEqual(encodeKey({key:"Enter"},false,false,lnm.newLineMode),e.encode("\r\n"));
assert.deepEqual(encodeKey({key:"Enter",code:"NumpadEnter"},false,true,lnm.newLineMode),e.encode("\x1bOM"));
lnmOut("\x1bDg");assert.equal(row(5,lnm)," g      ","IND remains indexed, not NEL");
assert.deepEqual(lnmOut("\x1b[?20l\x1b[20;h\x1b[20$p\x1b[20l\x1b[20$p"),
 ["\x1b[20;1$y","\x1b[20;2$y"]);
assert.deepEqual(encodeKey({key:"Enter"},false,false,lnm.newLineMode),e.encode("\r"));
lnmOut("\x1b[20h\x1b[?1049h");assert(lnm.newLineMode,"standard mode spans both buffers");
lnmOut("\x1bc");assert(!lnm.newLineMode);
console.log("APKC_TERMINAL_LNM_LINE_POSITION_RETURN_BYTES_AND_RESET_OK");

// C1 code points encoded in the terminal's UTF-8 PTY stream, not raw Latin-1.
const movement7="\x1b[2;4r\x1b[20h\x1b[2;3H\x1bDA\x1bEB\x1bH\x1bM\x1b[3g\x1b[3;4H\x1bH\r\tC";
const movement8=movement7.replace(/\x1b([DEHM])/g,(_,v)=>String.fromCharCode(v.charCodeAt(0)+64));
const c1=new TerminalModel(10,5), esc=new TerminalModel(10,5);
send(movement7,esc);
for(const byte of e.encode(movement8))c1.write(Uint8Array.of(byte));
assert.deepEqual(c1.screen,esc.screen);
assert.deepEqual(c1.tabs,esc.tabs);
assert.equal(row(2,c1)[2],"A","IND ignored LNM and kept original column");
assert.equal(row(2,c1)[3],"C","HTS selected the new fourth cell");
const raw=new TerminalModel(6,2);
raw.write(Uint8Array.of(0x84,0x41));
assert.equal(raw.screen.y,0,"unpaired legacy 8-bit byte not executed");
assert.equal(row(0,raw).slice(0,2),"�A");
console.log("APKC_UTF8_C1_MOVEMENT_TAB_AND_SCROLL_MATCH_ESC_ALIASES_OK");

const rect=new TerminalModel(9,6);
const ctrl=s=>send(s,rect);
ctrl("\x1b[2;3H\x1b[1;38;5;196m\x1b[65;2;4;3;6$x");
assert.equal(row(1,rect),"   AAA   ");
assert.equal(row(2,rect),"   AAA   ");
assert.deepEqual([rect.screen.x,rect.screen.y,rect.screen.grid[1][3].fg,rect.screen.grid[1][3].bold],[2,1,196,true]);
ctrl("\x1b[2;5;3;5$z");
assert.equal(row(1,rect),"   A A   ");
assert.deepEqual([rect.screen.grid[1][4].fg,rect.screen.grid[1][4].bold],[-1,false]);
ctrl("X");
assert.equal(row(1,rect),"  XA A   ");
ctrl("\x1b[2;4r\x1b[?6h\x1b[66;1;1;5;1$x");
assert.equal(row(0,rect)[0]," "); // DECOM moves origin.
assert.deepEqual([1,2,3,4,5].map(y=>row(y,rect)[0]),["B","B","B","B","B"]); // clip page, not scroll region
const snapshot=rect.screen.grid.map(r=>r.slice());
ctrl("\x1b[31;1;1;1;8$x\x1b[?65;1;1;6;9$x\x1b[6;4;1;1$z\x1b[70;1;6;2;3$x");
assert.deepEqual(rect.screen.grid,snapshot);
ctrl("\x1b[?1049h\x1b(0\x1b[113;1;1;1;3$x");
assert.equal(row(0,rect),"───      ");
ctrl("\x1b[?1049l");
assert.deepEqual(rect.screen.grid,snapshot);
const flood=new TerminalModel(240,80);
send("\x1b[65$x\x1b[66$x\x1b[67$x\x1b[68$x\x1b[69$x",flood);
assert.equal(row(79,flood)[239],"D","one output burst exceeds rectangle work budget");
send("\x1b[69$x",flood);assert.equal(row(79,flood)[239],"E");
console.log("APKC_DEC_RECTANGULAR_FILL_ERASE_ORIGIN_ATTRIBUTES_AND_BUDGET_OK");

const copy=new TerminalModel(9,5), csend=s=>send(s,copy);
csend("\x1b[31mABCDE\x1b[2;1HFGHIJ\x1b[m\x1b[4;9H");
csend("\x1b[1;1;2;4;1;2;3;1$v");
assert.equal(row(0,copy),"ABCDE    ");
assert.equal(row(1,copy),"FGABCD   ");
assert.equal(row(2,copy),"  FGHI   ");
assert.equal(copy.screen.grid[1][2].fg,1);
assert.deepEqual([copy.screen.x,copy.screen.y],[8,3]);
csend("\x1b[1;1;2;4;;5;8;$v");
assert.equal(row(4,copy),"       AB");
const savedCopy=copy.screen.grid.map(r=>r.slice());
csend("\x1b[1;1;2;4;2;3;3;1$v\x1b[3;1;1;4;1;1;1;1$v");
assert.deepEqual(copy.screen.grid,savedCopy,"unsupported source page and inverted corners are inert");
csend("\x1b[?1049h\x1b[2;4r\x1b[?6hXY\x1b[1;1;1;2;;3;3;$v");
assert.equal(row(0,copy),"         ");
assert.equal(row(3,copy),"  XY     ");
csend("\x1b[?1049l");
assert.deepEqual(copy.screen.grid,savedCopy,"alternate page and main page stay isolated");
console.log("APKC_VT_DECCRA_OVERLAP_CLIP_ORIGIN_RENDITION_AND_PAGE_OK");

const concealed=new TerminalModel(12,3);
send("\x1b[41;4;9;8mQ\x1b7\x1b[28mA\x1b8S\x1b[0m!\x1b[8mN\x1b[?1049hV\x1b[?1049lO",concealed);
assert.deepEqual(concealed.screen.grid[0].slice(0,5).map(c=>[c.ch,c.conceal,c.bg,c.underline,c.strike]),[
  ["Q",true,1,true,true],["S",true,1,true,true],["!",false,-1,false,false],["N",true,-1,false,false],["O",true,-1,false,false]
]);
send("\x1b[28mP",concealed);
assert.equal(concealed.screen.grid[0][5].conceal,false);
console.log("APKC_TERMINAL_SGR_CONCEAL_STATE_OK");

const scrolled=new TerminalModel(8,6), scr=s=>send(s,scrolled);
const scrollRows=()=>Array.from({length:6},(_,y)=>row(y,scrolled).trim());
scr("\x1b[1;1HTOP\x1b[2;1HA\x1b[3;1HB\x1b[4;1HC\x1b[5;1HD\x1b[6;1HBOTTOM");
scr("\x1b[2;5r\x1b[6;8H\x1b[44m\x1b[2");scr("S");
assert.deepEqual(scrollRows(),["TOP","C","D","","","BOTTOM"]);
assert.deepEqual([scrolled.screen.x,scrolled.screen.y],[7,5]);
assert.equal(scrolled.screen.grid[4][7].bg,4);
scr("\x1b[0m\x1b[T");
assert.deepEqual(scrollRows(),["TOP","","C","D","","BOTTOM"]);
scr("\x1b[1;2;3;4;5T\x1b[2;S\x1b[2 T\x1b[>2T");
assert.deepEqual(scrollRows(),["TOP","","C","D","","BOTTOM"]);
scr("\x1b[?6h\x1b[2;3H\x1b[0^");
assert.deepEqual(scrollRows(),["TOP","","","C","D","BOTTOM"]);
assert.deepEqual([scrolled.screen.x,scrolled.screen.y],[2,2]);
scr("\x1b[?1049hABC\x1b[9999T\x1b[?1049l");
assert.deepEqual(scrollRows(),["TOP","","","C","D","BOTTOM"]);
scr("\x1b[9999S");
assert.deepEqual(scrollRows(),["TOP","","","","","BOTTOM"]);
console.log("APKC_TERMINAL_SCROLL_UP_DOWN_MARGINS_CURSOR_AND_BCE_OK");
const scrollFlood=new TerminalModel(240,80);
send("\x1b[80;1HALIVE",scrollFlood);
send("\x1b[T".repeat(8)+"\x1b[80;1HEND\x1b[80S",scrollFlood);
assert.equal(row(79,scrollFlood).trim(),"END","excess scrolls in one chunk are discarded");
send("\x1b[80S",scrollFlood);
assert.equal(row(79,scrollFlood).trim(),"","a later chunk may scroll again");

const positioned=new TerminalModel(10,6), posCmd=s=>send(s,positioned);
posCmd("\x1b[2;5r\x1b[?6h\x1b[1;3H\x1b[2");posCmd("aA\x1b[2e\x1b[2"+String.fromCharCode(96)+"B");
assert.equal(row(1,positioned),"    A     ");
assert.equal(row(3,positioned)," B        ");
assert.deepEqual(posCmd("\x1b[6n"),["\x1b[3;3R"]);
posCmd("\x1b[1;2a\x1b[2;3e\x1b[1;2"+String.fromCharCode(96));
assert.deepEqual(posCmd("\x1b[6n"),["\x1b[3;3R"],"multi-parameter variants are inert");
posCmd("\x1b[9999a\x1b[9999eX"); // clamp inside the origin area
assert.equal(row(4,positioned),"         X");
posCmd("\x1b["+String.fromCharCode(96)+"Y"); // bare HPA cancels pending wrap
assert.equal(row(4,positioned),"Y        X");
assert.equal(row(3,positioned)," B        ");
posCmd("\x1b[3g\x1bH\x1b[5;1H\tZ"); // currently only column two has a tab
assert.equal(row(4,positioned)[1],"Z");
posCmd("\x1b[?4W\x1b[5;1H\tQ");
assert.equal(row(4,positioned)[1],"Q","other private W commands are inert");
posCmd("\x1b[?5W\x1b[5;1H\tT");
assert.equal(row(4,positioned)[8],"T","DECST8C restores the eight-column tab stops");
console.log("APKC_TERMINAL_ALTERNATE_CURSOR_ADDRESSES_AND_DEC_TAB_RESET_OK");

const bkModel=new TerminalModel(10,6), bk=s=>send(s,bkModel);
const backBytes=()=>[...encodeKey({key:"Backspace"},false,false,false,bkModel.backarrowSendsBs)];
assert.deepEqual(backBytes(),[127]);
assert.deepEqual(bk("\x1b[?67$p"),["\x1b[?67;2$y"]);
bk("\x1b[?6");bk("7h");
assert.deepEqual(backBytes(),[8]);
assert.deepEqual(bk("\x1b[?67$p"),["\x1b[?67;1$y"]);
assert.deepEqual([...encodeKey({key:"Delete"},false,false,false,bkModel.backarrowSendsBs)],[27,91,51,126]);
bk("AB\bZ");assert.equal(row(0,bkModel),"AZ        ","guest BS still moves the cursor");
bk("\x1b[?67l");assert.deepEqual(backBytes(),[127]);
bk("\x1b[?67h\x1bc");assert.deepEqual(backBytes(),[127]);
bk("\x1b[?67h");bkModel.reset();assert.deepEqual(backBytes(),[127]);
console.log("APKC_TERMINAL_DECBKM_BACKSPACE_BYTES_QUERY_AND_RESET_OK");

const soft=new TerminalModel(12,6), softCmd=s=>send(s,soft);
softCmd("\x1b[1;2H\x1b[31mKEEP\x1b[3g\x1b[1;6H\x1bH\x1b[2;5r\x1b[?6h\x1b[2;4H\x1b7");
softCmd("\x1b[?25l\x1b[6 q\x1b[?1h\x1b=\x1b[?7l\x1b[4h\x1b(0\x1b[1!p");
assert.equal(soft.cursorVisible,false,"parameterized near miss is inert");
const screenBefore=soft.screen.grid.map(r=>r.slice());
softCmd("\x1b[!");softCmd("p");
assert.deepEqual(soft.screen.grid,screenBefore,"soft reset keeps cells and their original rendition");
assert.deepEqual([soft.screen.x,soft.screen.y],[3,2],"live cursor unchanged");
assert.deepEqual([soft.screen.top,soft.screen.bottom,soft.screen.origin],[0,5,false]);
assert.equal(soft.cursorVisible,true);
assert.equal(soft.cursorStyle,2);
assert.deepEqual([soft.applicationCursor,soft.applicationKeypad,soft.insertMode,soft.autoWrap],[false,false,false,true]);
softCmd("q");
assert.equal(row(2,soft)[3],"q","line drawing returned to ASCII");
assert.equal(soft.screen.grid[2][3].fg,-1);
softCmd("\x1b8\tX");
assert.equal(row(0,soft)[5],"X","saved cursor returned to home; custom tabs preserved");
softCmd("\x1b[?1049hALT\x1b[!p");
assert.ok(soft.alt);assert.equal(row(0,soft).slice(0,3),"ALT");
softCmd("\x1b[?1049l");
assert.equal(row(0,soft).slice(0,6)," KEEPX");
console.log("APKC_TERMINAL_DECSTR_PRESERVES_GRID_TABS_LIVE_CURSOR_AND_ALT_OK");

const embedded=new TerminalModel(12,6), emb=s=>send(s,embedded);
emb("AB\x1b[3;\n");emb("\x00\x7f4");emb("HZ");
assert.equal(row(0,embedded),"AB          ");
assert.equal(row(2,embedded),"   Z        ","LF/NUL/DEL do not discard cursor address");
emb("\x1b[2\r");assert.deepEqual(emb("C\x1b[6n"),["\x1b[3;3R"],"CR runs before the relative move");
emb("\x1b[3;1H\x1b(\x7f0q\x1b(\x00Bq");
assert.equal(row(2,embedded).slice(0,2),"─q","ESC designations survive ignored bytes");
emb("\x1b[31\x18X\x1b[32\x1aY");
assert.equal(row(2,embedded).slice(0,4),"─qXY");
assert.equal(embedded.screen.grid[2][2].fg,-1);
emb("\x1b["+"1".repeat(60)+"\rGZ");
assert.equal(row(2,embedded).slice(0,4),"ZqXY","overlong CSI remains discarded while CR runs");
emb("\x1b]ignored\r\n\x07Q");
assert.equal(row(2,embedded).slice(0,4),"ZQXY","OSC does not run embedded cursor operations");
emb("\x1b[4;1HK\x1b[3\x00\x7f" + "b");
assert.equal(row(3,embedded).slice(0,4),"KKKK","ignored bytes do not interrupt REP");
console.log("APKC_TERMINAL_EMBEDDED_C0_DEL_AND_DISCARD_OK");

const protectedModel=new TerminalModel(10,4), protect=s=>send(s,protectedModel);
protect("\x1b[31m\x1b[1");protect('"qA\x1b[0mB\x1b[2"q\x1b[44mCDEF');
protect("\x1b[1;4H\x1b[?1K");
assert.equal(row(0,protectedModel),"AB  EF    ");
assert.equal(protectedModel.screen.grid[0][2].bg,4,"DEC selective erase keeps the old rendition");
assert.deepEqual(protect("\x1b[6n"),["\x1b[1;4R"]);
protect("\x1b[2;1Hmore\x1b[?0J");
assert.equal(row(0,protectedModel),"AB  EF    ");
assert.equal(row(1,protectedModel),"more      ");
protect("\x1b[?2J");
assert.equal(row(0,protectedModel),"AB        ");
assert.equal(row(1,protectedModel),"          ");
protect("\x1b[1;1H\x1b[2K");
assert.equal(row(0,protectedModel),"          ","ANSI EL erases protected text");
protect('\x1b[1"q\x1b7\x1b[0"qU\x1b8P\x1b[!pN\x1b[?2K');
assert.equal(row(0,protectedModel),"P         ","DECSC restores protection; DECSTR clears it for later text");
protect("\x1b[?1049hX\x1b[?2J");assert.equal(row(0,protectedModel),"          ");
protect("\x1b[?1049l");assert.equal(row(0,protectedModel),"P         ");
protect("\x1b[2;1H\x1b[1;1;1;1;1;2;1;1$v\x1b[?2K");
assert.equal(row(1,protectedModel),"P         ","copy keeps the original cell protection");
protect("\x1b[2;2Hxyz\x1b[?1;2J");
assert.equal(row(1,protectedModel),"Pxyz      ","malformed selective erase is inert");
protect("\x1b[1;2;2;3${");
assert.equal(row(1,protectedModel),"P  z      ","DECSERA excludes outside columns and protected cells");
assert.deepEqual(protect("\x1b[6n"),["\x1b[2;5R"],"DECSERA keeps the cursor");
const cappedSelect=new TerminalModel(240,80);
send("\x1b[?2J".repeat(4)+"STAYS\x1b[?2J",cappedSelect);
assert.equal(row(0,cappedSelect).slice(0,5),"STAYS");
send("\x1b[?2J",cappedSelect);
assert.equal(row(0,cappedSelect).slice(0,5),"     ");
console.log("APKC_TERMINAL_DEC_SELECTIVE_ERASE_PROTECTION_AND_RENDITION_OK");

const shifted=new TerminalModel(16,6), sh=s=>send(s,shifted);
sh("\x1b*");sh("0\x1b+0\x1b");sh("Nlq\x1bOqk");
assert.equal(row(0,shifted).slice(0,4),"┌q─k","SS2 and SS3 map only the next printable character");
sh("\x1b[2;1H\x1bnqq\x1boqx\x0fq");
assert.equal(row(1,shifted).slice(0,5),"───│q","LS2 and LS3 remain in effect until another locking shift");
sh("\x1b[3;1H\x1bN\x1b[31mq\x1b[2bz\u008fxt");
assert.equal(row(2,shifted).slice(0,6),"───z│t","CSI preserves single shift; REP repeats the displayed glyph");
sh("\x1b[4;1H\x1bn\x1b7\x1b*B\x0f\x1b8q");
assert.equal(row(3,shifted)[0],"─","DECSC/DECRC retains G2 designation and locking shift");
sh("\x1b[?1049hq\x1b[?1049lq");
assert.equal(row(3,shifted).slice(0,2),"──","alternate page uses independent charset state");
sh("\x1b[5;1H\x1bO\x1b[!pq\x1bOq");
assert.equal(row(4,shifted).slice(0,2),"qq","DECSTR resets designations and pending shift");
sh("\x1b[6;1H\x1b+0\x1bOéq\x1b+Z\x1bOxq");
assert.equal(row(5,shifted).slice(0,4),"éq│q","Unicode unaffected and unsupported designations are inert");
console.log("APKC_TERMINAL_DEC_G2_G3_SINGLE_AND_LOCKING_SHIFTS_OK");

const styleStackModel=new TerminalModel(16,4), sty=s=>send(s,styleStackModel);
sty("\x1b[1;31;44m\x1b[#");sty("{\x1b[0;32mX\x1b[30;3#p\x1b[3;33;45mY\x1b[#qZ\x1b[#}Q");
const [sx,sy,sz,sq]=styleStackModel.screen.grid[0];
assert.deepEqual([sx.fg,sx.bg,sx.bold,sx.italic],[2,-1,false,false]);
assert.deepEqual([sy.fg,sy.bg,sy.bold,sy.italic],[3,5,false,true]);
assert.deepEqual([sz.fg,sz.bg,sz.bold,sz.italic],[2,5,false,false],"selectively restore only foreground and italic");
assert.deepEqual([sq.fg,sq.bg,sq.bold,sq.italic],[1,4,true,false],"restore all saved rendition");
sty("\x1b[1#}\x1b[#}W");
assert.equal(styleStackModel.screen.grid[0][4].fg,1,"invalid pop and underflow leave rendition");
sty("\x1b[2;1H\x1b[38;2;1;2;3m\x1b[30#{\x1b[39m\x1b[#}D");
assert.equal(styleStackModel.screen.grid[1][0].fg,DIRECT_COLOR+0x010203,"restore RGB exactly");
sty("\x1b[3;1H\x1b[31m"+"\x1b[#{".repeat(10)+"\x1b[32m\x1b[#{\x1b[33m\x1b[#}A\x1b[#}B");
assert.deepEqual(styleStackModel.screen.grid[2].slice(0,2).map(c=>c.fg),[3,1],"an over-capacity push balances a later pop without storing attributes");
sty("\x1bc\x1b[#}C");
assert.equal(styleStackModel.screen.grid[0][0].fg,-1,"hard reset clears the stack");
console.log("APKC_TERMINAL_XT_SGR_STACK_NESTING_SELECTIVE_RGB_AND_CAP_OK");

const reverseModel=new TerminalModel(12,4), rev=s=>send(s,reverseModel);
rev("BASE\x1b[7mE\x1b[27m");
const stored=reverseModel.screen.grid[0].slice();
assert.deepEqual(rev("\x1b[?5$p"),["\x1b[?5;2$y"]);
rev("\x1b[?");rev("5h");
assert.deepEqual(rev("\x1b[?5$p"),["\x1b[?5;1$y"]);
assert.deepEqual(reverseModel.screen.grid[0],stored,"reverse screen is visual, not a rewrite");
rev("\x1b[!p\x1b[?1049h\x1b[?1049l");
assert.deepEqual(rev("\x1b[?5$p"),["\x1b[?5;1$y"]);
rev("\x1b[?5l");
assert.deepEqual(reverseModel.screen.grid[0],stored);
rev("\x1b[?5h\x1bc");
assert.deepEqual(rev("\x1b[?5$p"),["\x1b[?5;2$y"]);
reverseModel.reset();assert.equal(reverseModel.reverseScreen,false);
console.log("APKC_TERMINAL_DECSCNM_QUERY_RESET_AND_STORED_TEXT_OK");

const decWrap=new TerminalModel(8,4), dw=s=>send(s,decWrap);
const saveCursor=execFileSync("tput",["-T","xterm-256color","sc"]).toString();
const restoreCursor=execFileSync("tput",["-T","xterm-256color","rc"]).toString();
assert.deepEqual([saveCursor,restoreCursor],["\x1b7","\x1b8"]);
dw("12345678"+saveCursor+"\x1b[4;4H!"+restoreCursor+"X");
assert.equal(row(0,decWrap),"12345678");
assert.equal(row(1,decWrap),"X       ");
assert.equal(row(3,decWrap),"   !    ");
dw("\x1bcABCDEFGH\x1b[?1048h\x1b[2;4H\x1b[?1048lY");
assert.equal(row(1,decWrap),"Y       ");
dw("\x1bc12345678"+saveCursor+"\x1b[?7l"+restoreCursor+"Z");
assert.equal(row(0,decWrap),"1234567Z");
assert.equal(row(1,decWrap),"        ");
dw("\x1bc12345678\x1b[s\x1b[2;2H\x1b[uZ");
assert.equal(row(0,decWrap),"1234567Z","SCO positional save does not retain pending wrap");
dw("\x1bc12345678"+saveCursor);
decWrap.resize(7,4);
dw(restoreCursor+"#");
assert.equal(row(0,decWrap),"123456#","resize cancels stale saved wrap");
assert.equal(row(1,decWrap),"       ");
console.log("APKC_TERMINAL_NCURSES_SAVE_RESTORE_PENDING_WRAP_OK");

const dec1048=new TerminalModel(12,8), d48=s=>send(s,dec1048);
d48("BASE\x1b[2;6r\x1b[?6h\x1b[2;3H\x1b[31m\x1b[?");
d48("1048h\x1b[?6l\x1b[6;8H\x1b[32m\x1b[?1048");
assert.equal(dec1048.alt,null);
d48("lQ");
assert.equal(row(0,dec1048).trim(),"BASE");
assert.equal(row(2,dec1048).trim(),"Q");
assert.equal(row(5,dec1048).trim(),"");
assert(dec1048.screen.origin);
assert.deepEqual(d48("\x1b[6n"),["\x1b[2;4R"]);
assert.equal(dec1048.screen.grid[2][2].fg,1);
d48("\x1b[?1049h\x1b[1;1H\x1b[?1048h\x1b[4;6H\x1b[?1048lX");
assert.equal(row(0,dec1048).trim(),"X");
d48("\x1b[?1049l");
assert.equal(row(0,dec1048).trim(),"BASE");
assert.equal(row(2,dec1048).trim(),"Q");
console.log("APKC_TERMINAL_DEC1048_SAVES_CURSOR_STYLE_ORIGIN_WITHOUT_SWITCHING_OK");

const keypadDec=new TerminalModel(12,8), kd=s=>send(s,keypadDec);
const kdKey=(key,code)=>new TextDecoder().decode(encodeKey({key,code},keypadDec.applicationCursor,keypadDec.applicationKeypad));
kd("\x1b[?1h\x1b[?6");kd("6h");
assert.equal(kdKey("0","Numpad0"),"\x1bOp");
assert.equal(kdKey("Enter","NumpadEnter"),"\x1bOM");
assert.equal(kdKey("Enter","Enter"),"\r");
assert.equal(kdKey("ArrowUp","ArrowUp"),"\x1bOA");
assert.deepEqual(kd("\x1b[?66$p"),["\x1b[?66;1$y"]);
assert.deepEqual(kd("\x1b>\x1b[?66$p"),["\x1b[?66;2$y"]);
kd("\x1b=\x1b[?66l");
assert.equal(kdKey("0","Numpad0"),"0");
assert.equal(kdKey("ArrowUp","ArrowUp"),"\x1bOA");
assert.deepEqual(kd("\x1b[?66h\x1b[!p\x1b[?66$p"),["\x1b[?66;2$y"]);
console.log("APKC_VT420_DECNKM_EXACT_KEYS_QUERY_RESET_OK");


// SGR 5/6 mark new cells, 25 disables just blink; save/restore and BCE remain independent.
const blinking=new TerminalModel(12,2);
send("\x1b[5;4;44mA\x1b7\x1b[25mB\x1b8\x1b[6mC\x1b[25mD\x1b[5m\x1b[K",blinking);
assert.deepEqual(blinking.screen.grid[0].slice(0,3).map(c=>[c.ch,c.blink,c.underline,c.bg]),[
  ["A",true,true,4],["C",true,true,4],["D",false,true,4]
]);
assert(blinking.screen.grid[0].slice(3).every(c=>!c.blink&&!c.underline&&c.bg===4));
console.log("APKC_TERMINAL_SGR_BLINK_SAVE_RESTORE_AND_ERASE_OK");

// Nonspacing/enclosing marks belong to the immediately printed cell, not to the cursor.
const combining=new TerminalModel(5,3);
send("\x1b[31;1me",combining);
const mark=new TextEncoder().encode("\u0301");
combining.write(mark.slice(0,1));
assert.equal(combining.screen.x,1);
combining.write(mark.slice(1));
assert.deepEqual([combining.screen.grid[0][0].ch,combining.screen.grid[0][0].fg,
  combining.screen.grid[0][0].bold,combining.screen.x],["e\u0301",1,true,1]);
send("\x1b[2bZ",combining);
assert.deepEqual(combining.screen.grid[0].slice(0,4).map(c=>c.ch),["e\u0301","e\u0301","e\u0301","Z"]);
send("a\u0300",combining);
assert.deepEqual([combining.screen.x,combining.screen.y,combining.screen.wrap,combining.screen.grid[0][4].ch],[4,0,true,"a\u0300"]);
send("Y",combining);
assert.deepEqual([combining.screen.x,combining.screen.y,combining.screen.grid[1][0].ch],[1,1,"Y"]);
send("\x1b[1;1H\u0301\x1b[2;1H\x1b[2K\u0301",combining);
assert.equal(combining.screen.grid[0][0].ch,"e\u0301","motion cannot append to a previous location");
assert.equal(combining.screen.grid[1][0].ch," ","erase cannot revive a former base");
send("b\u20dd\u0301\u0300\u0302\u0303\u0304",combining);
assert.equal(combining.screen.grid[1][0].ch,"b\u20dd\u0301\u0300\u0302","at most four marks, including Me");
send("\x1b[?1049h\u0301Q\x1b[?1049l\u0301",combining);
assert.equal(combining.screen.grid[1][0].ch,"b\u20dd\u0301\u0300\u0302","cannot cross screen switches");
send("\x1b[3;1H1\ufe0f\u20e3",combining);
assert.deepEqual([combining.screen.grid[2][0].ch,combining.screen.x],["1",1],"skip emoji presentation marks without adding cells");
combining.resize(6,3);
send("\u0301",combining);
assert.equal(combining.screen.grid[2][0].ch,"1","resize invalidates attachment");
send("\r\n\u0301",combining);
assert.equal(combining.screen.grid[2][0].ch," ","linefeed clears the anchor even at scrolling margins");
console.log("APKC_TERMINAL_COMBINING_MARKS_BOUNDED_UTF8_REP_WRAP_ERASE_AND_CURSOR_OK");

// Scrollback has its own plain-text ring: main full-height natural output only.
const history=new TerminalModel(8,3);
send("first\r\n\x1b[8mSECRET\x1b[28m\r\nthird\r\nfourth\r\n",history);
assert.deepEqual(history.previousOutput(),["first",""],"concealed data is never archived");
const prior=history.previousOutput();
send("\x1b[2S\x1b[2T\x1b[1;1H\x1b[1M\x1b[1L",history);
assert.deepEqual(history.previousOutput(),prior,"CSI scroll and insert/delete are not natural output");
send("\x1b[2;3r\x1b[3;1Hpartial\r\npartial\r\n",history);
assert.deepEqual(history.previousOutput(),prior,"no capture in partial-height scrolling region");
send("\x1b[?1049hALT\r\nALT\r\nALT\r\nALT\r\n\x1b[3J\x1b[?1049l",history);
assert.deepEqual(history.previousOutput(),prior,"alternate output and its ED3 cannot change main scrollback");
send("\x1b[3J",history);
assert.deepEqual(history.previousOutput(),[],"ED3 clears only scrollback");
assert(history.screen.grid.flat().some(c=>c.ch==="p"),"ED3 does not erase current text");
const capped=new TerminalModel(10,2);
for(let i=0;i<180;i++)send("L"+String(i).padStart(3,"0")+"\r\n",capped);
assert.deepEqual([capped.previousOutput().length,capped.previousOutput()[0],capped.previousOutput().at(-1)],[160,"L019","L178"]);
capped.finish();
assert.equal(capped.previousOutput().length,160,"finish leaves history selectable");
send("\x1bc",capped);
assert.deepEqual(capped.previousOutput(),[],"RIS clears the ring");
const wrappingHistory=new TerminalModel(4,2);
send("ABCDEFGHX",wrappingHistory);
assert.deepEqual(wrappingHistory.previousOutput(),["ABCD"],"printing past the right margin is captured");
wrappingHistory.clearScrollback();
assert.deepEqual(wrappingHistory.previousOutput(),[]);
console.log("APKC_TERMINAL_SCROLLBACK_MAIN_NATURAL_REDACTED_LIMIT_CLEAR_AND_EXIT_OK");

const tputArchive=(term,cap)=>execFileSync("tput",["-T",term,cap]).toString();
const vt220Ind=tputArchive("vt220","ind"), xtermNel=tputArchive("xterm-256color","nel");
assert.deepEqual([vt220Ind,xtermNel],["\x1bD","\x1bE"]);
for(const [advance,column] of [[vt220Ind,3],[xtermNel,0],["\u0084",3],["\u0085",0],
    ["\n",3],["\v",3],["\f",3]]){
  const h=new TerminalModel(10,3);
  send("HEAD\r\nMIDDLE\r\nEND",h);
  assert.deepEqual(h.previousOutput(),[],"moving within the page has not scrolled");
  for(const byte of advance)send(byte,h);
  assert.deepEqual(h.previousOutput(),["HEAD"],`archive lost for ${JSON.stringify(advance)}`);
  assert.deepEqual([h.screen.y,h.screen.x],[2,column]);
  assert.deepEqual([row(0,h).trimEnd(),row(1,h).trimEnd()],["MIDDLE","END"]);
  send("\x1b[2;3r\x1b[3;2H"+advance,h);
  assert.deepEqual(h.previousOutput(),["HEAD"],"partial screen does not become history");
  send("\x1b[?1049h\x1b[r\x1b[3;2H"+advance+"\x1b[?1049l",h);
  assert.deepEqual(h.previousOutput(),["HEAD"],"alternate screen does not become history");
}
console.log("APKC_TERMINAL_REAL_NCURSES_INDEX_NEXTLINE_AND_VERTICAL_FEEDS_ARCHIVE_OK");


const legacy=new TerminalModel(8,4);
send("MAIN\x1b[31m\x1b7\x1b[?4",legacy);send("7hALT",legacy);
assert.equal(row(0,legacy).trim(),"ALT");
assert.deepEqual(send("\x1b[?47$p\x1b[?1049$p",legacy),["\x1b[?47;1$y","\x1b[?1049;2$y"]);
send("\x1b[?47h\x1b[?1049l",legacy);
assert.equal(row(0,legacy).trim(),"ALT");
send("\x1b[?47l\x1b8!",legacy);
assert.equal(row(0,legacy).trim(),"MAIN!");
assert.equal(legacy.screen.grid[0][4].fg,1);
legacy.resize(6,3);
send("\x1b[?47h",legacy);
assert.equal(row(0,legacy),"ALT   ");
assert.equal(legacy.screen.grid.length,3);
send("\x1b[?47l\x1b[?1049hFRESH\x1b[?1049l\x1b[?47h",legacy);
assert.equal(row(0,legacy).trim(),"");
send("OTHER\x1b[?47l\x1bc\x1b[?47h",legacy);
assert.equal(row(0,legacy).trim(),"");
console.log("APKC_TERMINAL_LEGACY_ALT_PAGE_RETAIN_RESIZE_ISOLATE_RESET_OK");

const identify=new TerminalModel(8,4);
const basic="\x1b[?1;0c";
send("\x1b[31mMARK",identify);
assert.deepEqual(send("\x1b",identify),[]);
assert.deepEqual(send("Z\x1b[c\x1b[0c",identify),[basic,basic,basic]);
assert.deepEqual(send("\x1b[?1;0c\x1b[>c\x1b[=c\x1b[1c\x1b[;c\x1b[00c\x1b[0;0c\x1b)Z\x1b[\x18c",identify),[]);
assert.equal(row(0,identify),"MARKc   ");
assert.equal(identify.screen.grid[0][4].fg,1);
const burst=send("\x1b[c\x1b[5n".repeat(MAX_DSR_BURST),identify);
assert.deepEqual(burst,Array.from({length:MAX_DSR_BURST},(_,i)=>i%2?"\x1b[0n":basic));
console.log("APKC_TERMINAL_DA1_DECID_STATIC_NO_ECHO_AND_SHARED_BOUND_OK");

const focusMode=new TerminalModel(8,4);
assert.deepEqual(send("\x1b[?1004$p",focusMode),["\x1b[?1004;2$y"]);
assert.deepEqual(send("\x1b[?10",focusMode),[]);
assert.deepEqual(send("04h\x1b[?1004$p",focusMode),["\x1b[?1004;1$y"]);
assert.deepEqual(send("\x1b[?1049h\x1b[?1049l\x1b[?1004$p",focusMode),["\x1b[?1004;1$y"]);
assert.deepEqual(send("\x1b[?1004l\x1b[?1004$p",focusMode),["\x1b[?1004;2$y"]);
assert.deepEqual(send("\x1b[?1004h\x1bc\x1b[?1004$p",focusMode),["\x1b[?1004;2$y"]);
console.log("APKC_TERMINAL_FOCUS_REPORTING_MODE_SPLIT_QUERY_AND_RIS_OK");

const mouseMode=new TerminalModel(8,4);
assert.equal(mouseMode.sgrMouseButtons,false);
assert.deepEqual(send("\x1b[?1000$p\x1b[?1006$p",mouseMode),["\x1b[?1000;2$y","\x1b[?1006;2$y"]);
send("\x1b[?1006;10",mouseMode);
assert.equal(mouseMode.sgrMouseButtons,false);
send("00h",mouseMode);
assert.equal(mouseMode.sgrMouseButtons,true);
const priorMouseVersion=mouseMode.mouseModeVersion;
send("\x1b[?1006;1000h",mouseMode);
assert.equal(mouseMode.mouseModeVersion,priorMouseVersion,"idempotent mode setup retains active browser press");
send("\x1b[?1000l\x1b[?1000h",mouseMode);
assert.equal(mouseMode.sgrMouseButtons,true);
assert.equal(mouseMode.mouseModeVersion,priorMouseVersion+2,"disable then enable invalidates active browser press");
send("\x1b[?1006l",mouseMode);
assert.equal(mouseMode.sgrMouseButtons,false,"normal tracking without SGR does not use the SGR encoding");
assert.equal(mouseMode.classicMouseButtons,true);
send("\x1b[?1006h\x1bc",mouseMode);
assert.equal(mouseMode.sgrMouseButtons,false,"RIS clears guest subscription");
console.log("APKC_TERMINAL_SGR_MOUSE_SPLIT_MODES_QUERY_AND_RESET_OK");


// Cell motion is distinct from button-only mode and from the SGR wire encoding.
assert.deepEqual(send("\x1b[?1002h\x1b[?1002$p",mouseMode),["\x1b[?1002;1$y"]);
assert.equal(mouseMode.sgrMouseDrag,false,"do not report motion without SGR");
send("\x1b[?1006h",mouseMode);
assert.equal(mouseMode.sgrMouseDrag,true);
const dragVersion=mouseMode.mouseModeVersion;
send("\x1b[?1000l",mouseMode);
assert.equal(mouseMode.mouseModeVersion,dragVersion,"resetting an inactive mode keeps ownership");
assert.deepEqual(send("\x1b[?1000h\x1b[?1002$p",mouseMode),["\x1b[?1002;2$y"]);
assert.equal(mouseMode.sgrMouseButtons,true);
assert.equal(mouseMode.sgrMouseDrag,false);
assert.equal(mouseMode.mouseModeVersion,dragVersion+1);
send("\x1b[?1002h\x1b[?1003h",mouseMode);
assert.equal(mouseMode.sgrMouseButtons,true);
assert.equal(mouseMode.sgrMouseHover,true);
assert.equal(mouseMode.sgrMouseDrag,true);
assert.deepEqual(send("\x1b[?1003$p\x1b[?1002$p",mouseMode),["\x1b[?1003;1$y","\x1b[?1002;2$y"]);
send("\x1b[?1003l",mouseMode);
assert.equal(mouseMode.sgrMouseHover,false);
send("\x1b[?1003h\x1b[?1006l",mouseMode);
assert.equal(mouseMode.sgrMouseHover,false,"do not send hover without SGR negotiation");
send("\x1b[?1002h\x1bc",mouseMode);
assert.equal(mouseMode.sgrMouseDrag,false);
console.log("APKC_TERMINAL_CELL_MOTION_NEGOTIATION_EXCLUSIVE_AND_RESET_OK");
const classicMode=new TerminalModel(240,80);
send("\x1b[?1000h",classicMode);
assert.equal(classicMode.classicMouseButtons,true);
assert.equal(classicMode.mouseButtons,true);
const classicVersion=classicMode.mouseModeVersion;
send("\x1b[?1000h",classicMode);
assert.equal(classicMode.mouseModeVersion,classicVersion);
for(const unsupported of [1015,1016]){
  send(`\x1b[?${unsupported}h`,classicMode);
  assert.equal(classicMode.mouseButtons,false);
  const v=classicMode.mouseModeVersion;
  send("\x1b[?1006l",classicMode);
  assert.equal(classicMode.mouseModeVersion,v,"reset inactive SGR must preserve unsupported encoding");
  send(`\x1b[?${unsupported}l`,classicMode);
  assert.equal(classicMode.classicMouseButtons,true);
}
send("\x1b[?1005h\x1b[?1006h",classicMode);
assert.equal(classicMode.sgrMouseButtons,true);
assert.equal(classicMode.classicMouseButtons,false);
send("\x1b[?1006l",classicMode);
assert.equal(classicMode.classicMouseButtons,true);
send("\x1b[?1002h",classicMode);
assert.equal(classicMode.mouseButtons,false,"unsupported classic motion mode remains silent");
send("\x1b[?1000h\x1b[?1016h\x1bc\x1b[?1000h",classicMode);
assert.equal(classicMode.classicMouseButtons,true,"RIS clears unsupported encoding");
assert.deepEqual(encodeMouseReport(0,[5,4],false,0),Uint8Array.of(27,91,77,32,37,36));
assert.deepEqual(encodeMouseReport(16,[223,80],true,0),Uint8Array.of(27,91,77,51,255,112));
assert.deepEqual(encodeMouseReport(64,[200,2],false,0),Uint8Array.of(27,91,77,96,232,34));
assert.equal(encodeMouseReport(0,[224,1],false,0),null,"classic byte limit cannot wrap");
assert.deepEqual(encodeMouseReport(0,[240,80],false,1006),e.encode("\x1b[<0;240;80M"));
console.log("APKC_TERMINAL_CLASSIC_MOUSE_RAW_BYTES_AND_ENCODING_ISOLATION_OK");
const utf8Mouse=new TerminalModel(240,80);
send("\x1b[?1000;1005h",utf8Mouse);
assert.deepEqual(send("\x1b[?1005$p\x1b[?1006$p",utf8Mouse),["\x1b[?1005;1$y","\x1b[?1006;2$y"]);
assert.equal(utf8Mouse.mouseButtons,true);
assert.equal(utf8Mouse.utf8MouseButtons,true);
assert.equal(utf8Mouse.classicMouseButtons,false);
assert.equal(utf8Mouse.mouseDrag,false);
assert.equal(utf8Mouse.mouseHover,false);
const utf8Version=utf8Mouse.mouseModeVersion;
send("\x1b[?1006l\x1b[?1015l\x1b[?1005h",utf8Mouse);
assert.equal(utf8Mouse.mouseModeVersion,utf8Version,"resetting inactive or selecting same encoding is idempotent");
send("\x1b[?1002h",utf8Mouse);assert.equal(utf8Mouse.mouseDrag,true);assert.equal(utf8Mouse.mouseHover,false);
send("\x1b[?1003h",utf8Mouse);assert.equal(utf8Mouse.mouseHover,true);
send("\x1b[?1006h",utf8Mouse);assert.equal(utf8Mouse.sgrMouseButtons,true);assert.equal(utf8Mouse.mouseUtf8,false);
send("\x1b[?1016h\x1b[?1005l",utf8Mouse);assert.equal(utf8Mouse.mouseButtons,false);
send("\x1b[?1005h",utf8Mouse);assert.equal(utf8Mouse.utf8MouseButtons,true);
send("\x1bc",utf8Mouse);assert.equal(utf8Mouse.mouseUtf8,false);assert.equal(utf8Mouse.mouseButtons,false);
assert.deepEqual(encodeMouseReport(0,[230,4],false,1005),e.encode("\x1b[M "+String.fromCodePoint(262)+"$"));
assert.deepEqual(encodeMouseReport(0,[240,80],true,1005),e.encode("\x1b[M#"+String.fromCodePoint(272)+"p"));
assert.deepEqual(encodeMouseReport(32,[231,4],false,1005),e.encode("\x1b[M@"+String.fromCodePoint(263)+"$"));
assert.equal(encodeMouseReport(0,[241,1],false,1005),null);
assert.equal(encodeMouseReport(0,[5,4],false,1015),null);
assert.equal(encodeMouseReport(0,[5,4],false,1016),null);
console.log("APKC_TERMINAL_UTF8_MOUSE_COORDINATES_AND_EXCLUSIVE_MODE_OK");



// Modified xterm navigation never drops the modifier or falls into C0.
for(const applicationCursor of [false,true]){
  for(const [event,expected] of [
    [{key:"ArrowLeft",code:"ArrowLeft",shiftKey:true},"\x1b[1;2D"],
    [{key:"ArrowUp",code:"ArrowUp",ctrlKey:true},"\x1b[1;5A"],
    [{key:"Home",code:"Home",ctrlKey:true,shiftKey:true},"\x1b[1;6H"],
    [{key:"End",code:"End",shiftKey:true},"\x1b[1;2F"],
    [{key:"Insert",code:"Insert",ctrlKey:true},"\x1b[2;5~"],
    [{key:"Delete",code:"Delete",ctrlKey:true,shiftKey:true},"\x1b[3;6~"],
    [{key:"PageUp",code:"PageUp",shiftKey:true},"\x1b[5;2~"],
    [{key:"PageDown",code:"PageDown",ctrlKey:true},"\x1b[6;5~"],
  ])assert.deepEqual(encodeKey(event,applicationCursor),e.encode(expected));
}
assert.equal(encodeKey({key:"ArrowLeft",code:"ArrowLeft",altKey:true}),null);
assert.equal(encodeKey({key:"ArrowLeft",code:"ArrowLeft",metaKey:true,ctrlKey:true}),null);
assert.equal(encodeKey({key:"ArrowLeft",code:"ArrowLeft",isComposing:true,shiftKey:true}),null);
assert.equal(encodeKey({key:"ArrowLeft",code:"Numpad4",ctrlKey:true},true,true),null);
console.log("APKC_TERMINAL_XTERM_MODIFIED_NAVIGATION_RETAINS_MODIFIERS_AND_OWNERSHIP_OK");

// System ncurses xterm terminfo is an independent oracle for each wire key.
for(const [shiftKey,ctrlKey,offset] of [[false,false,0],[true,false,12],[false,true,24],[true,true,36]])
  for(let i=1;i<=12;i++){
    const expected=execFileSync("tput",["-T","xterm-256color","kf"+(i+offset)]);
    for(const cursor of [false,true])
      assert.deepEqual(Buffer.from(encodeKey({key:"F"+i,shiftKey,ctrlKey},cursor)),expected);
  }
for(let i=13;i<=24;i++){
  const expected=execFileSync("tput",["-T","xterm-256color","kf"+i]);
  for(const cursor of [false,true])
    assert.deepEqual(Buffer.from(encodeKey({key:"F"+i,code:"F"+i},cursor)),expected);
}
for(const event of [{key:"F25"},{key:"F13",shiftKey:true},{key:"F13",ctrlKey:true},
  {key:"F13",altKey:true},{key:"F13",metaKey:true},{key:"F13",isComposing:true},
  {key:"F2",altKey:true},{key:"F2",metaKey:true},{key:"F2",isComposing:true}])
  assert.equal(encodeKey(event),null);
console.log("APKC_TERMINAL_NCURSES_FUNCTION_KEYS_AND_EXTENDED_HARDWARE_ALIASES_OK");

const decVirtual=new TerminalModel(8,8);
const decWrite=value=>send(value,decVirtual);
decWrite("\x1b[4;3HMAIN");
assert.deepEqual(decWrite("\x1b[?6n\x1b[6n\x1b[5n"),
  ["\x1b[?4;7R","\x1b[4;7R","\x1b[0n"]);
decWrite("\x1b[?47hSAVED\x1b[?47l\x1b[?1047h");
assert.equal(row(0,decVirtual),"SAVED   ","1047 selects the existing alternate page");
decWrite("\x1b[?1049l"); assert.equal(row(0,decVirtual),"SAVED   ","unmatched reset stays inert");
assert.deepEqual(decWrite("\x1b[3;7r\x1b[?6h\x1b[2;4H\x1b[?6n\x1b[?1047$p\x1b[?1047l\x1b[?6n\x1b[?1047$p"),
  ["\x1b[?2;4R","\x1b[?1047;1$y","\x1b[?4;7R","\x1b[?1047;2$y"]);
assert.equal(row(3,decVirtual),"  MAIN  ");
decWrite("\x1b[?47h");
assert.equal(row(0,decVirtual),"        ","1047 exits without retaining old alternate contents");
assert.equal(decVirtual.screen.images.length,0);
decWrite("\x1b[?47l");
assert.deepEqual(decWrite("\x1b[?6;1n\x1b[?15n\x1b[?85n"),[],"no other private status admitted");
assert.equal(decWrite("\x1b[?6n\x1b[5n".repeat(16)).length,MAX_DSR_BURST);
console.log("APKC_TERMINAL_XTERM_PRIVATE_CPR_AND_1047_LOCAL_BUFFER_OK");

const horiz=new TerminalModel(8,5);
send("\x1b[1;1HTOP\x1b[2;1Habcdefgh\x1b[3;1H12345678\x1b[4;1HABCDEFGH\x1b[5;1HBOTTOM",horiz);
send("\x1b[2;4r\x1b[?6h\x1b[2;4H\x1b[44m\x1b[2 ",horiz);
send("@",horiz);
assert.deepEqual(Array.from({length:5},(_,i)=>row(i,horiz)),["TOP     ","cdefgh  ","345678  ","CDEFGH  ","BOTTOM  "]);
assert.deepEqual(send("\x1b[6n",horiz),["\x1b[2;4R"]);
assert.equal(horiz.screen.grid[2][7].bg,4);
send("\x1b[ A",horiz);
assert.equal(row(2,horiz)," 345678 ");
assert.equal(horiz.screen.grid[2][0].bg,4);
for(const seq of ["\x1b[?2 @","\x1b[1;2 @","\x1b[2  @","\x1b[00001 @"])send(seq,horiz);
assert.equal(row(2,horiz)," 345678 ");
send("\x1b[?1049h\x1b[1;1HXYZ\x1b[0 @",horiz);
assert.equal(row(0,horiz),"YZ      ");
send("\x1b[?1049l",horiz);
assert.equal(row(2,horiz)," 345678 ");
send("\x1b[9999 @",horiz);
assert.equal(row(2,horiz),"        ");
assert.equal(row(0,horiz),"TOP     ");
const large=new TerminalModel(240,80);
send("\x1b[1;1H0123456789"+"\x1b[1 @".repeat(10),large);
assert.equal(row(0,large).slice(0,2),"89","horizontal scroll shares bounded per-chunk work");
console.log("APKC_TERMINAL_ECMA_HORIZONTAL_SCROLL_REGIONS_BCE_AND_BUDGET_OK");

{
  const model=new TerminalModel(18,6);
  const q=value=>"\x1bP$q"+value+"\x1b\\";
  const report=value=>"\x1bP1$r"+value+"\x1b\\";
  const invalid="\x1bP0$r\x1b\\";
  assert.deepEqual(send("\x1bP$",model),[]);
  assert.deepEqual(send("qr\x1b",model),[]);
  assert.deepEqual(send("\\\x1b[2;5r\x1b[6 q\x1b[1\"q"+q("r")+q(" q")+q('"q')+q("m")+q("s")+q("unknown"),model),
    [report("1;6r"),report("2;5r"),report("6 q"),report('1"q'),report("0m"),report("1;18s"),invalid]);
  assert.deepEqual(send("\x1b[?1049h"+q("r")+q('"q')+"\x1b[?1049l"+q("r")+q('"q'),model),
    [report("1;6r"),report('0"q'),report("2;5r"),report('1"q')]);
  assert.deepEqual(send("\x1bP$qr\x18safe"+q("https://".repeat(8))+"\x1bP$q\x1b?rr\x1b\\",model),[]);
  assert.match(row(0,model),/safe/);
  assert.deepEqual(send("\u0090$q q\u009c"+q("r").repeat(20),model),
    [report("6 q"),...Array(MAX_DSR_BURST-1).fill(report("2;5r"))]);
  assert.deepEqual(send(q("r")+"\x1b[5n",model),[report("2;5r"),"\x1b[0n"]);
  console.log("APKC_TERMINAL_DECRQSS_BOUNDED_LOCAL_STATE_AND_NO_ECHO_OK");
}

{
  const b=new TerminalModel(18,6);
  assert.deepEqual(send("\x1b[4;8H\x1b[2j\x1b[1k\x1b[6n",b),["\x1b[3;6R"]);
  assert.deepEqual(send("\x1b[0j\x1b[k\x1b[6n",b),["\x1b[2;5R"]);
  assert.deepEqual(send("\x1b[?j\x1b[1;2k\x1b[ 2j\x1b[6n",b),["\x1b[2;5R"]);
  assert.deepEqual(send("\u009b9999j\x1b[9999k\x1b[6n",b),["\x1b[1;1R"]);
  console.log("APKC_TERMINAL_ECMA_BACKWARD_RELATIVE_CURSOR_OK");
}

{
  const b=new TerminalModel(18,6);
  const q="\x1b[?1007$p";
  assert.deepEqual(send(q+"\x1b[?1007h"+q,b),["\x1b[?1007;2$y","\x1b[?1007;1$y"]);
  assert.deepEqual(send("\x1b[?1049h"+q+"\x1b[?1049l"+q+"\x1b[?1007l"+q,b),
    ["\x1b[?1007;1$y","\x1b[?1007;1$y","\x1b[?1007;2$y"]);
  assert.deepEqual(send("\x1b[?1007h\x1bc"+q,b),["\x1b[?1007;2$y"]);
  console.log("APKC_TERMINAL_ALTERNATE_SCROLL_MODE_QUERY_AND_RESET_OK");
}

{
  const altGraph={ctrlKey:true,altKey:true,getModifierState:name=>name==="AltGraph"};
  for(const key of ["@", "€", "ł", "𐐀"])
    assert.deepEqual(encodeKey({...altGraph,key}),new TextEncoder().encode(key));
  for(const key of ["AltGraph","Dead","Enter","ArrowDown","F1","\x1b","\u009b","\ud800"])
    assert.equal(encodeKey({...altGraph,key}),null);
  for(const extra of [{metaKey:true},{isComposing:true},{keyCode:229},{getModifierState:()=>false}])
    assert.equal(encodeKey({...altGraph,key:"@",...extra}),null);
  assert.deepEqual(encodeKey({key:"c",ctrlKey:true}),Uint8Array.of(3));
  console.log("APKC_TERMINAL_ALTGRAPH_PRINTABLE_ONLY_AND_NO_CTRL_ALT_GUESS_OK");
}

{
  const w=new TerminalModel(8,4);
  const chars="日本𠀀Ａ🙂각Ａ･·e\u0301";
  // libc C.utf8 wcwidth independently gives 2,2,2,2,2,2,2,1,1,1,0.
  const delta=[2,2,2,2,2,2,2,1,1,1,0];
  let total=0;
  const probe=new TerminalModel(40,3);
  for(const [i,ch] of [...chars].entries()){
    send(ch,probe);total+=delta[i];
    assert.equal(probe.screen.x,total);
  }
  const cells=(r=0)=>w.screen.grid[r].map(c=>c.ch);
  const init=()=>{w.reset();send("a漢Ω字Z",w);};
  init();
  assert.deepEqual(cells(),["a","漢","","Ω","字","","Z"," "]);
  send("\x1b[1;3Hx",w); // overwrite only the continuation
  assert.deepEqual(cells(),["a"," ","x","Ω","字","","Z"," "]);
  init();send("\x1b[1;3H\x1b[@",w);
  assert.deepEqual(cells(),["a"," "," "," ","Ω","字","","Z"]);
  init();send("\x1b[1;3H\x1b[P",w);
  assert.deepEqual(cells(),["a"," ","Ω","字","","Z"," "," "]);
  init();send("\x1b[1;3H\x1b[X\x1b[1;5H\x1b[K",w);
  assert.deepEqual(cells(),["a"," "," ","Ω"," "," "," "," "]);
  w.reset();send("\x1b[1\"q漢\x1b[0\"q字\x1b[1;2H\x1b[?0K",w);
  assert.deepEqual(cells().slice(0,4),["漢",""," "," "]);
  w.reset();send("a漢Ω字Z\x1b[1;3;1;5;1;2;1;1$v",w); // neither clipped source half is copied
  assert.deepEqual(cells(1).slice(0,3),[" ","Ω"," "]);
  w.reset();send("a漢Ω字Z\x1b[1;2;1;3;1;2;1;1$v",w);
  assert.deepEqual(cells(1).slice(0,2),["漢",""]);
  w.reset();send("漢\u20dd\x1b[b",w);
  assert.deepEqual(cells().slice(0,4),["漢\u20dd","","漢\u20dd",""]);
  w.reset();send("\x1b[1;8H漢",w);
  assert.deepEqual([w.screen.y,w.screen.x,...cells(1).slice(0,2)],[1,2,"漢",""]);
  w.reset();send("\x1b[1;7H漢",w);
  assert.deepEqual([w.screen.y,w.screen.x,w.screen.wrap],[0,7,true]);
  w.resize(7,4);
  assert.equal(cells()[6]," ");
  const edge=new TerminalModel(1,1);
  send("漢",edge);
  assert.equal(edge.screen.grid[0][0].ch,"\ufffd");
  console.log("APKC_TERMINAL_WIDE_UNICODE_CURSOR_WRAP_AND_ATOMIC_ROW_EDIT_OK");
}

{
  const b=new TerminalModel(18,6),q="\x1b[?2026$p";
  assert.deepEqual(send(q+"\x1b[?2026h"+q+"T\x1b[6n",b),
    ["\x1b[?2026;2$y","\x1b[?2026;1$y","\x1b[1;2R"]);
  assert.ok(row(0,b).startsWith("T"),"model keeps consuming live data while view holds");
  assert.deepEqual(send("\x1b[?2026l"+q+"\x1b[?2026h\x1bc"+q,b),
    ["\x1b[?2026;2$y","\x1b[?2026;2$y"]);
  console.log("APKC_TERMINAL_SYNCHRONIZED_OUTPUT_RECOGNIZED_AND_LIVE_MODEL_OK");
}

{
  const b=new TerminalModel(16,4), os=(n,body="?",end="\x1b\\")=>"\x1b]"+n+";"+body+end;
  const rgb=(n,text,end="\x1b\\")=>os(n,"rgb:"+text,end);
  const fg="e4e4/e9e9/f0f0",bg="1010/1515/1d1d";
  assert.deepEqual(send("\x1b]1",b),[]);
  assert.deepEqual(send("0;?",b),[]);
  assert.deepEqual(send("\x1b\\"+os(11,"?","\x07"),b),[rgb(10,fg),rgb(11,bg,"\x07")]);
  assert.deepEqual(send("\x1b[?5h"+os(10)+os(11)+os(13)+os(11,"#fffffZ")+os(10,"?;?;?;?"),b),[rgb(10,bg),rgb(11,fg)]);
  assert.deepEqual(send("\u009d11;?\u009c"+os(11,"?\x18")+os(52,"c;?"),b),[rgb(11,fg)]);
  assert.deepEqual(send("\x1bc"+os(11).repeat(10),b),Array(MAX_DSR_BURST).fill(rgb(11,bg)));
  console.log("APKC_TERMINAL_OSC_DEFAULT_COLORS_EXACT_QUERY_AND_BOUNDED_OK");
}

{
  const b=new TerminalModel(18,6),q="\x1bP$qm\x1b\\";
  send("\x1b[1;2;3;5;7;8;9;53;4:5m\x1b[38:2:255:128:169;48:2:246:147:198;58:2:203:252:250m",b);
  const saved={...b.attr};
  const [reply]=send(q,b);
  assert.equal(reply,"\x1bP1$r0;1;2;3;5;7;8;9;53;4:5;38:2:255:128:169;48:2:246:147:198;58:2:203:252:250m\x1b\\");
  const sgr=reply.slice(5,-2);
  send("\x1b[0m\x1b["+sgr,b);
  assert.deepEqual(b.attr,saved,"one bounded SGR command can replay maximum response");
  send("\x1b[?1049h",b);
  assert.deepEqual(send(q,b),["\x1bP1$r0m\x1b\\"]);
  send("\x1b[?1049l",b);
  assert.deepEqual(send(q,b),[reply]);
  send("\x1b["+"0".repeat(49)+"2J\x1b[0mKEEP\x1b["+"0".repeat(49)+"2J",b);
  assert.match(row(0,b),/KEEP/,"extra SGR recovery allowance never applies to other CSI commands");
  assert.deepEqual(send("\x1b["+"0".repeat(97)+"m"+q,b),["\x1bP1$r0m\x1b\\"]);
  console.log("APKC_TERMINAL_DECRQSS_SGR_MAXIMUM_ROUNDTRIP_AND_CSI_BOUNDS_OK");
}

{
  const b=new TerminalModel(24,4);
  assert.deepEqual(send("\x1b(0q\x1b(",b),[]);
  send("A#q\x1b7\x1b(B#",b);
  assert.match(row(0,b),/^─£q#/);
  send("\x1b8\x1b[b",b);
  // Cursor restoration applies UK without making REP replay a bogus ESC byte.
  send("#\x1b)A\x1b(B\x0e#q\x0f#\x1b*A\x1bN#q",b);
  assert.match(row(0,b),/^─£q££q#£q/);
  send("\x1b[?1049h#\x1b[?1049l\x1bc#",b);
  assert.match(row(0,b),/^#/);
  console.log("APKC_TERMINAL_DEC_UK_DESIGNATION_REPLACES_ACS_AND_IS_BANKED_OK");
}

{
  const b=new TerminalModel(18,10);
  const commands="\x1b[3;6r\x1b[?6l"
    +"\x1b[4;7H\x1b[99A\x1b[6n\x1b[99B\x1b[6n"
    +"\x1b[1;2H\x1b[99B\x1b[6n\x1b[10;2H\x1b[99A\x1b[6n"
    +"\x1b[2;3H\x1b[99A\x1b[6n\x1b[9;3H\x1b[99B\x1b[6n"
    +"\x1b[4;5H\x1b[99E\x1b[6n\x1b[99F\x1b[6n";
  assert.deepEqual(send(commands,b),["\x1b[3;7R","\x1b[6;7R",
    "\x1b[6;2R","\x1b[3;2R","\x1b[1;3R","\x1b[10;3R","\x1b[6;1R","\x1b[3;1R"]);
  assert.deepEqual(send("\x1b[?6h\x1b[2;4H\x1b[99A\x1b[6n\x1b[99B\x1b[6n",b),["\x1b[1;4R","\x1b[4;4R"]);
  assert.deepEqual(send("\x1b[?6l\x1b[4;4H\x1b[99e\x1b[6n",b),["\x1b[10;4R"],"VPR still follows DECOM/addressing rather than CUD");
  console.log("APKC_TERMINAL_RELATIVE_VERTICAL_RESPECTS_FAR_MARGIN_WITHOUT_DECOM_OK");
}

{
  const indexed=new TerminalModel(8,4);
  const report=(n,rgb,end="\x07")=>`\x1b]4;${n};rgb:${rgb}${end}`;
  assert.deepEqual(send("\x1b]4;1;?;16;?;231;?;255;?\x07",indexed),[
    report(1,"e0e0/5b5b/6262"),report(16,"0000/0000/0000"),
    report(231,"ffff/ffff/ffff"),report(255,"eeee/eeee/eeee")]);
  assert.deepEqual(send("\x1b[?5h\x1b]4;0;?;15;?\x1b",indexed),[]);
  assert.deepEqual(send("\\",indexed),[report(0,"cbcb/d5d5/dfdf","\x1b\\"),report(15,"6969/7777/8a8a","\x1b\\")]);
  for(const malformed of ["1;?;256;?","1;?;0;#00800Z","1;?;","1;??","1;\x18?","0000;?",
      Array(9).fill("255;?").join(";")])assert.deepEqual(send("\x1b]4;"+malformed+"\x07",indexed),[]);
  assert.deepEqual(send("\x1b[5n".repeat(7)+"\x1b]4;1;?;2;?\x07",indexed),
    [...Array(7).fill("\x1b[0n"),report(1,"e0e0/5b5b/6262")]);
  console.log("APKC_TERMINAL_OSC4_BOUNDED_SHARED_VIRTUAL_PALETTE_OK");
}

{
  const tabs=new TerminalModel(20,4);
  const ctc=s=>send(s,tabs);
  assert.deepEqual(ctc("\x1b[2;5H\x1b[5;0W\x1b[6n\r\tA"),["\x1b[2;5R"],"CTC does not move the cursor");
  assert.equal(row(1,tabs),"    A               ","clear then set aligns the next tab");
  ctc("\x1b[1;10H\x1b[W\r\tB\tC");
  assert.equal(row(0,tabs),"    B    C          ","omitted parameter sets a stop");
  ctc("\x1b[2;5H\x1b[2W\r\tD");
  assert.equal(row(1,tabs),"    A    D          ","clear removes only the selected stop");
  ctc("\x1b[0;5W\x1b[?5W\r\tE");
  assert.equal(row(1,tabs),"    A   ED          ","standard clear/set order and DECST8C remain independent");
  for(const invalid of ["5;1","5;3","5;4","5;6","5;",";5","5:0","99999"])
    assert.deepEqual(ctc("\x1b["+invalid+"W\r\t\x1b[6n"),["\x1b[2;9R"],"unsupported command is atomic: "+invalid);
  ctc("\x1b[5W\x1b[1;7H\x1b");
  ctc("[W\x1b[?1049h\t");
  assert.deepEqual(ctc("\x1b[6n"),["\x1b[1;7R"],"custom tab is shared with the alternate page");
  ctc("\x1b[?1049l\x1bc\t");
  assert.deepEqual(ctc("\x1b[6n"),["\x1b[1;9R"],"RIS restores default stops");
  console.log("APKC_TERMINAL_ECMA_CTC_CHARACTER_STOPS_ATOMIC_ORDER_AND_RESET_OK");
}

const decCache=new TerminalModel(8,4), cache=value=>send(value,decCache);
const savedKeys=execFileSync("tput",["-T","xterm-256color","smkx"]).toString();
const normalKeys=execFileSync("tput",["-T","xterm-256color","rmkx"]).toString();
cache(savedKeys+"\x1b[?1;25;66;1049s"+normalKeys+"\x1b[?25l");
assert.deepEqual(cache("\x1b[?25r\x1b[?1$p\x1b[?25$p"),["\x1b[?1;2$y","\x1b[?25;1$y"]);
cache("\x1b[?1;66;1049r");
assert.equal(decCache.applicationCursor,true);
assert.equal(decCache.applicationKeypad,true);
assert.equal(decCache.alternateMode,0);
cache(normalKeys+"\x1b[?1s"+savedKeys+"\x1b[?1;;66r");
assert.equal(decCache.applicationCursor,true,"malformed restore is atomic");
cache("\x1b[?1r");
assert.equal(decCache.applicationCursor,false,"save replaces one slot independently");
assert.equal(decCache.applicationKeypad,true);
cache("\x1bc\x1b[?66r");
assert.equal(decCache.applicationKeypad,false,"RIS discards saved settings");
console.log("APKC_TERMINAL_PRIVATE_MODE_CACHE_INDEPENDENT_AND_BOUNDED_OK");

const column=new TerminalModel(8,4), cs=value=>send(value,column);
cs("HEADER\r\nABCDEF\r\nGHIJKL\r\nFOOTER\x1b[2;3r\x1b[3;3H\x1b[1;41m\x1b[2'}");
assert.deepEqual([0,1,2,3].map(y=>row(y,column)),["HEADER  ","AB  CDEF","GH  IJKL","FOOTER  "]);
assert.deepEqual(cs("\x1b[6n"),["\x1b[3;3R"],"insertion does not move the cursor");
assert.equal(column.screen.grid[1][2].bg,-1,"blank columns have no video attributes");
// An out-of-region cursor and malformed input must not edit any row.
cs("\x1b[1;2H\x1b['~\x1b[3;3H\x1b[2;3'~");
assert.equal(row(2,column),"GH  IJKL");
cs("\x1b[0'~\x1b['~");
assert.equal(row(1,column),"ABCDEF  ");
assert.equal(row(2,column),"GHIJKL  ");
cs("\x1b[99'~");
assert.deepEqual([0,1,2,3].map(y=>row(y,column)),["HEADER  ","AB      ","GH      ","FOOTER  "]);
assert.deepEqual(cs("\x1b[6n"),["\x1b[3;3R"],"deletion does not move the cursor");
const wideEdit=new TerminalModel(8,4), wc=value=>send(value,wideEdit);
wc("A好B\x1b[1;3H\x1b['}");
assert.equal(row(0,wideEdit),"A   B   ","wide character split by insertion is erased without orphan cells");
wc("\x1bcA好B\x1b[1;3H\x1b['~");
assert.equal(row(0,wideEdit),"A B     ","wide character split by deletion is erased without orphan cells");
const manyColumns=new TerminalModel(240,80);
send("A\r"+"\x1b['}".repeat(10),manyColumns);
assert.equal(row(0,manyColumns).indexOf("A"),8,"column editing shares the bounded scrolling budget");
send("\x1b['~",manyColumns);
assert.equal(row(0,manyColumns).indexOf("A"),7,"a later input chunk has a fresh budget");
const isolatedCols=new TerminalModel(8,4);
send("MAIN\x1b[?1049hALT\r\x1b['}",isolatedCols);
assert.equal(row(0,isolatedCols)," ALT    ");
send("\x1b[?1049l",isolatedCols);
assert.equal(row(0,isolatedCols),"MAIN    ","only the active screen is edited");
console.log("APKC_TERMINAL_DEC_COLUMNS_INSIDE_MARGINS_WITH_STATIONARY_CURSOR_OK");

{
  const presentation=new TerminalModel(20,4), report=value=>send(value,presentation);
  assert.deepEqual(report("\x1b[\"v\x1b[2$w"),["\x1b[4;20;1;1;1\"w","\x1bP2$u9/17\x1b\\"]);
  report("\x1b[5W\x1b[3;5H\x1bH\x1b[3;15H\x1bH\x1b[?1049h");
  assert.deepEqual(report("\x1b[2$w\x1b[6n"),["\x1bP2$u5/15\x1b\\","\x1b[1;1R"]);
  assert.deepEqual(report("\x1b[?1049l\x1b[2$w\x1b[6n"),["\x1bP2$u5/15\x1b\\","\x1b[3;15R"]);
  assert.deepEqual(report("\x1b[1$w\x1b[2;$w\x1b[1\"v\x1b[?2$w"),[]);
  assert.deepEqual(report("\x1b[5W\x1b[2$w"),["\x1bP2$u\x1b\\"]);
  assert.deepEqual(report("\x1b[\""),[]);
  assert.deepEqual(report("v"),["\x1b[4;20;1;1;1\"w"]);
  assert.equal(report("\x1b[2$w".repeat(12)).length,8);
  const dense=new TerminalModel(240,8);
  for(let c=1;c<=240;c++) send(`\x1b[1;${c}H\x1bH`,dense);
  assert.deepEqual(send("\x1b[2$w\x1b[\"v",dense),["\x1b[8;240;1;1;1\"w"]);
  console.log("APKC_TERMINAL_DEC_PRESENTATION_REPORTS_EXACT_AND_BOUNDED_OK");
}

{
  const m=new TerminalModel(20,4), stream=value=>send(value,m);
  stream("\x1b[5W\x1b[1;4H\x1bH\x1b[1;12H\x1bH");
  const [saved]=stream("\x1b[2$w");
  assert.equal(saved,"\x1bP2$u4/12\x1b\\");
  stream("\x1b[?5W\x1b[3;7H");
  for(const ch of saved.replace("$u","$t"))stream(ch);
  assert.deepEqual(stream("\x1b[2$w\x1b[6n"),[saved,"\x1b[3;7R"]);
  stream("\rA\tB\tC");
  assert.equal(row(2,m),"A  B       C        ");
  for(const bad of ["5/21","7/5","4/4","0/5","4//8","1/".repeat(500)+"2"]){
    stream("\x1bP2$t"+bad+"\x1b\\");
    assert.deepEqual(stream("\x1b[2$w"),[saved]);
  }
  stream("\x1bP2$t2/3\x18\x1bP1$t6/8\x1b\\");
  assert.deepEqual(stream("\x1b[2$w"),[saved]);
  stream("\x1bP2$t\x1b\\");
  assert.deepEqual(stream("\x1b[2$w"),["\x1bP2$u\x1b\\"]);
  console.log("APKC_TERMINAL_DEC_TAB_STATE_RESTORE_ATOMIC_AND_BOUNDED_OK");
}

{
  const linux=new TerminalModel(20,4), stream=value=>send(value,linux);
  stream("\x1b[3;9H\x1b[?25h\x1b[?0c");
  assert.equal(linux.cursorStyle,4,"Linux cnorm selects the underline");
  for(const ch of "\x1b[?25h\x1b[?8c")stream(ch);
  assert.equal(linux.cursorStyle,2,"Linux cvvis selects a block");
  stream("\x1b[?1c");
  assert.equal(linux.linuxCursorHidden,true);
  assert.deepEqual(stream("\x1b[?25$p\x1b[6n"),["\x1b[?25;1$y","\x1b[3;9R"]);
  stream("\x1b[?8;16c\x1b[?9c");
  assert.equal(linux.linuxCursorHidden,true,"unsupported VGA controls are inert");
  stream("\x1b[5 q");
  assert.equal(linux.linuxCursorHidden,false);
  assert.equal(linux.cursorStyle,5,"a standard explicit style restores a usable cursor");
  stream("\x1b[?1c\x1b[!p");
  assert.equal(linux.linuxCursorHidden,false);
  assert.equal(linux.cursorStyle,2);
  stream("\x1b[?1c\x1bc");
  assert.equal(linux.linuxCursorHidden,false);
  console.log("APKC_TERMINAL_LINUX_CURSOR_SHAPES_AND_VISIBILITY_OK");
}

{
  // Browser key labels are virtual text, not a way around the IME/paste
  // control filter. Explicitly supported navigation/terminal keys stay valid.
  const bytes=(key,extras={})=>encodeKey({key,...extras});
  for(const key of ["\x00","\x07","\x1b","\x7f","\x85","\x9b","\ud800","\udfff"])
    assert.equal(bytes(key),null,"direct text rejects non-text U+"+key.charCodeAt(0).toString(16));
  for(const key of ["constructor","__proto__","toString","hasOwnProperty"])
    assert.equal(bytes(key,{ctrlKey:true}),null,"unknown Ctrl labels do not inherit object properties");
  for(const key of ["a","ñ","界","🙂"])
    assert.deepEqual(bytes(key),encodeTerminalText(key));
  assert.deepEqual(bytes("Enter"),Uint8Array.of(13));
  assert.deepEqual(bytes("Backspace"),Uint8Array.of(127));
  assert.deepEqual(bytes("c",{ctrlKey:true}),Uint8Array.of(3));
  assert.deepEqual(bytes("[",{ctrlKey:true}),Uint8Array.of(27));
  assert.deepEqual(bytes(" ",{ctrlKey:true}),Uint8Array.of(0));
  console.log("APKC_TERMINAL_DIRECT_KEY_TEXT_USES_THE_SAME_CONTROL_FILTER_OK");
}

// VT420 Back/Forward Index (ESC 6/9), with the existing full-width margins.
const hindex=new TerminalModel(8,4);
const hi=value=>send(value,hindex);
hi("\x1b[1;1HHEAD\x1b[2;1HABCDE\x1b[3;1H12345\x1b[4;1HTAIL\x1b[2;3r");
hi("\x1b[2;3H\x1b");
assert.deepEqual(hi("6\x1b[6n"),["\x1b[2;2R"]);
assert.deepEqual(hi("\x1b9\x1b[6n"),["\x1b[2;3R"]);
hi("\x1b[31;44m\x1b[2;1H\x1b6");
assert.equal(row(1,hindex)," ABCDE  ");
assert.equal(row(2,hindex)," 12345  ");
assert.equal(hindex.screen.grid[1][0].bg,-1,"insert an unstyled cell");
assert.equal(row(0,hindex),"HEAD    ");
assert.equal(row(3,hindex),"TAIL    ");
assert.deepEqual(hi("\x1b[3;8H\x1b9\x1b[6n"),["\x1b[3;8R"]);
assert.equal(row(1,hindex),"ABCDE   ");
assert.equal(row(2,hindex),"12345   ");
hi("\x1b[1;1H\x1b6\x1b[4;8H\x1b9");
assert.equal(row(0,hindex),"HEAD    ","edge outside margins cannot scroll the region");
assert.equal(row(3,hindex),"TAIL    ");
assert.deepEqual(hindex.previousOutput(),[]);
hi("\x1b[?1049h\x1b[1;1H界A\x1b[1;8H\x1b9");
assert.equal(row(0,hindex)," A      ","clipped wide glyph is erased");
hi("\x1b[?1049l");
assert.equal(row(1,hindex),"ABCDE   ","alternate does not alter main buffer");
console.log("APKC_TERMINAL_VT420_HORIZONTAL_INDEX_OK");

// A UTF-8 C1 CSI begins a fresh command, even after a partial ESC or CSI.
{
  const c1=new TerminalModel(10,4), c=value=>send(value,c1);
  for(const prefix of ["\x1b[99;","\x1b[=99 ","\x1b[1"+";1".repeat(60),"\x1b(", "\u009b99;"]){
    c("\x1bc"+prefix);
    assert.deepEqual(c1.write(Uint8Array.of(0xc2)),[]);
    assert.deepEqual(c1.write(Uint8Array.of(0x9b)),[]);
    assert.deepEqual(c("2;3H\x1b[6n"),["\x1b[2;3R"]);
    c("X");
    assert.equal(row(1,c1),"  X       ");
    assert.equal(row(0,c1),"          ");
  }
  c("\x1bc");
  // Ignore CSI within a bounded string; it may neither move nor reply.
  for(const start of ["\x1b]0;","\x1bP","\x1b_","\x1b^","\x1bX"])
    assert.deepEqual(c(start+"\u009b3;5H\u009b6n\x1b\\"),[]);
  assert.deepEqual(c("\u009b6n"),["\x1b[1;1R"]);
  c("A\u009b3b");
  assert.equal(row(0,c1),"AAAA      ","REP remains available after a plain graphic");
  console.log("APKC_TERMINAL_C1_CSI_RESTARTS_INCOMPLETE_ESCAPE_WITHOUT_LEAVING_STRINGS_OK");
}

// VT420 attribute change/reversal, independent of the current rendition.
{
  const area=new TerminalModel(8,4), a=value=>send(value,area), cells=()=>area.screen.grid;
  a("\x1b[31mABCDEFGH\x1b[2;1Habcdefgh\x1b[3;1H12345678\x1b[4;1HKEEP\x1b[34m");
  // Default stream includes the end of row 1, all of row 2 and start of row 3.
  const pos=[area.screen.x,area.screen.y,area.screen.wrap];
  a("\x1b[1;6;3;2;1;4$r");
  assert.deepEqual(cells().map(r=>r.map(c=>+c.bold).join("")),["00000111","11111111","11000000","00000000"]);
  assert(cells()[1].every(c=>c.fg===1&&c.underline));
  assert.deepEqual([area.screen.x,area.screen.y,area.screen.wrap],pos);
  assert.equal(area.attr.fg,4);assert.equal(area.attr.bold,false);
  // Rectangle does not cover the rest of intermediate lines.
  a("\x1b[2*x\x1b[1;2;3;3;7;5$r");
  assert.deepEqual(cells().map(r=>r.map(c=>+c.inverse).join("")),["01100000","01100000","01100000","00000000"]);
  assert(cells()[1][1].blink&&cells()[1][1].bold);
  a("\x1b[1;2;3;3;7;5$t");
  assert(cells().every(r=>r.every(c=>!c.inverse&&!c.blink)));
  a("\x1b[2;2;2;3;22;24$r");
  assert(!cells()[1][1].bold&&!cells()[1][2].underline&&cells()[1][3].bold);
  a("\x1b[2;2;2;2;0$t");
  assert(cells()[1][1].bold&&cells()[1][1].underline&&cells()[1][1].blink&&cells()[1][1].inverse);
  a("\x1b[2;2;2;2;0$r");
  assert(!cells()[1][1].bold&&!cells()[1][1].underline&&!cells()[1][1].blink&&!cells()[1][1].inverse);
  assert.equal(cells()[1][1].fg,1);
  const before=JSON.stringify(cells());
  a("\x1b[1;1;3;8;1;38$r\x1b[1;1;3;8;24$t\x1b[3;1;1;8;1$r\x1b[1;9;2;8;1$r");
  assert.equal(JSON.stringify(cells()),before,"invalid lists and inverted/outside ranges are atomic");
  assert.deepEqual(cells().map(r=>r.map(c=>c.ch).join("")),["ABCDEFGH","abcdefgh","12345678","KEEP    "]);
  // Protected and wide cells keep their identity, extending style to both halves.
  a("\x1b[4;1H\x1b[1\"q界Z\x1b[0\"q\x1b[4;2;4;2;4$r");
  assert(cells()[3][0].widePair===cells()[3][1].widePair&&cells()[3][1].continuation);
  assert(cells()[3][0].underline&&cells()[3][1].underline&&cells()[3][0].protectedText);
  assert.equal(cells()[3][2].underline,false);
  // Origin mode clips the range to the scrolling region.
  a("\x1b[2;3r\x1b[?6h\x1b[1;1;99;1;7$r");
  assert(!cells()[0][0].inverse&&cells()[1][0].inverse&&cells()[2][0].inverse&&!cells()[3][0].inverse);
  a("\x1b[?6l\x1b[?1049h\x1b[1;1HNEW\x1b[1;1;1;1;1$r");
  assert(cells()[0][0].bold);a("\x1b[?1049l");assert(!cells()[0][0].bold);
  // Fragmentation and pending autowrap survive both types.
  a("\x1bcABCDEFGH\x1b[2*");a("x\x1b[1;8;1;8;4");a("$r");
  assert(area.screen.wrap&&cells()[0][7].underline);
  a("X");assert.equal(cells()[1][0].ch,"X");
  a("\x1b[!p");assert.equal(area.attributeExtent,1);
  a("\x1b[2*x\x1bc");assert.equal(area.attributeExtent,1);
  area.resize(240,80);
  a("\x1b[2*x"+"\x1b[1;1;80;240;7$t".repeat(5));
  assert(cells().every(r=>r.every(c=>!c.inverse)),"the fifth full-page reversal exceeds work budget");
  assert.equal(area.rectangleWork,0);
  console.log("APKC_TERMINAL_DEC_ATTRIBUTE_AREAS_STREAM_RECTANGLE_REVERSE_OK");
}

// XTerm XTGETTCAP: static capabilities, no access to host terminfo/environment.
{
  const v=new TerminalModel(12,4), w=value=>send(value,v);
  const hx=value=>Buffer.from(value,"ascii").toString("hex").toUpperCase();
  const query=(...names)=>"\x1bP+q"+names.map(hx).join(";")+"\x1b\\";
  const yes=(name,value)=>"\x1bP1+r"+hx(name)+"="+hx(value)+"\x1b\\";
  const no=name=>"\x1bP0+r"+hx(name)+"\x1b\\";
  w("KEEP\x1b[31m");const saved=JSON.stringify(v.screen),attr=v.attr;
  const wire=query("Co","colors","pa","pairs","ku","kcuu1","k;","Ms");
  assert.deepEqual(w(wire),[yes("Co","256"),yes("colors","256"),yes("pa","65536"),yes("pairs","65536"),
    yes("ku","\x1bOA"),yes("kcuu1","\x1bOA"),yes("k;","\x1b[21~"),no("Ms")]);
  assert.deepEqual(w(query("RGB","TN","clipboard","HOME","__proto__","constructor")),["RGB","TN","clipboard","HOME","__proto__","constructor"].map(no));
  assert.equal(JSON.stringify(v.screen),saved);assert.equal(v.attr,attr);
  for(const split of Array.from({length:query("kB").length-1},(_,i)=>i+1)){
    const packet=query("kB");
    assert.deepEqual(w(packet.slice(0,split)),[]);
    assert.deepEqual(w(packet.slice(split)),[yes("kB","\x1b[Z")]);
  }
  // UTF-8 C1 DCS/ST and lowercase hex identify the same virtual capability.
  assert.deepEqual(w("\u0090+q6b68\u009c"),[yes("kh","\x1bOH")]);
  for(const payload of ["","4","434F;GG","434F;","434F;;6B75","434F;00","434F;"+hx("A".repeat(33)),Array(9).fill(hx("Co")).join(";")])
    assert.deepEqual(w("\x1bP+q"+payload+"\x1b\\"),[],"invalid batch: "+payload);
  for(const payload of ["\x1bP+p434F=31\x1b\\","\x1bP+q434F\x18","\x1bP+q434F\x1bX\x1b\\"])
    assert.deepEqual(w(payload),[],"malformed or mutation");
  assert.deepEqual(w("\x1b[6n".repeat(7)+query("Co","kB")),Array(7).fill("\x1b[1;5R").concat(yes("Co","256")));
  assert.deepEqual(w(query("Co").repeat(12)),Array(8).fill(yes("Co","256")));
  assert.deepEqual(w(query("Co")),[yes("Co","256")],"reply budget refresh");
  assert.equal(JSON.stringify(v.screen),saved);assert.equal(v.attr,attr);
  assert.equal(v.screen.images.length,0);
  console.log("APKC_TERMINAL_XTGETTCAP_STATIC_VIRTUAL_BOUNDED_QUERY_OK");
}

// VT420 DECLRMM/DECSLRM: split panes redraw without scrolling neighbors.
{
  const t=new TerminalModel(12,6),w=v=>send(v,t);
  const rows=()=>t.screen.grid.map(r=>r.map(c=>c.ch).join(""));
  const outside=()=>rows().map(r=>r.slice(0,2)+r.slice(8));
  const input=Array.from({length:6},(_,i)=>"\x1b["+(i+1)+";1H"+String.fromCharCode(65+i)+"|"+String(i+1).repeat(6)+"|END").join("");
  w(input);const exterior=outside();
  const nativeMargin=execFileSync("tput",["-T","xterm-256color","smglr","2","7"]).toString();
  assert.equal(nativeMargin,"\x1b[?69h\x1b[3;8s");
  w(nativeMargin.slice(0,-1));w(nativeMargin.slice(-1)+"\x1b[2;5r\x1b[?6h");
  assert.deepEqual([t.screen.x,t.screen.y],[2,1]);
  assert.deepEqual(w("\x1b[?69$p\x1bP$qs\x1b\\\x1b[6n\x1b[?6n"),
    ["\x1b[?69;1$y","\x1bP1$r3;8s\x1b\\","\x1b[1;1R","\x1b[?1;1R"]);
  // The region scrolls naturally on delayed wrap at its right/bottom edge.
  w("\x1b[4;6HZX");
  assert.deepEqual(rows(),["A|111111|END","B|333333|END","C|444444|END","D|55555Z|END","E|X     |END","F|666666|END"]);
  assert.deepEqual(outside(),exterior);
  assert.deepEqual([t.screen.x,t.screen.y],[3,4]);assert.deepEqual(t.previousOutput(),[]);
  w("\x1b[1;1H\x1b[L");
  assert.deepEqual(rows().slice(1,5).map(r=>r.slice(2,8)),["      ","333333","444444","55555Z"]);
  w("\x1b[M");assert.deepEqual(rows().slice(1,5).map(r=>r.slice(2,8)),["333333","444444","55555Z","      "]);
  w("\x1b[T");assert.deepEqual(rows().slice(1,5).map(r=>r.slice(2,8)),["      ","333333","444444","55555Z"]);
  w("\x1b[S");assert.deepEqual(rows().slice(1,5).map(r=>r.slice(2,8)),["333333","444444","55555Z","      "]);
  assert.deepEqual(outside(),exterior);
  // ICH/DCH and column operations stop at the right edge.
  w("\x1b[1;1Habcdef\x1b[1;3H\x1b[2@");
  assert.equal(rows()[1].slice(2,8),"ab  cd");
  w("\x1b[2P");assert.equal(rows()[1].slice(2,8),"abcd  ");
  w("\x1b[1;2H\x1b[2X");assert.equal(rows()[1].slice(2,8),"a  d  ");
  w("\x1b[1;1H\x1b[1'}");
  assert.equal(rows()[1].slice(2,8)," a  d ");
  w("\x1b[1'~");assert.equal(rows()[1].slice(2,8),"a  d  ");
  assert.deepEqual(outside(),exterior);
  // CUF/CUB and tab stops respect the margin; HPA/VPA use origin.
  w("\x1b[1;1H\x1b[99C");assert.deepEqual(w("\x1b[6n"),["\x1b[1;6R"]);
  w("\x1b[99D");assert.deepEqual(w("\x1b[6n"),["\x1b[1;1R"]);
  w("\t");assert.deepEqual(w("\x1b[6n"),["\x1b[1;6R"]);
  w("\x1b[3G\x1b[2d");assert.deepEqual(w("\x1b[6n"),["\x1b[2;3R"]);
  w("\r");assert.deepEqual(w("\x1b[6n"),["\x1b[2;1R"]);
  // Rectangular commands use the horizontal origin, not the screen edge.
  w("\x1b[81;1;1;1;2$x");assert.equal(rows()[1].slice(2,4),"QQ");
  w("\x1b[2*x\x1b[1;1;1;2;1$r");assert(t.screen.grid[1][2].bold&&t.screen.grid[1][3].bold);
  w("\x1b[1;1;1;2;1;2;2;1$v");assert.equal(rows()[2].slice(3,5),"QQ");
  assert.deepEqual(outside(),exterior);
  // DECOM off: the cursor can enter the neighboring pane but its LF must
  // not scroll the rectangular region; explicit SU is still regional.
  w("\x1b[?6l\x1b[5;1H");
  const before=rows();w("\x1b[2@\x1b[2P\x1b[L\x1b[M");assert.deepEqual(rows(),before);w("\n");assert.deepEqual(rows(),before);assert.equal(t.screen.y,5);
  w("\x1b[?6h\x1b[4;1H\x1b[?7l\x1b[4;6H界");
  assert.equal(t.screen.grid[4][7].ch,"�");assert.deepEqual(outside(),exterior);
  w("\x1b[?7h\x1b[1;5H界");assert(t.screen.grid[1][6].widePair===t.screen.grid[1][7].widePair&&t.screen.grid[1][7].continuation);
  w("\x1b[1;6H\x1b[1P");assert(!t.screen.grid[1][6].widePair&&!t.screen.grid[1][7].continuation);
  assert.deepEqual(outside(),exterior);
  // Alternate starts full-width, while main maintains its own margins.
  w("\x1b[?1049h");assert.deepEqual(w("\x1bP$qs\x1b\\"),["\x1bP1$r1;12s\x1b\\"]);
  w("\x1b[2;4s\x1b[?1049l");assert.deepEqual(w("\x1bP$qs\x1b\\"),["\x1bP1$r3;8s\x1b\\"]);
  w("\x1b[9;2s\x1b[1;13s");assert.deepEqual(w("\x1bP$qs\x1b\\"),["\x1bP1$r3;8s\x1b\\"]);
  const clearMargin=execFileSync("tput",["-T","xterm-256color","mgc"]).toString();
  assert.equal(clearMargin,"\x1b[?69l");w(clearMargin);assert.deepEqual(w("\x1b[?69$p\x1bP$qs\x1b\\"),["\x1b[?69;2$y","\x1bP1$r1;12s\x1b\\"]);
  w("\x1b[?6l\x1b[2;4H\x1b[s\x1b[1;1H\x1b[u");assert.deepEqual([t.screen.x,t.screen.y],[3,1]);
  w("\x1b[?69h\x1b[3;8s");t.resize(14,6);assert.deepEqual([t.screen.left,t.screen.right],[0,13]);
  w("\x1b[3;8s\x1b[!p");assert(!t.leftRightMarginMode);assert.deepEqual([t.screen.left,t.screen.right],[0,13]);
  w("\x1b[?69h\x1b[3;8s\x1bc");assert(!t.leftRightMarginMode);
  // Full-height partial-width scrolling should not archive the entire row.
  w("\x1b[?69h\x1b[2;4s\x1b[?6h\x1b[6;1H\n");assert.deepEqual(t.previousOutput(),[]);
  const bounded=new TerminalModel(240,80),b=value=>send(value,bounded);
  b("\x1b[?69h\x1b[2;239s\x1b[?6h");
  b("\x1b[2 @".repeat(8)+"\x1b[1;1HEND\x1b[2 A");
  assert.equal(row(0,bounded).slice(1,4),"END","ninth regional shift exceeds shared bounded work");
  b("\x1b[2 A");assert.equal(row(0,bounded).slice(1,3),"  ","next burst can move the region again");
  console.log("APKC_TERMINAL_DECLRMM_DECSLRM_SPLIT_PANES_SCROLL_EDIT_ORIGIN_OK");
}

// Native VT52 terminfo and explicit DECANM compatibility mode.
{
  const m=new TerminalModel(16,6),w=value=>send(value,m);
  const cap=(name,...arg)=>execFileSync("tput",["-T","vt52",name,...arg.map(String)]).toString();
  const cup=(y,x)=>cap("cup",y,x);
  const enc=(key,code,extra={})=>Buffer.from(encodeKey({key,code,...extra},m.applicationCursor,m.applicationKeypad,m.newLineMode,m.backarrowSendsBs,m.vt52Mode)??[]).toString();
  assert.equal(cup(2,3),"\x1bY"+String.fromCharCode(34,35));
  assert.deepEqual(w("\x1b[?2$p"),["\x1b[?2;1$y"]);
  w("\x1b[31mORIGINAL\x1b[?69h\x1b[3;10s\x1b[2;5r\x1b[?6h\x1b[?1h\x1b[?1000;1006;1004;2004h\x1b[?2l");
  assert(m.vt52Mode&&!m.autoWrap&&!m.mouseTracking&&!m.focusReporting&&!m.bracketedPaste);
  assert.equal(row(0,m).slice(0,8),"ORIGINAL","mode switch never clears existing cells");
  assert.deepEqual([m.screen.left,m.screen.right,m.screen.top,m.screen.bottom,m.screen.origin],[0,15,0,5,false]);
  // Use a real native address, fragmented at every boundary.
  for(const byte of e.encode(cup(2,3)))assert.deepEqual(m.write(Uint8Array.of(byte)),[]);
  w("TEXT");assert.equal(row(2,m),"   TEXT         ");
  w(cap("cub1")+cap("cub1")+cap("cuu1")+"A"+cap("cud1")+cap("cuf1")+"B");
  assert.equal(row(1,m)[5],"A");assert.equal(row(2,m)[7],"B");
  w(cup(2,5)+cap("el"));assert.equal(row(2,m),"   TE           ");
  w(cup(0,0)+cap("ri"));assert.equal(row(1,m).slice(0,8),"ORIGINAL");
  w(cap("clear"));assert(m.screen.grid.every(r=>r.every(c=>c.ch===" ")));
  // No automatic wrap in VT52 (native terminfo does not advertise am).
  w(cup(0,15)+"XY");assert.equal(row(0,m)[15],"Y");assert.equal(row(1,m).trim(),"");
  w(cup(1,0)+cap("smacs")+"hkaffglnprs"+cap("rmacs")+"p");
  assert.equal(row(1,m).trimEnd(),"→↓█°°±⎺⎻─⎼⎽p");
  const acs=cap("acsc");assert.equal(acs,"+h.k0affggolpnqprrss");
  assert.deepEqual(w(cap("u9")),[ "\x1b/K" ]);
  assert.match("\x1b/K",new RegExp(cap("u8")));
  assert.deepEqual(w(cap("u9").repeat(20)),Array(8).fill("\x1b/K"));
  // In VT52 an ANSI CSI/DCS cannot activate mouse, hyperlinks or reports.
  w(cup(3,0)+"\x1b[?1000h\u009b6n");
  assert.equal(m.mouseTracking,0);assert.equal(m.vt52Mode,true);
  assert.deepEqual(w("\x1bP+q436F\x1b\\"),[]);
  w(cup(4,4).slice(0,-1)+"\x18"+cup(4,1)+"C");
  assert.equal(row(4,m)[1],"C");
  w("\x1bY\x7f\x7f");assert.deepEqual([m.screen.x,m.screen.y],[15,5]);
  // Native input key strings in VT52, including application keypad.
  for(const [key,name] of [["ArrowUp","kcuu1"],["ArrowDown","kcud1"],["ArrowLeft","kcub1"],["ArrowRight","kcuf1"],
    ["Backspace","kbs"],["F1","kf1"],["F2","kf2"],["F3","kf3"]])assert.equal(enc(key),cap(name),key);
  assert.equal(enc("F4"),"");assert.equal(enc("ArrowUp",undefined,{shiftKey:true}),"");
  w(cap("smkx"));
  for(const [key,code,name] of [["End","Numpad1","ka1"],["ArrowDown","Numpad2","kb2"],["PageDown","Numpad3","ka3"],
    ["Insert","Numpad0","kc1"],["Delete","NumpadDecimal","kc3"],["PageUp","Numpad9","kf0"],["ArrowLeft","Numpad4","kf5"]])
    assert.equal(enc(key,code),cap(name),code);
  assert.equal(enc("Enter","NumpadEnter"),"\x1b?M");w(cap("rmkx"));assert.equal(enc("1","Numpad1"),"1");
  const old=JSON.stringify(m.screen.grid);
  w("\x1b<");assert(!m.vt52Mode&&m.autoWrap&&m.applicationCursor);
  assert.deepEqual([m.screen.left,m.screen.right,m.screen.top,m.screen.bottom,m.screen.origin],[2,9,1,4,true]);
  assert.equal(JSON.stringify(m.screen.grid),old);assert.equal(m.attr.fg,1);
  assert.equal(enc("ArrowUp"),"\x1bOA");assert.deepEqual(w("\x1b[?2$p"),["\x1b[?2;1$y"]);
  w("\x1b[?2l");m.resize(8,3);w("\x1b<");
  assert.deepEqual([m.screen.left,m.screen.right,m.screen.top,m.screen.bottom],[0,7,0,2]);
  w("\x1b[?2l");m.reset();assert(!m.vt52Mode);
  console.log("APKC_TERMINAL_VT52_NATIVE_TERMINFO_ADDRESS_GRAPHICS_INPUT_OK");
}

// OSC 4/104 mutable virtual session palette. Native xterm terminfo emits
// exactly these controls for curses init_color/orig_colors.
{
  const a=new TerminalModel(16,4),other=new TerminalModel(16,4),w=value=>send(value,a);
  const cap=(...args)=>execFileSync("tput",["-T","xterm-256color",...args]).toString();
  const q=(i,end="\x07")=>"\x1b]4;"+i+";?"+end;
  const set=(i,value,end="\x1b\\")=>"\x1b]4;"+i+";"+value+end;
  const reset=(...indices)=>"\x1b]104"+(indices.length?";"+indices.join(";"):"")+"\x07";
  const initial=a.paletteColor(42),original=other.paletteColor(42);
  w("\x1b[38;5;42mOLD");const grid=JSON.stringify(a.screen.grid),version=a.paletteVersion;
  const init=cap("initc","42","1000","500","0"),oc=cap("oc");
  assert.equal(init,"\x1b]4;42;rgb:FF/7F/00\x1b\\");assert.equal(oc,"\x1b]104\x07");
  for(const byte of e.encode(init))assert.deepEqual(a.write(Uint8Array.of(byte)),[]);
  assert.equal(a.paletteColor(42),"#ff7f00");assert.equal(a.paletteVersion,version+1);
  assert.equal(other.paletteColor(42),original);
  assert.equal(JSON.stringify(a.screen.grid),grid,"indexed cells keep their indices/content");
  assert.deepEqual(w(q(42)),["\x1b]4;42;rgb:ffff/7f7f/0000\x07"]);
  assert.deepEqual(w("\x1b]4;1;rgb:f/0/8;1;?;196;#1234ab;196;?\x07"),
    ["\x1b]4;1;rgb:ffff/0000/8888\x07","\x1b]4;196;rgb:1212/3434/abab\x07"]);
  w(set(9,"rgb:1234/abcd/ffff"));assert.equal(a.paletteColor(9),"#12abff");
  w(set(42,"#ff7f00"));assert.equal(a.paletteOverrides.size,4);
  const snapshot=new Map(a.paletteOverrides),before=a.paletteVersion;
  for(const value of ["1;?;42;rgb:qq/1/2","1;#123456;256;?","1;#12345","1;red","1;https://example.invalid","1;rgb:10000/2/3","1;?;","1;;42;?","0000;?","42;#001122;2;#12345Z",Array(9).fill("42;?").join(";")])
    assert.deepEqual(w("\x1b]4;"+value+"\x07"),[]);
  for(const value of ["104x","104;42;256","104;;42","104;42;bad", "104;"+Array(9).fill("42").join(";")])
    assert.deepEqual(w("\x1b]"+value+"\x1b\\"),[]);
  w("\x1b]4;42;#000000\x18\x1b]104;42\x1a\x1b]4;42;rgb:0/0/0\x1bX\x1b\\");
  assert.deepEqual(a.paletteOverrides,snapshot);assert.equal(a.paletteVersion,before);
  // Screen switches share the palette; soft reset preserves it.
  w("\x1b[?1049h");assert.equal(a.paletteColor(42),"#ff7f00");
  w("\x1b[!p\x1b[?1049l");assert.equal(a.paletteColor(42),"#ff7f00");
  w(reset(42,196));assert.equal(a.paletteColor(42),initial);assert.equal(a.paletteColor(196),"#ff0000");assert.equal(a.paletteColor(1),"#ff0088");
  w("\x1b[?5h"+set(0,"#00ff00"));assert.equal(a.paletteColor(0),"#00ff00");
  assert.deepEqual(w(q(0)),["\x1b]4;0;rgb:0000/ffff/0000\x07"]);
  w("\x1b[?5l");assert.equal(a.paletteColor(7),"#00ff00");
  w(reset(7));assert.equal(a.paletteColor(7),"#cbd5df");
  // Invalid default-color controls do not alter the indexed palette, host or direct colors.
  w("\x1b]10;rgb:0/0/z\x07\x1b]11;#ff000Z\x07");
  assert.deepEqual(w("\x1b]10;?\x07\x1b]11;?\x07"),["\x1b]10;rgb:e4e4/e9e9/f0f0\x07","\x1b]11;rgb:1010/1515/1d1d\x07"]);
  w(oc);assert.equal(a.paletteOverrides.size,0);
  // Bound palette work separately from replies. A batch that would exceed
  // 32 mutations does not partially alter or publish query state.
  assert.deepEqual(w(Array.from({length:31},(_,i)=>set(i,"#010203")).join("")+"\x1b]4;1;#ffffff;2;#fffefe;1;?\x07"),[]);
  assert.equal(a.paletteColor(1),"#010203");assert.equal(a.paletteColor(2),"#010203");assert.equal(a.remainingPaletteChanges,1);
  w(set(1,"#ffffff"));assert.equal(a.paletteColor(1),"#ffffff");
  w(set(99,"#123456")+"\x1bc");assert.equal(a.paletteOverrides.size,0);assert.equal(a.paletteColor(99),other.paletteColor(99));
  w(set(1,"#002244"));a.reset();assert.equal(a.paletteColor(1),other.paletteColor(1));
  assert.equal(other.paletteOverrides.size,0);
  console.log("APKC_TERMINAL_OSC4_104_SESSION_PALETTE_NATIVE_NCURSES_BOUNDED_OK");
}

// OSC 10/11 dynamically address virtual foreground/background.
// No host CSS or external lookup.
{
  const a=new TerminalModel(16,4),b=new TerminalModel(16,4),w=v=>send(v,a);
  const osc=(n,p,end="\x1b\\")=>"\x1b]"+n+";"+p+end, reset=(n,end="\x07")=>"\x1b]"+n+end;
  const report=(n,rgb,end="\x1b\\")=>osc(n,"rgb:"+rgb,end);
  const df=a.defaultColor(true),db=a.defaultColor(false);
  w("OLD\x1b[31mINDEX\x1b[38;2;10;20;30mRGB");
  const content=JSON.stringify(a.screen.grid),version=a.paletteVersion;
  const combined=osc(10,"rgb:1/2/3;#445566");
  for(const byte of e.encode(combined))assert.deepEqual(a.write(Uint8Array.of(byte)),[]);
  assert.equal(a.defaultColor(true),"#112233");assert.equal(a.defaultColor(false),"#445566");
  assert.equal(a.paletteVersion,version+2);assert.equal(JSON.stringify(a.screen.grid),content);
  assert.equal(b.defaultColor(true),df);assert.equal(b.defaultColor(false),db);
  assert.equal(a.paletteColor(1),b.paletteColor(1));
  assert.deepEqual(w(osc(10,"?;?","\x07")),[report(10,"1111/2222/3333","\x07"),report(11,"4444/5555/6666","\x07")]);
  assert.deepEqual(w(osc(10,"#abcdef;?")),[report(11,"4444/5555/6666")]);assert.equal(a.defaultColor(true),"#abcdef");
  assert.deepEqual(w(osc(10,"?;rgb:1234/abcd/ffff")),[report(10,"abab/cdcd/efef")]);assert.equal(a.defaultColor(false),"#12abff");
  const before=[...a.defaultColors],v=a.paletteVersion;
  for(const body of [osc(10,"#000000;bad"),osc(10,"?;rgb:12345/1/2"),osc(10,"?;?;?;?"),osc(11,"#112233;?;?"),
    osc(10,""),osc(11,"?;"),osc(10,"rgba:1/2/3/4"),osc(11,"https://outside.invalid"),osc(11,"#12abfZ"),
    osc(13,"#000000"),reset(113),reset("110;"),reset("111;5"),osc(10,"#000000\x18")])
    assert.deepEqual(w(body),[]);
  assert.deepEqual(a.defaultColors,before);assert.equal(a.paletteVersion,v);
  // Native ncurses resets SGR defaults for subsequent text, not the
  // virtual terminal palette. Indexed reset OSC104 is independent.
  const operation=execFileSync("tput",["-T","xterm-256color","op"]).toString();
  assert.equal(operation,"\x1b[39;49m");w(operation+"NEW");assert.equal(a.attr.fg,-1);assert.equal(a.attr.bg,-1);
  w("\x1b]4;1;#123456\x07"+reset(104));assert.equal(a.paletteColor(1),b.paletteColor(1));assert.deepEqual(a.defaultColors,before);
  w("\x1b[?1049h");assert.deepEqual(a.defaultColors,before);w("\x1b[!p\x1b[?1049l");assert.deepEqual(a.defaultColors,before);
  // Reverse video addresses effective slots consistently for both mutation
  // and reset. Restore the background while it is shown as foreground.
  w("\x1b[?5h");assert.deepEqual(w(osc(10,"?;?")),[report(10,"1212/abab/ffff"),report(11,"abab/cdcd/efef")]);
  w(osc(10,"#789abc"));assert.equal(a.defaultColor(true),"#789abc");
  w(reset(110));assert.equal(a.defaultColor(true),db);assert.equal(a.defaultColor(false),"#abcdef");
  w("\x1b[?5l");assert.equal(a.defaultColor(true),"#abcdef");assert.equal(a.defaultColor(false),db);
  w(reset(110));assert.equal(a.defaultColor(true),df);
  w(osc(11,"#102030"));w(reset(111));assert.equal(a.defaultColor(false),db);
  // Shared mutation budget: 31 indexed changes leave no capacity for a
  // two-slot default batch, which is rejected without a partial update.
  const flood=Array.from({length:31},(_,i)=>osc(4,i+";#010203")).join("");
  assert.deepEqual(w(flood+osc(10,"#000000;#ffffff")),[]);
  assert.deepEqual(a.defaultColors,[df,db]);assert.equal(a.remainingPaletteChanges,1);
  w(osc(10,"#000000"));assert.equal(a.defaultColor(true),"#000000");
  assert.deepEqual(w("\x1b[5n".repeat(7)+osc(10,"?;?")),[...Array(7).fill("\x1b[0n"),report(10,"0000/0000/0000")]);
  w(osc(10,"#123456;#abcdef")+"\x1bc");assert.deepEqual(a.defaultColors,[df,db]);assert.equal(a.paletteOverrides.size,0);
  w(osc(10,"#123456;#abcdef"));a.reset();assert.deepEqual(a.defaultColors,[df,db]);
  assert.deepEqual(b.defaultColors,[df,db]);assert.equal(b.paletteOverrides.size,0);
  console.log("APKC_TERMINAL_OSC10_11_110_111_VIRTUAL_DEFAULTS_BOUNDED_RESET_OK");
}

// Xterm reverse-wraparound ?45, only actual soft-wrap links, never history
// or an unrelated line/pane. Use real ncurses left-motion bytes.
{
  const m=new TerminalModel(4,4),w=v=>send(v,m),q=()=>w("\x1b[6n")[0];
  const cub1=execFileSync("tput",["-T","xterm-256color","cub1"]).toString();
  const cub=n=>execFileSync("tput",["-T","xterm-256color","cub",String(n)]).toString();
  assert.equal(cub1,"\b");assert.equal(cub(5),"\x1b[5D");
  assert.deepEqual(w("\x1b[?45$p\x1b[?1045$p"),["\x1b[?45;2$y","\x1b[?1045;0$y"]);
  w("ABCDE"+cub1+cub1);assert.equal(q(),"\x1b[2;1R","default backward motion stays in its line");
  w("\x1b[?45h"+cub1);assert.equal(q(),"\x1b[1;4R","enable mode after existing soft wrap");
  assert.deepEqual(w("\x1b[?45$p"),["\x1b[?45;1$y"]);
  assert.equal(row(0,m),"ABCD");assert.equal(row(1,m),"E   ");
  // Delayed wrap: the first backspace cancels pending wrap at the edge.
  w("\x1bc\x1b[?45hABCD"+cub1);assert.equal(q(),"\x1b[1;4R");
  w("Z");assert.equal(row(0,m),"ABCZ");assert.equal(row(1,m),"    ");
  w("E"+cub(2));assert.equal(q(),"\x1b[1;4R");
  w("\x1bc\x1b[?45hABCDEFGHIJ"+cub(7));assert.equal(q(),"\x1b[1;4R");
  w(cub(9999));assert.equal(q(),"\x1b[1;1R","no top-to-bottom circular reverse wrap");
  // Hard LF, even following a full row, does not create a connection.
  w("\x1bc\x1b[?45hABCD\r\nE"+cub(2));assert.equal(q(),"\x1b[2;1R");
  // Attributes alone retain a link; destructive erasures do not.
  w("\x1bc\x1b[?45hABCDE\x1b[2*x\x1b[1;4;1;4;1$r"+cub(2));
  assert.equal(q(),"\x1b[1;4R");assert(m.screen.grid[0][3].bold);
  w("\x1b[1;4H\x1b[X\x1b[2;1H"+cub1);assert.equal(q(),"\x1b[2;1R");
  w("\x1bc\x1b[?45hABCDE\x1b[2;1H\x1b[K"+cub1);assert.equal(q(),"\x1b[2;1R");
  // Insert/delete lines can rearrange rows, but old links refer to the
  // original target identity, never the newly inserted row.
  w("\x1bc\x1b[?45hABCDE\x1b[2;1H\x1b[L"+cub1);
  assert.equal(q(),"\x1b[2;1R");assert.equal(row(2,m),"E   ");
  // Natural scroll moves surviving links with their content.
  const scrolled=new TerminalModel(4,3),s=v=>send(v,scrolled),sq=()=>s("\x1b[6n")[0];
  s("\x1b[?45hABCDEFGHIJKLMNOP"+cub1);
  assert.equal(sq(),"\x1b[3;4R");assert.deepEqual(scrolled.previousOutput(),["ABCD"]);
  s(cub(7));assert.equal(sq(),"\x1b[2;1R");s(cub1);assert.equal(sq(),"\x1b[1;4R");
  s(cub(9999));assert.equal(sq(),"\x1b[1;1R");
  assert.deepEqual(scrolled.screen.grid.map(r=>r.map(c=>c.ch).join("")),["EFGH","IJKL","MNOP"]);
  s("\x1bc\x1b[?45hABCDEFGHI\x1b[S\x1b[2;1H"+cub1);
  assert.equal(sq(),"\x1b[1;4R","explicit scroll preserves adjacency of surviving linked rows");
  // A wide character wrapping to the next line can be traversed, but
  // destroying either half at the old boundary invalidates its link.
  w("\x1bc\x1b[?45hAB界C"+cub(2));assert.equal(q(),"\x1b[1;4R");
  w("\x1b[1;3HQ\x1b[2;1H"+cub1);assert.equal(q(),"\x1b[2;1R");
  // Split pane wraps preserve the region and do not touch outside columns.
  const p=new TerminalModel(10,5),pout=v=>send(v,p),pq=()=>pout("\x1b[6n")[0];
  const initial=Array.from({length:5},(_,i)=>"\x1b["+(i+1)+";1H"+String.fromCharCode(65+i)+"|      |Z").join("");
  pout(initial+"\x1b[?69h\x1b[3;6s\x1b[2;4r\x1b[?6h\x1b[?45hABCDEFGHIJKLMNOP");
  const pane=p.screen.grid.map(r=>r.map(c=>c.ch).join(""));
  assert.deepEqual(pane,["A|      |Z","B|EFGH  |Z","C|IJKL  |Z","D|MNOP  |Z","E|      |Z"]);
  pout(cub1+cub(7));assert.equal(pq(),"\x1b[2;1R");pout(cub1);assert.equal(pq(),"\x1b[1;4R");
  pout(cub(9999));assert.equal(pq(),"\x1b[1;1R");
  assert.deepEqual(p.previousOutput(),[]);assert.deepEqual(p.screen.grid.map(r=>r.map(c=>c.ch).join("")),pane);
  // Disabling autowrap blocks reverse wrap; mode can be saved/restored.
  w("\x1bc\x1b[?45hABCDE\x1b[?7l"+cub(2));assert.equal(q(),"\x1b[2;1R");
  w("\x1b[?7h\x1b[?45s\x1b[?45l"+cub1);assert.equal(q(),"\x1b[2;1R");
  w("\x1b[?45r"+cub1);assert.equal(q(),"\x1b[1;4R");
  // Alternate page is independent. A resize invalidates old geometry.
  w("\x1b[?1049h\x1b[2;1H"+cub1);assert.equal(q(),"\x1b[2;1R");
  w("\x1b[?1049l");w("\x1b[2;1H"+cub1);assert.equal(q(),"\x1b[1;4R");
  m.resize(6,4);w("\x1b[2;1H"+cub1);assert.equal(q(),"\x1b[2;1R");
  w("\x1b[!p");assert.deepEqual(w("\x1b[?45$p"),["\x1b[?45;2$y"]);
  w("\x1b[?45h\x1bc");assert.deepEqual(w("\x1b[?45$p"),["\x1b[?45;2$y"]);
  console.log("APKC_TERMINAL_XTERM_REVERSE_WRAP_SOFT_LINKS_NATIVE_CUB_OK");
}

// Kitty progressive keyboard protocol flag 1: separate stacks, no
// unsupported flags advertised, precise CSI-u and legacy terminfo keys.
{
  const m=new TerminalModel(16,4),w=v=>send(v,m),q="\x1b[?u";
  const reply=n=>"\x1b[?"+n+"u";
  const key=(key,extra={})=>{
    const bytes=encodeKey({key,...extra},m.applicationCursor,m.applicationKeypad,m.newLineMode,m.backarrowSendsBs,m.vt52Mode,m.keyboardFlags);
    return bytes===null?null:Buffer.from(bytes).toString();
  };
  assert.deepEqual(w(q),[reply(0)]);
  assert.deepEqual([key("Escape"),key("i",{ctrlKey:true}),key("m",{ctrlKey:true}),key("Tab"),key("Enter")],["\x1b","\t","\r","\t","\r"]);
  assert.deepEqual(w("\x1b[>"),[]);assert.deepEqual(w("1u"+q),[reply(1)]);
  assert.deepEqual([key("Escape"),key("i",{ctrlKey:true}),key("m",{ctrlKey:true}),key("[",{ctrlKey:true})],
    ["\x1b[27u","\x1b[105;5u","\x1b[109;5u","\x1b[91;5u"]);
  assert.deepEqual([key("Tab"),key("Enter"),key("Backspace"),key("A",{shiftKey:true})],["\t","\r","\x7f","A"]);
  assert.deepEqual([key("Tab",{shiftKey:true}),key("Enter",{shiftKey:true}),key("Backspace",{ctrlKey:true}),key(" ",{ctrlKey:true})],
    ["\x1b[9;2u","\x1b[13;2u","\x1b[127;5u","\x1b[32;5u"]);
  assert.equal(key("A",{ctrlKey:true,shiftKey:true}),"\x1b[97;6u");
  assert.equal(key("a",{altKey:true}),"\x1b[97;3u");
  assert.equal(key("é",{ctrlKey:true,altKey:true}),"\x1b[233;7u");
  assert.equal(key("@",{ctrlKey:true,altKey:true,getModifierState:k=>k==="AltGraph"}),"@");
  assert.equal(key("a",{metaKey:true}),null);assert.equal(key("a",{isComposing:true}),null);
  assert.equal(key("ArrowLeft",{altKey:true}),null,"leave browser navigation shortcuts alone");
  assert.equal(key("\u001b",{ctrlKey:true}),null,"a browser key label cannot inject a control string");
  const native=cap=>execFileSync("tput",["-T","xterm-256color",cap]).toString();
  w(native("smkx"));
  for(const [k,c] of [["ArrowUp","kcuu1"],["F1","kf1"],["Backspace","kbs"]])assert.equal(key(k),native(c));
  assert.equal(key("Enter",{code:"NumpadEnter"}),native("kent"));
  assert.equal(key("F1",{shiftKey:true}),native("kf13"));
  w(native("rmkx"));
  // Supported bits only; unsupported features do not alter the protocol
  // beyond the supported intersection. Mode sets are independent of stack.
  assert.deepEqual(w("\x1b[>31u"+q),[reply(1)]);
  assert.equal(m.screen.keyboardStack.length,2);
  assert.deepEqual(w("\x1b[=2u"+q+"\x1b[=1;2u"+q+"\x1b[=31;3u"+q),[reply(0),reply(1),reply(0)]);
  assert.deepEqual(w("\x1b[<u"+q+"\x1b[<1u"+q),[reply(1),reply(0)]);
  for(const bad of ["\x1b[>1;2u","\x1b[=1;0u","\x1b[=;1u","\x1b[<1;2u","\x1b[?1u","\x1b[>10000u"])
    assert.deepEqual(w(bad),[]);
  assert.equal(m.keyboardFlags,0);assert.equal(m.screen.keyboardStack.length,0);
  // Every response shares the normal terminal reply budget.
  assert.deepEqual(w(q.repeat(16)),Array(8).fill(reply(0)));
  // Main/alternate screen flags and stacks are distinct, including parked alt.
  w("\x1b[>1u\x1b[?47h");assert.deepEqual(w(q),[reply(0)]);
  w("\x1b[>1u\x1b[?47l");assert.deepEqual(w(q),[reply(1)]);assert.equal(m.screen.keyboardStack.length,1);
  w("\x1b[?47h");assert.deepEqual(w(q),[reply(1)]);assert.equal(m.screen.keyboardStack.length,1);
  w("\x1b[?47l\x1b[?1049h");assert.deepEqual(w(q),[reply(0)]);
  w("\x1b[?1049l");assert.deepEqual(w(q),[reply(1)]);
  // VT52 cannot negotiate this ANSI extension and does not use its input.
  w("\x1b[?2l");assert.equal(m.keyboardFlags,0);assert.equal(key("Escape"),"\x1b");
  w("\x1b<");assert.equal(m.keyboardFlags,1);
  // Stack overflow discards oldest entry; memory remains bounded and
  // oversized pops restore default rather than looping on untrusted counts.
  w("\x1bc"+Array.from({length:33},(_,i)=>"\x1b[>"+(i%2)+"u").join(""));
  assert.equal(m.screen.keyboardStack.length,16);assert.equal(m.keyboardFlags,0);
  assert.deepEqual(w("\x1b[<u"+q),[reply(1)]);
  assert.deepEqual(w("\x1b[<9999u"+q),[reply(0)]);assert.equal(m.screen.keyboardStack.length,0);
  w("\x1b[>1u\x1b[!p");assert.equal(m.keyboardFlags,1,"DECSTR does not reset negotiated extended keyboard stack");
  w("\x1bc");assert.equal(m.keyboardFlags,0);assert.equal(m.screen.keyboardStack.length,0);
  console.log("APKC_TERMINAL_KITTY_DISAMBIGUATE_KEYS_STACK_LEGACY_BOUNDED_OK");
}

{
  // UTS #51 / UAX #29: supported already-wide sequence components remain
  // one two-cell glyph even across split UTF-8 writes and a delayed wrap.
  const m=new TerminalModel(20,4),feed=s=>send(s,m);
  const text="A👍🏽👩‍💻👨‍👩‍👧‍👦B";
  const bytes=new TextEncoder().encode(text);
  for(const byte of bytes)m.write(Uint8Array.of(byte));
  assert.deepEqual(m.screen.grid[0].slice(0,8).map(c=>c.ch),["A","👍🏽","","👩‍💻","","👨‍👩‍👧‍👦","","B"]);
  assert.equal(m.screen.x,8);
  assert.equal(m.screen.grid[0][1].widePair,m.screen.grid[0][2].widePair);
  assert.equal(m.screen.grid[0][3].widePair,m.screen.grid[0][4].widePair);
  feed("\x1b[2;1H\x1b[31m👩🏿‍💻\x1b[2bZ");
  assert.deepEqual(m.screen.grid[1].slice(0,7).map(c=>c.ch),["👩🏿‍💻","","👩🏿‍💻","","👩🏿‍💻","","Z"]);
  assert.deepEqual(m.screen.grid[1].slice(0,6).map(c=>c.fg),[1,1,1,1,1,1]);
  feed("\x1b[2;2H\x1b[P");
  assert.deepEqual(m.screen.grid[1].slice(0,6).map(c=>c.ch),[" ","👩🏿‍💻","","👩🏿‍💻","","Z"]);
  m.reset();feed("A".repeat(18)+"👩");assert(m.screen.wrap);
  feed("‍💻");
  assert.equal(m.screen.y,0);assert(m.screen.wrap);assert.equal(m.screen.grid[0][18].ch,"👩‍💻");
  feed("Z");assert.equal(m.screen.y,1);assert.equal(m.screen.grid[1][0].ch,"Z");
  // Resize and cursor motion must not attach to stale screen cells.
  m.reset();feed("👩‍");m.resize(15,4);feed("💻");assert.equal(m.screen.x,4);
  assert.deepEqual(m.screen.grid[0].slice(0,4).map(c=>c.ch),["👩","","💻",""]);
  m.reset();feed("👩‍\x1b[2;1H💻");assert.equal(m.screen.grid[0][0].ch,"👩");assert.equal(m.screen.grid[1][0].ch,"💻");
  m.reset();feed("👩‍\x1b[?1049h💻\x1b[?1049l💻");assert.deepEqual(m.screen.grid[0].slice(0,4).map(c=>c.ch),["👩","","💻",""]);
  // Unknown/narrow bases and keycaps preserve the previous stable cell widths;
  // a detached ZWJ does not add a phantom blank cell.
  m.reset();feed("a‍b👩‍♥1\ufe0f\u20e3");
  assert.deepEqual(m.screen.grid[0].slice(0,6).map(c=>c.ch),["a","b","👩","","♥","1"]);
  assert.equal(m.screen.x,6);
  m.reset();feed("👩‍‍‍💻");assert.deepEqual(m.screen.grid[0].slice(0,4).map(c=>c.ch),["👩","","💻",""]);
  m.reset();feed("👍\ufe0f🏽Z");assert.equal(m.screen.grid[0][0].ch,"👍\ufe0f🏽");assert.equal(m.screen.grid[0][2].ch,"Z");
  m.reset();feed("👩"+"‍👩".repeat(200));
  assert(m.screen.grid.flat().every(c=>[...c.ch].length<=16),"bounded cluster length");
  const cells=m.screen.grid.flat().filter(c=>c.ch.includes("👩"));
  assert(cells.length>1&&cells.some(c=>[...c.ch].length>=15));
  console.log("APKC_TERMINAL_UAX29_WIDE_EMOJI_CLUSTER_BOUNDED_SPLIT_WRAP_EDIT_AND_RESIZE_OK");
}

{
  const m=new TerminalModel(16,4),other=new TerminalModel(16,4),w=s=>send(s,m);
  const osc=(n,p,end="\x07")=>"\x1b]"+n+";"+p+end,reset=n=>"\x1b]"+n+"\x07";
  const q=(n,c,end="\x07")=>osc(n,"rgb:"+c,end);
  const native=(...args)=>execFileSync("tput",["-T","xterm-256color",...args]).toString();
  const set=native("Cs","#ff0022"),clear=native("Cr");
  assert.equal(set,osc(12,"#ff0022"));assert.equal(clear,reset(112));
  assert.equal(m.cursorOverride,null);assert.equal(m.cursorColor(),m.defaultColor(true));
  w("OLD\x1b[31mINDEX");const text=JSON.stringify(m.screen.grid),attrs={...m.attr};
  for(const byte of e.encode(set))assert.deepEqual(m.write(Uint8Array.of(byte)),[]);
  assert.equal(m.cursorColor(),"#ff0022");assert.deepEqual(w(osc(12,"?")),[q(12,"ffff/0000/2222")]);
  assert.equal(other.cursorOverride,null);assert.equal(JSON.stringify(m.screen.grid),text);assert.deepEqual(m.attr,attrs);
  w(osc(10,"#123456;#654321"));assert.equal(m.cursorColor(),"#ff0022");
  w("\x1b[?5h");assert.equal(m.cursorColor(),"#ff0022");w(clear);assert.equal(m.cursorOverride,null);
  assert.equal(m.cursorColor(),"#654321");w("\x1b[?5l");assert.equal(m.cursorColor(),"#123456");
  assert.deepEqual(w(osc(10,"?;?;#102030")),[q(10,"1212/3434/5656"),q(11,"6565/4343/2121")]);
  assert.deepEqual(w(osc(11,"#112233;?","\x1b\\")),[q(12,"1010/2020/3030","\x1b\\")]);
  assert.equal(m.defaultColor(false),"#112233");
  const snap=[...m.defaultColors,m.cursorOverride,m.paletteVersion];
  for(const body of [osc(10,"#000000;#ffffff;bad"),osc(12,"?;?"),osc(12,"red"),osc(12,"#001122;"),
    osc(12,"https://outside.invalid"),osc(13,"?"),reset("112;"),osc(12,"rgb:12345/1/2"),osc(12,"#001122\x18")])
    assert.deepEqual(w(body),[]);
  assert.deepEqual([...m.defaultColors,m.cursorOverride,m.paletteVersion],snap);
  w(osc(10,"rgb:ffff/1111/2222;rgb:3333/4444/5555;rgb:6666/7777/8888"));
  assert.deepEqual([...m.defaultColors,m.cursorColor()],["#ff1122","#334455","#667788"]);
  assert.deepEqual(w(osc(10,"?;?;?")),[q(10,"ffff/1111/2222"),q(11,"3333/4444/5555"),q(12,"6666/7777/8888")]);
  w("\x1b[?1049h\x1b[!p");assert.equal(m.cursorColor(),"#667788");w("\x1b[?1049l");
  const flood=Array.from({length:30},(_,i)=>osc(4,i+";#010203")).join("");
  w(flood+osc(10,"#000000;#000000;#000000"));assert.equal(m.remainingPaletteChanges,2);
  assert.equal(m.cursorColor(),"#667788");assert.equal(m.defaultColor(true),"#ff1122");
  w(osc(4,"1;#020304").repeat(32)+clear);assert.equal(m.cursorColor(),"#667788");
  assert.equal(w("\x1b[5n".repeat(8)+osc(12,"?")).length,8);
  w(clear);assert.equal(m.cursorOverride,null);assert.equal(m.cursorColor(),m.defaultColor(true));
  w(set+"\x1bc");assert.equal(m.cursorOverride,null);assert.equal(m.cursorColor(),other.cursorColor());
  w(set);m.reset();assert.equal(m.cursorOverride,null);
  console.log("APKC_TERMINAL_OSC12_112_NATIVE_CURSOR_COLOR_ATOMIC_BOUNDED_VIRTUAL_OK");
}
