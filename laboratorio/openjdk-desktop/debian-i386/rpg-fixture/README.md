# Terminal RPG Engine original: prueba aislada

Usa el JAR original de [Terminal RPG Engine, commit fijo 48e2861](https://github.com/oscar-dilkes/terminal-rpg-engine/tree/48e286156b58a92242456cad9a2b387cc92e338c/demo):
`TerminalRPGEngine.jar` y los dos archivos de autor en `config/`,
`example-entities.dot` y `example-actions.xml`. Guárdalos juntos en
la carpeta local de insumos. No hay copias de estos archivos en Git.

En la raíz del checkout, con la caché Debian y el puente OpenJDK ya
preparados (como en [LOCAL-JAR](../LOCAL-JAR.md)):

```sh
python3 laboratorio/openjdk-desktop/debian-i386/rpg-fixture/preparar.py \
    "$RPG_INPUTS" "$CACHE_DEB" "$BRIDGE_JAR" "$RPG_BUNDLE" --mke2fs "$MKE2FS"
```

El script verifica los tres SHA-256, prepara una copia desechable del
arranque y añade solo los dos datos públicos como solo lectura.
El JAR no cambia y pasa por el selector normal. No se habilita ingreso
general de datos ni una ruta al anfitrión. Instala el disco de esa prueba
en la distribución local, nunca encima de una distribución normal:

```sh
python3 laboratorio/preparar-java-desktop.py "$RPG_DIST" "$PINNED_V86" \
    "$PINNED_KERNEL" "$RPG_BUNDLE"
python3 laboratorio/servir.py "$RPG_DIST" --java-desktop-only --port 8765
```

El harness de navegador usa solo esa sesión de loopback:

```sh
node laboratorio/terminal/probar-rpg-publicado.cjs http://127.0.0.1:8765 \
    "$RPG_INPUTS/TerminalRPGEngine.jar"
```

No requiere cuenta, conectividad del invitado o ejecución de Java de
terceros en el anfitrión. La prueba toca el menú de inicio, examina la
habitación, toma una poción y la usa antes de cerrar el proceso. Los
datos se preinstalan solo para esta validación; el selector normal
todavía no admite archivos de datos arbitrarios.
