"use strict";
const token = location.hash.slice(1);
history.replaceState(null,"",location.pathname);
const cvs = document.querySelector("canvas");
const status = document.querySelector("#status");
const auth = {"Authorization":"Bearer "+token};
let active = /^[A-Za-z0-9_-]{43}$/.test(token), busy = false;
const wait = () => new Promise(resolve => setTimeout(resolve,150));
async function draw() {
  while (active) {
    await wait();
    try {
      const response = await fetch("/frame",{headers:auth,mode:"same-origin",cache:"no-store",redirect:"error"});
      if (!response.ok) throw Error();
      const image = await createImageBitmap(await response.blob());
      if (image.width > 1600 || image.height > 1200) {image.close(); throw Error();}
      if (image.width!==cvs.width || image.height!==cvs.height) {cvs.width=image.width; cvs.height=image.height;}
      cvs.getContext("2d",{alpha:false}).drawImage(image,0,0);
      image.close();
      status.textContent = "Pantalla X11 conectada.";
    } catch {
      active=false;
      status.textContent="No se pudo leer la pantalla X11.";
    }
  }
}
async function send(event) {
  if (!active || busy) return;
  busy=true;
  try {
    const response = await fetch("/input",{method:"POST",mode:"same-origin",redirect:"error",
      headers:{...auth,"Content-Type":"application/json"},body:JSON.stringify(event)});
    if (!response.ok) throw Error();
  } catch { status.textContent="No se pudo enviar la entrada X11."; }
  finally { busy=false; }
}
cvs.addEventListener("click",e=>{
  if (!e.isTrusted) return;
  const box = cvs.getBoundingClientRect();
  cvs.focus();
  send({kind:"click",x:Math.floor((e.clientX-box.left)*cvs.width/box.width),
      y:Math.floor((e.clientY-box.top)*cvs.height/box.height)});
});
cvs.addEventListener("keydown",e=>{
  if (!e.isTrusted || e.repeat || e.metaKey || e.ctrlKey || e.altKey) return;
  const k = {"Enter":"Return"," ":"space","ArrowLeft":"Left","ArrowRight":"Right","ArrowUp":"Up","ArrowDown":"Down" }[e.key] || e.key;
  if (/^(?:[A-Za-z0-9]|Return|space|BackSpace|Escape|Tab|Left|Right|Up|Down)$/.test(k)){
    e.preventDefault();send({kind:"key",key:k});}
});
if (active) draw(); else status.textContent="Abre la dirección privada que imprimió el visor.";
