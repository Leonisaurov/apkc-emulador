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
