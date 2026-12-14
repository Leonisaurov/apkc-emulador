const assert = require('node:assert/strict');
const {chromium} = require('playwright');
const [url, file] = process.argv.slice(2);
assert(file && /^http:\/\/127\.0\.0\.1:\d+(?:\/java-desktop\/)?$/.test(url),
  'usage: localhost-url[/java-desktop/] drag-fixture.jar');
const source=url.endsWith("/")?url:url+"/";
(async () => {
  const browser = await chromium.launch({executablePath:process.env.CHROME||undefined,args:['--disable-background-networking']});
  const mobile=process.env.APKC_MOBILE==="1";
  const page=await browser.newPage(mobile?
    {viewport:{width:360,height:600},deviceScaleFactor:2,isMobile:true,hasTouch:true}:
    {viewport:{width:1100,height:900}});
  const cdp=mobile?await page.context().newCDPSession(page):null;
  const errors=[], blocked=[], sockets=[];
  page.on('pageerror', e => errors.push(e.message));
  page.on('websocket', w => sockets.push(w.url()));
  await page.route('**/*', r => {
    const q=r.request();
    if(q.url().startsWith(source) && q.method()==='GET' && q.postData()===null)return r.continue();
    blocked.push(q.method()+' '+q.url());return r.abort();
  });
  try {
    await page.goto(url);
    await page.getByLabel('JAR local').setInputFiles(file);
    await page.getByRole('button',{name:'Abrir JAR'}).click();
    await page.locator('#openjdk').waitFor({timeout:210000});
    assert(await page.evaluate(()=>window.serial.includes('APKC_LOCAL_JAR_NIC_FREE') &&
      window.serial.includes('APKC_LOCAL_JAR_CD_READ_ONLY')));
    const send = line => page.evaluate(s => window.vm.serial_send_bytes(1,new TextEncoder().encode(s)),line);
    const pixel = async want => {
      for (let i=0;;i++) {
        try {
          await page.waitForFunction(c => {
            const d=document.querySelector('#openjdk').getContext('2d').getImageData(300,235,1,1).data;
            return c.every((v,j)=>d[j]===v) && d[3]===255;
          }, want, {timeout:6000});
          return;
        } catch(e) {
          if(i===9)throw e;
          await send('S\n');
        }
      }
    };
    await pixel([20,70,170]);
    if (mobile) {
      await page.locator("#openjdk").scrollIntoViewIfNeeded();
      const box=await page.locator("#openjdk").boundingBox();
      const touch=(type,...pos)=>cdp.send("Input.dispatchTouchEvent",{type,touchPoints:pos.length?
        [{id:1,x:box.x+pos[0]*box.width/640,y:box.y+pos[1]*box.height/480}]:[]});
      await page.evaluate(()=>{
        window.pointerReceipt=[];
        const original=window.vm.serial_send_bytes.bind(window.vm);
        window.vm.serial_send_bytes=(port,bytes)=>{
          const line=new TextDecoder().decode(bytes).trim().replace(/^C2 [1-9][0-9]* /,"C ");
          if(port===1&&/^[CPMRX](?: |$)/.test(line))window.pointerReceipt.push(line);
          original(port,bytes);
        };
      });
      await touch("touchStart",170,150);
      await touch("touchMove",232,150);
      await touch("touchMove",300,165);
      await pixel([25,155,75]);
      await touch("touchCancel");
      await pixel([170,75,25]);
      await touch("touchStart",170,180);
      await touch("touchMove",280,180);
      await pixel([95,55,155]);
      await touch("touchMove",320,180);
      await touch("touchEnd");
      await pixel([145,30,45]);
      const commands=await page.evaluate(()=>window.pointerReceipt);
      assert.match(commands.join(";"),/^P 1 [\d ]+;(?:M [\d ]+;)+X;P 1 [\d ]+;(?:M [\d ]+;)+R 1 [\d ]+$/);
      assert(commands.length <= 9,"expected coalesced bounded M stream: "+commands);
      // No frame wait or refresh between movement and cancellation: the actual
      // browser must emit P, move synchronously, and only then release via X.
      await touch("touchStart",170,205);
      await touch("touchMove",250,205);
      await touch("touchCancel");
      await pixel([220,160,35]);
      const quick=(await page.evaluate(()=>window.pointerReceipt)).slice(commands.length);
      assert.match(quick.join(";"),/^P 1 [\d ]+;M [\d ]+;X$/);
      assert.notEqual(quick[0].slice(4),quick[1].slice(2));
      console.log("APKC_REAL_MOBILE_QUICK_CANCEL_PMX_AND_RELEASE_OK",quick.join(";"));
      console.log("APKC_REAL_MOBILE_POINTER_SERIAL",commands.join(";"));
      console.log("APKC_REAL_MOBILE_SWING_DRAG_CANCEL_DRAG_RELEASE_OK");
    } else {
      // Raw isolated guest protocol; not a claim about browser-UI event wiring.
      await send('P 1 170 150\nM 230 150\nM 300 165\nS\n');
      await pixel([25,155,75]);
      await send('X\n');
      await pixel([170,75,25]);
      await send('X\nP 1 170 180\nM 280 180\nS\n');
      await pixel([95,55,155]);
      await send('R 1 320 180\n');
      await pixel([145,30,45]);
    }
    assert.deepEqual([errors,blocked,sockets],[[],[],[]]);
    if(!mobile)console.log('APKC_REAL_SWING_GUEST_SERIAL_DRAG_CANCEL_DRAG_RELEASE_OK');
  } catch(error) {
    console.error(await page.evaluate(()=>({serial:(window.serial||'').slice(-900),frames:window.frames,
      status:document.querySelector('#status')?.textContent})));
    throw error;
  } finally { await browser.close(); }
})().catch(e=>{console.error(e);process.exitCode=1;});
