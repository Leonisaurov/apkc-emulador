window.serial='';
const canvas = document.getElementById('openjdk');
const ctx = canvas.getContext('2d');
let line = '', pending = '', timer, awaitingEnter = false;
window.frames=0;
function send(msg) { window.vm.serial_send_bytes(1,new TextEncoder().encode(msg+'\n')); }
function flush() {
  if (!pending) return;
  const text=pending; pending=''; send('T '+text);
}
function processLine(value) {
  if (!value.startsWith('SWING_FRAME_PNG ')) {
    window.serial=(window.serial+value+'\n').slice(-16384);
    return;
  }
  const base64=value.slice('SWING_FRAME_PNG '.length);
  if (base64.length>188000 || !/^[A-Za-z0-9+/=]+$/.test(base64)) return;
  const img=new Image();
  img.onload=()=>{
    if (img.width!==640 || img.height!==480) return;
    ctx.drawImage(img,0,0); canvas.hidden=false;window.frames++;
    if(awaitingEnter){awaitingEnter=false;send('E');}
  };
  img.src='data:image/png;base64,'+base64;
}
window.vm.add_listener('serial0-output-byte', n=>{
  if(n===10) { processLine(line); line=''; }
  else if(n!==13 && line.length<188050) line+=String.fromCharCode(n);
});
canvas.addEventListener('click',ev=>{
 const r=canvas.getBoundingClientRect();
 const x=Math.floor((ev.clientX-r.left)*640/r.width);
 const y=Math.floor((ev.clientY-r.top)*480/r.height);
 if(x>=0&&x<640&&y>=0&&y<480) send('C '+x+' '+y);
});
canvas.addEventListener('keydown',ev=>{
 if(ev.key==='Enter'){
  ev.preventDefault();clearTimeout(timer);
  if(pending){awaitingEnter=true;flush();}else send('E');
 } else if(/^[a-z0-9]$/.test(ev.key)&&pending.length<12){
  ev.preventDefault();pending+=ev.key;clearTimeout(timer);timer=setTimeout(flush,350);
 }
});
