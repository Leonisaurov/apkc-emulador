# CharMap4 original: clic de Chromium sobre é

[JAR de Keith Fenske](https://kwfenske.github.io/#java-programs),
SHA-256 `df7ea9c0d9b53afc2d3c2474276011c744b7fa5c776adc1f65e745b5c59dff65`.
Se ejecuta intacto, como dependencia hermana del arnés, con el
modo C1 del laboratorio y su opción documentada `-s12`. El disco
inmutable del invitado no se copia ni se modifica.

El auxiliar lee la posición de la celda U+00E9 en la cuadrícula
real ya pintada y la comunica por un testigo de tamaño fijo. No
selecciona, no cambia la cuadrícula y no escribe en el cuadro de
texto. Chromium obtiene esa posición y realiza un solo clic real
en el Canvas. Un observador pasivo verifica que el JTextField
original pasa de vacío a exactamente «é». Se exige además un
cambio de píxeles en el propio campo de muestra.

```sh
curl --fail --location --proto '=https' --max-time 30 \
  https://kwfenske.github.io/character-map-java.zip -o /ruta/charmap.zip
unzip -p /ruta/charmap.zip CharMap4.jar >/ruta/charmap.jar
bash build-fixture.sh /ruta/pick.jar
CHROME=/ruta/chromium node verify.cjs http://127.0.0.1:8765 /ruta/pick.jar /ruta/charmap.jar
```

El arnés usa recursos HTML/JS coincidentes y un solo invitado
X11 amplio 800×600, sin NIC, con medio de solo lectura, y Chrome
con vista móvil de 425×825. No lee ni prueba el portapapeles
del navegador o del anfitrión.

En la prueba real, el único clic fue (327,302). En el Canvas se
vio la etiqueta original «U+00E9 = Latin-1 Supplement» y la «é»
escrita en el propio cuadro. El observador del JTextField
confirmó exactamente «é» y el recorte pasó de 0 a 25 píxeles
oscuros. El guion de este directorio fue el ejecutado:

```
CHARMAP_REAL_CLICK {"ready":true,"point":[327,302],"sample":"67,70,96","ink":0}
CHARMAP_ORIGINAL_SAMPLETEXT_U00E9_OK {"ready":true,"point":[327,302],"sample":"21,170,91","ink":25}
CLOSED
```

La captura local se usó solo para revisar el fotograma y no se
incluye. No se probó todo Unicode ni se ejecutaron los JAR en el
anfitrión.
