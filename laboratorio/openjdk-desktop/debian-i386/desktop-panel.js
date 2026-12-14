// A refresh can race startup (no drawable window yet) or a discarded
// frame. Keep just one trailing request, and then recover on a watchdog,
// not at the UI's faster polling rate. This is not an input queue.
export function desktopRefresh(send, {schedule=setTimeout,cancel=clearTimeout,watchdogMs=12_000}={}) {
  let waiting=false, pending=false, ticket=null, closed=false, inputPending=false;
  let mapped=false, firstFrame=false, startupMisses=0;
  function arm() {
    const delay=watchdogMs*(mapped&&!firstFrame ? 2**startupMisses : 1);
    const expiry=schedule(()=>{
      if (ticket!==expiry) return;
      if(mapped&&!firstFrame)startupMisses=Math.min(2,startupMisses+1);
      finish();
    },delay);
    ticket=expiry;
  }
  function finish() {
    if (closed || !waiting) return;
    waiting=false;
    if (ticket!==null) cancel(ticket);
    ticket=null;
    if (pending) {
      pending=false;
      request();
    }
  }
  function request() {
    if (closed || inputPending) return;
    if (waiting) {
      pending=true;
      return;
    }
    waiting=true;
    arm();
    send();
  }
  return {request, holdForInput(){
    // The guest reads capture and input requests on one sequential wire.
    // Do not dispatch a queued retry in front of the matched click frame.
    inputPending=true;
    pending=false;
  }, releaseInput(){
    inputPending=false;
  },frame(){
    firstFrame=true;
    finish();
  }, mapped(){
    if(closed||mapped||firstFrame)return;
    mapped=true;
    // The guest found a window and is preparing the first PNG. Give that
    // capture time; do not build a queue of screenshots ahead of input.
    startupMisses=1;
    if(ticket!==null){
      cancel(ticket);
      arm();
    }
  },close(){
    closed=true;
    waiting=pending=false;
    if(ticket!==null)cancel(ticket);
    ticket=null;
  }};
}

export function desktopPanel(vm, canvas, session, onMarker, onFrame, {tall=false,wide=false}={}) {
  const context = canvas.getContext("2d");
  const encoder = new TextEncoder();
  const document = canvas.ownerDocument, window = document?.defaultView;
  if (tall && wide) throw new Error("ambiguous X11 screen");
  const screen = wide ? [1024,768] : tall ? [800,600] : null;
  const screenMarker = screen && "APKC_LOCAL_JAR_SCREEN_" + screen.join("_") + "_V1";
  let screenReady = !screen;
  let closed = false, line = "", overflow = false, pending = "", timer, enter = false;
  let frame = 0, drawn = 0, pointer = null;
  let refreshTimers = [], dragTimer, dragProbe = false, dragSampleAt = 0, dragSupported = false, ctrlSupported = false, specialSupported = false, pathTextSupported = false;
  function settle() {
    // Robot's EDT belongs to the viewer, not to the JAR. Sample again after
    // giving the other process time to handle input and paint its own window.
    refreshTimers.forEach(clearTimeout);
    refreshTimers = [650, 1900].map(ms => setTimeout(refresh.request, ms));
  }
  function send(msg) { if (!closed) vm.serial_send_bytes(1, encoder.encode(msg + "\n")); }
  let canReuse=false, displayed=0, clickReceipts=false, clickID=0, waitingClick=0, clickTimeout=null;
  function clickSettled(receipt) {
    if (closed || receipt===0 || receipt!==waitingClick) return;
    waitingClick=0;
    refresh.releaseInput();
    clearTimeout(clickTimeout);
    clickTimeout=null;
    if(!document?.hidden) settle();
  }
  function tap(target) {
    if(!clickReceipts || clickID===0x7fffffff){send("C " + target);settle();return;}
    refreshTimers.forEach(clearTimeout);
    refreshTimers=[];
    clearTimeout(clickTimeout);
    const receipt=++clickID;
    waitingClick=receipt;
    refresh.holdForInput();
    // Large guest captures can take more than two minutes to drain after
    // an older request is already on the wire. Keep the existing bound on
    // smaller screens and a separate finite deadline for the wide profile.
    clickTimeout=setTimeout(()=>clickSettled(receipt),wide ? 180_000 : 120_000);
    send("C2 " + receipt + " " + target);
  }
  const refresh=desktopRefresh(()=>send(canReuse ? "S2 " + (drawn===frame ? displayed : 0) : "S"));
  function presented() {
    dragProbe = false;
    onFrame();
    if (enter) {
      enter = false;
      if (!document?.hidden) { send("E"); settle(); }
    }
    refresh.frame();
  }
  function version(raw) {
    if (!/^[1-9][0-9]{0,9}$/.test(raw)) return 0;
    const number=Number(raw);
    return number<=0x7fffffff ? number : 0;
  }
  function validText(text) {
    return typeof text==="string" && text.length>=1 && text.length<=12 &&
      !(pathTextSupported ? /[^a-z0-9.\/-]/ : /[^a-z0-9]/).test(text);
  }
  function sendText(text) {
    send((/[.\/-]/.test(text) ? "T2 " : "T ") + text);
  }
  function flush() {
    if (document?.hidden) { dropQueuedKeys(); return; }
    if (!pending) return;
    const text = pending;
    pending = "";
    sendText(text);
    settle();
  }
  function serial(n) {
    if (closed) return;
    if (n !== 10) {
      if (n !== 13 && !overflow) {
        if (line.length < 188050) line += String.fromCharCode(n);
        else overflow = true;
      }
      return;
    }
    const complete = overflow ? "" : line;
    line = "";
    overflow = false;
    if (complete.startsWith("SWING_FRAME_SAME ")) {
      const confirmed=version(complete.slice(17));
      if (canReuse && confirmed!==0 && confirmed===displayed &&
          drawn===frame && session.acceptsFrame() && session.activeFrame()) presented();
      return;
    }
    let data, pictureID=0, receipt=0;
    if (complete.startsWith("SWING_FRAME_PNG ")) {
      data = complete.slice(16);
    } else if (complete.startsWith("SWING_FRAME_CLICK ")) {
      if(!clickReceipts) return;
      const boundary=complete.indexOf(" ",18);
      if(boundary<0) return;
      receipt=version(complete.slice(18,boundary));
      if(receipt===0 || receipt!==waitingClick) return;
      data=complete.slice(boundary+1);
    } else if (complete.startsWith("SWING_FRAME_PNG_V2 ")) {
      if (!canReuse) return;
      const boundary=complete.indexOf(" ",19);
      if (boundary<0) return;
      pictureID=version(complete.slice(19,boundary));
      if (pictureID===0) return;
      data=complete.slice(boundary+1);
    } else {
      if (complete === screenMarker && screen && session.acceptsFrame() &&
          canvas.width === screen[0] && canvas.height === screen[1]) screenReady = true;
      if (complete === "APKC_LOCAL_JAR_POINTER_V1" && session.acceptsFrame()) dragSupported = true;
      if (complete === "APKC_LOCAL_JAR_CLICK_RECEIPT_V1" && session.acceptsFrame()) clickReceipts = true;
      if (complete === "APKC_LOCAL_JAR_SPECIAL_KEYS_V1" && session.acceptsFrame()) specialSupported = true;
      if (complete === "APKC_LOCAL_JAR_PATH_TEXT_V1" && session.acceptsFrame()) pathTextSupported = true;
      if (complete === "APKC_LOCAL_JAR_CTRL_V1" && session.acceptsFrame()) ctrlSupported = true;
      if (complete === "APKC_LOCAL_JAR_FRAME_REUSE_V1" && session.acceptsFrame()) canReuse = true;
      if (complete) onMarker(complete);
      if (complete === "APKC_LOCAL_JAR_WINDOW_MAPPED" && session.acceptsFrame()) refresh.mapped();
      return;
    }
    if (!screenReady || !session.acceptsFrame() || data.length > 188000 || !/^[A-Za-z0-9+/=]+$/.test(data)) return;
    const sequence = ++frame;
    const img = new Image();
    img.onload = () => {
      if (receipt!==0 && receipt!==waitingClick) return;
      if (closed || !session.acceptsFrame() || sequence <= drawn ||
          img.width !== canvas.width || img.height !== canvas.height) {
        if (!closed && session.acceptsFrame()) clickSettled(receipt);
        return;
      }
      if (!session.activeFrame()) return;
      drawn = sequence;
      displayed=pictureID;
      context.drawImage(img, 0, 0);
      presented();
      clickSettled(receipt);
    };
    img.onerror=()=>{if(session.acceptsFrame())clickSettled(receipt);};
    img.src = "data:image/png;base64," + data;
  }
  function point(ev) {
    const rect = canvas.getBoundingClientRect();
    if (!rect.width || !rect.height) return null;
    const x = Math.floor((ev.clientX - rect.left) * canvas.width / rect.width);
    const y = Math.floor((ev.clientY - rect.top) * canvas.height / rect.height);
    return x >= 0 && x < canvas.width && y >= 0 && y < canvas.height ? x + " " + y : null;
  }
  function abandonPointer() {
    const active = pointer;
    pointer = null;
    clearTimeout(dragTimer); dragTimer = undefined;
    if (!active) return;
    if (active.held) { send("X"); settle(); }
    if (canvas.hasPointerCapture(active.id)) canvas.releasePointerCapture(active.id);
  }
  function down(ev) {
    if (!screenReady || canvas.hidden || ev.button !== 0 || !session.acceptsFrame()) return;
    if (!ev.isPrimary) { abandonPointer(); return; }
    if (pointer) return;
    const origin = point(ev);
    if (!origin) return;
    canvas.setPointerCapture(ev.pointerId);
    canvas.focus({preventScroll:true});
    pointer = {id:ev.pointerId, x:ev.clientX, y:ev.clientY, origin, moved:false, held:false, next:null, last:null};
  }
  function pumpDrag() {
    dragTimer = undefined;
    if (!pointer?.held || !pointer.next) return;
    if (pointer.next !== pointer.last) {
      send("M " + pointer.next);
      pointer.last = pointer.next;
    }
    pointer.next = null;
    const now = performance.now();
    if (!dragProbe && now - dragSampleAt >= 350) {
      dragSampleAt = now;
      dragProbe = true;
      refresh.request();
    }
  }
  function move(ev) {
    if (!pointer || pointer.id !== ev.pointerId) return;
    pointer.moved ||= Math.hypot(ev.clientX - pointer.x, ev.clientY - pointer.y) > 8;
    if (!pointer.moved || !dragSupported) return;
    const target = point(ev);
    if (!target) { abandonPointer(); return; }
    if (!pointer.held) {
      clearTimeout(timer);
      flush();
      if (enter) { enter = false; send("E"); }
      refreshTimers.forEach(clearTimeout);
      dragSampleAt = -Infinity;
      dragProbe = false;
      pointer.held = true;
      // Establish the drag before a fast cancel can release at its origin.
      // Only later motion is coalesced.
      send("P 1 " + pointer.origin);
      send("M " + target);
      pointer.last = target;
    }
    pointer.next = target;
    if (dragTimer === undefined) dragTimer = setTimeout(pumpDrag, 80);
  }
  function cancel(ev) { if (pointer?.id === ev.pointerId) abandonPointer(); }
  function dropQueuedKeys() {
    clearTimeout(timer);
    pending = "";
    enter = false;
  }
  function loseFocus() {
    dropQueuedKeys();
    abandonPointer();
  }
  function onVisibility() { if (document?.hidden) loseFocus(); }
  function up(ev) {
    if (!pointer || pointer.id !== ev.pointerId) return;
    const target = point(ev);
    if (canvas.hidden || !target) { abandonPointer(); return; }
    const active = pointer;
    pointer = null;
    clearTimeout(dragTimer); dragTimer = undefined;
    if (active.held) { send("R 1 " + target); settle(); }
    else if (!active.moved && Math.hypot(ev.clientX - active.x, ev.clientY - active.y) <= 8) {
      tap(target);
    }
  }
  function pressEnter() {
    if (!screenReady || closed || canvas.hidden || document?.hidden || pointer?.held) return;
    clearTimeout(timer);
    if (pending) { enter = true; flush(); }
    else if (!enter) { send("E"); settle(); }
  }
  function typeText(text) {
    if (!screenReady || closed || canvas.hidden || document?.hidden || pointer?.held || !validText(text)) return false;
    clearTimeout(timer);
    flush();
    sendText(text);
    settle();
    return true;
  }
  // An explicit in-page control works on touch and never hijacks browser Ctrl shortcuts.
  function ctrlLetter(letter) {
    if (!screenReady || !ctrlSupported || closed || canvas.hidden || document?.hidden || pointer || enter ||
        !session.acceptsFrame() || !/^[a-z]$/.test(letter)) return false;
    clearTimeout(timer);
    flush();
    send("K " + letter);
    settle();
    return true;
  }
  // Explicit controls: physical Tab and Escape retain their normal browser behavior.
  function specialKey(key) {
    if (!screenReady || !specialSupported || closed || canvas.hidden || document?.hidden || pointer || enter ||
        !session.acceptsFrame() || !["tab","backtab","escape"].includes(key)) return false;
    clearTimeout(timer);
    flush();
    send("I " + key);
    settle();
    return true;
  }
  function keydown(ev) {
    if (!screenReady || canvas.hidden || document?.hidden || pointer?.held || ev.isComposing || ev.altKey || ev.ctrlKey || ev.metaKey) return;
    if (ev.key === "Enter") {
      ev.preventDefault();
      if (!ev.repeat) pressEnter();
    } else if (ev.key.length===1 && validText(ev.key) && pending.length < 12) {
      ev.preventDefault();
      pending += ev.key;
      clearTimeout(timer);
      timer = setTimeout(flush, 350);
    }
  }
  vm.add_listener("serial0-output-byte", serial);
  const pointers = {pointerdown:down, pointermove:move, pointerup:up,
    pointercancel:cancel, lostpointercapture:cancel, blur:loseFocus};
  for (const [event, handler] of Object.entries(pointers)) canvas.addEventListener(event, handler);
  canvas.addEventListener("keydown", keydown);
  window?.addEventListener("blur", loseFocus);
  document?.addEventListener("visibilitychange", onVisibility);
  return {
    probe: refresh.request,
    settle, typeText, pressEnter, ctrlLetter, supportsCtrl:()=>ctrlSupported&&!closed,
    specialKey, supportsPathText:()=>pathTextSupported&&!closed, supportsSpecial:()=>specialSupported&&!closed,
    close() {
      loseFocus();
      refresh.close();
      closed = true;
      refreshTimers.forEach(clearTimeout);
      waitingClick=0;
      clearTimeout(clickTimeout);
      vm.remove_listener("serial0-output-byte", serial);
      for (const [event, handler] of Object.entries(pointers)) canvas.removeEventListener(event, handler);
      canvas.removeEventListener("keydown", keydown);
      window?.removeEventListener("blur", loseFocus);
      document?.removeEventListener("visibilitychange", onVisibility);
      context.clearRect(0, 0, canvas.width, canvas.height);
    },
  };
}
