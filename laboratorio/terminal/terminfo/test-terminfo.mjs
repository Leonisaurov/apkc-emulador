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
const env={PATH:"/usr/bin:/bin",TERMINFO:tmp,TERMINFO_DIRS:tmp,HOME:tmp,TERM:"apkc-256color",LC_ALL:"C.UTF-8"};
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
  // Read the *fixture's* compiled terminfo in this test only. The model
  // contains no process execution or dynamic environment lookups.
  const caps=[["colors","Co"],["pairs","pa"],["kcuu1","ku"],["kcud1","kd"],["kcuf1","kr"],["kcub1","kl"],
    ["khome","kh"],["kend","@7"],["kpp","kP"],["knp","kN"],["kich1","kI"],["kdch1","kD"],["kbs","kb"],["kcbt","kB"],["kent","@8"]];
  for(let i=1;i<=12;i++)caps.push(["kf"+i,i<10?"k"+i:i===10?"k;":"F"+(i-10)]);
  const virtual=new TerminalModel(),hx=s=>Buffer.from(s,"ascii").toString("hex").toUpperCase();
  for(const [name,alias] of caps){
    const actual=value("tput",[name]);
    const expected=(name==="colors"||name==="pairs")?actual.toString().trimEnd():actual.toString();
    const response=virtual.write(Buffer.from("\x1bP+q"+hx(name)+";"+hx(alias)+"\x1b\\"));
    assert.deepEqual(response,[name,alias].map(key=>"\x1bP1+r"+hx(key)+"="+hx(expected)+"\x1b\\"),name);
  }
  console.log("APKC_TERMINAL_XTGETTCAP_MATCHES_PINNED_TERMINFO_OK");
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
  for(const [key,name] of [["ArrowUp","kcuu1"],["ArrowDown","kcud1"],["ArrowRight","kcuf1"],
    ["ArrowLeft","kcub1"],["Home","khome"],["End","kend"],["PageUp","kpp"],["PageDown","knp"]]){
    const encoded=encodeKey({key},model.applicationCursor,model.applicationKeypad);
    assert.equal(Buffer.from(encoded).toString(),cap(name),key);
  }
  const keys=[["Tab","kcbt",true]];
  for(let i=1;i<=24;i++)keys.push([`F${i>12?i-12:i}`,`kf${i}`,i>12]);
  const encoded=keys.map(([key,name,shiftKey])=>{
    const bytes=Buffer.from(encodeKey({key,shiftKey}));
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
  result=[curses.keyname(scr.getch()).decode("ascii") for _ in range(25)]
  print(",".join(result), file=sys.stderr, flush=True)
finally:
  curses.endwin()
"""
with subprocess.Popen([sys.executable,"-c",child_code],stdin=slave,stdout=slave,stderr=subprocess.PIPE) as child:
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
`,Buffer.concat(encoded).toString("hex")]).toString().trim().split(",");
  assert.deepEqual(witness,["KEY_BTAB",...Array.from({length:24},(_,i)=>`KEY_F(${i+1})`)]);
  write(cap("rmkx"),cap("cnorm"),cap("rmcup"));
  assert.equal(model.cursorVisible,true);
  assert.equal(model.applicationCursor,false);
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
  scr.refresh()
  sys.stdout.flush()
finally:
  os._exit(0 if sys.exc_info()[0] is None else 1)
`]);
  const rendered=new TerminalModel(80,24);
  for(const byte of output) rendered.write(Uint8Array.of(byte));
  rendered.finish();
  assert.deepEqual(rendered.screen.grid[2].slice(3,5).map(c=>[c.ch,c.fg,c.bg,c.bold]),
    [["N",196,25,true],["C",196,25,true]]);
  console.log("APKC_256COLOR_TERMINFO_TIC_TPUT_NCURSES_MODEL_OK");
}finally{rmSync(tmp,{recursive:true,force:true});}
