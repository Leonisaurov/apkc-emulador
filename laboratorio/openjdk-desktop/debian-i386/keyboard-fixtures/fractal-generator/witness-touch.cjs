const assert=require('node:assert/strict');
async function viewportPoints(canvas, points) {
  await canvas.scrollIntoViewIfNeeded();
  return canvas.evaluate((c,points)=>{
    const b=c.getBoundingClientRect();
    return points.map(([x,y])=>{
      const cx=b.left+(x+.5)*b.width/c.width, cy=b.top+(y+.5)*b.height/c.height;
      return {native:[x,y],x:cx,y:cy,hit:x>=0&&x<c.width&&y>=0&&y<c.height&&
        cx>=0&&cx<innerWidth&&cy>=0&&cy<innerHeight&&document.elementFromPoint(cx,cy)===c};
    });
  },points);
}
async function observe(page, selector) {
  await page.evaluate(selector=>{
    const c=document.querySelector(selector),vm=window.vm;
    if(!c||!vm)throw new Error('missing guest canvas or VM');
    const w=window.fractalTouch={events:[],commands:[],fresh:[],order:[],dropped:false};
    const add=(list,value)=>{if(list.length<256)list.push(value);else w.dropped=true;};
    for(const type of ['pointerdown','pointermove','pointerup','pointercancel'])
      document.addEventListener(type,e=>add(w.events,[type,e.isTrusted,e.pointerType,e.target===c]),true);
    const ctx=c.getContext('2d'),draw=ctx.drawImage.bind(ctx);
    ctx.drawImage=(...args)=>{
      draw(...args);
      add(w.order,'paint');
    };
    const send=vm.serial_send_bytes.bind(vm);
    vm.serial_send_bytes=(port,bytes)=>{
      const cmd=new TextDecoder().decode(bytes).trim();
      if(port===1&&/^(?:C2?|P|M|R|X|S3)(?: |$)/.test(cmd)){add(w.commands,cmd);add(w.order,cmd);}
      return send(port,bytes);
    };
    let prefix='',atEnd=false;
    vm.add_listener('serial0-output-byte',byte=>{
      if(byte===10){const m=/^SWING_FRAME_REFRESH_PNG (\d+) (\d+) /.exec(prefix);
        if(m){const tag=[Number(m[1]),Number(m[2])];add(w.fresh,tag);add(w.order,tag);}
        else if(/^SWING_FRAME_REFRESH_(?:SAME [1-9]\d{0,9} [1-9]\d{0,9}|(?:DONE|TOO_LARGE) [1-9]\d{0,9})$/.test(prefix))
          add(w.order,prefix.slice('SWING_FRAME_REFRESH_'.length));
        prefix='';atEnd=false;
      }else if(!atEnd){
        prefix+=String.fromCharCode(byte);
        if(prefix.length>=64)atEnd=true;
      }
    });
  },selector);
}
function requireGesture(receipt, points) {
  assert(!receipt.dropped,'pointer diagnostics overflow');
  const events=receipt.events.filter(e=>e[3]);
  assert(events.every(e=>e[1]&&e[2]==='touch'),'not exclusively trusted touch on canvas');
  assert.equal(events[0]?.[0],'pointerdown');
  assert.equal(events.at(-1)?.[0],'pointerup');
  assert(events.some(e=>e[0]==='pointermove')&&!events.some(e=>e[0]==='pointercancel'));
  const commands=receipt.commands.filter(s=>/^(?:P|M|R|X)(?: |$)/.test(s));
  assert.deepEqual(commands[0], 'P 1 '+points[0].native.join(' '));
  assert(commands.slice(1,-1).some(s=>s.startsWith('M ')));
  assert(!commands.includes('X'),'guest drag was cancelled');
  assert.equal(commands.at(-1),'R 1 '+points.at(-1).native.join(' '));
}
function afterReleaseTrace(receipt) {
  assert(!receipt.dropped,'post-release diagnostics overflow');
  const end=receipt.order.findLastIndex(s=>typeof s==='string'&&s.startsWith('R '));
  return end<0?[]:receipt.order.slice(end+1).filter(e=>
    Array.isArray(e)||typeof e==='string'&&/^(?:S3|SAME|DONE|TOO_LARGE) /.test(e));
}
function afterReleaseRequests(trace) {
  const requests=new Map();
  for(const event of trace){
    if(Array.isArray(event)){
      if(requests.has(event[0]))requests.get(event[0]).png=event[1];
      continue;
    }
    const [,kind,raw]=/^(S3|SAME|DONE|TOO_LARGE) ([1-9][0-9]{0,9})(?: |$)/.exec(event)||[];
    const id=Number(raw);
    if(kind==='S3')requests.set(id,{id,png:null,same:false,done:false,tooLarge:false});
    else if(requests.has(id))requests.get(id)[{SAME:'same',DONE:'done',TOO_LARGE:'tooLarge'}[kind]]=true;
  }
  return [...requests.values()];
}
function freshAfterRelease(receipt) {
  const ids=new Set();
  for(const event of afterReleaseTrace(receipt)){
    if(Array.isArray(event)){if(event[1]>0&&ids.has(event[0]))return event;continue;}
    const m=/^S3 (\d+) \d+$/.exec(event);
    if(m)ids.add(Number(m[1]));
  }
  return null;
}
// The last canvas pixels can remain visible after resume, even when the
// panel is still correctly rejecting input pending a fresh tagged paint.
function presentedAfter(receipt, checkpoint) {
  assert(!receipt.dropped,'display diagnostics overflow');
  const sent=new Set();
  let tagged=null;
  for(const event of receipt.order.slice(checkpoint)){
    if(Array.isArray(event)){
      if(event[1]>0&&sent.has(event[0]))tagged=event;
    }else if(event==='paint'){
      if(tagged)return tagged;
    }else{
      const m=/^S3 (\d+) 0$/.exec(event);
      if(m)sent.add(Number(m[1]));
    }
  }
  return null;
}
module.exports={viewportPoints,observe,requireGesture,afterReleaseTrace,afterReleaseRequests,freshAfterRelease,presentedAfter};
