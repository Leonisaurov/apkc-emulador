const form = document.querySelector("#java-form");
const input = document.querySelector("#java-file");
const run = document.querySelector("#java-run");
const status = document.querySelector("#java-status");
const consoleOut = document.querySelector("#java-output");
const canvas = document.querySelector("#java-frame");
let worker;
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

form.addEventListener("submit", event => {
  event.preventDefault();
  if (worker || !input.files.length) return;
  const file = input.files[0];
  consoleOut.textContent = "";
  consoleOut.hidden = true;
  canvas.hidden = true;
  canvas.width = canvas.height = 1;
  if (file.size < 1 || file.size > 16 * 1024 * 1024) {
    status.textContent = "Selecciona un JAR de hasta 16 MiB.";
    return;
  }
  try {
    worker = new Worker("./java-preview-worker.js");
  } catch {
    status.textContent = "No se pudo iniciar el motor Java del laboratorio.";
    return;
  }
  run.disabled = true;
  status.textContent = "Ejecutando localmente…";
  const timer = setTimeout(() => finish("La ejecución superó el tiempo de espera."), 12000);
  function finish(message, output) {
    clearTimeout(timer);
    worker.terminate();
    worker = undefined;
    run.disabled = false;
    status.textContent = message;
    if (typeof output === "string") {
      consoleOut.textContent = output;
      consoleOut.hidden = false;
    }
  }
  worker.onmessage = ({data}) => {
    if (typeof data.output === "string") {
      try {
        draw(data.frame);
      } catch {
        finish("No se pudo mostrar la imagen Java.");
        return;
      }
      finish(data.output.length || data.frame ? "Ejecución terminada." : "Ejecución terminada sin salida.",
        data.output || undefined);
    } else {
      finish("No se pudo ejecutar: " + data.error);
    }
  };
  worker.onerror = () => finish("No se pudo iniciar el motor Java del laboratorio.");
  worker.postMessage(file);
});
