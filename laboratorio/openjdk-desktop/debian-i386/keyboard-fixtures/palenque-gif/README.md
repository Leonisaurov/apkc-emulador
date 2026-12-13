# Aplicación externa: PalenqueAniGifMaker

Prueba del [editor Swing del autor](https://akusius.github.io/palenque/appagm.html),
sin reempaquetarlo: [versión 201510071713](https://github.com/akusius/palenque-anigifmaker/releases/tag/201510071713).
GitHub identifica al usuario `akusius` como autor de la subida del
asset 923543. JAR de 335 479 bytes, 123 entradas, bytecode Java 7
(mayor 51), sin dependencias declaradas. SHA-256:
`9f12ee258faba76efe54ce1ca0247d3c4ec91e28084f85375c1f8528502ad48a`.
El JAR no viene con este laboratorio.

```sh
curl -fL --proto '=https' --max-time 30 \
  https://github.com/akusius/palenque-anigifmaker/releases/download/201510071713/PalenqueAniGifMaker.jar \
  -o PalenqueAniGifMaker.jar
CHROME=/ruta/chromium node verify.cjs http://127.0.0.1:8765 PalenqueAniGifMaker.jar
```

Se usó el invitado habitual Debian i386/OpenJDK 17–X11 dentro de un
Chromium móvil de 425×825, no conectividad X11 al anfitrión. La app
mostró el primer y último dibujo. Tocar Grid añadió la cuadrícula:
18 608/42 025 píxeles del recorte interior del último dibujo
cambiaron. El spinner FPS pasó de 20 a 21; el editor recalculó 665
fotogramas y 33,25 s a 699 fotogramas y 33,29 s. Al desmarcar Grid,
los 42 025 píxeles interiores originales volvieron exactamente
mientras se conservó el cálculo nuevo. Se fotografió cada fase
en el huésped y se comparó el texto de estado y los píxeles. El
guion usa esas coordenadas y detecta los mismos cambios de región
en lugar de guardar capturas de la aplicación.

El invitado no tenía NIC, ejecutó con UID restringido y leyó el JAR
del CD de solo lectura. Se cerró la VM, sin peticiones externas,
WebSockets ni errores del navegador. Los controles Preview y
Generate quedan fuera del recorte original de X11 de 640×480:
no se probó esa ventana, generación de GIF ni un teléfono físico.
