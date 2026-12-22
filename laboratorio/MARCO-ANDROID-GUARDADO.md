# Marco visual compartido
El selector de tamaño de laboratorio clásico se reutiliza, no se sustituye por
otro catálogo ni se inventa una densidad. Hay dos presets canónicos y tamaño
personalizado validado. Girar cambia la relación de aspecto del marco; la
pantalla real publicada por el invitado conserva su proporción mediante bandas
negras si hace falta. No implica rotación Android, cambio de recursos,
recreación de Activity, cambio de pantalla virtual o generación de eventos.

El módulo no monta un Worker ni recibe una concesión Android. La superficie
propietaria debe proporcionar:
- el canvas existente y la barra, una clave única por montaje;
- una función que devuelve el espacio **CSS** disponible (ancho y alto positivos,
  medidos en el área de contenido, sin toolbar, menú, estado ni padding);
- la pantalla del modelo actual, tal cual se publicó;
- si la superficie está expandida, para permitir ampliación proporcional;
- un callback que cancela cualquier gesto anterior y solicita repintado usando
  las nuevas medidas del canvas y vuelve a posicionar el EditText;
- la misma señal de desmontaje y, si conviene, un nodo estable para ResizeObserver.

No usar como área disponible el marco que el propio módulo dimensiona. En una
superficie con altura fija (laboratorio o fullscreen) medir el área del grid que
queda libre después de los controles; en un diálogo/editor con altura automática,
medir el contenedor exterior y su límite de alto, no la altura de su hijo.
Invocar refrescar después de actualizar canvas.hidden y antes de leer su rect;
refrescar devuelve false si no hubo cambio (o no existe pantalla medible);
no solicitar una nueva máquina al cambiar medidas. Si cambia la geometría durante
un gesto, cancelar el gesto compartido antes del próximo toque. El número de dp
desplazados vive en el módulo de scroll, no en el marco.

Studio debe consumir, por pin de Emulator, marco-guardado.mjs y pantalla-marco.js
además de shared-emulator.mjs; añadir las dos al precache/allowlist y verificar
SHA y copia byte a byte. El montaje en la superficie común no se incluye en
este commit, para no interferir con cambios concurrentes de permisos.

## Evidencia local reproducible
    node laboratorio/prueba-marco-guardado.mjs
    PLAYWRIGHT_MODULE=/ruta/playwright CHROME_PATH=/ruta/chrome \
      node laboratorio/prueba-marco-guardado-browser.cjs

Chromium de escritorio y táctil con modelo sintético, render y hit-test reales:
320/360/600 px, tamaño personalizado, giro, desplazamiento conservado, toque
sobre la fila correcta tras resize, expansión, cancelación de arrastre en el
botón táctil y desmontaje. No se ha probado un cambio de configuración del
invitado ni un montaje en los hosts reales. No se publica ningún artefacto.
