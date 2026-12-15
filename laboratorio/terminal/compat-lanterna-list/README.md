# Lanterna: lista desplazable y diálogo modal en la consola

Esta comprobación carga clases Lanterna originales del JAR [2048 publicado por
celioggr](https://github.com/celioggr/2048). Se reutiliza el JAR ya comprobado
anteriormente (SHA-256 `6bd4a2bc…e64a`) **sin modificarlo**, como biblioteca
directa con otra aplicación principal. No vuelve a ejecutar ni empaqueta el juego.
`LanternaList.java` compila sin procesadores de anotaciones. La biblioteca no
se ejecuta en el anfitrión; no se incluye ningún JAR en el repositorio.

```sh
bash laboratorio/terminal/compat-lanterna-list/build.sh /ruta/2048.jar /tmp/lista
CHROME=/ruta/chromium node laboratorio/terminal/compat-lanterna-list/probar.cjs \
  http://127.0.0.1:8123 /tmp/lista
```

La segunda orden necesita el perfil Java servido localmente. Prueba que la
lista no muestra la sexta opción al abrir, la desplaza con cinco pulsaciones
táctiles, comprueba el diálogo de la sexta opción antes de confirmar y verifica
el resultado exacto después de la segunda pulsación. El huésped debe confirmar
PTY, UID sin privilegios, CD de solo lectura, sin NIC y el hash del JAR principal;
el navegador prohíbe toda solicitud fuera del origen local. La presencia de este
arnés no acredita esa ejecución hasta observar su marcador de éxito.

Agrega `expand` como último argumento para comprobar el diálogo abierto
durante la transición a terminal ampliada, el cambio a un viewport
horizontal y el regreso al tamaño inicial. La misma selección debe
seguir pendiente, sin confirmarse hasta pulsar Enter de nuevo.
