# Atrás de Android en Pages

El botón **Atrás de Android** pertenece al panel Android. Envía `--atras` a la
sesión activa del mismo APK: llama al `Activity.onBackPressed()` de la app si
existe; si no, vuelve a la actividad anterior conservando su instancia. No
cambia el historial del navegador ni reinicia el espacio Java. Sin actividad
anterior, no inventa un lanzador. No se afirma compatibilidad con la
cancelación de diálogos, el Atrás predictivo, los dispatchers de AndroidX,
Home o Recientes.

Para repetir la prueba, construir Pages con `laboratorio/pages/build.sh` y,
en el clon desechable de APKC Web donde se materializó el emulador, ejecutar
desde `apkc/`:

```sh
APKC_ANDROID_JAR=/ruta/android.jar BACK_FIXTURE_DIR=/directorio/privado \
  go test -run 'TestAtrasAndroidEntregaCallbackYSesion|TestEmitBrowserBackFixtures' -v .
python3 /ruta/emulador/laboratorio/pages/smoke-back.py \
  /salida/apkc-emulador /directorio/privado /directorio/fixture.jar
```

El JAR de prueba Java 8 contiene un `main` que imprime `PAGES_JAVA_OK`. Los
dos APK de prueba son sintéticos; no se colocan dentro del sitio publicado.
