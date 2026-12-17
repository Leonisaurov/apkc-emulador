import {localJarIso, localPinnedElfIso, MAX_LOCAL_DEPENDENCIES, MAX_LOCAL_JAR, MAX_MAIN_JAR_V2, MAX_LOCAL_COMPRESSED, XCALC_I386_SHA256} from "./local-jar-iso.js";
import {desktopSession, desktopStartup} from "./desktop-session.js";
import {desktopPanel} from "./desktop-panel.js";

const mode = document.getElementById("executable-mode");
const label = document.querySelector('label[for="jar-file"]');
const dependencies = document.getElementById("jar-deps");
const form = document.getElementById("open-jar");
const launchArgs = document.getElementById("launch-args");
const launchArgsPanel = document.getElementById("launch-args-panel");
function allowsLaunchArgs(info, value) {
  return info?.ttyArgvVersion === 1 && info.ttyVersion === 1 && (value === "terminal" ||
    value === "mixed" && info.mixedX11Version === 1 && info.mixedX11ArgvVersion === 1);
}
function updateLaunchArgs() {
  // The staged profile must explicitly attest support. A legacy disk still
  // runs its old console flow and cannot be given a new optical member.
  const enabled = allowsLaunchArgs(images, mode.value);
  launchArgsPanel.hidden = !enabled;
  launchArgs.disabled = !enabled || !!active || stopping;
  if (!enabled) {
    launchArgs.value = "";
    launchArgsPanel.open = false;
  }
}
const input = document.getElementById("jar-file");
const button = document.getElementById("boot-jar");
const xcalcButton = document.getElementById("boot-xcalc");
const mixedToggle = document.getElementById("toggle-mixed-view");
const refresh = document.getElementById("refresh-frame");
const status = document.getElementById("status");
const stop = document.getElementById("stop-jar");
const canvas = document.getElementById("openjdk");
const screen = document.getElementById("screen");
const tallDesktop = document.getElementById("tall-desktop");
const tallDesktopLabel = document.getElementById("tall-desktop-label");
const wideDesktop = document.getElementById("wide-desktop");
const wideDesktopLabel = document.getElementById("wide-desktop-label");
const mixedC1 = document.getElementById("mixed-c1");
const mixedC1Label = document.getElementById("mixed-c1-label");
let optedMixedC1 = false;
function hasMixedC1() {
  return mode.value === "mixed" && images?.mixedX11Version === 1 && images.ttyVersion === 1 &&
    images.mixedX11C1Version === 1 && !validPin(images.javafxSha256);
}
function canUseMixedC1() {
  return hasMixedC1() && images.jarIntakeVersion !== 2 &&
    (!allowsLaunchArgs(images, mode.value) || launchArgs.value === "");
}
function resetMixedC1() {
  optedMixedC1 = mixedC1.checked = false;
}
function updateMixedC1() {
  mixedC1Label.hidden = !hasMixedC1();
  const allowed = canUseMixedC1() && !active && !stopping;
  mixedC1.disabled = !allowed;
  if(!allowed)resetMixedC1();
}
mixedC1.addEventListener("change", event => {
  optedMixedC1 = event.isTrusted && mixedC1.checked && !mixedC1.disabled && canUseMixedC1();
  mixedC1.checked = optedMixedC1;
});
for(const event of ["input","change"])
  launchArgs.addEventListener(event,updateMixedC1);
for(const field of [input,dependencies])
  field.addEventListener("change",resetMixedC1);
tallDesktop.addEventListener("change",()=>{if(tallDesktop.checked) wideDesktop.checked=false;});
wideDesktop.addEventListener("change",()=>{if(wideDesktop.checked) tallDesktop.checked=false;});
const guestKeys = document.getElementById("guest-keys");
const guestText = document.getElementById("guest-text");
const guestKeyHint = document.getElementById("guest-key-hint");
const guestTextError = document.getElementById("guest-text-error");
function guestTextMessage(message, invalid = false) {
  guestTextError.textContent = message;
  guestTextError.hidden = !message;
  if (invalid) guestText.setAttribute("aria-invalid", "true");
  else guestText.removeAttribute("aria-invalid");
}
function showPathText(show, preserveCase=false) {
  guestText.pattern = show ? "[a-zA-Z0-9.\\x2f\\x2d]{1,12}" : "[a-zA-Z0-9]{1,12}";
  guestKeyHint.textContent = (show ? "Letras sin acento, números y . / -" : "Letras sin acento y números") +
    ", hasta 12 por envío." + (preserveCase ? " Se conservan las mayúsculas." : "") +
    " Toca primero el campo dentro de la ventana.";
}
const guestEnter = document.getElementById("guest-enter");
const guestCtrl = document.getElementById("guest-ctrl");
const guestSpecial = document.getElementById("guest-special");
const guestSpecialButtons = ["tab","backtab","escape"].map(key=>[key, document.getElementById("guest-"+key)]);
function showGuestSpecial(show) {
  guestSpecial.hidden = !show;
  for (const [,key] of guestSpecialButtons) key.disabled = !show;
}
const guestNavigation = document.getElementById("guest-navigation");
const guestArrowButtons = ["up","down","left","right"].map(key=>[key, document.getElementById("guest-"+key)]);
function showGuestNavigation(show) {
  guestNavigation.hidden = !show;
  for (const [,button] of guestArrowButtons) button.disabled = !show;
}
const guestKeyFocus = document.getElementById("guest-key-focus");
const guestKeyFocusLabel = document.getElementById("guest-key-focus-label");
function showGuestKeyFocus(show) {
  guestKeyFocusLabel.hidden = guestKeyFocus.disabled = !show;
  if (!show) guestKeyFocus.checked = false;
}
guestKeyFocus.addEventListener("change",() => {
  if (active?.mixed && active.graphical && !guestKeyFocus.disabled)
    active.panel?.setInitialKeyFocus(guestKeyFocus.checked);
});
const terminalArea = document.getElementById("guest-terminal");
const terminalSurface = document.getElementById("terminal-surface");
const terminalInput = document.getElementById("terminal-input");
const terminalText = document.getElementById("terminal-text");
const terminalTextError = document.getElementById("terminal-text-error");
let terminalTextComposing = false;
const terminalSize = document.getElementById("terminal-size");
const terminalEncoder = new TextEncoder();
const terminalExpand = document.getElementById("terminal-expand");
const terminalWorkspaceWindow = document.getElementById("terminal-workspace-window");
const terminalWorkspaceFit = document.getElementById("terminal-workspace-fit");
const terminalWorkspaceMore = document.getElementById("terminal-workspace-more");
const viewport = window.visualViewport;
let expandedTerminal = null, inertSiblings = [];
let terminalCSS;

function syncTerminalViewport() {
  if (!expandedTerminal) return;
  const {width,height,offsetLeft,offsetTop} = viewport ??
    {width:window.innerWidth,height:window.innerHeight,offsetLeft:0,offsetTop:0};
  if (![width,height,offsetLeft,offsetTop].every(Number.isFinite) || width<=0 || height<=0) return;
  for (const [name,value] of Object.entries({width,height,left:offsetLeft,top:offsetTop}))
    terminalArea.style.setProperty("--terminal-vp-"+name, value+"px");
}

function syncTerminalWorkspace() {
  terminalExpand.hidden = !active?.terminalView || active.closing || terminalArea.hidden;
  terminalWorkspaceWindow.hidden = !expandedTerminal || !active?.mixed || !active.graphicsReady || active.graphical;
  terminalWorkspaceFit.hidden = terminalWorkspaceMore.hidden = !expandedTerminal;
}

function setTerminalExpanded(on, refocus = false) {
  if ((on && (!active?.terminalView || active.graphical || active.closing)) || on === Boolean(expandedTerminal)) return;
  expandedTerminal = on ? active : null;
  terminalArea.classList.toggle("terminal-expanded", on);
  document.body.classList.toggle("terminal-expanded-page", on);
  terminalExpand.setAttribute("aria-pressed", String(on));
  terminalExpand.textContent = on ? "Reducir" : "Ampliar terminal";
  terminalExpand.setAttribute("aria-label", on ? "Reducir terminal" : "Ampliar terminal");
  if (on) {
    terminalArea.setAttribute("role","dialog");
    terminalArea.setAttribute("aria-modal","true");
    inertSiblings = [...terminalArea.parentElement.children].filter(node=>node!==terminalArea&&!node.inert);
    for (const node of inertSiblings) node.inert = true;
    viewport?.addEventListener("resize",syncTerminalViewport);
    viewport?.addEventListener("scroll",syncTerminalViewport);
    window.addEventListener("resize",syncTerminalViewport);
    syncTerminalViewport();
  } else {
    viewport?.removeEventListener("resize",syncTerminalViewport);
    viewport?.removeEventListener("scroll",syncTerminalViewport);
    window.removeEventListener("resize",syncTerminalViewport);
    for (const node of inertSiblings) node.inert = false;
    inertSiblings = [];
    for (const name of ["width","height","left","top"]) terminalArea.style.removeProperty("--terminal-vp-"+name);
    terminalArea.removeAttribute("role");
    terminalArea.removeAttribute("aria-modal");
    terminalArea.classList.remove("terminal-expanded-tools");
    terminalWorkspaceMore.setAttribute("aria-expanded","false");
    terminalWorkspaceMore.textContent="Más";
    terminalWorkspaceMore.setAttribute("aria-label","Mostrar más teclas y opciones");
  }
  syncTerminalWorkspace();
  if (refocus) terminalExpand.focus({preventScroll:true});
}

terminalExpand.addEventListener("click", () => setTerminalExpanded(!expandedTerminal,true));
terminalWorkspaceMore.addEventListener("click", () => {
  if (!expandedTerminal) return;
  const open=terminalArea.classList.toggle("terminal-expanded-tools");
  terminalWorkspaceMore.setAttribute("aria-expanded",String(open));
  terminalWorkspaceMore.textContent=open?"Menos":"Más";
  terminalWorkspaceMore.setAttribute("aria-label",open?"Ocultar teclas y opciones adicionales":"Mostrar más teclas y opciones");
});
terminalWorkspaceWindow.addEventListener("click", () => {
  if (active && active===expandedTerminal && !active.closing) mixedView(active,true,true);
});

let guestTextComposing = false;
// IME candidate confirmation can cause implicit submission even after
// compositionend. Only the explicit button or a non-composing key sends.
guestKeys.addEventListener("submit", event => event.preventDefault());
guestText.addEventListener("compositionstart", () => { guestTextComposing = true; });
guestText.addEventListener("compositionend", () => { guestTextComposing = false; });
guestText.addEventListener("blur", () => { guestTextComposing = false; });
guestText.addEventListener("input", () => guestTextMessage(""));
function sendGuestText() {
  if (guestTextComposing) return;
  if (!guestText.validity.valid) {
    guestTextMessage(guestText.value ? "Solo se admiten los caracteres indicados para esta ventana."
      : "Escribe texto antes de enviarlo.", true);
    return;
  }
  if (!active?.panel?.typeText(guestText.value, true)) {
    guestTextMessage("La ventana todavía no acepta el texto. Inténtalo de nuevo.");
    return;
  }
  guestText.value = "";
  guestTextMessage("");
}
document.getElementById("guest-send").addEventListener("click", sendGuestText);
guestText.addEventListener("keydown", event => {
  if (event.key !== "Enter" || event.isComposing || guestTextComposing ||
      event.keyCode === 229 || event.ctrlKey || event.metaKey || event.altKey) return;
  event.preventDefault();
  if (!event.repeat) sendGuestText();
});
guestEnter.addEventListener("click", () => active?.panel?.pressEnter());
guestCtrl.addEventListener("click", () => {
  if (active?.panel?.ctrlLetter(guestText.value.toLowerCase())) {
    guestText.value = "";
    guestTextMessage("");
    canvas.focus({preventScroll:true});
  }
});
for (const [key,button] of guestSpecialButtons)
  button.addEventListener("click", () => active?.panel?.specialKey(key));
for (const [key,button] of guestArrowButtons)
  button.addEventListener("click", () => active?.panel?.navigationKey(key));
let active = null, stopping = false;
const captureWarning = document.getElementById("guest-capture-warning");
const gamepadToggle = document.getElementById("gamepad-enable");
const gamepadLabel = document.getElementById("gamepad-label");
const gamepadError = document.getElementById("gamepad-error");
const gamepadAvailable = typeof navigator.getGamepads === "function";
function canRouteGamepad(run) {
  return gamepadAvailable && active === run && run.gamepadAllowed && run.ready && !run.closing &&
    ((!canvas.hidden && !!run.panel) || (!terminalArea.hidden && !!run.terminalView));
}
function syncGamepad(run) {
  gamepadLabel.hidden = !canRouteGamepad(run);
  // Re-arm through a neutral sample on every view transition.
  run.gamepad?.enable(!gamepadLabel.hidden && gamepadToggle.checked);
}
function clearGamepad(run) {
  run.gamepad?.dispose();
  run.gamepad = null;
  gamepadToggle.checked = false;
  gamepadLabel.hidden = gamepadError.hidden = true;
}
gamepadToggle.addEventListener("change", async event => {
  if (!event.isTrusted || !active || !canRouteGamepad(active)) return;
  const run=active;
  if (!gamepadToggle.checked || run.gamepad) {syncGamepad(run);return;}
  gamepadError.hidden=true;
  try {
    const {gamepadInput}=await import("./gamepad-input.js");
    if (active!==run || !gamepadToggle.checked || run.gamepad || !canRouteGamepad(run)) return;
    run.gamepad=gamepadInput({window,document,isActive:()=>canRouteGamepad(run),onKey:key=>{
      if(!canRouteGamepad(run))return;
      if(!canvas.hidden){
        if(key==="Enter")run.panel.pressEnter();
        else if(key==="Escape")run.panel.specialKey("escape");
        else run.panel.navigationKey(key.slice(5).toLowerCase());
      }else run.terminalView.pressKey(key);
    }});
    syncGamepad(run);
  }catch{
    if(active!==run || !gamepadToggle.checked)return;
    gamepadToggle.checked=false;
    gamepadError.textContent="No se pudo abrir el control de mandos.";
    gamepadError.hidden=false;
  }
});
const max = 512 * 1024 * 1024;
const base = new URL("./", import.meta.url);
const asset = name => new URL(name, base).href;
const options = {mode:"same-origin", redirect:"error"};
let images;
const validPin = value => typeof value === "string" && /^[0-9a-f]{64}$/.test(value);
const canOpenPreparedFx = () => validPin(images?.javafxSha256) &&
  Number.isSafeInteger(images.javafxDemoSize) && images.javafxDemoSize >= 4 && images.javafxDemoSize <= MAX_LOCAL_JAR;
const canOpenXcalc = () => images?.xcalcBuiltIn === 1 && images.elfSha256 === XCALC_I386_SHA256 && !validPin(images.javafxSha256);
async function readiness() {
  try {
    let response = await fetch(asset("sizes"), options);
    // Static hosts cannot generate the local server's /sizes endpoint.
    const staticHost = response.status === 404;
    if (staticHost) response = await fetch(asset("sizes.json"), {...options, cache:"no-store"});
    if (!response.ok) throw new Error();
    const info = await response.json();
    if (![info.kernel, info.boot, info.disk].every(n => Number.isSafeInteger(n) && n > 0 && n <= max)) throw new Error();
    if (staticHost) {
      // v86 reads disk sectors via Range. Reject a full/mismatched reply
      // before starting the emulator or downloading the entire guest disk.
      const range = await fetch(asset("guest-disk"), {...options, cache:"no-store",
        headers:{Range:"bytes=0-0"}});
      if (range.status !== 206 || range.headers.get("Content-Range") !== `bytes 0-0/${info.disk}` ||
          range.headers.get("Content-Length") !== "1") {
        await range.body?.cancel();
        status.textContent = "El sitio no ofrece rangos HTTP correctos para el disco. Usa la distribución local.";
        return;
      }
      if ((await range.arrayBuffer()).byteLength !== 1) throw new Error();
    }
    images = info;
    const canFx = validPin(info.javafxSha256);
    const canElf = !canFx && validPin(info.elfSha256);
    if (info.elfSha256 === XCALC_I386_SHA256)
      mode.querySelector('option[value="elf"]').textContent = "X11 i386 · XCalc (Debian)";
    const canTerminal = !canFx && info.ttyVersion === 1;
    const canMixed = !canFx && info.mixedX11Version === 1;
    for (const [value,available] of [["jar",!canFx],["elf",canElf],["terminal",canTerminal],["mixed",canMixed],["javafx",canFx]]) {
      const option = mode.querySelector(`option[value="${value}"]`);
      option.hidden = option.disabled = !available;
    }
    mode.value = canFx ? "javafx" : canMixed ? "mixed" : "jar";
    mode.hidden = document.getElementById("executable-mode-label").hidden = !canElf && !canTerminal && !canMixed && !canFx;
    button.disabled = false;
    xcalcButton.hidden = xcalcButton.disabled = !canOpenXcalc();
    updateMode(canFx);
  } catch {
    status.textContent = "No está preparada la imagen local de Java. Instala los recursos siguiendo el README del laboratorio. No se descargó la imagen.";
  }
}
function canUseWideDesktop() {
  return images?.x11WideVersion === 1 && !validPin(images.javafxSha256) &&
    (mode.value === "jar" || (mode.value === "mixed" && images.mixedX11Version === 1 &&
      images.ttyVersion === 1 && images.mixedX11WideVersion === 1));
}
function updateTallDesktop() {
  const allowed = images?.x11TallVersion === 1 && mode.value === "jar" && !validPin(images.javafxSha256);
  tallDesktopLabel.hidden = !allowed;
  tallDesktop.disabled = !allowed || !!active || stopping;
  if (!allowed) tallDesktop.checked = false;
  const wideAllowed = canUseWideDesktop();
  wideDesktopLabel.hidden = !wideAllowed;
  wideDesktop.disabled = !wideAllowed || !!active || stopping;
  if (!wideAllowed) wideDesktop.checked = false;
}
function updateMode(clearFiles) {
  resetMixedC1();
  updateTallDesktop();
  updateLaunchArgs();
  updateMixedC1();
  const native = mode.value === "elf", javafx = mode.value === "javafx";
  if (clearFiles) input.value = dependencies.value = "";
  dependencies.hidden = document.getElementById("jar-deps-label").hidden = native || javafx;
  input.required = !(javafx && canOpenPreparedFx());
  input.accept = native ? ".elf,application/x-elf,application/octet-stream" : ".jar,application/java-archive";
  label.textContent = native ? "ELF local" : "JAR local";
  button.textContent = native ? "Abrir ELF" : javafx ? "Abrir demo JavaFX" : mode.value === "terminal" ? "Abrir consola" : "Abrir JAR";
  const mainMiB = images.jarIntakeVersion === 2 ? 2 : 1;
  status.textContent = javafx ? (canOpenPreparedFx()
    ? "Abre el demo JavaFX incluido o selecciona su copia local."
    : "Selecciona fxcolor.jar, el demo que se generó con este disco.") : native ? (images.elfSha256 === XCALC_I386_SHA256
    ? "Selecciona el ejecutable XCalc i386 original de Debian."
    : "Selecciona el ELF i386 aprobado para este laboratorio.") : mode.value === "terminal"
    ? `Selecciona un JAR de consola de hasta ${mainMiB} MiB.` : mode.value === "mixed"
    ? `Selecciona un JAR de hasta ${mainMiB} MiB. Empieza en consola y cambia a la ventana cuando se abra.`
    : `Selecciona un JAR de hasta ${mainMiB} MiB.`;
}
await readiness();
mode.addEventListener("change", () => updateMode(true));
function loadEngine() {
  if (typeof window.V86 === "function") return Promise.resolve();
  return new Promise((resolve, reject) => {
    const script = document.createElement("script");
    script.src = asset("libv86.js");
    script.onload = resolve;
    script.onerror = () => { script.remove(); reject(new Error("No se encontró el motor local v86.")); };
    document.head.append(script);
  });
}
function loadTerminal() {
  if (!terminalCSS) terminalCSS = new Promise((resolve,reject)=>{
    const link = document.createElement("link");
    link.rel = "stylesheet";
    link.href = asset("terminal/terminal.css");
    link.onload = resolve;
    link.onerror = () => { link.remove(); terminalCSS = null; reject(new Error("No se encontró la vista local de consola.")); };
    document.head.append(link);
  });
  return Promise.all([import("./terminal/view.mjs"), import("./terminal/wire.mjs"), terminalCSS]);
}
let retainedTerminal;
async function end(run, reason, keepTerminal = false) {
  if (!run || run !== active) return;
  setTerminalExpanded(false);
  clearGamepad(run);
  active = null;
  syncTerminalWorkspace();
  stopping = true;
  run.lifecycle.terminate();
  run.demoRead?.abort();
  clearInterval(run.pulse);
  run.startup?.close();
  clearTimeout(run.closeTimeout);
  run.panel?.close();
  if (run.terminalListener) run.vm.remove_listener(run.terminalPort, run.terminalListener);
  if (keepTerminal && run.terminalView) {
    // If the process exits in its window, reveal the final PTY output
    // rather than retaining an invisible suspended surface.
    run.terminalView.resume();
    run.terminalView.finish();
    run.terminalView.element.blur();
    run.terminalView.element.tabIndex = -1;
    retainedTerminal = run.terminalView;
    terminalArea.hidden = false;
  } else {
    run.terminalView?.destroy();
    terminalArea.hidden = true;
  }
  terminalInput.hidden = true;
  captureWarning.hidden = true;
  terminalText.value = "";
  terminalTextComposing = false;
  terminalTextError.textContent = "";
  terminalTextError.hidden = true;
  guestCtrl.hidden = guestCtrl.disabled = true;
  showGuestSpecial(false);
  showGuestNavigation(false);
  showGuestKeyFocus(false);
  showPathText(false);
  mixedToggle.hidden = true;
  stop.hidden = refresh.hidden = canvas.hidden = screen.hidden = guestKeys.hidden = true;
  guestText.value = "";
  guestTextMessage("");
  canvas.width = 640; canvas.height = 480;
  status.textContent = reason;
  try {
    // A still-loading V86 has no started CPU, and destroy() is deferred by
    // its loaded/error callback. Its display nodes are already detached.
    if (run.loaded) await run.vm.destroy();
  } catch (error) {
    console.warn("No se pudo liberar la máquina Java.", error);
  } finally {
    window.vm = null;
    screen.replaceChildren();
    stopping = false;
    updateMixedC1();
    input.disabled = mode.disabled = dependencies.disabled = false;
    updateTallDesktop();
    updateLaunchArgs();
    xcalcButton.disabled = !canOpenXcalc();
    button.disabled = !images;
  }
}
refresh.addEventListener("click", () => active?.panel?.probe());
const CLOSED = "Sesión cerrada. Puedes volver a abrir el mismo JAR.";
stop.addEventListener("click", () => {
  const run = active;
  if (!run || run.closing) return;
  if (!run.terminalWire?.close()) { void end(run, CLOSED); return; }
  run.closing = true;
  clearGamepad(run);
  terminalInput.hidden = true;
  status.textContent = "Cerrando la consola…";
  run.closeTimeout = setTimeout(() => void end(run, CLOSED), 3000);
});
// Native implicit submit may follow Enter that confirms an IME candidate.
terminalInput.addEventListener("submit", event => event.preventDefault());
function terminalTextMessage(message) {
  terminalTextError.textContent = message;
  terminalTextError.hidden = !message;
}
terminalText.addEventListener("compositionstart", () => { terminalTextComposing = true; });
terminalText.addEventListener("compositionend", () => { terminalTextComposing = false; });
terminalText.addEventListener("input", () => terminalTextMessage(""));
// This fallback is an input, whose browser default would silently join lines.
// Multiline content belongs to an explicit paste on the terminal surface.
terminalText.addEventListener("paste", event => {
  if (!event.isTrusted || !event.clipboardData ||
      !/[\r\n]/.test(event.clipboardData.getData("text/plain"))) return;
  event.preventDefault();
  terminalTextMessage("Para pegar varias líneas, usa la consola cuando la aplicación habilite ese modo.");
});
terminalText.addEventListener("blur", () => { terminalTextComposing = false; });
function sendTerminalText() {
  if (terminalTextComposing || !terminalText.value) return;
  const result = active?.terminalView?.pasteText(terminalText.value);
  if (result === "invalid") {
    terminalTextMessage("Texto de una línea: hasta 192 bytes UTF‑8 (180 en modo pegado), sin controles.");
    return;
  }
  if (result !== "sent") {
    terminalTextMessage("La consola no está lista.");
    return;
  }
  terminalText.value = "";
  terminalTextMessage("");
}
document.getElementById("terminal-send").addEventListener("click", sendTerminalText);
terminalText.addEventListener("keydown", event => {
  if (event.key !== "Enter" || event.isComposing || terminalTextComposing ||
      event.keyCode === 229 || event.ctrlKey || event.metaKey || event.altKey) return;
  event.preventDefault();
  if (!event.repeat) sendTerminalText();
});
document.getElementById("terminal-keyboard").addEventListener("click",()=>active?.terminalView?.openKeyboard());
function bindTerminalAccessory(button,key,ctrlKey=false) {
  button.addEventListener("pointerdown", event => active?.terminalView?.keepKeyboardFocus(event));
  button.addEventListener("click", () => active?.terminalView?.pressKey(key,ctrlKey));
}
for (const [id,key,ctrlKey=false] of [
  ["terminal-enter","Enter"],["terminal-escape","Escape"],["terminal-tab","Tab"],["terminal-backspace","Backspace"],
  ["terminal-left","ArrowLeft"],["terminal-up","ArrowUp"],["terminal-down","ArrowDown"],["terminal-right","ArrowRight"],
  ["terminal-interrupt","c",true],
]) {
  bindTerminalAccessory(document.getElementById(id),key,ctrlKey);
}
for(let i=1;i<=12;i++){
  const key="F"+i, button=document.createElement("button");
  button.type="button";
  button.textContent=key;
  bindTerminalAccessory(button,key);
  document.getElementById("terminal-function-keys").append(button);
}
terminalSize.addEventListener("change", () => {
  const size = {normal:[80,24], compact:[48,18], large:[100,30]}[terminalSize.value];
  if (size) active?.terminalView?.resize(...size);
});
function fitTerminalWidth() {
  const size = active?.terminalView?.fitWidth();
  if(!size)return;
  terminalSize.querySelector('option[value="fitted"]').textContent = `${size.cols} × ${size.rows} (ajustado)`;
  terminalSize.value = "fitted";
}
for (const button of [document.getElementById("terminal-fit-width"), terminalWorkspaceFit]) {
  // Fitting is a one-shot action, not a change of input surface.
  button.addEventListener("pointerdown", event => active?.terminalView?.keepKeyboardFocus(event));
  button.addEventListener("click", fitTerminalWidth);
}

function mixedConsoleStatus(run) {
  if (run.graphicsFailed) return "La ventana X11 dejó de estar disponible. La consola Java sigue activa.";
  if (run.graphicsMapped && !run.graphicsReady) return "Ventana X11 detectada. Preparando la primera imagen…";
  return "Consola Java lista.";
}

function mixedView(run, graphical, focus = false) {
  if (active !== run || !run.mixed || !run.terminalView || (graphical && !run.graphicsReady)) return;
  // A first window still needs to be detected while text is visible.
  // After admission, only the selected view paints; neither side relaunches
  // or pauses the guest process.
  if (graphical) {setTerminalExpanded(false);run.terminalView.suspend();}
  else {
    captureWarning.hidden=true;
    if (run.graphicsReady) run.panel.suspendPresentation();
  }
  run.graphical = graphical;
  terminalArea.hidden = terminalInput.hidden = graphical;
  syncTerminalWorkspace();
  refresh.hidden = canvas.hidden = guestKeys.hidden = !graphical;
  if (graphical) run.panel.resumePresentation();
  else run.terminalView.resume();
  mixedToggle.hidden = !run.graphicsReady;
  mixedToggle.textContent = graphical ? "Ver consola" : "Ver ventana";
  mixedToggle.setAttribute("aria-controls", graphical ? "guest-terminal" : "openjdk");
  syncGamepad(run);
  status.textContent = graphical ? "Ventana X11 de la aplicación lista." : mixedConsoleStatus(run);
  if (focus) {
    if (graphical) canvas.focus({preventScroll:true});
    else run.terminalView.focus();
  }
}
mixedToggle.addEventListener("click", () => {
  if (active?.mixed && active.graphicsReady && !active.closing) mixedView(active, !active.graphical, true);
});

function observeBoot(run, line) {
  if (active !== run) return false;
  if (!line.startsWith("APKC_TTY_DATA ")) window.serial = (window.serial + line + "\n").slice(-16384);
  if (line === "DEBIAN_I386_DISK_BOOTSTRAP" && run.media) {
    const media = run.media;
    run.media = null;
    run.vm.set_cdrom({buffer:media});
  }
  if (run.mixed) {
    if (line === "APKC_LOCAL_JAR_NIC_FREE") run.nicFree = true;
    if (line === "APKC_LOCAL_JAR_CD_READ_ONLY") run.readOnly = true;
    if (line === "APKC_LOCAL_JAR_STARTED_AS_UID_1000") run.unprivileged = true;
    if (line === "APKC_LOCAL_JAR_MIXED_X11_V1" && run.unprivileged && run.nicFree && run.readOnly) {
      run.mixedMarker = true;
      // The bridge observes mapping when it receives a probe. Poll before
      // WINDOW_MAPPED, without applying an X11 timeout to a console-only JAR.
      if (!run.graphicsReady && !run.pulse)
        run.pulse = setInterval(() => run.panel.pollStartup(), 2000);
    }
    if (line === "APKC_LOCAL_JAR_DISPLAY_FAILED" && run.mixedMarker) {
      // The authenticated mixed boot runs X11 and PTY on different lanes.
      // A failed capture bridge no longer discards the still-live app or
      // its console. Before admission the same marker remains fatal.
      run.graphicsFailed = true;
      run.graphicsReady = false;
      clearInterval(run.pulse);
      run.panel?.close();
      if (run.terminalView && !run.closing) mixedView(run, false, true);
      return false;
    }
    // Completion of the real process travels over the PTY protocol so
    // its final queued output, exit status and history aren't discarded.
    if (/^APKC_LOCAL_JAR_EXITED (\d{1,3})$/.test(line)) return true;
  }
  const reason = run.lifecycle.marker(line);
  if (reason) { void end(run, reason); return false; }
  if (line === "APKC_LOCAL_JAR_STARTED_AS_UID_1000") run.startup?.started();
  if (line === "APKC_LOCAL_JAR_WINDOW_MAPPED" && run.lifecycle.acceptsFrame()) {
    if (!run.mixed) run.startup?.mapped();
    else if (run.mixedMarker && !run.graphicsFailed && !run.graphicsReady && !run.closing) {
      run.graphicsMapped = true;
      // Mapping is not a decoded image. Leave the live console and its
      // focus intact throughout a potentially slow first capture.
      status.textContent = mixedConsoleStatus(run);
    }
  }
  return true;
}

function attachTerminal(run, mountTerminal, createTerminalWire) {
  let line="",overflow=false,unprivileged=false,nicFree=false,readOnly=false;
  run.terminalPort = run.mixed ? "serial2-output-byte" : "serial0-output-byte";
  const wire=createTerminalWire({
    sendLine:message=>{if(active===run)run.vm.serial_send_bytes(run.mixed?2:1,terminalEncoder.encode(message));},
    onReady:({rows,cols})=>{
      if(active!==run)return;
      const admitted = run.mixed
        ? run.mixedMarker && run.unprivileged && run.nicFree && run.readOnly
        : unprivileged && nicFree && readOnly;
      if(!admitted) {
        void end(run, "No se pudo comprobar el aislamiento de la consola.");
        return;
      }
      run.ready = true;
      run.startup?.close();
      run.terminalView = mountTerminal(terminalSurface,{rows,cols,directTyping:true,
        onInput:bytes=>wire.input(bytes),onResize:geometry=>wire.resize(geometry)});
      terminalSize.value = "normal";
      terminalArea.hidden = terminalInput.hidden = false;
      syncTerminalWorkspace();
      status.textContent = "Consola Java lista.";
      if (run.mixed) {
        mixedView(run, run.graphicsReady, run.graphicsReady);
      } else {run.terminalView.focus();syncGamepad(run);}
    },
    onData:bytes=>{if(active===run)run.terminalView?.output(bytes);},
    onExit:code=>void end(run, run.closing ? CLOSED : `La consola Java terminó. Código: ${code}.`, !run.closing),
    onError:()=>void end(run, "La consola Java no pudo continuar en el entorno aislado.", Boolean(run.ready)),
  });
  run.terminalWire=wire;
  run.terminalListener=byte=>{
    if(active!==run)return;
    if(run.mixed) {wire.byte(byte);return;}
    if(byte===10){
      const observed=line;
      line="";
      const over=overflow;
      overflow=false;
      if(!over){
        if(!observeBoot(run,observed))return;
        if(observed==="APKC_LOCAL_JAR_NIC_FREE")nicFree=true;
        if(observed==="APKC_LOCAL_JAR_CD_READ_ONLY")readOnly=true;
        if(observed==="APKC_LOCAL_JAR_STARTED_AS_UID_1000"){
          unprivileged=true;run.starting=true;
          status.textContent = "Esperando la consola de la aplicación…";
        }
      }
    } else if(byte!==13&&!overflow) {
      if(line.length<400)line+=String.fromCharCode(byte);
      else overflow=true;
    }
    wire.byte(byte);
  };
  run.vm.add_listener(run.terminalPort,run.terminalListener);
}

form.addEventListener("submit", event => {
  event.preventDefault();
  void openDesktop(false);
});
xcalcButton.addEventListener("click", () => void openDesktop(true));

const missingPreparedFx = "El demo incluido no coincide con este disco o no está disponible. Selecciona su fxcolor.jar local.";
async function readPreparedFx(run, size) {
  // Never follow URLs from profile metadata or retain more than the exact
  // bounded length. The browser and guest each check the SHA before launch.
  const controller = new AbortController();
  run.demoRead = controller;
  const timeout = setTimeout(() => controller.abort(), 10000);
  let reader;
  try {
    const response = await fetch(asset("fxcolor.jar"), {
      ...options, credentials:"omit", cache:"no-store", signal:controller.signal,
    });
    if (!response.ok || !response.body) throw new Error();
    const length = response.headers.get("content-length");
    if (length !== null && length !== String(size)) throw new Error();
    reader = response.body.getReader();
    const bytes = new Uint8Array(size);
    let offset = 0;
    while (true) {
      const {value, done} = await reader.read();
      if (done) break;
      if (value.length > bytes.length - offset) throw new Error();
      bytes.set(value, offset);
      offset += value.length;
    }
    if (offset !== size) throw new Error();
    return bytes;
  } catch {
    throw new Error(missingPreparedFx);
  } finally {
    clearTimeout(timeout);
    controller.abort();
    reader?.releaseLock();
    run.demoRead = null;
  }
}
async function openDesktop(builtin) {
  const preparedFx = !builtin && mode.value === "javafx" && input.files.length === 0 && canOpenPreparedFx();
  if (active || stopping || !images || (builtin ? !canOpenXcalc() : input.files.length !== 1 && !preparedFx)) return;
  const native = !builtin && mode.value === "elf";
  const terminal = !builtin && mode.value === "terminal";
  const mixed = !builtin && mode.value === "mixed";
  const javafx = !builtin && mode.value === "javafx";
  const wide = !builtin && canUseWideDesktop() && !wideDesktop.disabled && wideDesktop.checked;
  const tall = !wide && !builtin && mode.value === "jar" && images.x11TallVersion === 1 &&
    !tallDesktop.disabled && tallDesktop.checked;
  const wideMain = !builtin && !native && !javafx && images.jarIntakeVersion === 2;
  const argv = !builtin && allowsLaunchArgs(images, mode.value) && !launchArgs.disabled && launchArgs.value !== ""
    ? launchArgs.value.replace(/\r\n/g,"\n").split("\n") : null;
  if (javafx !== validPin(images.javafxSha256) || (native && mode.querySelector('option[value="elf"]').disabled)
      || (terminal && images.ttyVersion !== 1) || (mixed && images.mixedX11Version !== 1)) return;
  const enableMixedC1 = mixed && optedMixedC1 && mixedC1.checked && !wideMain && argv===null && canUseMixedC1();
  retainedTerminal?.destroy();
  retainedTerminal = null;
  terminalArea.hidden = true;
  const run = {lifecycle:desktopSession(), starting:false, ready:false, media:null, mixed, gamepadAllowed:!builtin&&!native};
  active = run;
  updateMixedC1();
  updateTallDesktop();
  updateLaunchArgs();
  canvas.width = wide ? 1024 : tall ? 800 : 640; canvas.height = wide ? 768 : tall ? 600 : 480;
  window.serial = "";
  window.frames = 0;
  button.disabled = input.disabled = mode.disabled = dependencies.disabled = xcalcButton.disabled = true;
  stop.hidden = false;
  status.textContent = builtin ? "Preparando XCalc local…" : native ? "Validando el ELF local…" : "Preparando el JAR local…";
  run.startup = desktopStartup(phase => void end(run, phase === 0
    ? "La máquina de Java no arrancó a tiempo. Puedes volver a intentarlo."
    : (terminal || mixed) ? "La aplicación no abrió una consola a tiempo. Puedes volver a intentarlo."
    : phase === 1 ? "La aplicación no mostró una ventana X11 a tiempo. Puedes volver a intentarlo."
    : "La ventana X11 abrió, pero no se recibió la imagen a tiempo. Puedes volver a intentarlo."));
  try {
    if (!builtin) {
      const rejectSelectedFx = () => {
        if (preparedFx) throw new Error(missingPreparedFx);
        if (canOpenPreparedFx()) {
          // Keep the built-in choice reachable after an invalid manual pick;
          // only a new explicit submit may request or launch it.
          input.value = "";
          throw new Error("Ese archivo no coincide con el demo de este disco. Pulsa Abrir demo JavaFX para usar el incluido.");
        }
        throw new Error("Este disco solo abre el demo JavaFX exacto con que se preparó.");
      };
      const file = input.files[0];
      const mainCap = wideMain ? MAX_MAIN_JAR_V2 : MAX_LOCAL_JAR;
      const mainSize = preparedFx ? images.javafxDemoSize : file.size;
      if (mainSize < 4 || mainSize > mainCap) {
        if (javafx) rejectSelectedFx();
        throw new Error(`El archivo debe tener como máximo ${mainCap / MAX_LOCAL_JAR} MiB.`);
      }
      const libraries = native || javafx ? [] : Array.from(dependencies.files);
      if (libraries.length > MAX_LOCAL_DEPENDENCIES || libraries.some(lib=>lib.size > MAX_LOCAL_JAR))
        throw new Error("Elige hasta 12 bibliotecas JAR, de hasta 1 MiB cada una.");
      if (libraries.reduce((total, lib)=>total+lib.size, mainSize) > MAX_LOCAL_COMPRESSED)
        throw new Error("Todos los JAR juntos deben ocupar hasta 13 MiB.");
      const bytes = preparedFx ? await readPreparedFx(run, mainSize) : new Uint8Array(await file.arrayBuffer());
      if (active !== run) return;
      if (javafx) {
        const pin = Array.from(new Uint8Array(await crypto.subtle.digest("SHA-256", bytes)),
          byte => byte.toString(16).padStart(2,"0")).join("");
        if (active !== run) return;
        if (pin !== images.javafxSha256 || dependencies.files.length) rejectSelectedFx();
      }
      if (active !== run) return;
      const extra = await Promise.all(libraries.map(async lib=>({name:lib.name,bytes:new Uint8Array(await lib.arrayBuffer())})));
      if (active !== run) return;
      run.media = native ? await localPinnedElfIso(bytes, images.elfSha256) : localJarIso(bytes, extra, wideMain, argv);
      if (active !== run) return;
    }
    const info = images;
    const terminalParts = (terminal || mixed) ? await loadTerminal() : null;
    await loadEngine();
    if (active !== run) return;
    status.textContent = "Arrancando la máquina aislada…";
    const display = document.createElement("div");
    display.className = "guest-boot-display";
    display.append(document.createElement("div"), document.createElement("canvas"));
    screen.replaceChildren(display);
    screen.hidden = terminal || mixed;
    run.vm = window.vm = new V86({
      wasm_path: asset("v86.wasm"), memory_size: 512 * 1024 * 1024, vga_memory_size: 8 * 1024 * 1024,
      uart1: true, ...(mixed ? {uart2:true} : {}), disable_keyboard:true, disable_mouse:true, disable_speaker:true, net_device: {type: "none"}, screen_container: display,
      bios: {url: asset("seabios.bin")}, vga_bios: {url: asset("vgabios.bin")},
      bzimage: {url:asset("guest-kernel"), size:info.kernel, async:false},
      initrd: {url:asset("guest-initrd"), size:info.boot, async:false},
      hda: {url:asset("guest-disk"), size:info.disk, async:true},
      cmdline: [
        "tsc=reliable random.trust_cpu=on console=tty0 console=ttyS0 rdinit=/init",
        mixed ? "apkc.mixed=1 8250.share_irqs=1" : terminal ? "apkc.terminal=1" : javafx ? "apkc.javafx=1" : builtin ? "apkc.xcalc=1" : "",
        argv!==null ? "apkc.terminal-argv=1" : "",
        enableMixedC1 ? "apkc.mixed-c1=1" : "",
        wideMain ? "apkc.jar-intake=2" : "",
        wide ? "apkc.x11-screen=1024x768" : tall ? "apkc.x11-screen=800x600" : "",
      ].filter(Boolean).join(" "),
      autostart:false,
    });
    const vm = run.vm;
    vm.add_listener("emulator-loaded", () => {
      run.loaded = true;
      if (run !== active) { void vm.destroy().catch(() => {}); return; }
      void vm.run().catch(() => end(run, "No se pudo iniciar la máquina Java."));
    });
    vm.add_listener("download-error", () => {
      if (run !== active) { void vm.destroy().catch(() => {}); return; }
      run.loaded = true;
      void end(run, "No se pudieron leer las imágenes locales de Java.");
    });
    if (terminalParts) {
      attachTerminal(run, terminalParts[0].mountTerminal, terminalParts[1].createTerminalWire);
      if (!mixed) return;
    }
    run.panel = desktopPanel(run.vm, canvas, run.lifecycle, line => {
      if (!observeBoot(run,line)) return;
      if (line === "APKC_LOCAL_JAR_STARTED_AS_UID_1000" && !run.starting) {
        run.starting = true;
        screen.hidden = true;
        if (!mixed) {
          status.textContent = "Esperando la primera ventana X11 de la aplicación…";
          run.pulse = setInterval(() => run.panel.pollStartup(), 2000);
        }
      }
    }, () => {
      if (active !== run) return;
      window.frames++;
      guestCtrl.hidden = guestCtrl.disabled = !run.panel.supportsCtrl();
      showGuestSpecial(run.panel.supportsSpecial());
      showGuestNavigation(run.panel.supportsNavigation());
      showGuestKeyFocus(mixed && run.panel.supportsInitialKeyFocus());
      showPathText(run.panel.supportsPathText(), run.panel.supportsCaseText());
      if (mixed) {
        if (!run.mixedMarker || run.graphicsFailed || run.graphicsReady) return;
        run.graphicsReady = true;
        clearInterval(run.pulse);
        run.panel.warmup();
        if (run.terminalView && !run.closing) mixedView(run, true, true);
        return;
      }
      if (run.ready) return;
      run.ready = true;
      clearInterval(run.pulse);
      run.startup?.close();
      refresh.hidden = canvas.hidden = guestKeys.hidden = false;
      run.panel.warmup();
      syncGamepad(run);
      status.textContent = "Ventana X11 de la aplicación lista.";
    }, {tall,wide,liveFrames:mixed,onCaptureLimit:limited=>{
      if(active!==run || run.closing)return;
      captureWarning.hidden=!limited;
      if(limited)captureWarning.textContent=window.frames
        ? "No se pudo actualizar la ventana: la imagen era demasiado grande. Puedes intentar actualizarla."
        : "La ventana abrió, pero su imagen es demasiado grande para mostrarla.";
    }});
  } catch (err) {
    await end(run, err instanceof Error ? err.message : "No se pudo abrir el archivo.");
  }
}
