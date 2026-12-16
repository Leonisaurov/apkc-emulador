const { chromium } = require('playwright');
const assert = require('node:assert/strict');
const [base] = process.argv.slice(2);
if (!base) throw new Error('Uso: CHROME=... node probar-xcalc-preflight.cjs URL_LOCAL');
(async()=>{
 const browser=await chromium.launch({executablePath:process.env.CHROME});
 try{
  for(const mode of [0,1,2,3,4]){
   const page=await browser.newPage(); let config;
   await page.route('**/sizes',async r=>{
    const res=await r.fetch(), info=await res.json();assert.equal(info.xcalcBuiltIn,1);
    if(mode===0) delete info.xcalcBuiltIn;
    if(mode===2) info.elfSha256='0'.repeat(64);
    if(mode===3) info.xcalcBuiltIn='1';
    if(mode===4) info.javafxSha256='0'.repeat(64);
    await r.fulfill({response:res,json:info});
   });
   await page.route('**/libv86.js', r=>r.fulfill({contentType:'application/javascript',body:'window.V86=class { constructor(cfg) { window.testConfig=cfg; } add_listener(){} };'}));
   await page.goto(new URL('java-desktop/',base).href);
   const xcalc=page.locator('#boot-xcalc');
   assert.equal(await xcalc.isVisible(),mode===1);
   assert.equal(await xcalc.isEnabled(),mode===1);
   if(mode===1){
    assert.equal(await page.locator('#jar-file').evaluate(n=>n.files.length),0);
    await xcalc.click();
    await page.waitForFunction(()=>window.testConfig);
    assert.equal(await page.evaluate(()=>window.testConfig.net_device.type),'none');
    assert.match(await page.evaluate(()=>window.testConfig.cmdline),/ apkc\.xcalc=1$/);
    assert(!await page.evaluate(()=>Object.hasOwn(window.testConfig,'cdrom')));
   }
   await page.close();
  }
  console.log('XCALC_BUILTIN_PROFILE_UI_CMDLINE_ISOLATION_AND_STALE_METADATA_CONTROLS_OK');
 }finally{ await browser.close(); }
})().catch(e=>{console.error(e);process.exitCode=1;});
