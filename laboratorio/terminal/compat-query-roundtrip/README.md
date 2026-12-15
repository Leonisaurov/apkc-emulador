# Consultas ANSI verificadas dentro de un Java local

La prueba construye un JAR propio sin dependencias. En el huésped pasa el
PTY a entrada sin eco ni procesamiento canónico usando el BusyBox ya
incluido. Java emite cada consulta y lee la respuesta binaria exacta sin
accionar el teclado ni usar un servidor remoto. Verifica SGR via DECRQSS,
color de fondo via OSC 11 y el rechazo de una consulta no soportada; sólo
entonces imprime `PTY-CONSULTAS-EXACTAS` y restaura el terminal.

```sh
bash laboratorio/terminal/compat-query-roundtrip/build.sh /tmp/roundtrip.jar
CHROME=/ruta/chromium node laboratorio/terminal/compat-query-roundtrip/probar.cjs \
  http://127.0.0.1:8123 /tmp/roundtrip.jar
```

Sirve antes una distribución Java local con el frontend actualizado y usa
el puerto mostrado por `laboratorio/servir.py`. La prueba también exige que
el huésped confirme PTY, UID sin privilegios, CD de solo lectura, ausencia
de NIC y hash correcto; el navegador impide tráfico fuera del origen. No
implica compatibilidad universal con otros terminales, aplicaciones o JARs.
