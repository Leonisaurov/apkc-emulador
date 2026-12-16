const {chromium}=require("playwright");
const assert=require("node:assert/strict");
const fs=require("node:fs");
const [urlPath,eventPath,chrome] = process.argv.slice(2);
(async()=>{
const url=fs.readFileSync(urlPath,"utf8").trim(), o=new URL(url).origin;
const bad=await fetch(o+"/frame");assert.equal(bad.status,403);
const wrongOrigin=await fetch(o+"/input",{method:"POST",headers:{Origin:"http://wrong.invalid",Authorization:"Bearer "+new URL(url).hash.slice(1),"Content-Type":"application/json"},body:'{"kind":"click","x":52,"y":128}'});
assert.equal(wrongOrigin.status,403);
const b=await chromium.launch({executablePath:chrome,args:["--disable-background-networking"]});
try{
const ctx=await b.newContext();const leaks=[];const requests=[];
await ctx.route("**/*",r=>{if(!r.request().url().startsWith(o+"/")){leaks.push(r.request().url());return r.abort();}return r.continue();});
const p=await ctx.newPage();p.on("request",r=>requests.push(new URL(r.url()).pathname));
await p.goto(url);
await p.getByText("Pantalla X11 conectada.",{exact:true}).waitFor({timeout:5000});
assert.equal(await p.evaluate(()=>location.hash),"");
const surf=p.locator("canvas"); const box=await surf.boundingBox();
const pix=async (x,y)=>surf.evaluate((el,[x,y])=>[...el.getContext("2d").getImageData(x,y,1,1).data],[x,y]);
const firstA=await pix(180,85), firstB=await pix(500,250);
assert.deepEqual(firstA,[255,255,255,255]);assert.deepEqual(firstB,[255,255,255,255]);
await p.mouse.click(box.x+410,box.y+225);await p.waitForTimeout(350);await p.keyboard.press("a");await p.waitForTimeout(350);
assert.match(fs.readFileSync(eventPath,"utf8"),/ButtonPress event/);
assert.match(fs.readFileSync(eventPath,"utf8"),/keysym 0x61, a/);
await p.mouse.click(box.x+68,box.y+128);
await p.waitForFunction(()=>document.querySelector("canvas").getContext("2d").getImageData(180,85,1,1).data[0]===0);
assert.deepEqual(await pix(500,250),firstB);
assert.deepEqual(leaks,[]);
assert(requests.every(p=>["/","/viewer.js","/frame","/input"].includes(p)));
console.log("REAL_XORG_TWO_UNRELATED_CLIENTS_BROWSER_MOUSE_KEY_PIXELS_AND_AUTH_OK");
}finally{await b.close()}
})().catch(e=>{console.error(e);process.exitCode=1});
