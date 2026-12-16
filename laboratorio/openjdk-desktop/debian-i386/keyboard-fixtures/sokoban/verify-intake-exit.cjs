const {chromium}=require('playwright');
const assert=require('node:assert/strict'),crypto=require('node:crypto'),fs=require('node:fs');
const [origin,jar]=process.argv.slice(2);
const sha='a147c7de0af6b32e493906cb1f6474632052a59f25ac47f1f166b3eb43242683';
assert(/^http:\/\/127\.0\.0\.1:\d+$/.test(origin));
assert.equal(fs.statSync(jar).size,40209);
assert.equal(crypto.createHash('sha256').update(fs.readFileSync(jar)).digest('hex'),sha);
(async()=>{
const browser=await chromium.launch({executablePath:process.env.CHROME,args:['--disable-background-networking']});
const page=await browser.newPage({viewport:{width:425,height:825},isMobile:true,hasTouch:true});
const blocked=[],errors=[];
page.on('pageerror',e=>errors.push(e.message));page.on('websocket',w=>blocked.push(w.url()));
await page.route('**/*',r=>{
 const q=r.request(); if(q.url().startsWith(origin+'/java-desktop/')&&q.method()==='GET'&&q.postData()===null)return r.continue();
 blocked.push(q.url());return r.abort();
});
const canvas=page.getByLabel('Pantalla de OpenJDK');
const serial=()=>page.evaluate(()=>window.serial||'');
try{
 await page.goto(origin+'/java-desktop/');
 await page.getByLabel('JAR local',{exact:true}).setInputFiles(jar);
 await page.getByLabel('Pantalla X11 amplia').check();
 await page.getByRole('button',{name:'Abrir JAR',exact:true}).tap();
 await page.waitForFunction(()=>(window.serial||'').includes('APKC_LOCAL_JAR_EXITED 0'),null,{timeout:190000});
 const state=await serial();
 for(const mark of ['APKC_SOKOBAN_AUTHOR_DATA_READY','APKC_LOCAL_JAR_NIC_FREE','APKC_LOCAL_JAR_CD_READ_ONLY','APKC_LOCAL_JAR_UID_CAPS_GUARD_OK',
  'APKC_LOCAL_JAR_SHA256 '+sha,'APKC_LOCAL_JAR_VALIDATED','APKC_LOCAL_JAR_STARTED_AS_UID_1000'])assert(state.includes(mark),mark);
 assert(!state.includes('APKC_LOCAL_JAR_WINDOW_MAPPED'),'If this now opens, investigate play rather than recording this old outcome');
 assert(!await canvas.isVisible());
 await page.waitForFunction(()=>window.vm===null,null,{timeout:30000});
 assert.deepEqual([blocked,errors],[[],[]]);
 console.log('APKC_SOKOBAN_JAVA17_REBUILD_ADMITTED_EARLY_EXIT_NO_WINDOW');
}catch(e){
 console.error((await serial().catch(()=>'')).slice(-4500));throw e;
}finally{await browser.close();}
})().catch(e=>{console.error(e);process.exitCode=1});
