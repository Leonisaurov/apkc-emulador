# CharMap4: copiar un carácter dentro de X11

Prueba del [JAR original de Keith Fenske](https://kwfenske.github.io/#java-programs),
SHA-256 `df7ea9c0d9b53afc2d3c2474276011c744b7fa5c776adc1f65e745b5c59dff65`.
Se ejecuta intacto como dependencia hermana del arnés. El proceso inicial del
huésped pone un texto de control en su portapapeles X11 privado y arranca otra
JVM (C1) para CharMap4 con su opción `-s12`.

El auxiliar de la segunda JVM solo muestra dónde está U+00E9 en la cuadrícula
ya dibujada. Chromium da un único toque real en esa coordenada del Canvas. El
proceso de CharMap señala en el directorio temporal del invitado que su
cuadro de muestra contiene exactamente «é». La **primera** JVM, que no es
dueña de la nueva selección, pide el contenido al mismo servidor X11 y solo
acepta «é» exacta. El testigo azul confirma ese resultado y Chromium también
exige que se haya dibujado texto en el campo original, no solo en el testigo.

```sh
curl --fail --location --proto '=https' --max-time 30 \
  https://kwfenske.github.io/character-map-java.zip -o /ruta/charmap.zip
unzip -p /ruta/charmap.zip CharMap4.jar >/ruta/charmap.jar
bash build-fixture.sh /ruta/probe.jar
CHROME=/ruta/chromium node verify.cjs http://127.0.0.1:8765 /ruta/probe.jar /ruta/charmap.jar
```

Requiere un sitio local del laboratorio con Java en modo solo ventanas y
pantalla 1024×768. El arnés usa vista táctil Chromium de 425×825, invitado sin
NIC y medio de solo lectura; rechaza solicitudes fuera de ese sitio. No
solicita permisos de portapapeles al navegador, no lee el del anfitrión y no
prueba pegado fuera del huésped. No incluye disco, JAR ni capturas.

## Prueba ejecutada

Una pulsación táctil en (327,302) cambió el recorte de 0 a 25 píxeles
oscuros. La lectura de U+00E9 desde la otra JVM dio el testigo azul
`CHARMAP_ORIGINAL_GUEST_X11_CLIPBOARD_U00E9_OK`. La sesión cerró con
`CLOSED` y sin solicitudes externas. Esta prueba usa la presentación
solo ventanas, no el cambio automático entre consola y ventana.
