window.serial=''; window.frames=0;
const canvas=document.querySelector('#openjdk'),ctx=canvas.getContext('2d');
let line='',held=null,last=null;
function send(msg){window.vm.serial_send_bytes(1,new TextEncoder().encode(msg+'\n'));}
window.vm.add_listener('serial0-output-byte', n=>{
  if(n!==10){if(n!==13&&line.length<188050)line+=String.fromCharCode(n);return;}
  const msg=line;line='';
  if(!msg.startsWith('SWING_FRAME_PNG ')){
    window.serial=(window.serial+msg+'\n').slice(-32768);
    return;
  }
  const base64=msg.slice(16); // ASCII marker and separating space.
  if(base64.length>188000||!/^[A-Za-z0-9+/=]+$/.test(base64))return;
  const img=new Image();
  img.onload=()=>{
    if(img.width!==640||img.height!==480)return;
    ctx.drawImage(img,0,0);canvas.hidden=false;window.frames++;
  };
  img.src='data:image/png;base64,'+base64;
});
function coords(ev){
 const r=canvas.getBoundingClientRect();
 const clip=(n,max)=>Math.max(0,Math.min(max-1,Math.floor(n)));
 return clip((ev.clientX-r.left)*640/r.width,640)+' '+clip((ev.clientY-r.top)*480/r.height,480);
}
canvas.addEventListener('contextmenu',ev=>ev.preventDefault());
canvas.addEventListener('pointerdown',ev=>{
  if(!ev.isTrusted||!ev.isPrimary||held||(ev.button!==0&&ev.button!==2))return;
  ev.preventDefault(); canvas.focus({preventScroll:true}); canvas.setPointerCapture(ev.pointerId);
  held={id:ev.pointerId,button:ev.button+1}; last=coords(ev);
  send('P '+held.button+' '+last);
});
canvas.addEventListener('pointermove',ev=>{
  if(!ev.isTrusted||!held||held.id!==ev.pointerId)return;
  const xy=coords(ev);if(xy===last)return;
  last=xy;send('M '+xy);
});
function end(ev){
  if(!ev.isTrusted||!held||held.id!==ev.pointerId)return;
  send('R '+held.button+' '+(ev.type==='pointercancel'?last:coords(ev))); held=null;last=null;
}
canvas.addEventListener('pointerup',end);
canvas.addEventListener('pointercancel',end);
canvas.addEventListener('keydown',ev=>{
  if(!ev.isTrusted||ev.repeat||held)return;
  if(ev.key==='Enter'){ev.preventDefault();send('E');}
  else if(/^[a-z0-9]$/.test(ev.key)){ev.preventDefault();send('T '+ev.key);}
});
