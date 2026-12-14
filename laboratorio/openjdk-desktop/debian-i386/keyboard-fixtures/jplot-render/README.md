# JPlot 1.2.2: abrir una curva real sin escribir el disco

Se usa el [JAR oficial de Jan van der Lee](https://jplot.sourceforge.net/)
como dependencia local intacta. El guion verifica SHA-256 exacto:
`a6a955380b42d198993b67c4e5e58728669339340951828b00e5424416274a74`.
El JAR de la prueba escribe sólo seis pares `x, x²` en un archivo
nuevo del directorio privado del invitado, mediante la operación de
archivo normal que la JVM ya permite. Después llama a la opción
oficial `jplot.JPlot -s archivo`; no toca el disco invitado
inmutable, no agrega binarios ni modifica el JAR oficial. Ni el
JAR oficial ni el de esta prueba se ejecutan en el anfitrión.

```sh
curl --fail --location --proto '=https' --max-time 30 \
  https://jplot.sourceforge.net/download/JPlot.jar -o /ruta/jplot.jar
bash build-fixture.sh /ruta/render.jar
CHROME=/ruta/chromium node verify.cjs http://127.0.0.1:8765 /ruta/render.jar /ruta/jplot.jar
```

Sirve la distribución Java amplia conocida, con el disco existente
en sólo lectura. El testigo inspecciona sin modificar `Graph_2D`;
la insignia verde exige un componente visible y que la serie usada
por esa gráfica contenga exactamente los seis pares esperados.
Chromium comprueba el color, el perfil sin red, medio de entrada
de sólo lectura y cierre. El camino es la carga oficial al arrancar;
no afirma haber resuelto el diálogo ni el botón gráfico de la prueba
manual anterior.

## Evidencia real

En Chromium con Debian i386/OpenJDK 17 y pantalla X11 de 800×600,
JPlot mostró su ventana de datos y abrió una ventana de gráfica:
se vieron ejes, cuadrícula y una curva azul. El testigo produjo
`JPLOT_VISIBLE_MODEL {"success":1008,"failure":0}` y `CLOSED`.
El extremo derecho de la ventana quedó recortado. El modelo de la
gráfica contiene los seis pares aunque no se vean todos.

Para cotejar los píxeles de la curva, añade
`JPLOT_PILOT_CAPTURE=/ruta/privada/nueva.png` al comando de
Chromium y ejecuta `python3 verify-pixels.py /ruta/privada/nueva.png`
(Pillow). Cuatro recortes junto a los valores x=1, 2, 3 y 4
tienen píxeles azules, y el recorte de control fuera de la curva
no tiene ninguno. Este verificador se ejecutó sobre el Canvas
del mismo piloto; no se incluyen imagen ni JAR en Git.
