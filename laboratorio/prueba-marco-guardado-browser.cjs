const assert=require("node:assert/strict");
const {pathToFileURL}=require("node:url");
const {join}=require("node:path");
const {chromium}=require(process.env.PLAYWRIGHT_MODULE||"playwright");
(async()=>{
 const browser=await chromium.launch({executablePath:process.env.CHROME_PATH,args:["--allow-file-access-from-files"]});
 try{
  for(const mobile of [false,true]){
    const page=await browser.newPage({viewport:{width:360,height:900},hasTouch:mobile,isMobile:mobile});
    await page.goto(pathToFileURL(join(__dirname,"fixtures/marco-guardado.html")).href);
    await page.waitForFunction(()=>!!window.fixture);
    const estado=()=>page.evaluate(()=>fixture.estado());
    const tamano=async()=>{const s=await estado();assert(Math.abs(s.canvas[0]/s.canvas[1]-360/640)<.002);
      assert(s.canvas[0]<=s.marco[0]+.1&&s.canvas[1]<=s.marco[1]+.1);
      assert.deepEqual(s.pantalla,{ancho:360,alto:640});return s;};
    const canvas=page.locator("canvas"),girar=page.getByRole("button",{name:"Girar marco"});await tamano();
    if(mobile){
      // A native click may follow this touch; exactly one rotation must win.
      await girar.tap();await page.waitForFunction(()=>fixture.estado().medida.ancho===640);
      await page.waitForTimeout(100);assert.equal((await tamano()).medida.ancho,640);
      await girar.tap();await page.waitForFunction(()=>fixture.estado().medida.ancho===360);
      await page.waitForTimeout(100);assert.equal((await tamano()).medida.ancho,360);
    }
    const b=await canvas.boundingBox();
    if(mobile){
      const cd=await page.context().newCDPSession(page),x=b.x+b.width*.5,y=b.y+b.height*.75;
      const t=(type,yy)=>cd.send("Input.dispatchTouchEvent",{type,touchPoints:type==="touchEnd"?[]:[{x,y:yy}]});
      await t("touchStart",y);await t("touchMove",y-b.height*.35);await t("touchEnd");await cd.detach();
    }else{
      await page.mouse.move(b.x+b.width*.5,b.y+b.height*.5);await page.mouse.wheel(0,b.height*.35);
    }
    await page.waitForFunction(()=>fixture.estado().offset>0);
    const offset=(await estado()).offset;
    assert.deepEqual((await estado()).pulsos,[]);
    if(mobile)await girar.tap();else await girar.click();
    await page.waitForFunction(()=>fixture.estado().medida.ancho===640);
    assert.deepEqual((await tamano()).medida,{ancho:640,alto:360});
    assert.equal((await estado()).offset,offset);
    if(mobile){
      const cd=await page.context().newCDPSession(page),g=await girar.boundingBox(),x=g.x+g.width*.3,y=g.y+g.height/2;
      await cd.send("Input.dispatchTouchEvent",{type:"touchStart",touchPoints:[{x,y}]});
      await cd.send("Input.dispatchTouchEvent",{type:"touchMove",touchPoints:[{x:x+20,y}]});
      await cd.send("Input.dispatchTouchEvent",{type:"touchEnd",touchPoints:[]});
      await cd.detach();
      assert.equal((await estado()).medida.ancho,640);
    }
    const select=page.getByLabel("Tamaño del marco",{exact:true});
    await select.selectOption("personalizado");
    await page.getByLabel("Ancho",{exact:true}).fill("600");
    await page.getByLabel("Alto",{exact:true}).fill("960");
    const aplicar=page.getByRole("button",{name:"Aplicar"});
    if(mobile)await aplicar.tap();else await aplicar.click();
    await page.waitForFunction(()=>fixture.estado().medida.ancho===600);
    assert.deepEqual((await tamano()).medida,{ancho:600,alto:960});
    for(const width of [320,360,600]){
      await page.setViewportSize({width,height:900});
      await page.waitForFunction(w=>{const s=fixture.estado();return Math.abs(s.marco[0]-Math.min(w,450))<.1&&s.canvas[0]<=s.marco[0]+.1&&s.canvas[1]<=s.marco[1]+.1;},width);
      const s=await tamano();assert.equal(s.offset,offset);
    }
    // A click maps back through the current proportional frame, not the old size.
    const cc=await canvas.boundingBox(),px=cc.x+cc.width*.5,py=cc.y+cc.height*.3;
    if(mobile)await page.touchscreen.tap(px,py);else await page.mouse.click(px,py);
    assert.deepEqual((await estado()).pulsos,["fila-"+Math.floor((offset+640*.3)/64)]);
    await page.evaluate(()=>fixture.ampliar(true));await tamano();
    await page.evaluate(()=>fixture.cerrar());
    assert.equal(await page.locator(".apkc-marco-visual").count(),0);
    assert.equal(await page.locator(".apkc-controles-marco").count(),0);
    console.log("Marco visual: resize real 320/360/600, orientación, scroll y toque; touch="+mobile);
    await page.close();
  }
 }finally{await browser.close();}
})().catch(e=>{console.error(e);process.exitCode=1;});
