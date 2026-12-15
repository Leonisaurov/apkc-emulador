const assert=require("node:assert/strict"),fs=require("node:fs"),path=require("node:path");
const {chromium}=require("playwright");
(async()=>{
 const browser=await chromium.launch({executablePath:process.env.CHROME||undefined,args:["--disable-background-networking"]});
 try{
  const page=await browser.newPage({isMobile:true,hasTouch:true,viewport:{width:390,height:720}});
  await page.setContent("<label><input type=checkbox id=pad> Usar mando</label><output></output>");
  const src="data:text/javascript;base64,"+fs.readFileSync(path.join(__dirname,"gamepad-input.js")).toString("base64");
  await page.evaluate(async src=>{
   const {gamepadInput}=await import(src);
   window.sample={index:0,id:"fixture",connected:true,mapping:"standard",axes:[0,0],buttons:Array.from({length:16},()=>({pressed:false}))};
   window.reads=0;
   Object.defineProperty(navigator,"getGamepads",{value:()=>{reads++;return [sample];}});
   const input=gamepadInput({window,document,isActive:()=>true,onKey:key=>{document.querySelector("output").textContent+=key+" ";}});
   document.querySelector("#pad").onchange=e=>input.enable(e.target.checked);
  },src);
  await page.waitForTimeout(30);assert.equal(await page.evaluate(()=>reads),0);
  await page.locator("#pad").tap();
  await page.waitForFunction(()=>reads>0);
  await page.evaluate(()=>{sample.buttons[12].pressed=true;});
  await page.waitForFunction(()=>document.querySelector("output").textContent==="ArrowUp ");
  await page.evaluate(()=>{
   Object.defineProperty(document,"hidden",{configurable:true,value:true});
   document.dispatchEvent(new Event("visibilitychange"));
   window.before=reads;
   sample.buttons[12].pressed=false;sample.buttons[0].pressed=true;
  });
  await page.waitForTimeout(100);assert.equal(await page.evaluate(()=>reads),await page.evaluate(()=>before));
  await page.evaluate(()=>{
   delete document.hidden;document.dispatchEvent(new Event("visibilitychange"));
  });
  await page.waitForFunction(()=>reads>before);
  assert.equal(await page.locator("output").textContent(),"ArrowUp ");
  await page.evaluate(()=>{sample.buttons[0].pressed=false;window.before=reads;});
  await page.waitForFunction(()=>reads>before+1);
  await page.evaluate(()=>{sample.buttons[0].pressed=true;});
  await page.waitForFunction(()=>document.querySelector("output").textContent==="ArrowUp Enter ");
  console.log("APKC_GAMEPAD_CHROMIUM_TOUCH_OPT_IN_TAB_VISIBILITY_OK");
 }finally{await browser.close();}
})().catch(e=>{console.error(e);process.exitCode=1;});
