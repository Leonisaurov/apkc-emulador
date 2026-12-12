export function desktopPanel(vm, canvas, session, onMarker, onFrame) {
  const context = canvas.getContext("2d");
  const encoder = new TextEncoder();
  let closed = false, line = "", overflow = false, pending = "", timer, enter = false;
  let frame = 0, drawn = 0, pointer = null;
  let refreshTimers = [];
  function settle() {
    // Robot's EDT belongs to the viewer, not to the JAR. Sample again after
    // giving the other process time to handle input and paint its own window.
    refreshTimers.forEach(clearTimeout);
    refreshTimers = [650, 1900].map(ms => setTimeout(() => send("S"), ms));
  }
  function send(msg) { if (!closed) vm.serial_send_bytes(1, encoder.encode(msg + "\n")); }
  function flush() {
    if (!pending) return;
    const text = pending;
    pending = "";
    send("T " + text);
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
    if (!complete.startsWith("SWING_FRAME_PNG ")) {
      if (complete) onMarker(complete);
      return;
    }
    const data = complete.slice(16);
    if (!session.acceptsFrame() || data.length > 188000 || !/^[A-Za-z0-9+/=]+$/.test(data)) return;
    const sequence = ++frame;
    const img = new Image();
    img.onload = () => {
      if (closed || !session.acceptsFrame() || sequence <= drawn ||
          img.width !== canvas.width || img.height !== canvas.height) return;
      if (!session.activeFrame()) return;
      drawn = sequence;
      context.drawImage(img, 0, 0);
      onFrame();
      if (enter) { enter = false; send("E"); settle(); }
    };
    img.src = "data:image/png;base64," + data;
  }
  function abandonPointer() { pointer = null; }
  function down(ev) {
    if (canvas.hidden || !ev.isPrimary || ev.button !== 0 || pointer) return;
    pointer = {id: ev.pointerId, x: ev.clientX, y: ev.clientY, moved: false};
    canvas.setPointerCapture(ev.pointerId);
    canvas.focus({preventScroll:true});
  }
  function move(ev) {
    if (!pointer || pointer.id !== ev.pointerId) return;
    if (Math.hypot(ev.clientX - pointer.x, ev.clientY - pointer.y) > 8) pointer.moved = true;
  }
  function cancel(ev) { if (pointer?.id === ev.pointerId) abandonPointer(); }
  function up(ev) {
    if (!pointer || pointer.id !== ev.pointerId) return;
    move(ev);
    const moved = pointer.moved;
    abandonPointer();
    if (canvas.hidden || moved) return;
    const rect = canvas.getBoundingClientRect();
    if (!rect.width || !rect.height) return;
    const x = Math.floor((ev.clientX - rect.left) * canvas.width / rect.width);
    const y = Math.floor((ev.clientY - rect.top) * canvas.height / rect.height);
    if (x >= 0 && x < canvas.width && y >= 0 && y < canvas.height) {
      send("C " + x + " " + y);
      settle();
    }
  }
  function pressEnter() {
    if (closed || canvas.hidden) return;
    clearTimeout(timer);
    if (pending) { enter = true; flush(); }
    else if (!enter) { send("E"); settle(); }
  }
  function typeText(text) {
    if (closed || canvas.hidden || !/^[a-z0-9]{1,12}$/.test(text)) return false;
    clearTimeout(timer);
    flush();
    send("T " + text);
    settle();
    return true;
  }
  function keydown(ev) {
    if (canvas.hidden || ev.isComposing || ev.altKey || ev.ctrlKey || ev.metaKey) return;
    if (ev.key === "Enter") {
      ev.preventDefault();
      if (!ev.repeat) pressEnter();
    } else if (/^[a-z0-9]$/.test(ev.key) && pending.length < 12) {
      ev.preventDefault();
      pending += ev.key;
      clearTimeout(timer);
      timer = setTimeout(flush, 350);
    }
  }
  vm.add_listener("serial0-output-byte", serial);
  const pointers = {pointerdown:down, pointermove:move, pointerup:up,
    pointercancel:cancel, lostpointercapture:cancel, blur:abandonPointer};
  for (const [event, handler] of Object.entries(pointers)) canvas.addEventListener(event, handler);
  canvas.addEventListener("keydown", keydown);
  return {
    probe() { send("S"); },
    settle, typeText, pressEnter,
    close() {
      closed = true;
      clearTimeout(timer);
      refreshTimers.forEach(clearTimeout);
      vm.remove_listener("serial0-output-byte", serial);
      if (pointer && canvas.hasPointerCapture(pointer.id)) canvas.releasePointerCapture(pointer.id);
      abandonPointer();
      for (const [event, handler] of Object.entries(pointers)) canvas.removeEventListener(event, handler);
      canvas.removeEventListener("keydown", keydown);
      context.clearRect(0, 0, canvas.width, canvas.height);
    },
  };
}
