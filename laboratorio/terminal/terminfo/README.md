# Descripción terminfo acotada para la terminal APKC

`apkc-256color.ti` es una descripción propia, no una terminal empaquetada.
No hereda de xterm: anuncia color indexado, posicionamiento y borrado,
pantalla alternativa, atributos básicos, líneas ACS y teclas concretas.
No declara ratón, título/ventanas, portapapeles, Bluetooth, imágenes,
color RGB directo, ni compatibilidad completa con ningún emulador.

Prueba del anfitrión, sin red ni navegador:

```sh
node laboratorio/terminal/terminfo/test-terminfo.mjs
```

Usa `tic` y `tput` nativos en un directorio temporal; una salida ncurses
de pantalla completa también pasa por el modelo APKC, incluidos color,
negrita, teclado de cursor y restauración de pantalla. La prueba comprueba
que el nombre no existía antes de compilarlo y que capacidades ajenas no
producen bytes. No requiere instalar nada en el invitado.

## Perfil de invitado (aún no habilitado)

Una inspección de la imagen Debian inicial encontró `libtinfo.so.6` pero
ninguna de las bases `/lib/terminfo`, `/usr/share/terminfo` o
`/etc/terminfo`, ni `/usr/bin/tput`. El paquete oficial de datos Debian
Bookworm `ncurses-base_6.4-4_all.deb`, 261308 bytes, SHA‑256
`bfd1d89f833c09a28b062ee916495cf69649ca2bf529532476c7b69d75d24909`
desde el índice firmado, contiene `x/xterm` (3832 bytes) y
`x/xterm-256color` (3912 bytes). No es necesario incluirlos: sus entradas
declaran capacidades que esta terminal no expone. Las utilidades
`ncurses-bin` no son una dependencia del invitado para leer la base.

Si se integra posteriormente, el compilador de imagen puede usar `tic`
en el anfitrión sobre esta única entrada y copiar solo el archivo
`a/apkc-256color` (más su recibo de perfil) a un directorio raíz de solo
lectura. Ningún comando `tic`, `tput` ni shell nuevo se ejecuta al iniciar
la app. Mantén `TERM=xterm` en las imágenes anteriores. Para la nueva,
el lanzador fija `TERMINFO` a ese directorio y `TERM=apkc-256color` solo
cuando el perfil y su archivo están presentes; no acepta variables,
rutas o un nombre de terminal del JAR. Antes de anunciarlo por omisión,
valida una aplicación que realmente consulta libtinfo y otra biblioteca
Java que solo conoce nombres como `xterm` (por ejemplo JLine/Lanterna).
No se comprobó esa matriz en el invitado ni en el navegador.
