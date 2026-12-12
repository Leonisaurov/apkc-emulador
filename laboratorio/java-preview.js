const form = document.querySelector("#java-form");
const input = document.querySelector("#java-file");
const run = document.querySelector("#java-run");
const status = document.querySelector("#java-status");
const consoleOut = document.querySelector("#java-output");
const canvas = document.querySelector("#java-frame");
const swing = document.querySelector("#java-swing");
const swingTitle = document.querySelector("#java-swing-title");
const swingButton = document.querySelector("#java-swing-button");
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
function stop(session, message, output) {
  if (active !== session) return;
  clearTimeout(session.timer);
  session.worker.terminate();
  active = undefined;
  run.disabled = false;
  swing.hidden = true;
  swingTitle.textContent = swingButton.textContent = "";
  swingButton.disabled = true;
  if (message) status.textContent = message;
  if (typeof output === "string") {
    consoleOut.textContent = output;
    consoleOut.hidden = false;
  }
}
function wait(session) {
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
    if (data.swing) {
      const {title, button, interactive, width, height} = data.swing;
      if (typeof title !== "string" || typeof button !== "string" || title.length > 160 || button.length > 160 ||
          typeof interactive !== "boolean" || !Number.isInteger(width) || !Number.isInteger(height) ||
          width < 0 || height < 0 || width > 1024 || height > 1024) {
        stop(session, "Ventana Java inválida.");
        return;
      }
      clearTimeout(session.timer);
      session.swing = true;
      swingTitle.textContent = title;
      swingButton.textContent = button;
      swing.hidden = false;
      swingButton.disabled = !interactive;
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
  worker.postMessage(file);
});
