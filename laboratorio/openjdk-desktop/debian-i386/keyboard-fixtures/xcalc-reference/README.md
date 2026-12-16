# Prueba aislada: XCalc de Debian bajo Chromium/v86

Receta histórica de 93042df; para el perfil incorporado, consulta [LOCAL-JAR.md](../../LOCAL-JAR.md). El selector normal rechaza este PIE (ET_DYN).
Este ensayo habilita únicamente los bytes exactos de XCalc en una copia
desechable del laboratorio. No sustituye el selector normal ni prueba JARs.

Base probada: `93042dfb7141db0af77cf6a6386267ed6faa4356`.
[Paquete Debian i386 de referencia](https://deb.debian.org/debian/pool/main/x/x11-apps/x11-apps_7.7+9_i386.deb),
`x11-apps_7.7+9_i386.deb`. Validar el paquete contra `Packages` autenticado
por Debian Bookworm. SHA-256 paquete:
`f80dd35d29fb196e67dca247dfc6d4675510cddc3b2a8b0fff62be1b192671ce`.
SHA-256 del ejecutable original:
`da07d780ffa8bd651d7ccfb3b8523233f7fd636c7bd9f121c8646ce7ab325362`.

En una copia temporal aplica `perfil-privado.patch` con `patch -p1`.
Recompila el puente Java 17 y prepara el huésped local siguiendo
[LOCAL-JAR.md](../../LOCAL-JAR.md), con `stage.py --offline --local-jar-loader`.
Instala **en la imagen de prueba, no en el host**, los recursos originales
`/etc/X11/app-defaults/XCalc` y `/etc/X11/app-defaults/XCalc-color` y fija
`/opt/apkc-native.sha256` al digest del ELF. En la distribución de prueba,
usa el JS parcheado y `native-profile.sha256` con los perfiles del laboratorio
y el hash del disco recompuesto. No habilites la NIC del huésped.

Ejecuta el arnés con Playwright, Chromium en `CHROME`, un directorio
de trabajo aislado con la distribución bajo `dist/`, el servidor estático
local de la prueba y la ruta al ELF. El servidor sólo debe servir la
distribución local en loopback; el arnés no acepta POST ni WebSocket.
Prepara los archivos de comandos siguientes antes de arrancar:

```sh
printf 'screen\n' > "$WORK/cmd-0"
printf 'click 69 287\n' > "$WORK/cmd-1"
printf 'click 201 346\n' > "$WORK/cmd-2"
printf 'click 114 287\n' > "$WORK/cmd-3"
printf 'click 200 377\n' > "$WORK/cmd-4"
for i in 5 6 7 8 9 10; do printf 'screen\n' > "$WORK/cmd-$i"; done
printf 'close\n' > "$WORK/cmd-11"
node probar-xcalc.cjs "$WORK" "$SERVER" "$XCALC"
```

El arnés exige rechazo de un byte modificado antes de arrancar el huésped,
la ventana lista, hash coincidente, CD sólo lectura, UID sin capacidades,
sin NIC y cierre limpio. La comprobación visual separada recorta el LCD
(137,6)-(214,28): capturas 0→`0`, 1→`7`, y 8, 9 y 10→`15` después
de tocar 7,+,8,=. Las tres últimas capturas tenían el mismo SHA-256
`3597db7509e472c37f8595090814da9f8a5e43dae6f3fb57945d3f9abff3fa77`.
Los primeros refrescos pueden mostrar la operación anterior; la captura
de un frame por sí sola no implica que la interfaz ya procesó el clic.
