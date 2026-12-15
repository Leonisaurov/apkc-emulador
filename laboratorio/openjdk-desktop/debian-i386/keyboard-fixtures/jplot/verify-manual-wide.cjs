const {chromium}=require('playwright');
const assert=require('node:assert/strict'),crypto=require('node:crypto'),fs=require('node:fs');
const [origin,jar,dir]=process.argv.slice(2);
const sha='a6a955380b42d198993b67c4e5e58728669339340951828b00e5424416274a74';
assert(/^http:\/\/127\.0\.0\.1:\d+$/.test(origin));
assert.equal(fs.statSync(jar).size,321084);
assert.equal(crypto.createHash('sha256').update(fs.readFileSync(jar)).digest('hex'),sha);
(async()=>{
const b=await chromium.launch({executablePath:process.env.CHROME,args:['--disable-background-networking']});
const p=await b.newPage({viewport:{width:425,height:825},isMobile:true,hasTouch:true});
const errs=[],blocked=[];
p.on('pageerror',e=>errs.push(e.message));p.on('websocket',w=>blocked.push(w.url()));
await p.route('**/*',r=>{const q=r.request(); if(q.url().startsWith(origin+'/java-desktop/')&&q.method()==='GET'&&q.postData()===null)return r.continue();blocked.push(q.url());return r.abort();});
const c=p.getByLabel('Pantalla de OpenJDK');
const capture=async f=>{
 if(dir)fs.writeFileSync(dir+'/'+f,Buffer.from(await c.evaluate(e=>e.toDataURL().split(',')[1]),'base64'),{flag:'wx'});
};
const tap=async(x,y)=>{
 assert(x>=0&&x<1024&&y>=0&&y<768);
 await c.scrollIntoViewIfNeeded();
 const r=await c.boundingBox();assert(r);
 await p.touchscreen.tap(r.x+(x+.5)*r.width/1024,r.y+(y+.5)*r.height/768);
};
try{
 await p.goto(origin+'/java-desktop/');
 await p.getByLabel('JAR local',{exact:true}).setInputFiles(jar);
 await p.locator('#wide-desktop').check();
 await p.locator('#launch-args-panel summary').click();
 await p.locator('#launch-args').fill('/tmp/apkc-user/curve.dat');
 await p.locator('#boot-jar').tap();
 await c.waitFor({timeout:200000});
 const state=await p.evaluate(()=>window.serial);
 for(const expected of ['APKC_LOCAL_JAR_NIC_FREE','APKC_LOCAL_JAR_CD_READ_ONLY','APKC_LOCAL_JAR_SHA256 '+sha,'APKC_LOCAL_JAR_WINDOW_MAPPED','APKC_LOCAL_JAR_SCREEN_1024_768_V1','APKC_LOCAL_JAR_STARTED_AS_UID_1000'])assert(state.includes(expected),expected);
 const pre=async([x,y,w,h])=>crypto.createHash('sha256').update(Buffer.from(await c.evaluate((e,rect)=>Array.from(e.getContext('2d').getImageData(...rect).data).filter((_,i)=>i%4!==3),[x,y,w,h]))).digest('hex');
 const fingerprint=async()=>await pre([363,206,40,32])==='e233a61b534958dffe75837ac41f7f108f19c0b8739baaa3266a213443d76dd2'&&await pre([261,270,487,137])==='0dadcfd8fbec6c237d5bbf4852cdfa7d139eb3e40955d053ea7f452486bacf2e';
 const rgb=()=>c.evaluate(e=>{
   const ctx=e.getContext('2d');
   const around=(x,y)=>{
     const rgba=ctx.getImageData(x-4,y-4,9,9).data;let n=0;
     for(let i=0;i<rgba.length;i+=4)if(rgba[i]<180&&Math.abs(rgba[i]-rgba[i+1])<=3&&rgba[i+2]-rgba[i]>=30)n++;
     return n;
   };
   return {on:[[554,317],[630,287],[706,235],[783,162],[859,70]].map(([x,y])=>around(x,y)),off:around(555,230)}
 });
 async function awaitProof(fn,label,max){
  for(let j=0;j<max;j++){
   const result=await fn(); if(result)return result;
   if(j%8===7)await p.locator('#refresh-frame').tap();
   await p.waitForTimeout(1400);
  }
  throw new Error(label);
 }
 await awaitProof(fingerprint,'No visible JPlot toolbar and dataset',55);
 assert.equal((await rgb()).on.filter(n=>n>=3).length,0,'Curve must not be visible before the manual click');
 await capture('proof-before.png');
 console.log('JPLOT_EXACT_PREVIEW',await rgb());
 await tap(382,221);
 const after=await awaitProof(async()=>{
   const sample=await rgb();
   if(Math.min(...sample.on)>=3&&sample.off===0)return sample;
 },'No curve in all five expected regions after touching graph button',62);
 await capture('proof-after.png');
 console.log('APKC_JPLOT_ORIGINAL_MANUAL_GRAPH_WIDE_FIVE_POINTS_OK',after);
 await p.locator('#stop-jar').tap();
 await p.waitForFunction(()=>window.vm===null,null,{timeout:30000});
 assert.deepEqual([blocked,errs],[[],[]]);
 console.log('JPLOT_CLOSED_NO_EXTERNAL_REQUESTS',sha);
}catch(e){console.error(await p.evaluate(()=>({serial:(window.serial||'').slice(-6000),status:document.querySelector('#status')?.textContent})));throw e}
finally{await b.close();}
})().catch(e=>{console.error(e);process.exitCode=1});
