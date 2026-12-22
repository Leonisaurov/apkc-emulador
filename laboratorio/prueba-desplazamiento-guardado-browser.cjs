// PLAYWRIGHT_MODULE and CHROME_PATH can select a locally installed browser.
const assert=require("node:assert/strict");
const {pathToFileURL}=require("node:url");
const {join}=require("node:path");
const {chromium}=require(process.env.PLAYWRIGHT_MODULE||"playwright");
(async()=>{
  const browser=await chromium.launch({executablePath:process.env.CHROME_PATH,
    args:["--allow-file-access-from-files"]});
  try{
    const page=await browser.newPage({viewport:{width:360,height:640},hasTouch:true});
    page.on("pageerror",e=>console.error(e));
    await page.goto(pathToFileURL(join(__dirname,"fixtures/scroll-guardado.html")).href);
    await page.waitForFunction(()=>!!window.fixture);
    const state=()=>page.evaluate(()=>[fixture.leer(),fixture.maximo(),[...fixture.taps]]);
    await page.mouse.click(100,20);
    assert.deepEqual(await state(),[0,560,["fila-0"]]);
    await page.mouse.wheel(0,100);
    await page.waitForFunction(()=>fixture.leer()===200);
    await page.mouse.click(100,20);
    assert.deepEqual(await state(),[200,560,["fila-0","fila-2"]]);
    // Drag while resting over a row must not activate it (even at the bound).
    await page.mouse.move(100,180);await page.mouse.down();
    await page.mouse.move(100,80,{steps:10});await page.mouse.up();
    assert.deepEqual(await state(),[400,560,["fila-0","fila-2"]]);
    const cdp=await page.context().newCDPSession(page);
    const touch=(type,x,y)=>cdp.send("Input.dispatchTouchEvent",{type,touchPoints:type==="touchEnd"?[]:[{x,y}]});
    await touch("touchStart",100,180);await touch("touchMove",100,90);await touch("touchEnd");
    assert.deepEqual(await state(),[560,560,["fila-0","fila-2"]]);
    await page.evaluate(()=>fixture.refresh());
    assert.equal((await state())[0],560);
    await page.evaluate(()=>fixture.modal(true));
    await page.mouse.wheel(0,-500);
    assert.equal((await state())[0],560);
    await page.evaluate(()=>fixture.modal(false));
    await page.mouse.wheel(0,-10000);
    await page.waitForFunction(()=>fixture.leer()===0);
    await page.mouse.move(100,180);await page.mouse.down();
    await page.evaluate(()=>fixture.reiniciar());
    await page.mouse.up();
    assert.deepEqual(await state(),[0,560,["fila-0","fila-2"]]);
    console.log("Chromium: toque real, rueda, filas desplazadas, arrastre ratón/táctil, modal, reinicio.");
  } finally{await browser.close();}
})().catch(e=>{console.error(e);process.exitCode=1;});
