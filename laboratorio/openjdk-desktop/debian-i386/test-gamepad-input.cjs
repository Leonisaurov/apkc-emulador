const assert=require("node:assert/strict"),fs=require("node:fs"),path=require("node:path");
(async()=>{
 const {gamepadInput}=await import("data:text/javascript;base64,"+fs.readFileSync(path.join(__dirname,"gamepad-input.js")).toString("base64"));
 let focus=true,view=true,reads=0,id=0,pads=[];
 const jobs=new Map(),keys=[];
 const doc=Object.assign(new EventTarget(),{hasFocus:()=>focus,hidden:false});
 const win=Object.assign(new EventTarget(),{navigator:{getGamepads(){reads++;return pads;}},
  requestAnimationFrame(fn){jobs.set(++id,fn);return id;},cancelAnimationFrame(id){jobs.delete(id);}});
 const tick=()=>{for(const [id,fn] of [...jobs]){jobs.delete(id);fn();}};
 const pad=(index)=>({id:"fixture"+index,index,mapping:"standard",connected:true,axes:[0,0],buttons:Array.from({length:16},()=>({pressed:false}))});
 const a=pad(0),b=pad(1);pads=[a,b];
 const g=gamepadInput({window:win,document:doc,isActive:()=>view,onKey:key=>keys.push(key)});
 tick();assert.equal(reads,0);
 a.axes[0]=.82; b.axes[1]=.9;g.enable(true);tick();assert.deepEqual(keys,[]);
 a.axes[0]=.2;tick();a.axes[0]=.61;tick();assert.deepEqual(keys,[]);
 a.axes[0]=.65;tick();a.axes[0]=.43;tick();a.axes[0]=.65;tick();assert.deepEqual(keys,["ArrowRight"]);
 a.axes[0]=0;tick();a.buttons[0].pressed=true;tick();assert.deepEqual(keys,["ArrowRight","Enter"]);
 const clear=()=>assert.equal(jobs.size,0);
 doc.hidden=true;doc.dispatchEvent(new Event("visibilitychange"));clear();const n=reads;tick();assert.equal(reads,n);
 doc.hidden=false;doc.dispatchEvent(new Event("visibilitychange"));tick();assert.equal(keys.length,2);
 a.buttons[0].pressed=false;tick();pads=[b];win.dispatchEvent(Object.assign(new Event("gamepaddisconnected"),{gamepad:a}));tick();
 assert.equal(keys.length,2,"replacement must return neutral");b.axes[1]=0;tick();b.buttons[13].pressed=true;tick();
 assert.equal(keys.at(-1),"ArrowDown");
 view=false;g.sync();clear();view=true;g.sync();tick();assert.equal(keys.length,3);
 focus=false;win.dispatchEvent(new Event("blur"));clear();focus=true;win.dispatchEvent(new Event("focus"));tick();assert.equal(keys.length,3);
 g.enable(false);clear();g.dispose();win.dispatchEvent(new Event("focus"));clear();
 console.log("APKC_GAMEPAD_OPT_IN_SINGLE_NEUTRAL_HYSTERESIS_VISIBILITY_OK");
})().catch(e=>{console.error(e);process.exitCode=1;});
