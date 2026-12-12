const {chromium}=require("playwright");
const assert=require("node:assert/strict"), fs=require("node:fs"), crypto=require("node:crypto");
const [rawOrigin,jar]=process.argv.slice(2), origin=rawOrigin?.replace(/\/$/, ""), expected=["┌───┐","│abc│","└───┘","ASCII:lqqqk","ACS-READY"];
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
  timer=setInterval(async()=>{try {console.log("ACS_PROGRESS",await page.locator("#status").innerText(),(await page.evaluate(()=>window.serial||"")).slice(-130));}catch{}},12000);
  const term=page.getByRole("region",{name:"Terminal Java"});
  await term.getByText("ACS-READY").waitFor({timeout:175000});
  const rows=await term.locator(".apkc-terminal-row").allTextContents();
  assert.deepEqual(rows.slice(0,5).map(s=>s.trim()),expected);
  assert(!rows.join("").includes("DO-NOT-RENDER")&&!rows.join("").includes("IGNORE-ALSO"));
  const hash=crypto.createHash("sha256").update(fs.readFileSync(jar)).digest("hex"), serial=await page.evaluate(()=>window.serial);
  for (const marker of ["APKC_LOCAL_JAR_NIC_FREE","APKC_LOCAL_JAR_CD_READ_ONLY","APKC_LOCAL_JAR_STARTED_AS_UID_1000",
                        "APKC_LOCAL_JAR_CONTROLLING_TTY_READY","APKC_LOCAL_JAR_SHA256 "+hash])assert(serial.includes(marker),marker);
  await page.getByLabel("Escribir en la consola",{exact:true}).fill("q");
  await page.getByRole("button",{name:"Enviar texto",exact:true}).tap();
  await page.locator("#terminal-enter").tap();
  await term.getByText("ACS-FIN").waitFor({timeout:25000});
  await page.getByText("La consola Java terminó. Código: 0.").waitFor({timeout:25000});
  assert.deepEqual([errors,forbidden],[[],[]]);
  console.log("APKC_V86_GUEST_JAVA_PTY_BROWSER_DEC_G0_G1_ASCII_EXIT0_OK",JSON.stringify(expected),hash);
 } catch(e){if(page)console.error("ACS_STATUS",await page.locator("#status").innerText(),(await page.evaluate(()=>window.serial||"")).slice(-2500));throw e;}
 finally { clearInterval(timer);await browser.close(); }
})().catch(e=>{console.error(e);process.exitCode=1;});
