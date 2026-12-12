import {localJarIso, MAX_LOCAL_JAR} from "./local-jar-iso.js";

const form = document.getElementById("open-jar");
const input = document.getElementById("jar-file");
const button = document.getElementById("boot-jar");
const refresh = document.getElementById("refresh-frame");
const status = document.getElementById("status");
let active = false;
function refreshFrame() {
  window.vm?.serial_send_bytes(1, new TextEncoder().encode("S\n"));
}
refresh.addEventListener("click", refreshFrame);
form.addEventListener("submit", async event => {
  event.preventDefault();
  if (active || input.files.length !== 1) return;
  active = true;
  button.disabled = true;
  try {
    const file = input.files[0];
    if (file.size < 4 || file.size > MAX_LOCAL_JAR) throw new Error("Selecciona un JAR de hasta 1 MiB.");
    const bytes = new Uint8Array(await file.arrayBuffer());
    const media = localJarIso(bytes);
    const info = await (await fetch("./sizes", {mode:"same-origin",redirect:"error"})).json();
    if (![info.kernel, info.boot, info.disk].every(n => Number.isSafeInteger(n) && n > 0 && n <= 512*1024*1024)) {
      throw new Error("Imagen base no disponible.");
    }
    status.textContent = "Arrancando Java dentro de esta pestaña…";
    window.vm = new V86({
      wasm_path: "/v86.wasm", memory_size: 512 * 1024 * 1024, vga_memory_size: 8 * 1024 * 1024,
      uart1: true, disable_keyboard:true, disable_mouse:true, disable_speaker:true, net_device: {type: "none"}, screen_container: document.getElementById("screen"),
      bios: {url: "/seabios.bin"}, vga_bios: {url: "/vgabios.bin"},
      bzimage: {url:"/guest-kernel", size:info.kernel, async:false},
      initrd: {url:"/guest-initrd", size:info.boot, async:false},
      hda: {url:"/guest-disk", size:info.disk, async:true},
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
    status.textContent = err instanceof Error ? err.message : "No se pudo abrir el archivo.";
  }
});
