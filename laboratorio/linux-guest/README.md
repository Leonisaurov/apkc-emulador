# Arranque gráfico local en el navegador (laboratorio)

Este arnés arranca una máquina x86 en Chromium con [v86](https://github.com/copy/v86).
Tiny Core Linux ejecuta su propio servidor X y gestor de ventanas; el navegador
presenta su VGA. No necesita un servidor X en el anfitrión. El servidor HTTP de
prueba solamente entrega archivos estáticos de la máquina local. No hay
adaptador de red para el invitado ni conexiones WebSocket.

Esta imagen antigua es **solo un test sin red**, no una distribución para uso
diario. El invitado no incluye OpenJDK. No se ha conectado aún a la apertura de
JARs de APKC ni se afirma compatibilidad con cualquier cliente, extensiones X11
o aceleración 3D. El [visor X11 nativo](../x11-host/README.md) prueba stock
OpenJDK por otra ruta.

## Reproducir

Coloque estos archivos en un directorio local (no van en el repositorio):

- `libv86.js` y `v86.wasm` del directorio `build/` de [v86 0.5.494](https://www.npmjs.com/package/v86/v/0.5.494).
- `seabios.bin` y `vgabios.bin` del directorio `bios/` del [mismo commit de v86](https://github.com/copy/v86/tree/3d290f2fcdde31e41a70374fc87fc6ba19bc6849/bios).
- `TinyCore-11.0.iso` de [las imágenes de prueba de v86](https://github.com/copy/images); el archivo de ese perfil está en `https://i.copy.sh/TinyCore-11.0.iso`.

Los cinco SHA-256 están en el arnés y se verifican antes de arrancar.
Con Node, Playwright y Chrome/Chromium instalados:

```sh
CHROME=/ruta/a/chromium node laboratorio/linux-guest/probar-x11.cjs ./assets ./evidencia
```

El arnés usa una unidad CD virtual, el dispositivo de teclado para aceptar el
menú de arranque y captura la pantalla VGA del escritorio. Exige ausencia de
WebSocket o solicitudes ajenas a los recursos locales previstos.
