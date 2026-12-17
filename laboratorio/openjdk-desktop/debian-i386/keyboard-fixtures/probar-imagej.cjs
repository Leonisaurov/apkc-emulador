'use strict';
const assert = require('node:assert/strict');
const crypto = require('node:crypto');
const fs = require('node:fs');
const path = require('node:path');
const {spawn, spawnSync, execFileSync} = require('node:child_process');
const {chromium} = require('playwright');
const {performance} = require('node:perf_hooks');
const {createReadStream} = require('node:fs');

const [work, server, jar, operation] = process.argv.slice(2);
assert(operation === undefined || operation === '--invert' || operation === '--mobile-roi' || operation === '--mobile-histogram' || operation === '--mobile-histogram-list' || operation === '--mobile-measure-c1' || operation === '--mobile-edit-fields' || operation === '--mobile-edit-image');
const histogramList=operation==='--mobile-histogram-list';
const histogram=operation==='--mobile-histogram'||histogramList;
const measure=operation==='--mobile-measure-c1';
const editImage=operation==='--mobile-edit-image';
const editFields=operation==='--mobile-edit-fields'||editImage;
const mobile=operation==='--mobile-roi'||histogram||measure||editFields;
const digest = crypto.createHash('sha256').update(fs.readFileSync(jar)).digest('hex');
assert.equal(digest, '28dad2da5c0231beb7bcba050050f4458a9e0ea8b1d3981e8cc609f053233b26');
const serv = spawn('python3', [server, path.join(work, 'dist'), '--port', '0', ...((histogram||measure||editFields) ? ['--java-desktop-only'] : [])],
  {stdio:['ignore','pipe','inherit']});
(async () => {
  const base = await new Promise((resolve,reject) => {
    serv.stdout.once('data', b => resolve(b.toString().trim()));
    serv.once('error',reject);
  });
  if (measure) {
    const h=crypto.createHash('sha256');
    for await(const data of createReadStream(path.join(work,'dist/java-desktop/guest-disk'))) h.update(data);
    assert.equal(h.digest('hex'),'962893b57526e5d35693f020709812b40c77e19172cc6f84a9bacea38e9e79ed');
  }
  const browser = await chromium.launch({executablePath:process.env.CHROME,
    args:['--disable-background-networking']});
  const page = await browser.newPage(mobile ? {viewport:{width:390,height:844},isMobile:true,hasTouch:true,deviceScaleFactor:1} : {viewport:{width:1100,height:900}});
  const errors=[], sockets=[], denied=[];
  page.on('pageerror', e => errors.push(e.message));
  page.on('websocket', socket => sockets.push(socket.url()));
  await page.route('**/*', route => {
    const request = route.request();
    if (new URL(request.url()).origin === new URL(base).origin
        && request.method() === 'GET' && request.postData() === null) return route.continue();
    denied.push(request.url());
    return route.abort();
  });
  let report;
  try {
    await page.goto(new URL('/java-desktop/',base).href);
    await page.getByLabel('JAR local',{exact:true}).setInputFiles(jar);
    if (measure) {
      const c1=page.locator('#mixed-c1');
      await c1.waitFor({state:'visible'});
      assert(!(await c1.isChecked()));
      await c1.check();
      await page.getByRole('button',{name:'Abrir JAR',exact:true}).tap();
    } else await page.getByRole('button',{name:'Abrir JAR',exact:true}).click();
    report = setInterval(async()=>{try{
      console.log('IMAGEJ_STATE', ...(await page.evaluate(()=>[window.frames,document.querySelector('#status')?.textContent])));
    }catch{}}, 12000);
    await page.getByRole('status').getByText('Ventana X11 de la aplicación lista.').waitFor({timeout:210000});
    const serial = await page.evaluate(() => window.serial);
    for (const mark of ['NIC_FREE','CD_READ_ONLY','UID_CAPS_GUARD_OK','SHA256 '+digest])
      assert(serial.includes('APKC_LOCAL_JAR_'+mark),mark);
    if (measure) {
      assert(serial.includes('APKC_LOCAL_MIXED_C1_PROFILE_V1'));
      assert(serial.includes('APKC_LOCAL_JAR_LOCAL_LIBRARIES 0'));
      await page.evaluate(()=>{
        const vm=window.vm,send=vm.serial_send_bytes.bind(vm);
        window.measureWire=[];
        vm.serial_send_bytes=(uart,bytes)=>{
          const line=new TextDecoder().decode(bytes).trim();
          if(uart===1&&/^K /.test(line))window.measureWire.push(line);
          return send(uart,bytes);
        };
      });
    }
    const canvas = page.getByLabel('Pantalla de OpenJDK');
    if (operation==='--mobile-roi') await page.evaluate(()=>{
      const target=document.getElementById('openjdk');
      window.imagejTouch=[];
      window.imagejPointerWire=[];
      target.addEventListener('pointerdown',e=>window.imagejTouch.push(e.pointerType));
      const send=window.vm.serial_send_bytes.bind(window.vm);
      window.vm.serial_send_bytes=(uart,bytes)=>{
        const line=new TextDecoder().decode(bytes).trim().replace(/^C2 [1-9][0-9]* /,"C ");
        if(uart===1&&/^[CPMRX](?: |$)/.test(line)) window.imagejPointerWire.push(line);
        return send(uart,bytes);
      };
    });
    const click=async (x,y)=>{
      if (!mobile) return canvas.click({position:{x,y}});
      await canvas.scrollIntoViewIfNeeded();
      const box=await canvas.boundingBox();
      assert(box && box.width<400 && box.width>300,JSON.stringify(box));
      return page.touchscreen.tap(box.x+x*box.width/640,box.y+y*box.height/480);
    };
    let capture = 0;
    async function scan(stage, bounds, psm, accept, expectedTab, digits=false, inspectFile=null) {
      const started=performance.now(), deadline=started+130_000;
      while (performance.now()<deadline) {
        const old = await page.evaluate(()=>window.frames);
        await page.getByRole('button',{name:'Actualizar pantalla'}).click({timeout: Math.max(1,deadline-performance.now())});
        await page.waitForFunction(old=>window.frames>old,old,{timeout:Math.ceil(Math.max(1,deadline-performance.now()))});
        const picture = await page.evaluate(([x,y,w,h])=>{
          const canvas=document.querySelector('#openjdk');
          const buf=document.createElement('canvas');
          buf.width=w*6; buf.height=h*6;
          const ctx=buf.getContext('2d');
          ctx.drawImage(canvas,x,y,w,h,0,0,buf.width,buf.height);
          return buf.toDataURL('image/png').split(',')[1];
        }, bounds);
        const id=++capture;
        const file=path.join(work,'imagej-'+stage+'-'+id+'.png');
        fs.writeFileSync(file,Buffer.from(picture,'base64'));
        const text=inspectFile?inspectFile(file):execFileSync('tesseract',[file,'stdout','--psm',String(psm),
          ...(digits?['-c','tessedit_char_whitelist=0123456789']:[])],
          {timeout:15000,stdio:['ignore','pipe','ignore']}).toString().trim();
        const tab=expectedTab === undefined ? undefined : await page.evaluate(()=>{
          const context=document.querySelector('#openjdk').getContext('2d');
          const isBlue=x=>{
            const p=context.getImageData(x,38,1,1).data;
            return p[0]===200 && p[1]===221 && p[2]===242;
          };
          return isBlue(83) && !isBlue(175) ? 1 : isBlue(175) && !isBlue(83) ? 2 : 0;
        });
        console.log('IMAGEJ_SCREEN',stage,id,Math.round(performance.now()-started),tab,JSON.stringify(text));
        if (accept(text) && tab===expectedTab) { await canvas.screenshot({path:path.join(work,'imagej-'+stage+'.png')}); return; }
      }
      assert.fail('No se observó '+stage);
    }
    console.log('IMAGEJ_PRIVATE_NIC_FREE_GUEST_READY',digest);
    console.log('IMAGEJ_PRIVATE_NIC_FREE_GUEST_READY',digest);
    await scan('startup-tip',[141,96,357,92],6,t=>/Plugins folder not found/i.test(t));
    await click(320,170);
    await scan('toolbar',[150,77,462,23],7,t=>/1\.36b/.test(t));
    await click(171,44);
    await scan('file-menu',[151,57,203,275],6,t=>/New/.test(t)&&/Open/.test(t)&&/Quit/.test(t));
    await click(178,63);
    await scan('new-dialog',[228,66,185,251],6,t=>/8-bit/.test(t)&&/400/.test(t)&&/Height/i.test(t)&&
      (!editFields||/Width:\s*200\b/i.test(t)&&/Height:\s*400\b/i.test(t)));
    const type=async text=>{
      await page.getByLabel('Escribir en la ventana',{exact:true}).fill(text);
      await page.getByRole('button',{name:'Enviar',exact:true})[editFields?'tap':'click']();
    };
    if(editFields){
      await type('73');
      await scan('width',[299,170,45,28],7,t=>t==='73',undefined,true);
      await click(313,216);
      await type('41');
      await scan('height',[299,204,45,28],7,t=>t==='41',undefined,true);
      assert.deepEqual([denied,errors,sockets],[[],[],[]]);
      console.log('IMAGEJ_ORIGINAL_TOUCH_WIDTH_73_HEIGHT_41_FIELDS_OK',digest);
      if(!editImage)return;
    }else{
      await type('64');
      await scan('width',[299,170,45,28],7,t=>/64/.test(t));
      await click(313,216);
      await type('64');
      await scan('height',[299,204,45,28],7,t=>/64/.test(t));
    }
    await click(371,147);
    await scan('fill-options',[292,130,115,130],6,t=>/Black/.test(t)&&/White/.test(t));
    await click(316,186);
    await scan('selected-black',[294,134,88,24],8,t=>/Black/.test(t));
    console.log(editImage?'IMAGEJ_ORIGINAL_NEW_DIALOG_73x41_8BIT_BLACK_SELECTED_OK':'IMAGEJ_ORIGINAL_NEW_DIALOG_64x64_8BIT_BLACK_SELECTED_OK',digest);
    // ImageJ clips its subtitle in this small window; the dialog above
    // establishes its 8-bit type, and the rendered window establishes size.
    await click(310,296);
    if(editImage){
      // The narrow child window clips parts of the dimension subtitle in OCR.
      // Inspect exact guest pixels and the four window edges instead.
      async function isExactCreatedImage(){
        return page.evaluate(()=>{
          const c=document.getElementById('openjdk').getContext('2d');
          const px=(x,y)=>c.getImageData(x,y,1,1).data;
          const gray=(p,min,max)=>p[0]>=min&&p[0]<=max&&p[0]===p[1]&&p[0]===p[2]&&p[3]===255;
          // AWT's raised bezel can be flat white/black or shaded, depending
          // on the capture. Require contrasting samples on all four edges.
          for (const [x,y] of [[6,136],[85,136],[8,136],[10,114],[30,158],[64,158]])
            if (!gray(px(x,y),224,255)) return false;
          for (const [x,y] of [[9,136],[83,136],[50,115],[10,157]])
            if (!gray(px(x,y),0,31)) return false;
          const image=c.getImageData(10,116,73,41).data;
          for(let i=0;i<image.length;i+=4){
            if(image[i]||image[i+1]||image[i+2]||image[i+3]!==255)return false;
          }
          return true;
        });
      }
      let created=false;
      for(let tries=0;tries<12&&!created;tries++){
        const previous=await page.evaluate(()=>window.frames);
        await page.getByRole('button',{name:'Actualizar pantalla'}).tap();
        await page.waitForFunction(old=>window.frames>old,previous,{timeout:18000});
        created=await isExactCreatedImage();
      }
      assert(created,'No se observó un lienzo negro de 73×41 con sus cuatro bordes');
      await page.getByRole('button',{name:'Cerrar sesión'}).tap();
      await page.waitForFunction(()=>window.vm===null,null,{timeout:30000});
      assert.deepEqual([denied,errors,sockets],[[],[],[]]);
      console.log('IMAGEJ_ORIGINAL_TOUCH_CREATED_73x41_BLACK_2993_PIXELS_OK',digest);
      return;
    }
    await scan('black-image',[0,90,100,110],11,t=>/64\s*[xX×]\s*64/.test(t));
    const blackPixelCount=await page.evaluate(()=>{
      const c=document.getElementById('openjdk').getContext('2d');
      const pixels=c.getImageData(10,116,64,64).data;
      let count=0;
      for(let i=0;i<pixels.length;i+=4) {
        if(pixels[i]===0&&pixels[i+1]===0&&pixels[i+2]===0&&pixels[i+3]===255)count++;
      }
      // Require the real ImageJ white bezel around the black picture,
      // rather than sampling the black desktop by itself.
      const left=c.getImageData(6,146,1,1).data, right=c.getImageData(76,146,1,1).data;
      return left[0]===255&&right[0]===255 ? count : 0;
    });
    assert.equal(blackPixelCount,4096);
    console.log('IMAGEJ_REAL_CREATED_64x64_BLACK_8BIT',digest,blackPixelCount);
    const blackSnapshot=path.join(work,'imagej-black-image.png');
    if (operation === '--invert') {
      await click(215,44);
      await scan('edit-menu',[190,55,330,400],6,t=>/Invert/i.test(t)&&/Copy/i.test(t));
      const editImageID=path.join(work,'imagej-edit-menu-'+capture+'.png');
      const option=execFileSync('tesseract',[editImageID,'stdout','--psm','6','tsv'],{stdio:['ignore','pipe','ignore']})
        .toString().split('\n').map(row=>row.split('\t')).find(row=>/^Invert$/i.test(row[11]?.trim()));
      assert(option,'Could not locate Invert in the observed Edit menu');
      await click(190+Math.floor((Number(option[6])+Number(option[8])/2)/6),
                  55+Math.floor((Number(option[7])+Number(option[9])/2)/6));
      const before=await page.evaluate(async data=>{
        const image=new Image();
        image.src='data:image/png;base64,'+data;
        await image.decode();
        const buf=document.createElement('canvas'); buf.width=640; buf.height=480;
        const context=buf.getContext('2d'); context.drawImage(image,0,0);
        return Array.from(context.getImageData(0,0,640,480).data);
      },fs.readFileSync(blackSnapshot).toString('base64'));
      const until=performance.now()+130_000;
      let conversion;
      while(performance.now()<until) {
        const old=await page.evaluate(()=>window.frames);
        await page.getByRole('button',{name:'Actualizar pantalla'}).click({timeout:Math.max(1,until-performance.now())});
        await page.waitForFunction(old=>window.frames>old,old,{timeout:Math.ceil(Math.max(1,until-performance.now()))});
        conversion=await page.evaluate(before=>{
          const ctx=document.querySelector('#openjdk').getContext('2d');
          const after=ctx.getImageData(0,0,640,480).data;
          // Find the actual 64x64 uniform canvas conversion below the toolbar;
          // reject a black desktop recolor or mere modal text/popup pixels.
          const grid=new Uint16Array(641*481);
          for(let y=100;y<480;y++)for(let x=0;x<640;x++){
            const o=(y*640+x)*4;
            if(before[o]===0&&before[o+1]===0&&before[o+2]===0&&
               after[o]===255&&after[o+1]===255&&after[o+2]===255){
               const index=(y+1)*641+x+1;
               grid[index]=1+Math.min(grid[index-1],grid[index-641],grid[index-642]);
               if(grid[index]>=64)return {x:x-31,y:y-31,before:[0,0,0],after:[255,255,255],square:64};
            }
          }
          return null;
        },before);
        if(conversion)break;
      }
      assert(conversion,'No 64×64 black-to-white conversion observed');
      await canvas.screenshot({path:path.join(work,'imagej-after-invert.png')});
      console.log('IMAGEJ_REAL_EDIT_INVERT_64x64_EXACT',JSON.stringify(conversion),digest);
    }
    if (operation==='--mobile-roi') {
      // Real browser touch contacts on the original application's black canvas.
      await canvas.scrollIntoViewIfNeeded();
      const box=await canvas.boundingBox();
      const cdp=await page.context().newCDPSession(page);
      const touch=(type,...point)=>cdp.send("Input.dispatchTouchEvent",{type,touchPoints:point.length?
        [{id:1,x:box.x+point[0]*box.width/640,y:box.y+point[1]*box.height/480}]:[]});
      const start=(await page.evaluate(()=>window.imagejPointerWire)).length;
      await touch("touchStart",20,124);
      await touch("touchMove",39,143);
      await page.waitForTimeout(110);
      await touch("touchMove",55,160);
      await touch("touchEnd");
      const pointer=await page.evaluate(start=>window.imagejPointerWire.slice(start),start);
      assert.match(pointer.join(';'),/^P 1 [\d ]+;(?:M [\d ]+;)+R 1 [\d ]+$/);
      const types=await page.evaluate(()=>window.imagejTouch);
      assert(types.length>=8&&types.every(type=>type==='touch'),JSON.stringify(types));
      const deadline=performance.now()+120_000;
      let bounds;
      while(performance.now()<deadline) {
        const old=await page.evaluate(()=>window.frames);
        await page.getByRole('button',{name:'Actualizar pantalla'}).click({timeout:Math.max(1,deadline-performance.now())});
        await page.waitForFunction(old=>window.frames>old,old,{timeout:Math.max(1,deadline-performance.now())});
        bounds=await page.evaluate(()=>{
          const c=document.getElementById('openjdk').getContext('2d');
          const px=c.getImageData(10,116,64,64).data;
          const points=[];
          for(let y=0;y<64;y++)for(let x=0;x<64;x++){
            const k=(y*64+x)*4;
            if(px[k]+px[k+1]+px[k+2]>120)points.push([x+10,y+116]);
          }
          if(points.length<30||points.length>250) return null;
          const x0=Math.min(...points.map(p=>p[0])), x1=Math.max(...points.map(p=>p[0]));
          const y0=Math.min(...points.map(p=>p[1])), y1=Math.max(...points.map(p=>p[1]));
          const inside=c.getImageData(36,143,1,1).data;
          return {x0,y0,x1,y1,n:points.length,inside:[inside[0],inside[1],inside[2]]};
        });
        console.log('IMAGEJ_MOBILE_ROI_FRAME',JSON.stringify(bounds));
        if(bounds && Math.abs(bounds.x0-20)<=3 && Math.abs(bounds.y0-124)<=3 &&
            Math.abs(bounds.x1-55)<=3 && Math.abs(bounds.y1-160)<=3 &&
            bounds.inside.every(channel=>channel===0))break;
        bounds=null;
      }
      assert(bounds,'No matching ImageJ AWT selection drawn by touch drag');
      const screenshot=await page.evaluate(()=>document.getElementById('openjdk').toDataURL('image/png').split(',')[1]);
      fs.writeFileSync(path.join(work,'imagej-mobile-roi.png'),Buffer.from(screenshot,'base64'));
      console.log('APKC_IMAGEJ_REAL_MOBILE_AWT_TAP_DRAG_ROI_OK',digest,JSON.stringify({bounds,pointer,touches:types.length}));
    }
    if (measure) {
      // The original Analyze menu documents Ctrl+M. Drive its real
      // shortcut through the touchscreen-accessible Ctrl+letter control.
      await page.getByLabel('Escribir en la ventana',{exact:true}).fill('m');
      await page.getByRole('button',{name:'Enviar Ctrl más la letra escrita',exact:true}).tap();
      assert.deepEqual(await page.evaluate(()=>window.measureWire),['K m']);
      const results=t=>/\bArea\b/i.test(t)&&/\bMean\b/i.test(t)&&/\bMin\b/i.test(t)&&
        /\bMax\b/i.test(t)&&/^1 +4096 +0 +0 +0 *$/m.test(t);
      await scan('measure-results',[171,95,205,35],6,results);
      console.log('IMAGEJ_ORIGINAL_C1_TOUCH_CTRL_M_AREA_4096_OK',digest);
    }
    if (histogram) {
      function wordInLast(scanName, bounds, psm, word) {
        const file=path.join(work,'imagej-'+scanName+'-'+capture+'.png');
        const row=execFileSync('tesseract',[file,'stdout','--psm',String(psm),'tsv'],{stdio:['ignore','pipe','ignore']})
          .toString().split('\n').map(line=>line.split('\t')).find(line=>word.test(line[11]?.trim()||''));
        assert(row, 'menu word missing in accepted frame');
        return [bounds[0]+Math.floor((+row[6]+(+row[8])/2)/6),bounds[1]+Math.floor((+row[7]+(+row[9])/2)/6)];
      }
      const header=[140,30,497,31];
      await scan('analyze-label',header,7,t=>/Analyze/i.test(t));
      await click(...wordInLast('analyze-label',header,7,/^Analyze$/i));
      const menu=[250,56,365,370];
      await scan('histogram-menu',menu,6,t=>/Histogram/i.test(t));
      const menuImage=path.join(work,'imagej-histogram-menu-'+capture+'.png');
      const menuBefore=execFileSync('tesseract',[menuImage,'stdout','--psm','6'],{stdio:['ignore','pipe','ignore']}).toString();
      const stats=t=>/Count:\s*4096\b/i.test(t)&&/Mean:\s*0\b/i.test(t)&&/Mode:\s*0\s*\(4096\)/i.test(t);
      assert(!stats(menuBefore),'Histogram statistics appeared before the menu selection');
      await click(...wordInLast('histogram-menu',menu,6,/^Histogram$/i));
      const info=[0,88,640,390];
      // X11 may clip the title of this second child window. The independent
      // counts and the three plot controls identify the actual result panel.
      await scan('histogram-result',info,11,t=>stats(t)&&/\bList\b/i.test(t)&&/\bCopy\b/i.test(t)&&/\bLog\b/i.test(t));
      console.log('IMAGEJ_ORIGINAL_TOUCH_HISTOGRAM_4096_ZERO_MEAN_OK');
      if (histogramList) {
        // The table changes position with the underlying windows. Locate its
        // header, then inspect independent cells instead of global OCR lines.
        const pixels=[100,0,540,310];
        await click(...wordInLast('histogram-result',info,11,/^List$/i));
        const actualCounts=file=>{
          const verify=spawnSync('python3',[path.join(__dirname,'verify-imagej-histogram-list.py'),file],
            {encoding:'utf8',timeout:30000});
          if(verify.error)throw verify.error;
          if(verify.status===0)return verify.stdout.trim();
          if(verify.status===1&&verify.stderr.trim()==='missing or incorrect ImageJ Value/Count rows')return '';
          throw new Error('positional histogram verifier failed: '+verify.stderr);
        };
        await scan('histogram-list',pixels,6,t=>t.startsWith('IMAGEJ_HISTOGRAM_LIST_ROWS_0_5_EXACT_OK '),
          undefined,false,actualCounts);
        console.log('IMAGEJ_ORIGINAL_TOUCH_HISTOGRAM_LIST_ZERO_BIN_4096_NEXT_BINS_EMPTY_OK',digest);
      }
    }
    if (measure) await page.getByRole('button',{name:'Ver consola',exact:true}).tap();
    await page.getByRole('button',{name:'Cerrar sesión'}).click();
    await page.waitForFunction(()=>window.vm===null&&!document.getElementById('boot-jar').disabled, null, {timeout:30_000});
    assert.deepEqual([denied,errors,sockets],[[],[],[]]);
  }catch(e){console.error(await page.evaluate(()=>[window.frames,window.serial?.slice(-6000)]));throw e;}
  finally{clearInterval(report);await page.close();await browser.close();}
})().catch(e=>{console.error(e);process.exitCode=1;}).finally(()=>serv.kill());
