# X11 amplio: 800 × 600 (opcional)

Java mantiene la pantalla original de 640 × 480 por defecto. Una
imagen de laboratorio preparada para 800 × 600 puede mostrar
«Pantalla X11 amplia» en el modo JAR, incluso si no usa el perfil de
JAR grande. El modo CLI, el perfil fijado de JavaFX y los ELF no
cambian de resolución con esta opción.

Para reproducir, prepara el disco Java habitual con el `/init` de
esta revisión, el puente actualizado de `compile-bridge.py` y un
archivo de solo lectura `/opt/apkc-x11-screen-v1` que contenga
`800x600` seguido de salto de línea. Una vez terminado el disco,
escribe en la distribución `x11-tall-profile.sha256` con su SHA-256
en hex minúscula y salto de línea. El servidor anuncia la capacidad
solo si coincide exactamente con ese disco. El huésped admite la
opción del selector y mide el X11 real antes de habilitar los píxeles
o el teclado/ratón en el cliente. La capacidad y los límites se
negocian una vez al arrancar el huésped; no es redimensionamiento
dinámico. Los límites previos de archivos y PNG/UART no se amplían.

```sh
bash build-fixture.sh /ruta/nueva/tall-probe.jar
CHROME=/ruta/chromium node verify.cjs http://127.0.0.1:8765 /ruta/nueva/tall-probe.jar
```

La prueba abre el JAR propio, toca un control Swing donde no alcanza
ninguno de los ejes del modo 640 × 480 y comprueba el cambio de color
en una región distante. Al cerrar, la página vuelve a su dimensión
inicial. El caso de servidor de prueba usa recursos artificiales de
cuatro bytes y no abre una VM.

## Pantalla grande (1024 × 768)

Este perfil opcional de JAR admite ventanas mayores a 800 × 600.
Con el mismo puente y arranque, agrega el archivo de solo lectura
`/opt/apkc-x11-screen-wide-v1` con `1024x768` y salto de línea.
El servidor anuncia el perfil «Pantalla X11 grande» solo si
`x11-wide-profile.sha256` corresponde al disco. Las modalidades
640 × 480 y 800 × 600 siguen disponibles con sus perfiles originales;
las dos opciones grandes son excluyentes al iniciar una sesión.

El perfil requiere una señal nueva de geometría y rechaza las
capturas de otros tamaños. No aumenta el presupuesto existente de
PNG/UART: una escena de 1024 × 768 cuya captura lo exceda no se
entrega. No cambia el acceso a la red ni a archivos. Las pruebas de
escritorio verifican la negociación y un toque escalado hasta el
último píxel, no el arranque de este perfil en v86.

Para preparar el perfil 1024 × 768 con la vía normal, agrega
`--local-x11-wide` a `stage.py --local-jar-loader`. El instalador local comprueba
la huella del disco antes de copiar la capacidad de pantalla.
