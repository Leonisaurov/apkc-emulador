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
