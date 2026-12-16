const {chromium}=require("playwright");
const assert=require("node:assert/strict"), fs=require("node:fs"), crypto=require("node:crypto");
const [rawOrigin,jar]=process.argv.slice(2), origin=rawOrigin?.replace(/\/$/, "");
assert(/^http:\/\/127\.0\.0\.1:\d+$/.test(origin));
(async()=>{
 const browser=await chromium.launch({executablePath:process.env.CHROME,args:["--disable-background-networking"]});
 let page,timer;
 try {
  page=await browser.newPage({viewport:{width:425,height:825},isMobile:true,hasTouch:true});
  const errors=[], forbidden=[];
  page.on("pageerror",e=>errors.push(e.message));
  page.on("websocket",ws=>forbidden.push(ws.url()));
  await page.route("**/*",r=>{
   const q=r.request();
   if(q.method()==="GET"&&q.url().startsWith(origin+"/java-desktop/")&&q.postData()===null)return r.continue();
   forbidden.push(q.method()+" "+q.url());return r.abort();
  });
  await page.goto(origin+"/java-desktop/");
  await page.locator("#executable-mode").selectOption("terminal");
  await page.getByLabel("JAR local",{exact:true}).setInputFiles(jar);
  await page.getByRole("button",{name:"Abrir consola"}).click();
  timer=setInterval(async()=>{try {console.log("CURSOR_PROGRESS",await page.locator("#status").innerText(),(await page.evaluate(()=>window.serial||"")).slice(-130));}catch{}},12000);
  const term=page.getByRole("region",{name:"Terminal Java"});
  const marker=(n,timeout=25000)=>term.getByText("CURSOR-PHASE-"+n).waitFor({timeout});
  const button=name=>page.getByRole("button",{name,exact:true}).tap();
  await marker(1,175000);
  const hash=crypto.createHash("sha256").update(fs.readFileSync(jar)).digest("hex"), serial=await page.evaluate(()=>window.serial);
  for(const value of ["APKC_LOCAL_JAR_NIC_FREE","APKC_LOCAL_JAR_CD_READ_ONLY","APKC_LOCAL_JAR_STARTED_AS_UID_1000",
                      "APKC_LOCAL_JAR_CONTROLLING_TTY_READY","APKC_LOCAL_JAR_SHA256 "+hash])assert(serial.includes(value),value);
  await button("Flecha arriba");
  await term.focus();
  await term.press("ArrowLeft");
  await term.press("Home");
  await page.locator("#terminal-enter").tap();
  await marker(2);
  await page.setViewportSize({width:825,height:425});
  await button("Flecha abajo");
  await button("Flecha derecha");
  await term.focus();
  await term.press("End");
  await page.locator("#terminal-enter").tap();
  await marker(3);
  await button("Flecha arriba");
  await page.locator("#terminal-enter").tap();
  await term.getByText("CURSOR-EXACT-BYTES-OK").waitFor({timeout:25000});
  await page.getByText("La consola Java terminó. Código: 0.").waitFor({timeout:25000});
  assert.equal(await term.getByText("CURSOR-BYTE-MISMATCH").count(),0);
  assert.deepEqual([errors,forbidden],[[],[]]);
  console.log("APKC_V86_GUEST_JAVA_PTY_DECCKM_MOBILE_EXACT_BYTES_EXIT0_OK",hash);
 } catch(e){if(page)console.error("CURSOR_STATUS",await page.locator("#status").innerText(),(await page.evaluate(()=>window.serial||"")).slice(-2500));throw e;}
 finally { clearInterval(timer);await browser.close(); }
})().catch(e=>{console.error(e);process.exitCode=1;});
