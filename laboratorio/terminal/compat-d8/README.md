# Compatibilidad externa de consola: D8 y LuaJ

Esta comprobación ejecuta CLI publicadas en OpenJDK del **anfitrión** (probado con 21), en directorios temporales y sin red mediante `unshare -Urn`. También invoca el preflight de APKC en el anfitrión. Los dos scripts de shell no usan Chromium ni publican binarios. También hay una comprobación separada de LuaJ en el navegador. Los scripts reciben archivos locales exactos, comprueban sus huellas y no descargan nada.

## D8 8.3.37

Distribuciones oficiales: [Google Maven](https://dl.google.com/dl/android/maven2/com/android/tools/r8/8.3.37/r8-8.3.37.jar) y [archivo de CI de R8](https://storage.googleapis.com/r8-releases/raw/8.3.37/r8lib.jar), descrito en el [tag 8.3.37 de Google](https://r8.googlesource.com/r8/+/refs/tags/8.3.37). Ambas copias comparadas fueron idénticas; el SHA-1 coincide con la publicación de Maven.

```sh
laboratorio/terminal/compat-d8/check.sh /ruta/r8-8.3.37.jar
```

- SHA-256: `59753e70a74f918389cc87f1b7d66b5c0862932559167425708ded159e3de439`.
- El D8 de Google convirtió una clase propia a un DEX válido de 656 bytes. Se verifican la cabecera, las integridades SHA-1/Adler-32, la clase y el método. Una entrada inválida se rechaza sin emitir DEX.
- Esta edición tiene **16,628,796 bytes y 6,528 entradas**. El preflight existente rechazó el archivo intacto (`media-file`) con ambos perfiles, 1 y 2 MiB. Aun con más espacio, rebasa el límite actual de 512 entradas. La clase publicada D8 es bytecode Java 11, así que su versión de bytecode no explica ese rechazo previo.
- El manifiesto apunta a `SwissArmyKnife`, clase ausente de las dos copias exactas. Se ejecuta mediante su entrada documentada `java -cp archivo.jar com.android.tools.r8.D8`, no con `java -jar`. Es otro requisito de compatibilidad aún no cubierto por el selector. No se recomienda relajar límites globales para este caso.

## LuaJ 3.0.1

[Maven Central, org.luaj:luaj-jse](https://repo.maven.apache.org/maven2/org/luaj/luaj-jse/3.0.1/luaj-jse-3.0.1.jar); el [proyecto LuaJ](https://github.com/luaj/luaj) documenta su intérprete CLI `lua`.

```sh
laboratorio/terminal/compat-d8/check-luaj.sh /ruta/luaj-jse-3.0.1.jar
# Preparar archivos locales para la prueba en el navegador.
laboratorio/terminal/compat-d8/check-luaj.sh /ruta/luaj-jse-3.0.1.jar /ruta/de/salida-nueva
CHROME=/ruta/chromium node laboratorio/terminal/compat-d8/probar-luaj.cjs \
    http://127.0.0.1:PUERTO /ruta/de/salida-nueva
```

- SHA-256: `9b1f0a3e8f68427c6d74c2bf00ae0e6dbfce35994d3001fed4cef6ecda50be55`; SHA-1 coincide con la publicación. Son 354,104 bytes y 365 entradas.
- El JAR intacto no declara `Main-Class`. Se comprobó el rechazo del paquete sin lanzador (`module`) y la admisión preliminar de un JAR principal pequeño con `Class-Path: luaj.jar`. El adaptador llama a `lua.main` con modo interactivo, sin alterar un solo byte de la biblioteca publicada.
- En OpenJDK del anfitrión, el proceso real interactivo de LuaJ y el lanzador arrojaron la misma salida: una corrutina entregó `true, 42`, y las funciones de texto produjeron `LUA, cba`. Se comprobó salida normal.
- En Chromium táctil de 425 × 825, el mismo intérprete se ejecutó dentro
  de Debian i386/OpenJDK 17 por el PTY de la terminal de APKC. Se teclearon
  dos expresiones: la corrutina devolvió `true 42` y el resultado de
  las dos funciones de texto fue `LUA cba`. Se comprobaron las filas de
  resultado, no el eco de entrada, y el código de salida `0` con la
  salida aún visible. El invitado verificó CD de solo lectura, UID sin
  privilegios, una biblioteca hermana y ausencia de NIC. El navegador
  no hizo solicitudes externas ni abrió WebSocket. No es una prueba
  en un teléfono físico. La distribución debe incluir el [perfil
  PTY](../README.md).

## Junie

La [documentación oficial de Junie CLI](https://junie.jetbrains.com/docs/junie-cli.html) describe autenticación para los proveedores remotos. El [modo Junie Local](https://junie.jetbrains.com/docs/junie-local.html) usa un servidor de modelos compatible separado; no plantea una app Java autónoma que funcione sin ese servicio. Aquí no se instalaron scripts, no se autenticó una cuenta y no se ejecutó Junie.
