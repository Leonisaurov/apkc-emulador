"use strict";
const assert=require("node:assert/strict");
const crypto=require("node:crypto");
const fs=require("node:fs");
const {chromium}=require("playwright");
const [origin,jar,profile]=process.argv.slice(2);
const rotate=profile==="--mixed-rotate";
const trace=rotate&&process.env.APKC_2048_ROTATE_TRACE==="1";
const mixed=profile==="--mixed"||rotate;
assert(jar&&/^http:\/\/127\.0\.0\.1:\d+$/.test(origin),"usage: http://127.0.0.1:port /path/to/unchanged/2048.jar");
const bytes=fs.readFileSync(jar);
const digest=crypto.createHash("sha256").update(bytes).digest("hex");
assert.equal(bytes.length,241408);
assert.equal(digest,"6bd4a2bcd65731f06a865622803a03362b7e36ac1e2d9a1c8f4d2ee69c89e64a");
(async()=>{
  const browser=await chromium.launch({executablePath:process.env.CHROME||undefined,args:["--disable-background-networking"]});
  const page=await browser.newPage({viewport:{width:425,height:825},isMobile:true,hasTouch:true});
  await page.addInitScript(options=>{
    const {trace}=options;
    window.proofTrace=[];
    window.proofDraws=0;
    window.proofMoves=[];
    if(options.rotate){
      document.addEventListener("click",e=>{
        const id=e.target.closest("[id]")?.id;
        if(e.isTrusted&&/^guest-(up|down|left|right)$/.test(id))window.proofMoves.push(id);
      },true);
    }
    function note(type,value){
      if(trace&&window.proofTrace.length<160)window.proofTrace.push([type,value]);
    }
    if(trace){
      const original=CanvasRenderingContext2D.prototype.drawImage;
      CanvasRenderingContext2D.prototype.drawImage=function(...args){
        const result=original.apply(this,args);
        if(this.canvas.id==="openjdk")note("draw",++window.proofDraws);
        return result;
      };
      document.addEventListener("click",e=>{
        const id=e.target.closest("[id]")?.id;
        if(e.isTrusted&&/^guest-(up|down|left|right)$/.test(id))note("trusted",id);
      },true);
    }
    let instance;
    window.proofBoots=0;
    Object.defineProperty(window,"vm",{configurable:true,get:()=>instance,set(vm){
      instance=vm;
      if(vm?.serial_send_bytes){
        window.proofBoots++;
        if(trace){
          const send=vm.serial_send_bytes;
          vm.serial_send_bytes=function(port,bytes){
            if(port===1){
              const m=new TextDecoder().decode(bytes).trim();
              if(/^(?:N (?:up|down|left|right)|S3 [0-9]+ [0-9]+)$/.test(m))note("out",m);
            }
            return send.call(this,port,bytes);
          };
          let head="";
          vm.add_listener("serial0-output-byte",byte=>{
            if(byte===10){
              const m=/^SWING_FRAME_REFRESH_(?:PNG [0-9]+ [0-9]+|SAME [0-9]+ [0-9]+|DONE [0-9]+|TOO_LARGE [0-9]+)(?= |$)/.exec(head);
              if(m)note("in",m[0]);
              head="";
            }else if (head.length<96)head+=String.fromCharCode(byte);
          });
        }
      }
    }});
  },{trace,rotate});
  const blocked=[],errors=[];
  let progress;
  page.on("pageerror",e=>errors.push(e.message));
  page.on("websocket",w=>blocked.push(w.url()));
  await page.route("**/*",r=>{
    const q=r.request();
    if(q.method()==="GET"&&q.url().startsWith(origin+"/java-desktop/")&&q.postData()===null)return r.continue();
    blocked.push(q.method()+" "+q.url());return r.abort();
  });
  const wait=fn=>page.waitForFunction(fn,undefined,{timeout:35000});
  const readColoredTiles=()=>{
    const canvas=document.querySelector("#openjdk"), {width:w,height:h}=canvas;
    if(canvas.hidden)return [];
    const data=canvas.getContext("2d").getImageData(0,0,w,h).data;
    const seen=new Uint8Array(w*h), stack=new Int32Array(w*h), tiles=[];
    const color=i=>{
      const r=data[i*4],g=data[i*4+1],b=data[i*4+2];
      return g>=75 && g-r>=42 && b<=g+90 ? (b>=75 ? 2:1):0;
    };
    for(let i=0;i<seen.length;i++){
      const kind=color(i);
      if(seen[i]||!kind)continue;
      let count=1;stack[0]=i;seen[i]=1;
      let l=w,t=h,r=0,b=0,n=0;
      while(count){
        const j=stack[--count],y=Math.floor(j/w),x=j%w;
        l=Math.min(l,x);r=Math.max(r,x);t=Math.min(t,y);b=Math.max(b,y);n++;
        for(const k of [x===0?-1:j-1,x===w-1?-1:j+1,j-w,j+w]){
          if(k>=0 && k<seen.length && !seen[k] && color(k)===kind){seen[k]=1;stack[count++]=k;}
        }
      }
      // Green/cyan are the game’s colored filled tile backgrounds, not its text.
      if(r-l>=18 && b-t>=6 && n>=100)tiles.push([l,t,r,b,kind]);
    }
    return tiles;
  };

  async function idleBoard(board,phase){
    const count=await page.evaluate(()=>window.proofMoves.length);
    // A board changed by startup, rotation or delayed repaint is not a move.
    for(let i=0;i<5;i++){
      await page.waitForTimeout(650);
      assert.equal(JSON.stringify(await page.evaluate(readColoredTiles)),board,phase+" board changed without touch input");
    }
    assert.equal(await page.evaluate(()=>window.proofMoves.length),count,phase+" idle witness included touch input");
  }
  async function touchArrow(direction){
    const prior=rotate?await page.evaluate(()=>window.proofMoves.length):0;
    await page.locator("#guest-"+direction).tap();
    if(rotate)assert.deepEqual(await page.evaluate(i=>window.proofMoves.slice(i),prior),["guest-"+direction],
      "the displayed arrow did not receive one trusted touch");
  }

  try{
    await page.goto(origin+"/java-desktop/");
    if(process.env.APKC_2048_PROGRESS)progress=setInterval(()=>page.evaluate(()=>({status:document.querySelector("#status")?.textContent,markers:(window.serial||"").split("\n").filter(x=>x.startsWith("APKC_")).slice(-6)})).then(s=>console.log("PROGRESS",s)).catch(()=>{}),14000);
    if(mixed)await page.waitForFunction(()=>document.querySelector("#executable-mode").value==="mixed");
    else await page.locator("#executable-mode").selectOption("terminal");
    await page.getByLabel("JAR local",{exact:true}).setInputFiles(jar);
    await page.getByRole("button",{name:mixed?"Abrir JAR":"Abrir consola",exact:true}).tap();
    await page.waitForFunction(()=>{
      const screen=document.querySelector(".apkc-terminal-grid")?.textContent??"";
      return screen.includes("Bem-vindo ao 2048")||
        /rechazó el archivo|La consola Java terminó/.test(document.querySelector("#status").textContent);
    },undefined,{timeout:220000});
    const serial=await page.evaluate(()=>window.serial||"");
    for(const marker of ["APKC_LOCAL_JAR_NIC_FREE","APKC_LOCAL_JAR_CD_READ_ONLY",
      "APKC_LOCAL_JAR_SHA256 "+digest,"APKC_LOCAL_JAR_STARTED_AS_UID_1000","APKC_LOCAL_JAR_CONTROLLING_TTY_READY"]){
      assert(serial.includes(marker),marker);
    }
    if(mixed){
      assert(serial.includes("APKC_LOCAL_JAR_MIXED_X11_V1"));
      assert(await page.locator("#openjdk").isHidden(),"the startup prompt should be in the terminal");
      assert.equal(await page.evaluate(()=>window.proofBoots),1,"expected one guest boot");
    }
    await page.locator(".apkc-terminal-grid").tap();
    await page.keyboard.type("1");
    await page.locator("#terminal-enter").tap();
    if(mixed){
      const canvas=page.locator("#openjdk");
      await canvas.waitFor({timeout:180000});
      assert(await page.locator("#guest-terminal").isHidden());
      await page.waitForFunction(()=>window.serial.includes("APKC_LOCAL_JAR_NAVIGATION_KEYS_V1"));
      let initial=[];
      for(let i=0;i<60 && initial.length<2;i++){
        initial=await page.evaluate(readColoredTiles);
        if(initial.length<2)await page.waitForTimeout(800);
      }
      assert(initial.length>=2,"expected genuine colored 2048 tiles");
      const initialBoard=JSON.stringify(initial);
      if(rotate)await idleBoard(initialBoard,"portrait");
      let changedBoard;
      for(const direction of ["left","right","up","down"]){
        await touchArrow(direction);
        for(let i=0;i<28&&!changedBoard;i++){
          const tiles=await page.evaluate(readColoredTiles);
          if(tiles.length>=2&&JSON.stringify(tiles)!==initialBoard)changedBoard=JSON.stringify(tiles);
          else await page.waitForTimeout(750);
        }
        if(changedBoard)break;
      }
      assert(changedBoard,"the original GUI retained the same colored tile layout after all arrows");
      await page.getByRole("button",{name:"Ver consola",exact:true}).tap();
      await page.locator("#guest-terminal").waitFor();
      assert.match(await page.locator("#terminal-surface").textContent(),/Bem-vindo ao 2048/);
      assert(await canvas.isHidden());
      const resumeDrawStart=trace?await page.evaluate(()=>window.proofDraws):0;
      if(trace)await page.evaluate(()=>window.proofTrace.push(["resume",window.proofDraws]));
      await page.getByRole("button",{name:"Ver ventana",exact:true}).tap();
      await canvas.waitFor();
      // A resumed board must preserve the real changed game state, not start a fresh JAR.
      let resumed;
      for(let i=0;i<15&&resumed!==changedBoard;i++){
        resumed=JSON.stringify(await page.evaluate(readColoredTiles));
        if(resumed!==changedBoard)await page.waitForTimeout(600);
      }
      assert.equal(resumed,changedBoard,"return to X11 reset the changed board");
      if(trace)await page.waitForFunction(before=>window.proofDraws>before,resumeDrawStart,{timeout:110000});
      if(rotate){
        await page.setViewportSize({width:825,height:425});
        await page.waitForFunction(()=>window.innerWidth===825&&window.innerHeight===425);
        await canvas.waitFor();
        assert.equal(JSON.stringify(await page.evaluate(readColoredTiles)),changedBoard,
          "landscape did not preserve the painted board");
        await idleBoard(changedBoard,"landscape");
        if(trace)await page.evaluate(()=>window.proofTrace.push(["landscape",window.proofDraws]));
        let landscapeBoard;
        for(const direction of ["up","down","left","right"]){
          await touchArrow(direction);
          for(let i=0;i<20&&!landscapeBoard;i++){
            const tiles=await page.evaluate(readColoredTiles);
            if(tiles.length>=2&&JSON.stringify(tiles)!==changedBoard)landscapeBoard=JSON.stringify(tiles);
            else await page.waitForTimeout(700);
          }
          if(landscapeBoard)break;
        }
        assert(landscapeBoard,"a landscape touch arrow did not change the board");
        await page.setViewportSize({width:425,height:825});
        await page.waitForFunction(()=>window.innerWidth===425&&window.innerHeight===825);
        let portraitBoard;
        for(let i=0;i<20&&portraitBoard!==landscapeBoard;i++){
          portraitBoard=JSON.stringify(await page.evaluate(readColoredTiles));
          if(portraitBoard!==landscapeBoard)await page.waitForTimeout(600);
        }
        assert.equal(portraitBoard,landscapeBoard,"rotating back reset the landscape move");
        await idleBoard(landscapeBoard,"return to portrait");
      }
      assert.equal(await page.evaluate(()=>window.proofBoots),1,"the launch was restarted");
      await page.getByRole("button",{name:"Cerrar sesión",exact:true}).tap();
      await page.getByText("Sesión cerrada. Puedes volver a abrir el mismo JAR.",{exact:true}).waitFor({timeout:35000});
      await page.waitForFunction(()=>window.vm===null,undefined,{timeout:35000});
      assert.deepEqual([errors,blocked],[[],[]]);
      if(rotate)console.log("APKC_OFFICIAL_2048_MIXED_TOUCH_ROTATION_OK",digest);
      console.log("APKC_OFFICIAL_2048_MIXED_LANTERNA_X11_TOUCH_ARROW_RESUME_OK",digest);
      return;
    }
    // The app's published Lanterna board writes four numbered rows at y=10,12,14,16.
    await wait(()=>{
      const rows=Array.from(document.querySelectorAll(".apkc-terminal-row"));
      return rows[21]?.textContent.includes("Score:") &&
        [10,12,14,16].every(y=>/^(?:\s*[024]){4}$/.test(rows[y]?.textContent.slice(30,54).trim()));
    });
    await page.evaluate(()=>{
      window.board2048=()=>[10,12,14,16].map(y=>document.querySelectorAll(".apkc-terminal-row")[y].textContent.slice(30,54)).join("|");
      window.initialBoard2048=window.board2048();
    });
    let moved=false;
    for(const direction of ["izquierda","derecha","arriba","abajo"]){
      await page.getByRole("button",{name:"Flecha "+direction,exact:true}).tap();
      try{
        await page.waitForFunction(()=>window.board2048()!==window.initialBoard2048&&
          document.querySelectorAll(".apkc-terminal-row")[21]?.textContent.includes("Score:"),
          undefined,{timeout:12000});
        moved=true;break;
      }catch(e){if(e.name!=="TimeoutError")throw e;}
    }
    assert(moved,"upstream TUI board did not change after arrows");
    await page.getByRole("button",{name:"Cerrar sesión",exact:true}).tap();
    await page.getByText("Sesión cerrada. Puedes volver a abrir el mismo JAR.",{exact:true}).waitFor({timeout:35000});
    assert.equal(await page.locator("#terminal-input").isVisible(),false);
    assert.deepEqual([errors,blocked],[[],[]]);
    console.log("APKC_OFFICIAL_2048_UNMODIFIED_LANTERNA_TUI_ARROW_AND_CLOSE_OK",digest,mixed?"mixed-default":"terminal");
  }catch(error){
    console.error("UPSTREAM_2048_FAIL",await page.evaluate(()=>({status:document.querySelector("#status")?.textContent,
      serial:(window.serial||"").slice(-1500),screen:document.querySelector(".apkc-terminal-grid")?.textContent?.trim()})).catch(()=>({state:"page unavailable"})),
      errors,blocked);
    throw error;
  }finally{
    clearInterval(progress);
    if(trace)console.log("APKC_2048_ROTATE_TRACE",JSON.stringify(await page.evaluate(()=>window.proofTrace).catch(()=>[])));
    await browser.close();
  }
})().catch(e=>{console.error(e);process.exitCode=1;});
