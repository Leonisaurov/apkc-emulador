const assert = require('node:assert/strict');
const fs = require('node:fs');
const http = require('node:http');
const path = require('node:path');
const { chromium } = require('playwright');
const vendor = process.argv[2] || path.join(__dirname,'../vendor');
const field = process.argv[3] || path.join(__dirname,'../campo-editable.js');
const actual = process.argv[4] ? JSON.parse(fs.readFileSync(process.argv[4],'utf8')) : null;
const assets = {'/vista-previa.js':path.join(vendor,'vista-previa.js'),'/lienzo.js':path.join(vendor,'lienzo.js'),'/campo-editable.js':field};
const servidor = http.createServer((req,res)=>{
  if(req.url==='/') return res.writeHead(200, {'Content-Type':'text/html'}).end('<meta charset=utf-8><canvas></canvas><input><style>input::placeholder{color:var(--android-pista);opacity:1}</style>');
  if(!Object.hasOwn(assets,req.url)) return res.writeHead(404).end();
  res.writeHead(200,{'Content-Type':'text/javascript'}).end(fs.readFileSync(assets[req.url]));
});
(async()=>{
  let browser;
  try {
    await new Promise(r=>servidor.listen(0,'127.0.0.1',r));
    browser=await chromium.launch({executablePath:process.env.CHROMIUM||undefined,args:['--no-sandbox']});
    for(const hasTouch of [false,true]) {
      const ctx=await browser.newContext({viewport:{width:500,height:760},hasTouch});
      const p=await ctx.newPage();
      await p.goto('http://127.0.0.1:'+servidor.address().port);
      const got=await p.evaluate(async ({actual})=>{
        const {pintarModelo}=await import('/vista-previa.js');
        const {montarCampoEditable,posicionarCampoEditable,posicionCaretPorX}=await import('/campo-editable.js');
        const canvas=document.querySelector('canvas'), input=document.querySelector('input');
        const calls=[];
        const controller=montarCampoEditable(input,{activo:()=>!input.hidden,cambiar:v=>calls.push(v)});
        const rect=(x,y,ancho,alto)=>({x,y,ancho,alto});
        const root=rect(0,0,360,640);
        const stock={tipo:'EditText',id:'id/stock',idRef:'0x7f020001',pista:'Hint stock',
          tinteCampo:'#718c20',tinteCampoActivo:'#8746b9',rect:rect(10,8,160,35),visible:true};
        const custom={tipo:'EditText',id:'id/custom',idRef:'0x7f020002',pista:'Hint custom',
          fondo:'#333333',color:'#eeeeee',fondoCampoPropio:true,rect:rect(10,60,160,35),visible:true};
        const none={tipo:'EditText',id:'id/none',idRef:'0x7f020003',pista:'Hint null',
          fondoCampoPropio:true,rect:rect(10,110,160,35),visible:true};
        const model={pantalla:root,raiz:{tipo:'LinearLayout',rect:root,fondo:'#eeeeee',visible:true,
          hijos:[stock,custom,none]}};
        const pixel=(x,y)=>[...canvas.getContext('2d').getImageData(x,y,1,1).data].slice(0,3);
        const colorCount=(box,color)=>{
          const rgb=[1,3,5].map(i=>parseInt(color.slice(i,i+2),16));
          const data=canvas.getContext('2d').getImageData(box.x,box.y,box.ancho,box.alto).data;
          let matches=0;
          for(let j=0;j<data.length;j+=4) if(rgb.every((v,i)=>v===data[j+i]))matches++;
          return matches;
        };
        const dims={ancho:360,alto:640};
        const out=pintarModelo(canvas,model,dims);
        const look=(id)=>out.rects.find(x=>x.id===id);
        const expose=(r, p)=>{
          const ok=posicionarCampoEditable(input,canvas,p,{id:r.idRef,tipo:r.tipo,recurso:r.id});
          controller.abrir({valor:'',pista:r.pista,etiqueta:r.pista});
          const b=input.getBoundingClientRect(), s=getComputedStyle(input);
          const data={ok,width:b.width,height:b.height,gradient:s.backgroundImage,
            placeholder:input.placeholder,pista:getComputedStyle(input,'::placeholder').color,
            focus:document.activeElement===input};
          controller.cerrar();
          return data;
        };
        const item=look('id/custom'), norma=look('id/stock'), nulo=look('id/none');
        const result={stock:pixel(30,35),stockNoFill:pixel(164,17),customBottom:pixel(166,94),
          nullBottom:pixel(166,144),customTint:item.campoEditable.pista,
          customInk:colorCount(rect(10,62,153,27),item.campoEditable.pista),
          stockField:expose(norma,out),customField:expose(item,out), nullField:expose(nulo,out)};
        if(actual){
          const show=pintarModelo(canvas,actual,dims);
          const field=show.rects.find(x=>x.tipo==='EditText');
          result.real={placeholder:field?.pista, backdrop:field?.campoEditable?.fondo,
            raya:field?.campoEditable?.raya, tinta:field?.campoEditable?.pista, visible:expose(field,show)};
        }
        // Canvas or styling may not swallow the actual DOM input changes.
        posicionarCampoEditable(input,canvas,out,{id:item.idRef,tipo:item.tipo,recurso:item.id});
        controller.abrir({valor:'',pista:item.pista,etiqueta:item.pista});
        input.value='abc';input.dispatchEvent(new InputEvent('input'));result.calls=calls;
        controller.cerrar();
        // Sin puntero (consumidor compartido) deja caret al final, no una selección destructiva.
        controller.abrir({valor:'ab😀c',pista:'Hint custom',etiqueta:'Campo'});
        result.caretSinPuntero=[input.selectionStart,input.selectionEnd];
        input.setSelectionRange(2,4);input.dispatchEvent(new Event('compositionstart'));
        result.seleccionComponiendo=[input.selectionStart,input.selectionEnd];
        controller.cerrar();
        const ancho=t=>Array.from(t).length*10;
        result.grafemas=[0,11,19,31,39,50].map(x=>posicionCaretPorX('A😀e\u0301B',x,ancho));
        return result;
      },{actual});
      assert.deepEqual(got.stock,[113,140,32],'unfocused stock tint painted at Android inset');
      assert.deepEqual(got.stockNoFill,[238,238,238],'stock background does not fill a new rectangle');
      assert.deepEqual(got.customBottom,[51,51,51],'custom flat drawable gets no stock underline');
      assert.deepEqual(got.nullBottom,[238,238,238],'explicitly removed drawable gets no stock underline');
      assert.ok(got.customInk>10,'hint must appear over its custom dark background');
      assert.equal(got.customTint,'#bdbdbd');
      assert.ok(got.stockField.gradient.includes('135, 70, 185'));
      for(const [f,hint] of [[got.stockField,'Hint stock'],[got.customField,'Hint custom'],[got.nullField,'Hint null']]){
        assert.equal(f.placeholder,hint); assert.ok(f.focus && f.ok);
        assert.equal(f.width,160); assert.equal(f.height,35);
      }
      assert.equal(got.customField.gradient,'none');assert.equal(got.nullField.gradient,'none');
      assert.deepEqual(got.calls,['abc']);
      assert.deepEqual(got.caretSinPuntero,[5,5]);
      assert.deepEqual(got.seleccionComponiendo,[2,4]);
      assert.ok(got.grafemas.every(n=>[0,1,3,5,6].includes(n)),JSON.stringify(got.grafemas));
      assert.deepEqual(got.grafemas,[0,1,3,5,5,6]);
      if(actual){
        assert.ok(got.real.placeholder);
        assert.equal(got.real.backdrop,'#333333');assert.equal(got.real.raya,null);
        assert.equal(got.real.tinta,'#bdbdbd');assert.ok(got.real.visible.focus);
      }
      console.log('EDITTEXT_ANDROID_THEME_OK touch='+hasTouch+(actual?' original APK fixture included':''));
      await ctx.close();
    }
  }finally{await browser?.close();servidor.close();}
})().catch(e=>{console.error(e);process.exitCode=1;});
