# Mayúsculas en Swing dentro del navegador

1. Construye el JAR de prueba con `bash build-fixture.sh /tmp/apkc-case.jar`.
2. Prepara una distribución Java Desktop con el puente de esta revisión
   (`compile-bridge.py`, instalado en la imagen del invitado) y sírvela en
   loopback con `laboratorio/servir.py <dist> --port 0 --java-desktop-only`.
3. Con Playwright y Chromium disponibles, ejecuta
   `CHROME=/ruta/a/chromium node verify.cjs http://127.0.0.1:PUERTO /tmp/apkc-case.jar`.

La prueba inyecta toques y teclado en Chromium con viewport móvil.
El invitado muestra tres colores diferentes solo si recibe, por orden,
las cadenas exactas del formulario táctil y del teclado físico emulado.
Se comprueba también el flujo de comandos del puente, el hash del JAR,
la ausencia de tráfico externo y el cierre. No instala nada en el host
ni ejercita un teclado o un teléfono físico.

Para verificar **Retroceso y Suprimir**, añade `--editing-keys` al
comando. La prueba escribe `Ab9`, comprueba que Retroceso deja `Ab` y,
tras llevar el cursor al comienzo, que Suprimir deja `b`. Comprueba
los píxeles de cada estado y los comandos que llegaron al invitado.
Requiere un puente con `APKC_LOCAL_JAR_EDIT_KEYS_V1`.

Para **Inicio y Fin**, usa `--line-edge-keys`. Después de escribir
`Ab9`, Inicio seguido de `x` debe producir `xAb9`, y Fin seguido de
`y` debe dejar `xAb9y`. El verificador compara píxeles y comandos,
y requiere que el puente anuncie `APKC_LOCAL_JAR_LINE_EDGE_KEYS_V1`.
