import {localJarIso, localPinnedElfIso, MAX_LOCAL_DEPENDENCIES, MAX_LOCAL_JAR} from "./local-jar-iso.js";
import {desktopSession} from "./desktop-session.js";
import {desktopPanel} from "./desktop-panel.js";

const mode = document.getElementById("executable-mode");
const label = document.querySelector('label[for="jar-file"]');
const dependencies = document.getElementById("jar-deps");
const form = document.getElementById("open-jar");
const input = document.getElementById("jar-file");
const button = document.getElementById("boot-jar");
const refresh = document.getElementById("refresh-frame");
const status = document.getElementById("status");
const stop = document.getElementById("stop-jar");
const canvas = document.getElementById("openjdk");
const screen = document.getElementById("screen");
const guestKeys = document.getElementById("guest-keys");
const guestText = document.getElementById("guest-text");
const guestEnter = document.getElementById("guest-enter");
guestKeys.addEventListener("submit", event => {
  event.preventDefault();
  if (active?.panel?.typeText(guestText.value.toLowerCase())) guestText.value = "";
});
guestEnter.addEventListener("click", () => active?.panel?.pressEnter());
const STARTUP_BUDGET_MS = 210_000;
let active = null, stopping = false;
const max = 512 * 1024 * 1024;
const base = new URL("./", import.meta.url);
const asset = name => new URL(name, base).href;
const options = {mode:"same-origin", redirect:"error"};
let images;
async function readiness() {
  try {
    const response = await fetch(asset("sizes"), options);
    if (!response.ok) throw new Error();
    const info = await response.json();
    if (![info.kernel, info.boot, info.disk].every(n => Number.isSafeInteger(n) && n > 0 && n <= max)) throw new Error();
    images = info;
    if (typeof info.elfSha256 === "string" && /^[0-9a-f]{64}$/.test(info.elfSha256)) {
      mode.hidden = document.getElementById("executable-mode-label").hidden = false;
    }
    button.disabled = false;
    status.textContent = "Selecciona un JAR de hasta 1 MiB.";
  } catch {
    status.textContent = "No está preparada la imagen local de Java. Instala los recursos siguiendo el README del laboratorio. No se descargó la imagen.";
  }
}
await readiness();
mode.addEventListener("change", () => {
  const native = mode.value === "elf";
  input.value = dependencies.value = "";
  dependencies.hidden = document.getElementById("jar-deps-label").hidden = native;
  input.accept = native ? ".elf,application/x-elf,application/octet-stream" : ".jar,application/java-archive";
  label.textContent = native ? "ELF local" : "JAR local";
  button.textContent = native ? "Abrir ELF" : "Abrir JAR";
  status.textContent = native ? "Selecciona el ELF i386 aprobado para este laboratorio." : "Selecciona un JAR de hasta 1 MiB.";
});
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
async function end(run, reason) {
  if (run !== active) return;
  active = null;
  stopping = true;
  run.lifecycle.terminate();
  clearInterval(run.pulse);
  clearTimeout(run.timeout);
  run.panel?.close();
  stop.hidden = refresh.hidden = canvas.hidden = screen.hidden = guestKeys.hidden = true;
  guestText.value = "";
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
    input.disabled = mode.disabled = dependencies.disabled = false;
    button.disabled = !images;
  }
}
refresh.addEventListener("click", () => active?.panel?.probe());
stop.addEventListener("click", () => void end(active, "Sesión cerrada. Puedes volver a abrir el mismo JAR."));
form.addEventListener("submit", async event => {
  event.preventDefault();
  if (active || stopping || !images || input.files.length !== 1) return;
  const native = mode.value === "elf";
  if (native && mode.hidden) return;
  const run = {lifecycle:desktopSession(), starting:false, ready:false, media:null};
  active = run;
  window.serial = "";
  window.frames = 0;
  button.disabled = input.disabled = mode.disabled = dependencies.disabled = true;
  stop.hidden = false;
  status.textContent = native ? "Validando el ELF local…" : "Preparando el JAR local…";
  run.timeout = setTimeout(() => void end(run, run.starting ?
    "La aplicación no mostró una ventana X11 a tiempo. Puedes volver a intentarlo." :
    "La máquina de Java no arrancó a tiempo. Puedes volver a intentarlo."), STARTUP_BUDGET_MS);
  try {
    const file = input.files[0];
    if (file.size < 4 || file.size > MAX_LOCAL_JAR) throw new Error("El archivo debe tener como máximo 1 MiB.");
    const bytes = new Uint8Array(await file.arrayBuffer());
    if (active !== run) return;
    const libraries = native ? [] : Array.from(dependencies.files);
    if (libraries.length > MAX_LOCAL_DEPENDENCIES || libraries.some(lib=>lib.size > MAX_LOCAL_JAR))
      throw new Error("Elige hasta 12 bibliotecas JAR, de hasta 1 MiB cada una.");
    const extra = await Promise.all(libraries.map(async lib=>({name:lib.name,bytes:new Uint8Array(await lib.arrayBuffer())})));
    if (active !== run) return;
    run.media = native ? await localPinnedElfIso(bytes, images.elfSha256) : localJarIso(bytes, extra);
    if (active !== run) return;
    const info = images;
    await loadEngine();
    if (active !== run) return;
    status.textContent = "Arrancando la máquina aislada…";
    const display = document.createElement("div");
    display.className = "guest-boot-display";
    display.append(document.createElement("div"), document.createElement("canvas"));
    screen.replaceChildren(display);
    screen.hidden = false;
    run.vm = window.vm = new V86({
      wasm_path: asset("v86.wasm"), memory_size: 512 * 1024 * 1024, vga_memory_size: 8 * 1024 * 1024,
      uart1: true, disable_keyboard:true, disable_mouse:true, disable_speaker:true, net_device: {type: "none"}, screen_container: display,
      bios: {url: asset("seabios.bin")}, vga_bios: {url: asset("vgabios.bin")},
      bzimage: {url:asset("guest-kernel"), size:info.kernel, async:false},
      initrd: {url:asset("guest-initrd"), size:info.boot, async:false},
      hda: {url:asset("guest-disk"), size:info.disk, async:true},
      cmdline:"tsc=reliable random.trust_cpu=on console=tty0 console=ttyS0 rdinit=/init",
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
    run.panel = desktopPanel(run.vm, canvas, run.lifecycle, line => {
      if (active !== run) return;
      window.serial = (window.serial + line + "\n").slice(-16384);
      if (line === "DEBIAN_I386_DISK_BOOTSTRAP" && run.media) {
        const media = run.media;
        run.media = null;
        run.vm.set_cdrom({buffer:media});
      }
      const reason = run.lifecycle.marker(line);
      if (reason) { void end(run, reason); return; }
      if (line === "APKC_LOCAL_JAR_STARTED_AS_UID_1000") {
        run.starting = true;
        screen.hidden = true;
        status.textContent = "Esperando la primera ventana X11 de la aplicación…";
        run.pulse = setInterval(() => run.panel.probe(), 2000);
      }
    }, () => {
      if (active !== run) return;
      window.frames++;
      if (run.ready) return;
      run.ready = true;
      clearInterval(run.pulse);
      clearTimeout(run.timeout);
      refresh.hidden = canvas.hidden = guestKeys.hidden = false;
      run.panel.settle();
      status.textContent = "Ventana X11 de la aplicación lista.";
    });
  } catch (err) {
    await end(run, err instanceof Error ? err.message : "No se pudo abrir el archivo.");
  }
});
