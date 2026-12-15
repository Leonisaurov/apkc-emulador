// States are scoped to one VM. A screenshot alone is never app readiness evidence.
export function desktopSession() {
  let started = false, mapped = false, ended = false, decoded = false;
  return {
    marker(line) {
      if (ended) return null;
      if (line === "APKC_LOCAL_JAR_STARTED_AS_UID_1000") started = true;
      if (line === "APKC_LOCAL_JAR_WINDOW_MAPPED" && started) mapped = true;
      const errors = {
        APKC_LOCAL_JAVAFX_REJECTED: "Este disco solo abre su demo JavaFX preparado.",
        APKC_LOCAL_ELF_REJECTED: "El huésped rechazó el ejecutable ELF no aprobado.",
        APKC_LOCAL_JAR_REJECTED: "El entorno aislado rechazó el archivo.",
        APKC_LOCAL_JAR_DISK_REJECTED: "No se pudo montar el JAR en modo de solo lectura.",
        APKC_LOCAL_JAR_NETWORK_REJECTED: "No se pudo verificar que el invitado esté aislado de la red.",
        APKC_LOCAL_JAR_DISPLAY_FAILED: "No se pudo abrir la pantalla X11 del invitado.",
      };
      const validation = /^APKC_LOCAL_JAR_REJECTED (isolation|bundle)(?: (media-file|archive|manifest|module|classpath|bundle-size|java-version|java-preview))?$/.exec(line);
      const issues = {
        "media-file": "No se pudo leer un JAR dentro de los límites del perfil.",
        archive: "El JAR no es válido o supera los límites de archivos internos.",
        manifest: "El JAR no declara una clase de inicio válida o contiene un manifiesto no admitido.",
        module: "El módulo Java no tiene una clase de inicio válida o requiere módulos que el invitado no incluye.",
        classpath: "Selecciona exactamente las bibliotecas JAR locales que declara el archivo principal.",
        "java-version": "La clase de inicio o el módulo necesita una versión de Java más reciente que la del invitado.",
        "java-preview": "La clase de inicio o el módulo requiere funciones de vista previa de Java que no están activadas.",
        "bundle-size": "El JAR y sus bibliotecas superan el tamaño total o el número de entradas admitido.",
      };
      const exit = /^APKC_LOCAL_JAR_EXITED (\d{1,3})$/.exec(line);
      const reason = (Object.hasOwn(errors, line) && errors[line]) ||
        (validation && (validation[1] === "bundle" ?
          ("El entorno aislado rechazó el archivo. " +
            (issues[validation[2]] ?? "Comprueba los JAR y sus bibliotecas declaradas.")) :
          "No se pudo verificar el aislamiento del JAR.")) || (exit && (decoded ? "La aplicación se cerró." :
        "La aplicación terminó sin presentar una ventana X11.") + " Código: " + exit[1] + ".");
      if (reason) {
        ended = true;
        return reason;
      }
      return null;
    },
    acceptsBridge() { return started && !ended; },
    acceptsFrame() { return mapped && !ended; },
    activeFrame() { decoded = mapped && !ended; return decoded; },
    terminate() { ended = true; },
  };
}


// A slow boot must not use up the time for an application that already
// started or a mapped window whose first screenshot is still in transit.
export function desktopStartup(onTimeout, {
  schedule=setTimeout,cancel=clearTimeout,now=()=>performance.now(),bootMs=210_000,appMs=120_000,frameMs=90_000,
}={}) {
  let phase=0,ticket=null;
  const bootFloor=now()+bootMs;
  const grace=own=>Math.max(own,bootFloor-now());
  const arm=(next,delay)=>{
    if(ticket!==null)cancel(ticket);
    phase=next;
    const expiry=schedule(()=>{
      if(ticket!==expiry||phase!==next)return;
      ticket=null;
      phase=3;
      onTimeout(next);
    },delay);
    ticket=expiry;
  };
  arm(0,bootMs);
  return {
    started(){if(phase===0)arm(1,grace(appMs));},
    mapped(){if(phase===1)arm(2,grace(frameMs));},
    close(){
      phase=3;
      if(ticket!==null)cancel(ticket);
      ticket=null;
    },
  };
}
