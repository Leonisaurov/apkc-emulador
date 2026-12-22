// A refresh can race startup (no drawable window yet) or a discarded
// frame. Keep just one trailing request, and then recover on a watchdog,
// not at the UI's faster polling rate. This is not an input queue.
export function desktopRefresh(send, {schedule=setTimeout,cancel=clearTimeout,watchdogMs=12_000,canRequest=()=>true}={}) {
  let waiting=false, pending=false, ticket=null, closed=false, inputPending=false, suspended=false;
  let mapped=false, firstFrame=false, startupMisses=0;
  let correlated=false, requestID=0, activeID=0;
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
    activeID=0;
    if (ticket!==null) cancel(ticket);
    ticket=null;
    if (pending) {
      pending=false;
      request();
    }
  }
  function request() {
    if (closed || suspended || inputPending || !canRequest()) return;
    if (waiting) {
      pending=true;
      return;
    }
    if (correlated && requestID===0x7fffffff) return;
    waiting=true;
    if (correlated) activeID=++requestID;
    else arm();
    send(activeID);
    return activeID;
  }
  return {request, isCorrelated:()=>correlated, suspend(){
    suspended=true;
    pending=false; // forget demand, not the command already on the wire
  }, resume(){
    if (closed || !suspended) return;
    suspended=false;
    request();
  }, passive(){
    if (!correlated || closed || suspended || inputPending || !canRequest()) return null;
    if (waiting) return {id:activeID,started:false};
    const id=request();
    return id!==undefined ? {id,started:true} : null;
  }, poll(decoding=false){
    // Startup polling observes readiness, it does not express a new
    // demand for another screenshot. In a negotiated session a poll
    // while S3 is on the wire cannot tell us anything yet. A valid PNG
    // can also still be decoding after its DONE is received.
    if (correlated && (waiting || firstFrame || decoding)) return;
    request();
  }, holdForInput(){
    // The guest reads capture and input requests on one sequential wire.
    // Do not dispatch a queued retry in front of the matched click frame.
    inputPending=true;
    pending=false;
  }, releaseInput(){
    inputPending=false;
  },frame(){
    firstFrame=true;
    if (!correlated) finish();
  }, negotiate(){
    if (closed || correlated) return;
    correlated=true;
    // A legacy probe already sent before the bridge started may still
    // display, but cannot finish a new request. No speculative tagged retries.
    if (ticket!==null) cancel(ticket);
    ticket=null;
    waiting=pending=false;
    request();
  }, matches(id){
    return !closed && correlated && waiting && id!==0 && id===activeID;
  }, limit(id){
    if (closed || !correlated || !waiting || id===0 || id!==activeID) return false;
    pending=false; // no immediate duplicate attempt on the same oversized frame
    finish();
    return true;
  }, done(id){
    if (!closed && correlated && waiting && id!==0 && id===activeID) finish();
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

export function desktopPanel(vm, canvas, session, onMarker, onFrame, {tall=false,wide=false,liveFrames=false,onCaptureLimit=()=>{}}={}) {
  const context = canvas.getContext("2d");
  const encoder = new TextEncoder();
  const document = canvas.ownerDocument, window = document?.defaultView;
  if (tall && wide) throw new Error("ambiguous X11 screen");
  const screen = wide ? [1024,768] : tall ? [800,600] : null;
  const screenMarker = screen && "APKC_LOCAL_JAR_SCREEN_" + screen.join("_") + "_V1";
  let screenReady = !screen;
  let closed = false, line = "", overflow = false, pending = "", timer, enter = false;
  let frame = 0, drawn = 0, decoding = 0, pointer = null;
  let suspended=false, epoch=0, captureEpoch=0, forceFresh=false, resumeAfterClick=false;
  let lineEpoch=0, linePageEpoch=0, skippedFrame=null, pageEpoch=0, capturePageEpoch=0, missedFrame=false;
  const inputBlocked=()=>closed||suspended||(forceFresh&&refresh.isCorrelated());
  let refreshTimers = [], dragTimer, dragProbe = false, dragSampleAt = 0, dragSupported = false, ctrlSupported = false, specialSupported = false, editingSupported = false, lineEdgeSupported = false, pageKeysSupported = false, navigationSupported = false, pathTextSupported = false, caseTextSupported = false;
  let warmupTimer, warmupID=0, warmupStage=0, warmupDecode=false;
  function cancelWarmup() {
    clearTimeout(warmupTimer);
    warmupTimer=undefined;
    warmupID=warmupStage=0;
    warmupDecode=false;
  }
  function armWarmup() {
    // A mapped window may first show a blank/partial paint. Give it up
    // to two samples, but leave a usable input window between them.
    if (closed || suspended) return;
    if (decoding!==0) {warmupDecode=true;return;}
    warmupTimer=setTimeout(()=>{
      warmupTimer=undefined;
      if (closed || suspended || document?.hidden) {cancelWarmup();return;}
      if (decoding!==0) {warmupDecode=true;return;}
      const sample=refresh.passive();
      if (!sample) return;
      warmupID=sample.id;
      if (sample.started) warmupStage++;
    },warmupStage===0 ? 650 : 1900);
  }
  function warmup() {
    if (!refresh.isCorrelated()) {settle();return;}
    cancelWarmup();
    armWarmup();
  }
  function settle() {
    cancelWarmup();
    if (closed || suspended) return;
    // Robot's EDT belongs to the viewer, not to the JAR. Sample again after
    // giving the other process time to handle input and paint its own window.
    refreshTimers.forEach(clearTimeout);
    refreshTimers = [650, 1900].map(ms => setTimeout(refresh.request, ms));
  }
  function send(msg) { if (!closed) vm.serial_send_bytes(1, encoder.encode(msg + "\n")); }
  let focusSupported=false, focusOptIn=false;
  function sendExplicitKey(msg) {send(focusSupported&&focusOptIn?"F "+msg:msg);}
  let canReuse=false, displayed=0, clickReceipts=false, wheelSupported=false, clickID=0, waitingClick=0, clickTimeout=null;
  function clickSettled(receipt) {
    if (closed || receipt===0 || receipt!==waitingClick) return;
    waitingClick=0;
    refresh.releaseInput();
    clearTimeout(clickTimeout);
    clickTimeout=null;
    if(resumeAfterClick&&!suspended){
      resumeAfterClick=false;
      refresh.request();
    } else if(!suspended&&!document?.hidden) settle();
  }
  function flushBeforePointer() {
    // A click/drag can focus another guest widget. Send the physical
    // keyboard burst and its requested Enter in serial order before
    // changing guest focus, rather than delivering them into the new widget.
    clearTimeout(timer);
    flush();
    if (enter) {
      enter = false;
      sendExplicitKey("E");
    }
  }
  function tap(target) {
    flushBeforePointer();
    if(!clickReceipts || clickID===0x7fffffff){send("C " + target);settle();return;}
    correlatedPointer(receipt=> "C2 " + receipt + " " + target);
  }
  function correlatedPointer(command) {
    refreshTimers.forEach(clearTimeout);
    refreshTimers=[];
    cancelWarmup();
    clearTimeout(clickTimeout);
    const receipt=++clickID;
    waitingClick=receipt;
    refresh.holdForInput();
    // Large guest captures can take more than two minutes to drain after
    // an older request is already on the wire. Keep the existing bound on
    // smaller screens and a separate finite deadline for the wide profile.
    clickTimeout=setTimeout(()=>clickSettled(receipt),wide ? 180_000 : 120_000);
    send(command(receipt));
  }
  const refresh=desktopRefresh(id=>{
    captureEpoch=epoch;capturePageEpoch=pageEpoch;
    const known=!forceFresh&&drawn===frame ? displayed : 0;
    send(id ? "S3 " + id + " " + known : canReuse ? "S2 " + known : "S");
  }, {canRequest:()=>!document?.hidden});
  let liveTimer, hasPresented=false;
  function clearLiveFrame(){
    clearTimeout(liveTimer);
    liveTimer=undefined;
  }
  function armLiveFrame(){
    if(!liveFrames||!hasPresented||!refresh.isCorrelated()||closed||suspended||
       canvas.hidden||document?.hidden||liveTimer!==undefined)return;
    liveTimer=setTimeout(()=>{
      liveTimer=undefined;
      if(closed||suspended||canvas.hidden||document?.hidden)return;
      // The guest uses one serial queue for screenshots and controls. Passive
      // sampling never queues work behind another capture or a pending click.
      if(!pointer&&!pending&&!enter&&!forceFresh&&decoding===0)refresh.passive();
      armLiveFrame();
    },wide?1800:1200);
  }
  function presented() {
    if(canvas.hasAttribute?.("aria-description"))onCaptureLimit(false);
    canvas.removeAttribute?.("aria-description");
    hasPresented=true;
    dragProbe = false;
    onFrame();
    if (enter) {
      enter = false;
      if (!document?.hidden) { sendExplicitKey("E"); settle(); }
    }
    refresh.frame();
    armLiveFrame();
  }
  function finishDecode() {
    if (--decoding===0 && warmupDecode) {
      warmupDecode=false;
      armWarmup();
    }
  }
  function version(raw) {
    if (!/^[1-9][0-9]{0,9}$/.test(raw)) return 0;
    const number=Number(raw);
    return number<=0x7fffffff ? number : 0;
  }
  function validText(text) {
    return typeof text==="string" && text.length>=1 && text.length<=12 &&
      !(pathTextSupported ? /[^a-zA-Z0-9.\/-]/ : /[^a-zA-Z0-9]/).test(text) &&
      (caseTextSupported || !/[A-Z]/.test(text));
  }
  function sendText(text) {
    send((/[.\/-]/.test(text) ? "T2 " : "T ") + text);
  }
  function flush() {
    if (inputBlocked() || document?.hidden) { dropQueuedKeys(); return; }
    if (!pending) return;
    const text = pending;
    pending = "";
    sendText(text);
    settle();
  }
  function partialFrame() {
    // The UART may stop anywhere, including before the first separating
    // space. Only potential image lines count, not ordinary guest markers.
    return !!line && ["SWING_FRAME_PNG ","SWING_FRAME_PNG_V2 ",
      "SWING_FRAME_REFRESH_PNG ","SWING_FRAME_CLICK "].some(prefix=>
        prefix.startsWith(line)||line.startsWith(prefix));
  }
  function skipStaleFrame() {
    if (skippedFrame!==null || overflow) return;
    if (line.startsWith("SWING_FRAME_PNG ") || line.startsWith("SWING_FRAME_PNG_V2 ") ||
        line.startsWith("SWING_FRAME_REFRESH_PNG ")) {
      skippedFrame=0;
    } else {
      const match=/^SWING_FRAME_CLICK ([1-9][0-9]{0,9}) /.exec(line);
      if (!match) return;
      const receipt=version(match[1]);
      if (!receipt || !clickReceipts || receipt!==waitingClick) skippedFrame=0;
      else {
        const prefix=match[0].length;
        const partial=line.slice(prefix);
        skippedFrame={receipt,length:partial.length,
          valid:partial.length<=188000 && !/[^A-Za-z0-9+/=]/.test(partial)};
      }
    }
    line="";
  }
  function serial(n) {
    if (closed) return;
    if (n !== 10) {
      if (n===13 || overflow) return;
      if (skippedFrame!==null) {
        if (skippedFrame && skippedFrame.valid) {
          skippedFrame.valid=++skippedFrame.length<=188000 &&
            ((n>=65&&n<=90)||(n>=97&&n<=122)||(n>=48&&n<=57)||n===43||n===47||n===61);
        }
        return;
      }
      if (!line) {lineEpoch=epoch;linePageEpoch=pageEpoch;}
      if (line.length < 188050) {
        line += String.fromCharCode(n);
        if (n===32 && (suspended || lineEpoch!==epoch || linePageEpoch!==pageEpoch)) skipStaleFrame();
      } else overflow=true;
      return;
    }
    const skip=skippedFrame;skippedFrame=null;
    if (skip!==null) {
      // Drain and validate only the already outstanding click receipt.
      // Its image is never buffered, decoded or presented after a switch.
      if (skip && skip.valid && skip.length && screenReady && session.acceptsFrame())
        clickSettled(skip.receipt);
      return;
    }
    const complete = overflow ? "" : line;
    line = "";
    overflow = false;
    if (complete.startsWith("SWING_FRAME_REFRESH_TOO_LARGE ")) {
      const id=version(complete.slice("SWING_FRAME_REFRESH_TOO_LARGE ".length));
      // A stale/hidden indication must not replace the pane or cancel a
      // replacement capture requested after a view/visibility transition.
      if (!document?.hidden && !suspended && captureEpoch===epoch && capturePageEpoch===pageEpoch &&
          screenReady && session.acceptsFrame() && refresh.limit(id)) {
        if(id===warmupID)cancelWarmup();
        canvas.setAttribute?.("aria-description","Cuadro demasiado grande; se conservó la última imagen disponible.");
        onCaptureLimit(true);
      }
      return;
    }
    if (complete.startsWith("SWING_FRAME_REFRESH_DONE ")) {
      const id=version(complete.slice("SWING_FRAME_REFRESH_DONE ".length));
      const warmed=id!==0&&id===warmupID&&refresh.matches(id);
      refresh.done(id);
      if(warmed){
        warmupID=0;
        if(warmupStage<2)armWarmup();
      }
      return;
    }
    if (complete.startsWith("SWING_FRAME_REFRESH_SAME ")) {
      const match=/^SWING_FRAME_REFRESH_SAME ([1-9][0-9]{0,9}) ([1-9][0-9]{0,9})$/.exec(complete);
      if (!document?.hidden && !suspended && !forceFresh && match && captureEpoch===epoch &&
          refresh.matches(version(match[1])) && version(match[2])===displayed && displayed!==0 &&
          drawn===frame && session.acceptsFrame() && session.activeFrame()) presented();
      return;
    }
    if (complete.startsWith("SWING_FRAME_SAME ")) {
      const confirmed=version(complete.slice(17));
      if (!document?.hidden && !suspended && !forceFresh && canReuse && confirmed!==0 && confirmed===displayed &&
          drawn===frame && session.acceptsFrame() && session.activeFrame()) presented();
      return;
    }
    let data, pictureID=0, receipt=0, tagged=false;
    if (complete.startsWith("SWING_FRAME_REFRESH_PNG ")) {
      const at="SWING_FRAME_REFRESH_PNG ".length;
      const first=complete.indexOf(" ",at),last=first<0?-1:complete.indexOf(" ",first+1);
      if(suspended || captureEpoch!==epoch || last<0 || !refresh.matches(version(complete.slice(at,first))))return;
      tagged=true;
      pictureID=version(complete.slice(first+1,last));
      if(pictureID===0)return;
      data=complete.slice(last+1);
    } else if (complete.startsWith("SWING_FRAME_PNG ")) {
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
      if (complete === "APKC_LOCAL_JAR_WHEEL_V1" && session.acceptsFrame()) wheelSupported = true;
      if (complete === "APKC_LOCAL_JAR_SPECIAL_KEYS_V1" && session.acceptsFrame()) specialSupported = true;
      if (complete === "APKC_LOCAL_JAR_EDIT_KEYS_V1" && session.acceptsFrame()) editingSupported = true;
      if (complete === "APKC_LOCAL_JAR_LINE_EDGE_KEYS_V1" && session.acceptsFrame()) lineEdgeSupported = true;
      if (complete === "APKC_LOCAL_JAR_PAGE_KEYS_V1" && session.acceptsFrame()) pageKeysSupported = true;
      if (complete === "APKC_LOCAL_JAR_EXPLICIT_KEY_FOCUS_V1" && session.acceptsFrame()) focusSupported = true;
      if (complete === "APKC_LOCAL_JAR_NAVIGATION_KEYS_V1" && session.acceptsFrame()) navigationSupported = true;
      if (complete === "APKC_LOCAL_JAR_PATH_TEXT_V1" && session.acceptsFrame()) pathTextSupported = true;
      if (complete === "APKC_LOCAL_JAR_CASE_TEXT_V1" && session.acceptsFrame()) caseTextSupported = true;
      if (complete === "APKC_LOCAL_JAR_CTRL_V1" && session.acceptsFrame()) ctrlSupported = true;
      if (complete === "APKC_LOCAL_JAR_FRAME_REUSE_V1" && session.acceptsFrame()) canReuse = true;
      if (complete === "APKC_LOCAL_JAR_REFRESH_RECEIPT_V1" && (session.acceptsBridge?.() ?? session.acceptsFrame())) refresh.negotiate();
      if (complete) onMarker(complete);
      if (complete === "APKC_LOCAL_JAR_WINDOW_MAPPED" && session.acceptsFrame()) refresh.mapped();
      return;
    }
    if (!screenReady || !session.acceptsFrame() || data.length > 188000 || !/^[A-Za-z0-9+/=]+$/.test(data)) return;
    if (suspended || lineEpoch!==epoch || linePageEpoch!==pageEpoch || (forceFresh && refresh.isCorrelated() && !tagged)) {
      // Even a hidden/stale click receipt may unlock the one pending
      // fresh capture; never decode its image or draw it into the canvas.
      clickSettled(receipt);
      return;
    }
    // Preserve the last visible image and drain any independent receipt.
    // A visible tab can request one replacement, without a hidden decode.
    if(document?.hidden){
      missedFrame=true;
      clickSettled(receipt);
      return;
    }
    const imageEpoch=epoch, imagePageEpoch=pageEpoch, sequence=++frame;
    decoding++;
    const img = new Image();
    img.onload = () => {
      finishDecode();
      if (receipt!==0 && receipt!==waitingClick) return;
      if (closed || suspended || document?.hidden || imagePageEpoch!==pageEpoch || imageEpoch!==epoch || !session.acceptsFrame() || sequence <= drawn ||
          img.width !== canvas.width || img.height !== canvas.height) {
        if (!closed && session.acceptsFrame()) clickSettled(receipt);
        return;
      }
      if (!session.activeFrame()) return;
      drawn = sequence;
      displayed=pictureID;
      forceFresh=false;
      context.drawImage(img, 0, 0);
      presented();
      clickSettled(receipt);
    };
    img.onerror=()=>{
      finishDecode();
      if(session.acceptsFrame())clickSettled(receipt);
    };
    img.src = "data:image/png;base64," + data;
  }
  function transform() {
    const {left, top, width, height} = canvas.getBoundingClientRect();
    return {left, top, width, height, pixelsWide:canvas.width, pixelsHigh:canvas.height};
  }
  function sameTransform(a,b) {
    return a.left===b.left && a.top===b.top && a.width===b.width && a.height===b.height &&
      a.pixelsWide===b.pixelsWide && a.pixelsHigh===b.pixelsHigh;
  }
  function point(ev,rect) {
    if (!rect.width || !rect.height) return null;
    const x = Math.floor((ev.clientX - rect.left) * rect.pixelsWide / rect.width);
    const y = Math.floor((ev.clientY - rect.top) * rect.pixelsHigh / rect.height);
    return x >= 0 && x < rect.pixelsWide && y >= 0 && y < rect.pixelsHigh ? x + " " + y : null;
  }
  function abandonPointer() {
    const active = pointer;
    pointer = null;
    clearTimeout(dragTimer); dragTimer = undefined;
    if (!active) return;
    if (active.held) { send("X"); settle(); }
    if (canvas.hasPointerCapture(active.id)) canvas.releasePointerCapture(active.id);
  }
  function watchOtherTouch(ev) {
    // A second finger may land beyond the canvas, especially on narrow
    // screens. Cancel only the guest gesture; leave the page event alone.
    if (pointer?.kind === "touch" && ev.pointerType === "touch" && ev.pointerId !== pointer.id)
      abandonPointer();
  }
  function down(ev) {
    if (inputBlocked() || !screenReady || canvas.hidden || ev.button !== 0 || !session.acceptsFrame()) return;
    if (!ev.isPrimary) { abandonPointer(); return; }
    if (pointer) return;
    const layout = transform();
    const origin = point(ev,layout);
    if (!origin) return;
    canvas.setPointerCapture(ev.pointerId);
    canvas.focus({preventScroll:true});
    pointer = {id:ev.pointerId, kind:ev.pointerType, x:ev.clientX, y:ev.clientY, origin, layout, moved:false, held:false, next:null, last:null};
  }
  function pumpDrag() {
    dragTimer = undefined;
    if (!pointer?.held) return;
    if (!sameTransform(pointer.layout,transform())) { abandonPointer(); return; }
    if (!pointer.next) return;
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
    // In a mouse chord, releasing left while another button stays down is
    // delivered as pointermove. Do not drag/click until that other release.
    if (pointer.kind === "mouse" && !(ev.buttons & 1)) { abandonPointer(); return; }
    const layout = transform();
    if (!sameTransform(pointer.layout,layout)) { abandonPointer(); return; }
    pointer.moved ||= Math.hypot(ev.clientX - pointer.x, ev.clientY - pointer.y) > 8;
    if (!pointer.moved || !dragSupported) return;
    const target = point(ev,layout);
    if (!target) { abandonPointer(); return; }
    if (!pointer.held) {
      flushBeforePointer();
      refreshTimers.forEach(clearTimeout);
      cancelWarmup();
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
    cancelWarmup();
    dropQueuedKeys();
    abandonPointer();
  }
  function onVisibility() {
    // Both transitions delimit a receive/presentation epoch. A PNG whose
    // serial header or body crosses either boundary cannot be shown as if
    // it were fresh. Drain a recognizable payload without buffering it;
    // an incomplete prefix will be recognized at the next separating space.
    pageEpoch++;
    if(partialFrame()){
      missedFrame=true;
      skipStaleFrame();
    }
    if (document?.hidden) {
      if(decoding!==0)missedFrame=true;
      clearLiveFrame();
      refreshTimers.forEach(clearTimeout);
      refreshTimers=[];
      loseFocus();
    } else {
      // A tab restored before its first frame may have deliberately
      // skipped the initial request. Established live views keep cadence.
      if(missedFrame){
        missedFrame=false;
        refresh.request();
      } else if (!hasPresented) refresh.poll(decoding!==0);
      armLiveFrame();
    }
  }
  function up(ev) {
    if (!pointer || pointer.id !== ev.pointerId) return;
    if (pointer.kind === "mouse" && ev.button !== 0) { abandonPointer(); return; }
    // Do not dispatch the release coordinates from a new layout against the
    // old press. This can happen during rotation or a mobile layout change.
    const layout = transform();
    if (!sameTransform(pointer.layout,layout)) { abandonPointer(); return; }
    const target = point(ev,layout);
    if (canvas.hidden || !target) { abandonPointer(); return; }
    const active = pointer;
    pointer = null;
    clearTimeout(dragTimer); dragTimer = undefined;
    if (active.held) { send("R 1 " + target); settle(); }
    else if (!active.moved && Math.hypot(ev.clientX - active.x, ev.clientY - active.y) <= 8) {
      tap(target);
    }
  }
  function wheel(ev) {
    if (!ev.isTrusted || !wheelSupported || !clickReceipts || inputBlocked() || !screenReady ||
        !hasPresented || canvas.hidden || document?.hidden || document?.activeElement!==canvas ||
        !session.acceptsFrame() || pointer || ev.buttons!==0 || ev.ctrlKey || ev.metaKey || ev.altKey || ev.shiftKey ||
        !Number.isFinite(ev.deltaY) || !Number.isFinite(ev.deltaX) || !ev.deltaY ||
        Math.abs(ev.deltaX)>=Math.abs(ev.deltaY) || ![0,1,2].includes(ev.deltaMode)) return;
    const target=point(ev,transform());
    if(!target)return;
    // A wheel burst must not fill the sequential guest capture queue.
    // Drop extra motion until the matching input frame settles; never replay.
    ev.preventDefault();
    if(waitingClick || clickID===0x7fffffff || decoding!==0)return;
    const unit=ev.deltaMode===0?100:ev.deltaMode===1?3:1;
    const steps=Math.sign(ev.deltaY)*Math.min(3,Math.ceil(Math.abs(ev.deltaY)/unit));
    flushBeforePointer();
    correlatedPointer(receipt=>"W2 "+receipt+" "+target+" "+steps);
  }
  function pressEnter() {
    if (inputBlocked() || !screenReady || canvas.hidden || document?.hidden || pointer?.held) return;
    clearTimeout(timer);
    if (pending) { enter = true; flush(); }
    else if (!enter) { sendExplicitKey("E"); settle(); }
  }
  function typeText(text, legacyFold=false) {
    if (legacyFold && !caseTextSupported && typeof text==="string") text=text.toLowerCase();
    if (inputBlocked() || !screenReady || canvas.hidden || document?.hidden || pointer?.held || !validText(text)) return false;
    clearTimeout(timer);
    flush();
    sendText(text);
    settle();
    return true;
  }
  // An explicit in-page control works on touch and never hijacks browser Ctrl shortcuts.
  function ctrlLetter(letter) {
    if (inputBlocked() || !screenReady || !ctrlSupported || canvas.hidden || document?.hidden || pointer || enter ||
        !session.acceptsFrame() || !/^[a-z]$/.test(letter)) return false;
    clearTimeout(timer);
    flush();
    send("K " + letter);
    settle();
    return true;
  }
  // Explicit controls: physical Tab and Escape retain their normal browser behavior.
  function specialKey(key) {
    if (inputBlocked() || !screenReady || !specialSupported || canvas.hidden || document?.hidden || pointer || enter ||
        !session.acceptsFrame() || !["tab","backtab","escape"].includes(key)) return false;
    clearTimeout(timer);
    flush();
    send("I " + key);
    settle();
    return true;
  }
  const navigationKeys={ArrowUp:"up",ArrowDown:"down",ArrowLeft:"left",ArrowRight:"right"};
  function navigationKey(key) {
    if (inputBlocked() || !screenReady || !navigationSupported || canvas.hidden || document?.hidden || pointer || enter ||
        !session.acceptsFrame() || !["up","down","left","right"].includes(key)) return false;
    clearTimeout(timer);
    flush();
    sendExplicitKey("N " + key);
    settle();
    return true;
  }
  const editingKeys={Backspace:"backspace",Delete:"delete",Home:"home",End:"end",PageUp:"pageup",PageDown:"pagedown"};
  function supportsEditingKey(key) {
    if(closed)return false;
    if(key==="home"||key==="end")return lineEdgeSupported;
    if(key==="pageup"||key==="pagedown")return pageKeysSupported;
    return (key==="backspace"||key==="delete")&&editingSupported;
  }
  function acceptsEditingKey(key) {
    return !inputBlocked() && screenReady && hasPresented && !canvas.hidden && !document?.hidden &&
      !pointer && !enter && session.acceptsFrame() && supportsEditingKey(key);
  }
  function editingKey(key) {
    if(!acceptsEditingKey(key))return false;
    clearTimeout(timer);
    flush(); // committed text must precede the requested guest edit
    send("D " + key);
    settle();
    return true;
  }
  function keydown(ev) {
    if (inputBlocked() || !screenReady || canvas.hidden || document?.hidden || pointer?.held || ev.isComposing || ev.altKey || ev.ctrlKey || ev.metaKey) return;
    if (Object.hasOwn(editingKeys, ev.key)) {
      const key=editingKeys[ev.key];
      // Never intercept editing in older guests, in an outer form, or
      // while awaiting an earlier keyboard commit.
      if (!ev.isTrusted || ev.shiftKey || !acceptsEditingKey(key)) return;
      ev.preventDefault();
      if (!ev.repeat) editingKey(key);
      return;
    }
    if (Object.hasOwn(navigationKeys, ev.key)) {
      if (!ev.repeat && !ev.shiftKey && navigationKey(navigationKeys[ev.key])) ev.preventDefault();
      return;
    }
    if (ev.key === "Enter") {
      ev.preventDefault();
      if (!ev.repeat) pressEnter();
    } else if (ev.key.length===1 && validText(ev.key)) {
      ev.preventDefault();
      clearTimeout(timer);
      // The wire cap is per command, not per burst of physical keystrokes.
      if (pending.length === 12) flush();
      pending += ev.key;
      timer = setTimeout(flush, 350);
    }
  }
  vm.add_listener("serial0-output-byte", serial);
  const pointers = {pointerdown:down, pointermove:move, pointerup:up,
    pointercancel:cancel, lostpointercapture:cancel, blur:loseFocus};
  for (const [event, handler] of Object.entries(pointers)) canvas.addEventListener(event, handler);
  canvas.addEventListener("keydown", keydown);
  canvas.addEventListener("wheel",wheel,{passive:false});
  window?.addEventListener("blur", loseFocus);
  document?.addEventListener("visibilitychange", onVisibility);
  document?.addEventListener("pointerdown", watchOtherTouch, true);
  return {
    probe: () => {cancelWarmup();refresh.request();},
    pollStartup: () => refresh.poll(decoding!==0),
    suspendPresentation() {
      if (closed || suspended) return;
      suspended=true;
      clearLiveFrame();
      epoch++;
      skipStaleFrame();
      resumeAfterClick=false;
      refresh.suspend();
      refreshTimers.forEach(clearTimeout);
      refreshTimers=[];
      dragProbe=false;
      loseFocus(); // release any held X11 button and erase pending text
    },
    resumePresentation() {
      if (closed) return;
      if (!suspended) {armLiveFrame();return;}
      suspended=false;
      forceFresh=true;
      resumeAfterClick=waitingClick!==0;
      refresh.resume();
    },
    warmup, settle, typeText, pressEnter, ctrlLetter, supportsCtrl:()=>ctrlSupported&&!closed,
    setInitialKeyFocus(value){focusOptIn=value===true&&focusSupported&&!closed;},
    supportsInitialKeyFocus:()=>focusSupported&&!closed,
    editingKey, supportsEditingKey, specialKey, navigationKey, supportsNavigation:()=>navigationSupported&&!closed, supportsCaseText:()=>caseTextSupported&&!closed, supportsPathText:()=>pathTextSupported&&!closed, supportsSpecial:()=>specialSupported&&!closed,
    close() {
      loseFocus();
      refresh.close();
      clearLiveFrame();
      closed = true;
      refreshTimers.forEach(clearTimeout);
      waitingClick=0;
      clearTimeout(clickTimeout);
      vm.remove_listener("serial0-output-byte", serial);
      for (const [event, handler] of Object.entries(pointers)) canvas.removeEventListener(event, handler);
      canvas.removeEventListener("keydown", keydown);
      canvas.removeEventListener("wheel",wheel);
      window?.removeEventListener("blur", loseFocus);
      document?.removeEventListener("visibilitychange", onVisibility);
      document?.removeEventListener("pointerdown", watchOtherTouch, true);
      canvas.removeAttribute?.("aria-description");
      context.clearRect(0, 0, canvas.width, canvas.height);
    },
  };
}
