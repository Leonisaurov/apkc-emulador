# Actualización manual de recursos Android
Abre una APK en la pestaña Android. En ⋮, elige **Actualizar recursos sin
reiniciar** y selecciona la APK que reconstruiste (máximo 16 MiB).
Debe corresponder al mismo paquete. Deben ser idénticos el manifiesto, código
DEX, bibliotecas nativas, assets y otros archivos que no sean recursos
compilados o metadatos de firma. Una diferencia rechaza el intento sin
reemplazar la ejecución. No cambia la APK de la biblioteca: al reiniciar
vuelve a abrirse el APK original. No se vigilan archivos ni se ejecuta el
candidato para identificarlo; la sesión Go viva compara y cambia los recursos.

La sustitución de código no está habilitada en este menú. El motor de Studio
tiene intercambio de métodos con una firma y un delta DEX explícitos. No es
una recarga arbitraria de toda la APK y requiere un flujo separado.

Para probar: crea cinco APKs sintéticas con `crea-fixtures-recarga.sh` (APKC
CLI y SDK 34 verificado), construye Pages con `build.sh` y ejecuta
`smoke-recarga.py` con el sitio, carpeta de APKs y Chromium. Prueba escritorio
y toque, texto realmente pintado, contador y máquina conservados, cambio de
código, manifiesto y paquete rechazados, y reinicio con el APK original.
