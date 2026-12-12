import {localJarIso, MAX_LOCAL_JAR} from "./local-jar-iso.js";

const form = document.getElementById("open-jar");
const input = document.getElementById("jar-file");
const button = document.getElementById("boot-jar");
const refresh = document.getElementById("refresh-frame");
const status = document.getElementById("status");
let active = false;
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
    button.disabled = false;
    status.textContent = "Selecciona un JAR de hasta 1 MiB.";
  } catch {
    status.textContent = "No está preparada la imagen local de Java. Instala los recursos siguiendo el README del laboratorio. No se descargó la imagen.";
  }
}
await readiness();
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
function refreshFrame() {
  window.vm?.serial_send_bytes(1, new TextEncoder().encode("S\n"));
}
refresh.addEventListener("click", refreshFrame);
form.addEventListener("submit", async event => {
  event.preventDefault();
  if (active || !images || input.files.length !== 1) return;
  active = true;
  button.disabled = true;
  try {
    const file = input.files[0];
    if (file.size < 4 || file.size > MAX_LOCAL_JAR) throw new Error("Selecciona un JAR de hasta 1 MiB.");
    const bytes = new Uint8Array(await file.arrayBuffer());
    const media = localJarIso(bytes);
    const info = images;
    await loadEngine();
    status.textContent = "Arrancando Java dentro de esta pestaña…";
    window.vm = new V86({
      wasm_path: asset("v86.wasm"), memory_size: 512 * 1024 * 1024, vga_memory_size: 8 * 1024 * 1024,
      uart1: true, disable_keyboard:true, disable_mouse:true, disable_speaker:true, net_device: {type: "none"}, screen_container: document.getElementById("screen"),
      bios: {url: asset("seabios.bin")}, vga_bios: {url: asset("vgabios.bin")},
      bzimage: {url:asset("guest-kernel"), size:info.kernel, async:false},
      initrd: {url:asset("guest-initrd"), size:info.boot, async:false},
      hda: {url:asset("guest-disk"), size:info.disk, async:true},
      cmdline:"tsc=reliable random.trust_cpu=on console=tty0 console=ttyS0 rdinit=/init",
      autostart:true,
    });
    await import("./visible-panel.js");
    let inserted = false;
    const timer = setInterval(() => {
      const transcript = window.serial ?? "";
      if (!inserted && transcript.includes("DEBIAN_I386_DISK_BOOTSTRAP")) {
        inserted = true;
        window.vm.set_cdrom({buffer:media});
      }
      if (transcript.includes("APKC_LOCAL_JAR_REJECTED") || transcript.includes("APKC_LOCAL_JAR_DISK_REJECTED") ||
          transcript.includes("APKC_LOCAL_JAR_NETWORK_REJECTED")) {
        clearInterval(timer);
        status.textContent = "El entorno aislado rechazó el archivo.";
        window.vm.destroy();
      } else if (window.frames > 0) {
        clearInterval(timer);
        refresh.hidden = false;
        status.textContent = "Pantalla de Java activa.";
        document.getElementById("screen").hidden = true;
      }
    }, 200);
  } catch (err) {
    active = false;
    button.disabled = false;
    window.vm?.destroy();
    status.textContent = err instanceof Error ? err.message : "No se pudo abrir el archivo.";
  }
});
