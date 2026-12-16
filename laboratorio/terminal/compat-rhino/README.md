# Consola original de Rhino 1.7.7

Prueba manual reproducible del JAR original de Mozilla en Chromium táctil
y OpenJDK 17/i386. El programa externo se ejecuta únicamente en el huésped
sin NIC, no en el equipo local. No se añade ni se redistribuye el JAR.

- [Artefacto oficial en Maven Central](https://repo.maven.apache.org/maven2/org/mozilla/rhino/1.7.7/rhino-1.7.7.jar)
- SHA-256: `73b8d6bbbd1a6a3a87ea0eea301996deac83f8d40b404518a10afd4d320b5b31`
- 1 255 595 bytes, 511 entradas. Usa el perfil mixto revisado de 2 MiB;
  no modifica el límite del distribuidor estándar de 1 MiB.

En una distribución local preparada con `--jar-intake-v2`, inicia el
servidor con `--reuse --serve` y ejecuta:

```sh
CHROME=/ruta/chromium node laboratorio/terminal/compat-rhino/probar.cjs \
  http://127.0.0.1:8765 /ruta/rhino-1.7.7.jar
```

La prueba exige la vista de terminal del modo mixto sin abrir
Canvas, entrada real tras Enter, cierre y ausencia de tráfico externo.
No prueba compatibilidad general de JAR, JavaScript actual ni todas las
funciones del REPL de Rhino.

El arnés decodifica los paquetes Base64 del PTY. Con la distribución
preparada desde `833b61d`, la prueba en Chromium táctil 425×825
vio el banner y el prompt `js> `, escribió tres órdenes y `quit(0)`
sin devolverle el foco manualmente al editor. Rhino sumó tres números
(`21`), se recuperó de un `ReferenceError` y mantuvo la variable para
devolver `{"resultado":42,"pais":"México"}`. Salió con código 0, sin
abrir la vista X11 ni reiniciar el huésped. No hubo peticiones a otros
orígenes, conexiones WebSocket ni errores de página. Ambas imágenes de
disco mantuvieron su SHA-256 después de la prueba.
