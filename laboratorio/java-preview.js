const form = document.querySelector("#java-form");
const input = document.querySelector("#java-file");
const run = document.querySelector("#java-run");
const status = document.querySelector("#java-status");
const consoleOut = document.querySelector("#java-output");
const canvas = document.querySelector("#java-frame");
const swing = document.querySelector("#java-swing");
const swingTitle = document.querySelector("#java-swing-title");
const swingButton = document.querySelector("#java-swing-button");
const checkboxGroup = document.querySelector("#java-checkbox-group");
const checkboxInput = document.querySelector("#java-checkbox");
const checkboxLabel = document.querySelector("#java-checkbox-label");
const sliderGroup=document.querySelector("#java-slider-group");
const sliderInput=document.querySelector("#java-slider");
const sliderValue=document.querySelector("#java-slider-value");
const comboGroup=document.querySelector("#java-combo-group");
const comboInput=document.querySelector("#java-combo");
const textFieldGroup=document.querySelector("#java-text-field-group");
const textFieldInput=document.querySelector("#java-text-field");
const x11 = document.querySelector("#java-x11");
const x11Surface=document.querySelector("#java-x11-surface");
const x11Option = document.querySelector("#java-use-x11");
const swingClose = document.querySelector("#java-swing-close");
let active;
function draw(frame) {
  if (!frame) return;
  const {width, height, rgba} = frame;
  if (!Number.isInteger(width) || !Number.isInteger(height) || width < 1 || width > 128 ||
      height < 1 || height > 128 || !(rgba instanceof Uint8ClampedArray) ||
      rgba.length !== width * height * 4) throw new Error("Imagen Java inválida.");
  canvas.width = width;
  canvas.height = height;
  canvas.getContext("2d").putImageData(new ImageData(rgba, width, height), 0, 0);
  canvas.hidden = false;
}
function drawX11(frame, interactive, checkbox=false, selected=false, slider=false, minimum=0,maximum=0,value=0,textField=false) {
  const {title,width,height,rects,text,wire} = frame;
  const intRange = (v, min, max) => Number.isInteger(v) && v >= min && v <= max;
  if (typeof title !== "string" || title.length > 160 || typeof interactive !== "boolean" || typeof checkbox !== "boolean" || typeof selected !== "boolean" || (!checkbox && selected) || typeof slider !== "boolean" || (slider && (checkbox || !interactive || ![minimum,maximum,value].every(n=>intRange(n,-2147483648,2147483647)) || minimum>value || value>maximum || maximum-minimum>2147483647)) ||
      !intRange(width,64,1024) || !intRange(height,40,1024) || !intRange(wire,1,32768) ||
      !Array.isArray(rects) || rects.length < 1 || rects.length > 16 ||
      !Array.isArray(text) || text.length !== 6) throw new Error("Pantalla X11 inválida.");
  if (x11.width !== width || x11.height !== height) {
    x11.width = width;
    x11.height = height;
  }
  const color = n => "#" + n.toString(16).padStart(6,"0");
  const ctx = x11.getContext("2d", {alpha: false});
  for (const r of rects) {
    if (!Array.isArray(r) || r.length !== 5) throw new Error("Rectángulo X11 inválido.");
    const [x,y,w,h,c] = r;
    if (!intRange(x,0,width) || !intRange(y,0,height) || !intRange(w,1,width-x) ||
        !intRange(h,1,height-y) || !intRange(c,0,0xffffff)) throw new Error("Rectángulo X11 inválido.");
    ctx.fillStyle = color(c);
    ctx.fillRect(x,y,w,h);
  }
  const [x,y,w,label,fg,bg] = text;
  if (!intRange(x,0,width) || !intRange(y,13,height-1) || !intRange(w,0,width-x) ||
      !intRange(fg,0,0xffffff) || !intRange(bg,0,0xffffff) || typeof label !== "string" ||
      label.length > 160 || label.length * 6 !== w) throw new Error("Texto X11 inválido.");
  if (w) {
    ctx.fillStyle = color(bg);
    ctx.fillRect(x,y-10,w,13);
    ctx.font = "10px monospace";
    ctx.textBaseline = "alphabetic";
    ctx.fillStyle = color(fg);
    ctx.fillText(label,x,y,w);
  }
  x11.dataset.wire = String(wire);
  x11.setAttribute("role",textField?"img":slider?"slider":checkbox?"checkbox":"button");
  x11.tabIndex=textField?-1:0;
  if(textField)x11.setAttribute("aria-hidden","true");else x11.removeAttribute("aria-hidden");
  if(slider){ x11.setAttribute("aria-valuemin",String(minimum)); x11.setAttribute("aria-valuemax",String(maximum)); x11.setAttribute("aria-valuenow",String(value)); }
  else for(const attr of ["aria-valuemin","aria-valuemax","aria-valuenow"]) x11.removeAttribute(attr);
  if(checkbox)x11.setAttribute("aria-checked",String(selected));
  else x11.removeAttribute("aria-checked");
  x11.setAttribute("aria-label",slider?"Deslizador Java X11":checkbox ? (label.slice(4)||"Casilla X11") : (label || "Pantalla X11"));
  x11.setAttribute("aria-disabled",String(!interactive));
  x11.hidden = false; x11Surface.hidden=false;
  swingTitle.textContent = title;
}

function stop(session, message, output) {
  if (active !== session) return;
  clearTimeout(session.timer);
  session.worker.terminate();
  active = undefined;
  run.disabled = false;
  swing.hidden = true;
  swingTitle.textContent = swingButton.textContent = "";
  swingButton.disabled = true;
  swingButton.hidden = false;
  checkboxGroup.hidden=true;
  checkboxGroup.removeAttribute("aria-busy");
  checkboxInput.disabled=true;
  checkboxInput.checked=false;
  checkboxLabel.textContent="";
  sliderGroup.hidden=true; sliderInput.disabled=true; sliderGroup.removeAttribute("aria-busy"); sliderValue.textContent="";
  comboGroup.hidden=true;comboGroup.removeAttribute("aria-busy");comboInput.disabled=true;comboInput.replaceChildren();
  textFieldGroup.hidden=true; textFieldGroup.removeAttribute("aria-busy"); textFieldInput.disabled=true; textFieldInput.readOnly=false; textFieldInput.value="";
  x11.hidden = true; x11Surface.hidden=true;
  x11.tabIndex=0; x11.removeAttribute("aria-hidden");
  textFieldGroup.removeAttribute("style");comboGroup.removeAttribute("style");
  swing.insertBefore(textFieldGroup,sliderGroup);swing.insertBefore(comboGroup,sliderGroup);
  x11.setAttribute("role","button");
  x11.removeAttribute("aria-checked");
  for(const attr of ["aria-valuemin","aria-valuemax","aria-valuenow"]) x11.removeAttribute(attr);
  x11.width = x11.height = 1;
  x11.removeAttribute("data-wire");
  x11.setAttribute("aria-label","Pantalla X11");
  if (message) status.textContent = message;
  if (typeof output === "string") {
    consoleOut.textContent = output;
    consoleOut.hidden = false;
  }
}
function wait(session) {
  clearTimeout(session.timer);
  session.timer = setTimeout(() => stop(session, "La ejecución superó el tiempo de espera."), 12000);
}
swingClose.addEventListener("click", () => {
  if (!active?.swing) return;
  stop(active, "Ventana Java cerrada.");
  run.focus();
});
swingButton.addEventListener("click", () => {
  if (!active?.swing || swingButton.disabled) return;
  swingButton.disabled = true;
  wait(active);
  active.worker.postMessage("click");
});
checkboxInput.addEventListener("click", event => {
  // Native input's default toggle is cancelled: only a successfully
  // completed guest callback may publish selected state to the browser.
  event.preventDefault();
  if (!event.isTrusted || !active?.swing || active.x11 || active.checkboxPending || checkboxInput.disabled) return;
  active.checkboxPending=true;
  checkboxGroup.setAttribute("aria-busy","true");
  wait(active);
  active.worker.postMessage("click");
});
sliderInput.addEventListener("input",()=>{ if(active?.sliderPending) sliderInput.value=String(active.sliderCommitted); });
sliderInput.addEventListener("change",event=>{
  if(!event.isTrusted || !active?.swing || !active.slider || active.sliderPending) return;
  const value=sliderInput.valueAsNumber;
  sliderInput.value=String(active.sliderCommitted);
  if (value===active.sliderCommitted) return;
  active.sliderPending=true;
  sliderGroup.setAttribute("aria-busy","true");
  wait(active);
  active.worker.postMessage({kind:"slider",value});
});
// Preserve the input and selection during asynchronous commits. Enter is a
// distinct action; blur only commits changed text and never fires listeners.
const validFieldText = text => typeof text === "string" && new TextEncoder().encode(text).length <= 160 &&
  !/[\u0000-\u001f\u007f-\u009f\u2028\u2029]/u.test(text);
// Native select opens the system picker; only the completed guest
// selection transaction publishes its selected index. Restore the old value
// while the Worker is pending without replacing the DOM control or focus.
comboInput.addEventListener("change",event=>{
  const session=active;
  if(!event.isTrusted || !(session?.combo||session?.list) || comboInput.disabled)return;
  if(session.comboPending){comboInput.selectedIndex=session.comboCommitted;return;}
  const value=comboInput.selectedIndex;
  comboInput.selectedIndex=session.comboCommitted;
  if(value===session.comboCommitted || value<0)return;
  session.comboPending=true;
  comboGroup.setAttribute("aria-busy","true");
  wait(session);
  session.worker.postMessage({kind:session.list?"list":"combo",value});
});
comboInput.addEventListener("focus",()=>{if(active?.x11&&(active.combo||active.list))sendX11("focus");});
comboInput.addEventListener("blur",()=>{if(active?.x11&&(active.combo||active.list))sendX11("blur");});
function sendFieldText(submit) {
  const session=active;
  if(!session?.textField || session.textPending || session.composing || textFieldInput.disabled) return;
  const text=textFieldInput.value;
  if(!validFieldText(text)) { textFieldInput.value=session.textCommitted; return; }
  if(!submit && text===session.textCommitted) return;
  session.textPending=true;
  textFieldInput.readOnly=true;
  textFieldGroup.setAttribute("aria-busy","true");
  wait(session);
  session.worker.postMessage({kind:"textField", text, submit});
}
textFieldInput.addEventListener("keydown", e => {
  if(e.key!=="Enter" || !e.isTrusted || e.isComposing || e.keyCode===229 || active?.composing) return;
  e.preventDefault();
  if(!e.repeat)sendFieldText(true);
});
textFieldInput.addEventListener("change",e=>{ if(e.isTrusted)sendFieldText(false); });
textFieldInput.addEventListener("compositionstart",()=>{if(active?.textField)active.composing=true;});
textFieldInput.addEventListener("compositionend",()=>{if(active?.textField)active.composing=false;});
textFieldInput.addEventListener("focus",()=>{if(active?.x11&&active.textField)sendX11("focus");});
textFieldInput.addEventListener("blur",e=>{if(!e.isTrusted)return;sendFieldText(false);if(active?.x11&&active.textField)sendX11("blur");});
function sendX11(kind,x=0,y=0) {
  if (!active?.x11) return;
  active.worker.postMessage({kind,x,y});
}
function pointerX11(e,kind) {
  if (!active?.x11 || active.textField || active.combo || active.list || !e.isTrusted || !e.isPrimary || e.button !== 0) return;
  const r = x11.getBoundingClientRect();
  const clamp = n => Math.max(-2048,Math.min(2048,n));
  const px = clamp(Math.floor((e.clientX-r.left)*x11.width/r.width));
  const py = clamp(Math.floor((e.clientY-r.top)*x11.height/r.height));
  if (kind==="dn") {
    x11.focus({preventScroll:true});
    x11.setPointerCapture(e.pointerId);
  }
  sendX11(kind,px,py);
}
x11.addEventListener("pointerdown",e => pointerX11(e,"dn"));
x11.addEventListener("pointerup",e => pointerX11(e,"up"));
x11.addEventListener("pointercancel",() => sendX11("cancel"));
x11.addEventListener("focus",() => {if(!active?.textField&&!active?.combo&&!active?.list)sendX11("focus");});
x11.addEventListener("blur",() => {if(!active?.textField&&!active?.combo&&!active?.list)sendX11("blur");});
for (const type of ["keydown","keyup"]) {
  x11.addEventListener(type,e => {
    if (!active?.x11 || active.textField || active.combo || active.list || !e.isTrusted || e.repeat) return;
    const keys=active.x11Slider ? {ArrowLeft:"left",ArrowRight:"right",Home:"home",End:"end"} : {Enter:"enter"," ":"space"};
    const k=keys[e.key];
    if(!Object.hasOwn(keys,e.key))return;
    e.preventDefault();
    sendX11(k + (type==="keydown" ? "-dn" : "-up"));
  });
}
function placeNativeX11Input(group,bounds,frame) {
  if(!Array.isArray(bounds)||bounds.length!==4||!bounds.every(Number.isInteger))throw new Error("Geometría X11 inválida.");
  const [x,y,w,h]=bounds;
  if(x<0||y<0||w<=0||h<=0||x+w>frame.width||y+h>frame.height||
      frame.rects.length!==3||!frame.rects[2].slice(0,4).every((n,i)=>n===bounds[i]))throw new Error("Geometría X11 inválida.");
  if(group.parentElement!==x11Surface)x11Surface.appendChild(group);
  Object.assign(group.style,{left:(100*x/frame.width)+"%",top:(100*y/frame.height)+"%",width:(100*w/frame.width)+"%",height:(100*h/frame.height)+"%"});
}
function placeX11TextField(data,session) {
  const {text,columns,textBounds:bounds,x11:frame}=data;
  if(data.checkbox||data.slider||data.combo||data.list||!data.interactive||!validFieldText(text)||!Number.isInteger(columns)||columns<0||columns>80)throw new Error("Campo X11 inválido.");
  placeNativeX11Input(textFieldGroup,bounds,frame);
  textFieldGroup.hidden=false;textFieldGroup.removeAttribute("aria-busy");
  session.textField=true;session.textPending=false;session.textCommitted=text;
  if(textFieldInput.value!==text)textFieldInput.value=text;
  textFieldInput.disabled=false;textFieldInput.readOnly=false;
}
function validComboOptions(items,index) {
  return Array.isArray(items)&&items.length<=16&&items.every(validFieldText)&&Number.isInteger(index)&&index>=-1&&index<items.length;
}
function updateCombo(session,combo,items,index,interactive,list=false) {
  session.list=list;const rows=list?Math.max(2,Math.min(8,items.length)):1;
  if(comboInput.size!==rows)comboInput.size=rows;
  comboInput.setAttribute("aria-label",list?"Lista de selección Java":"Lista Java");
  comboGroup.hidden=!combo;comboGroup.removeAttribute("aria-busy");
  session.combo=combo&&!list;session.comboPending=false;session.comboCommitted=index;
  if(combo){
    if(comboInput.options.length!==items.length||items.some((v,i)=>comboInput.options[i]?.textContent!==v)){
      comboInput.replaceChildren(...items.map(v=>{const o=document.createElement("option");o.textContent=v;return o;}));
    }
    if(comboInput.selectedIndex!==index)comboInput.selectedIndex=index;
  }
  comboInput.disabled=!combo||!interactive||items.length===0;
}
function placeX11Combo(data,session) {
  if(data.checkbox||data.slider||data.textField||data.list||!data.interactive||!validComboOptions(data.comboItems,data.comboIndex))throw new Error("Lista X11 inválida.");
  placeNativeX11Input(comboGroup,data.comboBounds,data.x11);
  updateCombo(session,true,data.comboItems,data.comboIndex,true);
}
function placeX11List(data,session) {
 if(data.checkbox||data.slider||data.textField||data.combo||!data.interactive||!validComboOptions(data.listItems,data.listIndex))throw new Error("Lista X11 inválida.");
 placeNativeX11Input(comboGroup,data.listBounds,data.x11);
 updateCombo(session,true,data.listItems,data.listIndex,true,true);
}
form.addEventListener("submit", event => {
  event.preventDefault();
  if ((active && !active.swing) || !input.files.length) return;
  if (active) stop(active);
  const file = input.files[0];
  consoleOut.textContent = "";
  consoleOut.hidden = true;
  canvas.hidden = true;
  canvas.width = canvas.height = 1;
  if (file.size < 1 || file.size > 16 * 1024 * 1024) {
    status.textContent = "Selecciona un JAR de hasta 16 MiB.";
    return;
  }
  let worker;
  try {
    worker = new Worker("./java-preview-worker.js");
  } catch {
    status.textContent = "No se pudo iniciar el motor Java del laboratorio.";
    return;
  }
  const session = {worker, swing: false};
  active = session;
  run.disabled = true;
  status.textContent = "Ejecutando localmente…";
  wait(session);
  worker.onmessage = ({data}) => {
    if (active !== session) return;
    if (data.x11) {
      try { drawX11(data.x11, data.interactive, data.checkbox, data.selected,data.slider,data.minimum,data.maximum,data.value,data.textField===true||data.combo===true||data.list===true); if(data.textField===true)placeX11TextField(data,session); if(data.combo===true)placeX11Combo(data,session); if(data.list===true)placeX11List(data,session); }
      catch { stop(session,"No se pudo dibujar la pantalla X11."); return; }
      clearTimeout(session.timer);
      session.swing = session.x11 = true;
      session.x11Slider=data.slider===true;
      swingButton.hidden = true;
      checkboxGroup.hidden = true;
      sliderGroup.hidden = true;
      if(!data.combo&&!data.list)comboGroup.hidden=true;
      if(!data.textField)textFieldGroup.hidden=true;
      swing.hidden = false;
      swing.style.width = "";
      swing.style.minHeight = "";
      run.disabled = false;
      status.textContent = "Ventana Java activa en X11 local.";
      return;
    }
    if(data.x11textidle){
      if(session.textPending){clearTimeout(session.timer);session.textPending=false;textFieldInput.value=session.textCommitted;textFieldInput.readOnly=false;textFieldGroup.removeAttribute("aria-busy");}
      return;
    }
    if(data.x11comboidle){
      if(session.comboPending){clearTimeout(session.timer);session.comboPending=false;comboInput.selectedIndex=session.comboCommitted;comboGroup.removeAttribute("aria-busy");}
      return;
    }
    if (data.x11idle) return;
    if (data.swing) {
      const {title, button, interactive, width, height, checkbox=false, selected=false,slider=false, minimum=0, maximum=0,value=0,textField=false,text="",columns=0,combo=false,comboItems=[],comboIndex=0,list=false,listItems=[],listIndex=0} = data.swing;
      if (typeof title !== "string" || typeof button !== "string" || title.length > 160 || button.length > 160 ||
          typeof list!=="boolean" || (list ? (!interactive||combo||checkbox||slider||textField||!validComboOptions(listItems,listIndex)):(listIndex!==0||!Array.isArray(listItems)||listItems.length!==0)) || typeof combo!=="boolean" || (combo ? (!interactive||checkbox||slider||textField||!validComboOptions(comboItems,comboIndex)) : (comboIndex!==0||!Array.isArray(comboItems)||comboItems.length!==0)) || typeof textField!=="boolean" || (textField ? (!interactive || checkbox || slider || !validFieldText(text) || !Number.isInteger(columns) || columns<0 || columns>80) : (text!=="" || columns!==0)) || typeof interactive !== "boolean" || typeof checkbox !== "boolean" || typeof selected !== "boolean" || (!checkbox && selected) || typeof slider !== "boolean" || (slider && (checkbox || !interactive || ![minimum,maximum,value].every(n=>Number.isInteger(n)&&n>=-2147483648&&n<=2147483647) || minimum>value || value>maximum || maximum-minimum>2147483647)) || !Number.isInteger(width) || !Number.isInteger(height) ||
          width < 0 || height < 0 || width > 1024 || height > 1024) {
        stop(session, "Ventana Java inválida.");
        return;
      }
      clearTimeout(session.timer);
      session.swing = true;
      swingTitle.textContent = title;
      swingButton.hidden = checkbox||slider||textField||combo||list;
      swingButton.textContent = checkbox||slider||textField||combo||list?"":button;
      checkboxGroup.hidden=!checkbox;
      checkboxGroup.removeAttribute("aria-busy");
      session.checkboxPending=false;
      checkboxLabel.textContent=checkbox?button:"";
      checkboxInput.checked=checkbox&&selected;
      checkboxInput.disabled=!checkbox||!interactive;
      swing.hidden = false;
      swingButton.disabled = checkbox||slider||textField||combo||list||!interactive;
      sliderGroup.hidden=!slider;
      sliderGroup.removeAttribute("aria-busy");
      session.slider=slider; session.sliderPending=false; session.sliderCommitted=value;
      if(slider) { sliderInput.min=String(minimum); sliderInput.max=String(maximum); sliderInput.value=String(value); sliderValue.textContent=String(value); }
      sliderInput.disabled=!slider||!interactive;
      updateCombo(session,combo||list,list?listItems:comboItems,list?listIndex:comboIndex,interactive,list);
      textFieldGroup.hidden=!textField; textFieldGroup.removeAttribute("aria-busy");
      session.textField=textField; session.textPending=false; session.textCommitted=text;
      if(textField) {
        // Avoid replacing the DOM control or caret when the text did not change.
        if(textFieldInput.value!==text)textFieldInput.value=text;
        textFieldInput.size=columns||20;
      }
      textFieldInput.disabled=!textField||!interactive; textFieldInput.readOnly=false;
      swing.style.width = width ? width+"px" : "";
      swing.style.minHeight = height ? height+"px" : "";
      run.disabled = false;
      status.textContent = "Ventana Java activa.";
      return;
    }
    if (typeof data.output === "string") {
      try {
        draw(data.frame);
      } catch {
        stop(session, "No se pudo mostrar la imagen Java.");
        return;
      }
      stop(session, data.output.length || data.frame ? "Ejecución terminada." : "Ejecución terminada sin salida.",
        data.output || undefined);
    } else {
      stop(session, "No se pudo ejecutar: " + data.error);
    }
  };
  worker.onerror = () => stop(session, "No se pudo iniciar el motor Java del laboratorio.");
  worker.postMessage({file,useX11:x11Option.checked});
});
