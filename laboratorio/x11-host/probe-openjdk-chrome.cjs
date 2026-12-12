// Usage: node probe-openjdk-chrome.cjs URL_FILE JAVA_LOG CHROME
// Run ONLY against a dedicated test display. The fixture and xmessage are
// already started by the host test harness, not by this browser program.
const {chromium}=require("playwright"), assert=require("node:assert/strict"), fs=require("node:fs"),cp=require("node:child_process");
const [urlPath,javaLog,chrome]=process.argv.slice(2);
const sleep=ms=>new Promise(r=>setTimeout(r,ms));
const info=(name)=>cp.spawnSync("xwininfo",["-name",name],{encoding:"utf8"}).stdout||"";
(async()=>{
const u=fs.readFileSync(urlPath,"utf8").trim();
const b=await chromium.launch({executablePath:chrome,args:["--disable-background-networking"]});
try{
const p=await b.newPage();await p.goto(u);await p.getByText("Pantalla X11 conectada.",{exact:true}).waitFor({timeout:5000});
const surf=p.locator("canvas"),box=await surf.boundingBox();
assert(info("Cliente Xmessage").includes("IsViewable"));
const pix=async()=>surf.evaluate(el=>el.toDataURL());
const before=await pix();
await p.mouse.click(box.x+147,box.y+80);
let details;
for(let i=0;i<30;i++){details=info("New record");if(details.includes("IsViewable"))break;await sleep(100);}
assert(details.includes("IsViewable"),details);
const extract=(re)=>Number(details.match(re)[1]);
const x=extract(/Absolute upper-left X:\s*(-?\d+)/),y=extract(/Absolute upper-left Y:\s*(-?\d+)/);
const xid=details.match(/Window id: (0x[0-9a-f]+)/)[1];
cp.execFileSync("python3",["-c",'import ctypes as C,sys;x=C.CDLL("libX11.so.6");x.XOpenDisplay.restype=C.c_void_p;x.XSetInputFocus.argtypes=[C.c_void_p,C.c_ulong,C.c_int,C.c_ulong];x.XSync.argtypes=[C.c_void_p,C.c_int];d=x.XOpenDisplay(None);assert d;x.XSetInputFocus(d,int(sys.argv[1],16),1,0);x.XSync(d,0)',xid]);
await sleep(200);
assert.notEqual(await pix(),before);
await p.mouse.click(box.x+x+105,box.y+y+16);
await sleep(250);
for(const key of "swing42"){
const response=p.waitForResponse(res=>res.url().endsWith("/input")&&res.request().method()==="POST");
await p.keyboard.press(key);assert.equal((await response).status(),204);await sleep(35);
}
await p.keyboard.press("Enter");
let log;
for(let i=0;i<30;i++){log=fs.readFileSync(javaLog,"utf8");if(log.includes("OPENJDK_SWING_RECORD 1 swing42"))break;await sleep(100);}
assert.match(log,/OPENJDK_SWING_READY sun.awt.X11.XToolkit/);
assert.match(log,/OPENJDK_SWING_RECORD 1 swing42/);
assert(!info("New record").includes("IsViewable"));
assert(info("Cliente Xmessage").includes("IsViewable"));
assert.notEqual(await pix(),before);
console.log("CHROME_TO_REAL_XORG_TO_STOCK_OPENJDK_SWING_MODAL_TABLE_AND_OTHER_CLIENT_OK");
}finally{await b.close()}
})().catch(e=>{console.error(e);process.exitCode=1});
