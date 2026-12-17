import assert from "node:assert/strict";
import {spawnSync} from "node:child_process";
import {mkdtempSync, rmSync} from "node:fs";
import {tmpdir} from "node:os";
import {join} from "node:path";
import {fileURLToPath} from "node:url";
import {TerminalModel} from "../model.mjs";
import {encodeKey} from "../view.mjs";

const tmp=mkdtempSync(join(tmpdir(),"apkc-terminfo-"));
const src=fileURLToPath(new URL("./apkc-256color.ti",import.meta.url));
const env={PATH:"/usr/bin:/bin",TERMINFO:tmp,TERMINFO_DIRS:tmp,HOME:tmp,TERM:"apkc-256color",LC_ALL:"C"};
function native(tool,args){
  const out=spawnSync(tool,args,{env,timeout:15000,maxBuffer:1<<20});
  assert.ifError(out.error);
  return out;
}
function value(tool,args){
  const out=native(tool,args);
  assert.equal(out.status,0,`${tool} ${args.join(' ')}: ${out.stderr}`);
  return out.stdout;
}
const cap=(...args)=>value("tput",args).toString();
try{
  assert.equal(native("tput",["colors"]).status,3,"fresh database must not recognise the custom name");
  assert.equal(value("tic",["-x","-o",tmp,src]).length,0);
  assert.equal(cap("colors"),"256\n");
  assert.equal(cap("pairs"),"65536\n");
  for(const key of ["kmous","XM","Ms","tsl","fsl","hs","RGB"]){
    const probe=native("tput",["-x",key]);
    assert.notEqual(probe.status,0,key+" must not be advertised");
    assert.equal(probe.stdout.length,0,key+" must not emit");
  }
  assert.equal(cap("setaf","196"),"\x1b[38;5;196m");
  assert.equal(cap("setab","25"),"\x1b[48;5;25m");
  assert.equal(cap("cup","2","3"),"\x1b[3;4H");
  assert.equal(cap("blink"),"\x1b[5m");
  assert.equal(cap("invis"),"\x1b[8m");
  assert.equal(cap("flash"),"\x07","the optional profile can request a local visual notice");
  assert.notEqual(native("tput",["bel"]).status,0,"do not advertise an audible bell");
  const alerts=value("python3",["-c",`
import errno, os, pty, select, subprocess, sys
master, slave=pty.openpty()
code="""
import curses, os
curses.initscr().refresh()
os.write(1,b"__FLASH__")
curses.flash()
os.write(1,b"__BEEP__")
curses.beep()
os.write(1,b"__END__")
os._exit(0)
"""
try:
  with subprocess.Popen([sys.executable,"-c",code],stdin=slave,stdout=slave,
                        stderr=subprocess.DEVNULL) as child:
    os.close(slave)
    try:
      packet=bytearray()
      while len(packet)<4096:
        assert select.select([master],[],[],2)[0],"PTY alert timed out"
        try: data=os.read(master,4096-len(packet))
        except OSError as e:
          if e.errno!=errno.EIO: raise
          break
        if not data: break
        packet.extend(data)
      assert child.wait(timeout=2)==0
      sys.stdout.buffer.write(packet)
    finally:
      if child.poll() is None: child.kill()
finally:
  os.close(master)
`]);
  assert.ok(alerts.includes(Buffer.from("__FLASH__\x07__BEEP__\x07__END__")),
    "actual ncurses flash and beep fallback should both emit one visual alert");
  const noticeModel=new TerminalModel(8,4);
  for(const index of [alerts.indexOf("__FLASH__")+9,alerts.indexOf("__BEEP__")+8]){
    const picked=alerts.subarray(index,index+1);
    assert.deepEqual(noticeModel.write(picked),[]);
    assert.equal(noticeModel.bell,true);
    assert.equal(noticeModel.reverseScreen,false);
  }
  assert.equal(cap("fe"),"\x1b[?1004h");
  assert.equal(cap("fd"),"\x1b[?1004l");

  assert.equal(cap("sgr","0","0","0","0","0","1","1","0","0"),"\x1b(B\x1b[0;1;8m");
  assert.equal(cap("sgr","0","0","0","0","0","0","0","1","1"),"\x1b(0\x1b[0m");
  assert.equal(cap("rep","88","1"),"X");
  assert.equal(cap("rep","88","38"),"X\x1b[37b");
  // Multi-line scrolling uses the application's active band, preserving its
  // footer, header and cursor, including during the reverse scroll.
  const scrollModel=new TerminalModel(16,8);
  const scrollWrite=(...parts)=>scrollModel.write(Buffer.from(parts.join("")));
  for(const [i,row] of ["HEADER","B","C","D","E","F","G","FOOTER"].entries())
    scrollWrite(cap("cup",String(i),"0"),row);
  scrollWrite(cap("csr","1","6"),cap("cup","7","4"));
  const text=()=>scrollModel.screen.grid.map(row=>row.map(c=>c.ch).join("").trimEnd());
  assert.equal(cap("indn","2"),"\x1b[2S");
  scrollWrite(cap("indn","2"));
  assert.deepEqual(text(),["HEADER","D","E","F","G","","","FOOTER"]);
  assert.deepEqual([scrollModel.screen.x,scrollModel.screen.y],[4,7]);
  assert.equal(cap("rin","3"),"\x1b[3T");
  scrollWrite(cap("rin","3"));
  assert.deepEqual(text(),["HEADER","","","","D","E","F","FOOTER"]);
  assert.deepEqual([scrollModel.screen.x,scrollModel.screen.y],[4,7]);

  const model=new TerminalModel(16,8);
  const write=(...parts)=>model.write(Buffer.from(parts.join("")));
  write(cap("clear"),"original",cap("smcup"),cap("cup","2","3"),cap("setaf","196"),cap("setab","25"),"A",cap("op"),"B");
  assert.ok(model.alt);
  assert.deepEqual(model.screen.grid[2].slice(3,5).map(c=>[c.ch,c.fg,c.bg]),[["A",196,25],["B",-1,-1]]);
  write(cap("cup","3","4"),cap("smacs"),"lqk",cap("rmacs"));
  assert.equal(model.screen.grid[3].slice(4,7).map(c=>c.ch).join(""),"┌─┐");
  write(cap("civis"),cap("smkx"));
  assert.equal(model.cursorVisible,false);
  assert.equal(model.applicationCursor,true);
  assert.equal(model.applicationKeypad,true);
  for(const [key,name] of [["ArrowUp","kcuu1"],["ArrowDown","kcud1"],["ArrowRight","kcuf1"],
    ["ArrowLeft","kcub1"],["Home","khome"],["End","kend"],["PageUp","kpp"],["PageDown","knp"]]){
    const encoded=encodeKey({key},model.applicationCursor,model.applicationKeypad);
    assert.equal(Buffer.from(encoded).toString(),cap(name),key);
  }
  const keys=[["Tab","kcbt",true,false,"KEY_BTAB"]];
  for(let i=1;i<=48;i++){
    const group=Math.floor((i-1)/12);
    keys.push([`F${(i-1)%12+1}`,`kf${i}`,Boolean(group&1),Boolean(group&2),`KEY_F(${i})`]);
  }
  for(let i=49;i<=63;i++)
    keys.push([`F${(i-1)%12+1}`,`kf${i}`,i>=61,false,`KEY_F(${i})`,true]);
  const navigation=[["ArrowUp","kUP"],["ArrowDown","kDN"],["ArrowRight","kRIT","KEY_SRIGHT"],
    ["ArrowLeft","kLFT","KEY_SLEFT"],["Home","kHOM","KEY_SHOME"],["End","kEND","KEY_SEND"],
    ["Insert","kIC","KEY_SIC"],["Delete","kDC","KEY_SDC"],["PageUp","kPRV","KEY_SPREVIOUS"],
    ["PageDown","kNXT","KEY_SNEXT"]];
  for(const [shiftKey,ctrlKey,altKey,suffix] of [
    [true,false,false,""],[false,true,false,"5"],[true,true,false,"6"],
    [false,false,true,"3"],[true,false,true,"4"],[false,true,true,"7"]]){
    for(const [key,name,known] of navigation)
      keys.push([key,name+suffix,shiftKey,ctrlKey,(!suffix&&known)||name+suffix,altKey]);
  }
  // keypad(True) sends smkx and requests application keypad mode. Digits and
  // operators are still plain text when that mode or physical NumLock says so.
  const keypad=[
    ["0","Numpad0","kpZRO"],["1","Numpad1","kc1","KEY_C1"],
    ["2","Numpad2","kc2"],["3","Numpad3","kc3","KEY_C3"],
    ["4","Numpad4","kb1"],["5","Numpad5","kb2","KEY_B2"],
    ["6","Numpad6","kb3"],["7","Numpad7","ka1","KEY_A1"],
    ["8","Numpad8","ka2"],["9","Numpad9","ka3","KEY_A3"],
    ["*","NumpadMultiply","kpMUL"],["+","NumpadAdd","kpADD"],
    [",","NumpadComma","kpCMA"],["-","NumpadSubtract","kpSUB"],
    [".","NumpadDecimal","kpDOT"],["/","NumpadDivide","kpDIV"],
    ["Enter","NumpadEnter","kent","KEY_ENTER"],
  ];
  for(const [key,code,capability,decoded=capability] of keypad){
    keys.push([key,capability,false,false,decoded,false,code]);
    const plain=key==="Enter"?"\r":key;
    for(const [enabled,numlock] of [[false,false],[true,true]])
      assert.equal(Buffer.from(encodeKey({key,code,getModifierState:k=>numlock&&k==="NumLock"},true,enabled)).toString(),plain,code);
  }
  assert.deepEqual(encodeKey({key:"End",code:"Numpad1"},true,true),
    encodeKey({key:"1",code:"Numpad1"},true,true),"physical key and navigation label agree with NumLock off");
  // Apps may switch DECNKM off independently of the curses key decoder.
  keys.push(["Clear","kbeg",false,false,"KEY_BEG",false,"Numpad5"]);
  const encoded=keys.map(([key,name,shiftKey,ctrlKey,,altKey,code])=>{
    const bytes=Buffer.from(encodeKey({key,shiftKey,ctrlKey,altKey,code},model.applicationCursor,model.applicationKeypad&&name!=="kbeg"));
    assert.deepEqual(bytes,value("tput",[name]),key);
    return bytes;
  });
  // Real curses keypad decoder, with bytes from the APKC input encoder.
  // The child announces readiness only after setting its tty to cbreak.
  const witness=value("python3",["-c",String.raw`
import os, pty, subprocess, sys
master, slave=pty.openpty()
child_code = """
import curses, os, sys
scr=curses.initscr()
try:
  curses.noecho()
  curses.cbreak()
  scr.keypad(True)
  scr.timeout(1000)
  print("READY", file=sys.stderr, flush=True)
  result=[curses.keyname(scr.getch()).decode("ascii") for _ in range(int(os.environ["APKC_KEY_COUNT"]))]
  print(",".join(result), file=sys.stderr, flush=True)
finally:
  curses.endwin()
"""
with subprocess.Popen([sys.executable,"-c",child_code],stdin=slave,stdout=slave,stderr=subprocess.PIPE,
                      env={**os.environ,"APKC_KEY_COUNT":sys.argv[2]}) as child:
  os.close(slave)
  try:
    assert child.stderr.readline()==b"READY\n"
    packet=bytes.fromhex(sys.argv[1])
    assert os.write(master,packet)==len(packet)
    _, result=child.communicate(timeout=6)
    assert child.returncode==0, result
    sys.stdout.buffer.write(result)
  finally:
    if child.poll() is None: child.kill()
    os.close(master)
`,Buffer.concat(encoded).toString("hex"),String(keys.length)]).toString().trim().split(",");
  assert.deepEqual(witness,keys.map(key=>key[4]));
  write(cap("rmkx"),cap("cnorm"),cap("rmcup"));
  assert.equal(model.cursorVisible,true);
  assert.equal(model.applicationCursor,false);
  assert.equal(model.applicationKeypad,false);
  assert.equal(model.alt,null);
  assert.equal(model.screen.grid[0].slice(0,8).map(c=>c.ch).join(""),"original");

  // Actual ncurses full-screen drawing, separate from tput command examples.
  const output=value("python3",["-c",`
import curses, os, sys
scr=curses.initscr()
try:
  curses.start_color()
  curses.use_default_colors()
  curses.init_pair(1, 196, 25)
  scr.addstr(2, 3, "NC", curses.color_pair(1) | curses.A_BOLD)
  scr.addstr(4, 0, "X" * 38 + "done")
  scr.addstr(5, 3, "HIDE", curses.A_BOLD | curses.A_INVIS)
  scr.addstr(5, 7, "REST")
  scr.addstr(6, 3, "RING", curses.A_BLINK | curses.A_UNDERLINE)
  scr.addstr(6, 7, "STOP")
  scr.addstr(7, 3, "FAINT", curses.A_DIM | curses.A_REVERSE)
  scr.addch(7, 8, curses.ACS_ULCORNER)
  scr.addch(7, 9, "q")
  scr.refresh()
  sys.stdout.flush()
finally:
  os._exit(0 if sys.exc_info()[0] is None else 1)
`]);
  assert.ok(output.includes(Buffer.from("X\x1b[37b")),"ncurses chose APKC REP "+JSON.stringify(output.toString()));
  const rendered=new TerminalModel(80,24);
  for(const byte of output) rendered.write(Uint8Array.of(byte));
  rendered.finish();
  assert.deepEqual(rendered.screen.grid[2].slice(3,5).map(c=>[c.ch,c.fg,c.bg,c.bold]),
    [["N",196,25,true],["C",196,25,true]]);
  assert.equal(rendered.screen.grid[4].map(c=>c.ch).join("").trimEnd(),"X".repeat(38)+"done");
  const cells=(y,start,len)=>rendered.screen.grid[y].slice(start,start+len);
  assert.deepEqual(cells(5,3,5).map(c=>[c.ch,c.bold,c.conceal]),
    [..."HIDE"].map(ch=>[ch,true,true]).concat([["R",false,false]]));
  assert.deepEqual(cells(6,3,5).map(c=>[c.ch,c.blink,c.underline]),
    [..."RING"].map(ch=>[ch,true,true]).concat([["S",false,false]]));
  assert.deepEqual(cells(7,3,7).map(c=>[c.ch,c.faint,c.inverse]),
    [..."FAINT"].map(ch=>[ch,true,true]).concat([["┌",false,false],["q",false,false]]));
  console.log("APKC_256COLOR_TERMINFO_TIC_TPUT_NCURSES_MODEL_OK");
}finally{rmSync(tmp,{recursive:true,force:true});}
