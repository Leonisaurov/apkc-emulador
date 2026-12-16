const { chromium }=require('playwright');
const assert=require('node:assert/strict'),fs=require('node:fs'),crypto=require('node:crypto');
const [origin,jar,mode='help',dependency]=process.argv.slice(2);
assert(/^http:\/\/127\.0\.0\.1:[0-9]+$/.test(origin));
assert(['help','empty','literal','bench','termdb'].includes(mode));
const digest=file=>crypto.createHash('sha256').update(fs.readFileSync(file)).digest('hex');
const sha=digest(jar), picocliSha='f86e30fffd10d2b13b8caa8d4b237a7ee61f2ffccf5b1941de718b765d235bf8';
if(mode==='bench')assert.equal(digest(dependency),picocliSha);
else if(mode!=='termdb')assert.equal(sha,picocliSha);
(async()=>{
  const browser=await chromium.launch({executablePath:process.env.CHROME||undefined,args:['--disable-background-networking']});
  const page=await browser.newPage({viewport:{width:390,height:720},isMobile:true,hasTouch:true});
  const blocked=[],errors=[];
  page.on('pageerror',e=>errors.push(String(e)));
  page.on('websocket',w=>blocked.push(w.url()));
  await page.route('**/*',r=>r.request().url().startsWith(origin+'/java-desktop/')&&r.request().method()==='GET'&&r.request().postData()===null
    ?r.continue():(blocked.push(r.request().url()),r.abort()));
  await page.addInitScript(()=>{
    const lines=[];
    window.ptyProof=lines;
    let vm=null;
    Object.defineProperty(window,'vm',{configurable:true,get:()=>vm,set(next){
      vm=next;
      if(!next||typeof next.add_listener!=='function')return;
      let line='',overflow=false;
      next.add_listener('serial0-output-byte',n=>{
        if(n===10){
          if(!overflow&&lines.length<300&&line.startsWith('APKC_'))lines.push(line);
          line='';overflow=false;
        }else if(n!==13){
          if(line.length<8192)line+=String.fromCharCode(n);else overflow=true;
        }
      });
    }});
  });
  try{
    await page.goto(origin+'/java-desktop/');
    await page.locator('#executable-mode').selectOption('terminal');
    await page.getByLabel('JAR local',{exact:true}).setInputFiles(jar);
    if(mode==='bench')await page.locator('#jar-deps').setInputFiles(dependency);
    const hasArgs=mode==='help'||mode==='literal';
    if(hasArgs){
      await page.getByText('Argumentos de consola',{exact:true}).tap();
      await page.getByLabel('Un argumento por línea').fill(mode==='help'?'--help':'--help extra');
    }
    await page.getByRole('button',{name:'Abrir consola'}).tap();
    await page.waitForFunction(()=>window.ptyProof.some(x=>/^APKC_TTY_EXIT |^APKC_TTY_ERROR |^APKC_LOCAL_JAR_REJECTED /.test(x)),null,{timeout:330000});
    const lines=await page.evaluate(()=>window.ptyProof);
    for(const exact of ['APKC_LOCAL_JAR_NIC_FREE','APKC_LOCAL_JAR_CD_READ_ONLY',
      'APKC_LOCAL_JAR_SHA256 '+sha,'APKC_LOCAL_JAR_UID_CAPS_GUARD_OK','APKC_LOCAL_JAR_CONTROLLING_TTY_READY',
      'APKC_TTY_READY 24 80','APKC_TTY_EXIT 0'])assert(lines.includes(exact),exact);
    assert.equal(lines.includes('APKC_LOCAL_JAR_ARGV_VALIDATED'),hasArgs);
    const out=Buffer.concat(lines.filter(s=>s.startsWith('APKC_TTY_DATA ')).map(s=>Buffer.from(s.slice(14),'base64')))
      .toString('utf8').replace(/\x1b\[[0-9;]*m/g,'');
    if(mode!=='bench'&&mode!=='termdb')assert.equal(out.includes("Missing required parameter: '<commandLineFQCN>'"),mode!=='help',out);
    if(mode==='bench'){
      const records=[...out.matchAll(/APKC_PICOCLI_MODE_(INT|C1) (\d+) ([a-f0-9]{64})/g)];
      assert.deepEqual(records.map(x=>x[1]),["INT","C1","C1","INT","INT","C1"],out);
      assert.equal(new Set(records.map(x=>x[3])).size,1,out);
      assert(out.includes("APKC_PICOCLI_MODES_SIX_EXACT_OUTPUTS_OK"),out);
      console.log("APKC_PICOCLI_COMPARABLE_C1_INT_ON_REAL_I386_PTY_OK",records.map(x=>[x[1],Number(x[2])]));
    }
    if(mode==='help')assert(out.includes('Generates a bash completion script for the specified command class.'),out);
    if(mode==='help'&&process.env.APKC_CHECK_HISTORY==="1"){
      await page.getByText("Salida anterior",{exact:true}).tap();
      const earlier=page.getByLabel("Texto de la salida anterior",{exact:true});
      await page.waitForFunction(()=>/Usage: picocli\.AutoComplete/.test(document.querySelector(".apkc-terminal-history[open] pre")?.textContent??""),null,{timeout:6000});
      const prior=await earlier.textContent();
      assert.match(prior,/Usage: picocli\.AutoComplete/);
      await page.getByRole("button",{name:"Borrar salida anterior"}).tap();
      assert.equal(await earlier.textContent(),"Todavía no hay salida anterior.");
      console.log("APKC_PICOCLI_REAL_TTY_USAGE_SCROLLBACK_SURVIVES_EXIT_OK");
    }
    if(mode==='termdb'){
      assert(out.includes("APKC_REAL_I386_TERMINFO_BYTES_OK"),out);
      const painted=page.getByText("TERMINFOPROOF",{exact:true});
      await painted.waitFor({timeout:10000});
      assert.deepEqual(await painted.evaluate(n=>[getComputedStyle(n).color,getComputedStyle(n).backgroundColor]),
        ["rgb(255, 0, 0)","rgb(0, 95, 175)"]);
      console.log("APKC_TERMINAL_REAL_I386_TPUT_RENDERED_EXACT_COLORS_OK");
    }
    assert.deepEqual([blocked,errors],[[],[]]);
    if(mode!=='bench'&&mode!=='termdb')console.log('APKC_PICOCLI_REAL_TACTILE_TERMINAL_ARGV_OK',mode,out.length);
  }catch(e){
    const receipt=await page.evaluate(()=>({status:document.querySelector('#status')?.textContent,
      lines:window.ptyProof.filter(x=>!x.startsWith('APKC_TTY_DATA ')).slice(-32),
      chunks:window.ptyProof.filter(x=>x.startsWith('APKC_TTY_DATA ')).slice(0,12),tail:(window.serial||'').slice(-1800)}));
    const {chunks,...meta}=receipt;
    console.error(meta,Buffer.concat(chunks.map(s=>Buffer.from(s.slice(14),'base64'))).toString('utf8').slice(0,1200));throw e;
  }finally{await browser.close();}
})().catch(e=>{console.error(e);process.exitCode=1;});
