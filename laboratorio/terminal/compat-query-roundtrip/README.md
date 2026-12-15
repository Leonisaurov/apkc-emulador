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

## Perfil optativo `apkc-256color`

Para comprobar la variante `--terminfo` del constructor, compila el mismo
test con su entrada alternativa y pasa la suma de la entrada extraída del
disco exacto, no la suma del disco entero:

```sh
bash laboratorio/terminal/compat-query-roundtrip/build.sh /tmp/terminfo-check.jar --terminfo
CHROME=/ruta/chromium node laboratorio/terminal/compat-query-roundtrip/probar.cjs \
  http://127.0.0.1:8123 /tmp/terminfo-check.jar "$ENTRY_SHA256"
```

Java requiere un PTY, verifica que el puente exportó
`TERM=apkc-256color` y `TERMINFO=/opt/apkc-terminfo`, y comprueba el
directorio, la entrada y la suma: propiedad de root, sin enlaces y sin
permisos de escritura. Luego compara la huella de la entrada con el recibo
interno y repite el intercambio de consultas. El arnés de Chromium
contrasta esa huella con la extraída independientemente del disco
preparado y exige código de salida 0.
