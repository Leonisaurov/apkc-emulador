# Teclas reales del escritorio Java

El arnés abre un JAR local desde `Java de escritorio` y envía `apkcproof` una sola vez por el formulario. Comprueba exactamente una orden `T` en la UART de la VM. No usa la máquina anfitriona para ejecutar el JAR, y verifica el montaje de solo lectura, el usuario no privilegiado, el hash y la ausencia de NIC.

`KeyboardProbe` pinta verde solo si su campo real recibió el texto completo y observó un evento de pulsar, escribir y soltar (en ese orden) para cada carácter. Las cadenas de eventos también son visibles, para distinguir una sola tecla sostenida de nueve pulsaciones reales. En Rune, un JAR externo distinto y sin cambios, se cotejan los caracteres pintados por el editor (requiere Tesseract).

Prepara la distribución y los recursos locales con la receta superior. En un directorio privado que contiene esa distribución como `dist/`, construye la prueba con un JDK 17:

```sh
javac --release 17 -d /ruta/privada/clases KeyboardProbe.java
jar --create --file /ruta/privada/keyboard.jar --main-class KeyboardProbe -C /ruta/privada/clases .
CHROME=/ruta/al/chromium node probar-teclado.cjs /ruta/privada /ruta/servir.py keyboard base
```

Para el control de terceros usa el asset original `rune.jar` de la [publicación Rune 1.0.5](https://github.com/gungwald/rune/releases/tag/1.0.5). Colócalo fuera del repositorio como `/ruta/privada/rune-1.0.5.jar` (el arnés verifica el SHA-256 conocido), y sustituye `keyboard` por `rune` en la orden. El arnés no descarga nada. Chromium y Playwright deben estar instalados.

### Rune: abrir una pestaña y diagnosticar el foco

```sh
CHROME=/ruta/al/chromium node probar-rune-pestanas.cjs /ruta/privada /ruta/servir.py /ruta/privada/rune-1.0.5.jar
```

El caso normal comprueba el puntero y las dos pestañas con capturas reales. Con `--verify-writing`, el arnés espera además que el campo de la segunda pestaña dibuje el cursor de texto después del clic, no solo que aparezca su título. Luego envía exactamente un `T` y comprueba visualmente el texto. En la ejecución de referencia el cursor se vio después de 9 s y el texto exacto en el 15.º cuadro de comprobación; el antiguo límite de 12 cuadros no era suficiente para ese caso. La prueba no demuestra que esperar al cursor sea necesario ni explica toda la latencia.

Con `--diagnose-tab-retention` se verifica que la primera pestaña quede activa y vacía y que, tras volver a la segunda, siga visible el mismo texto, sin reenviarlo. La selección se verifica por los píxeles del tab activo, no por el mero número de cuadros. En una pasada real el texto se vio a los 48.5 s, el primer cambio a los 52.5 s y el regreso a la segunda pestaña a los 62.9 s; cada comprobación queda acotada por 90 s. El caso termina pulsando «Cerrar sesión». Son mediciones de esta sesión, no una garantía de rendimiento; no se prueba guardado en disco ni persistencia tras reiniciar.
