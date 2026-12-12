const form = document.querySelector("#java-form");
const input = document.querySelector("#java-file");
const run = document.querySelector("#java-run");
const status = document.querySelector("#java-status");
const consoleOut = document.querySelector("#java-output");
let worker;

form.addEventListener("submit", event => {
  event.preventDefault();
  if (worker || !input.files.length) return;
  const file = input.files[0];
  consoleOut.textContent = "";
  consoleOut.hidden = true;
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
      finish(data.output.length ? "Ejecución terminada." : "Ejecución terminada sin salida.", data.output);
    } else {
      finish("No se pudo ejecutar: " + data.error);
    }
  };
  worker.onerror = () => finish("No se pudo iniciar el motor Java del laboratorio.");
  worker.postMessage(file);
});
