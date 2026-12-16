# D8 8.3.37: prueba de escritorio aislada

Este perfil experimental prepara un disco **dedicado y opt-in**, no cambia qué JAR admite el selector normal, ni expone un compilador para archivos del usuario. Solo comprueba que el D8 oficial convierte una única clase propia en el invitado i386 OpenJDK 17 de Chromium. No es un compilador Android integrado ni una ruta libre de carga de JAR grandes. [Prueba de anfitrión y fuentes oficiales](../../../terminal/compat-d8/README.md).

## Preparar y verificar

Con el mismo kernel TinyCore, caché Debian fijada, herramientas y archivos v86 del laboratorio OpenJDK:

```sh
p=laboratorio/openjdk-desktop/debian-i386
python3 "$p/compile-bridge.py" "$TEMP/bridge.jar"
python3 "$p/stage.py" --offline --local-jar-loader --local-tty \
  --builtin-d8-proof "$ARCHIVO_GOOGLE_MAVEN_8_3_37" \
  "$DEB_CACHE" "$TEMP/bridge.jar" "$TEMP/d8-disk"
CHROME=/ruta/a/chromium node "$p/d8-proof/verify.cjs" "$V86_FIJADO" "$KERNEL" "$TEMP/d8-disk"
```

- El constructor rechaza un D8 distinto del SHA-256 oficial observado, y combinaciones con perfiles especiales. Usa el caché de Debian offline y no ejecuta scripts de instalación. El disco no se publica en Git. No se debe meter en la distribución normal del selector.
- La comprobación de Chromium sirve rutas fijas en loopback, solo GET, y no adjunta disco óptico ni aporta argumentos. Verifica la huella del disco generado. El invitado no tiene NIC ni puente de red ni carpeta compartida. El bootstrap verifica el hash exacto de D8 nuevamente, fija sus permisos, y usa un comando PTY específico con UID 1000, sin capacidades y con `NoNewPrivs`.
- La aplicación recibe única y exclusivamente `Hello.class`, una clase de prueba compilada al construir el disco. El DEX se verifica y se borra en un tmpfs privado; solo llega un recibo de tamaño y hash por el PTY. No se entrega ni exporta DEX al anfitrión. Se espera el mismo DEX de 656 bytes del control de anfitrión, `c5250af361091d67c51e7bdf9622bcdc15a9d3d81abe9f829f4f94f10278b3a8`, y estado 0.
- No implica que el invitado pueda compilar un proyecto Android, APKs, entradas arbitrarias, o que se haya probado en un teléfono físico.

Resultado verificado: `APKC_REAL_I386_D8_PINNED_OFFLINE_PTY_DEX_EXACT_OK`.
