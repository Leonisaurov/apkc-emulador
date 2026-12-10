# Laboratorio APKC (solo vista de APK)

Marco y canvas de Studio, independientes del editor. Negro hasta cargar un APK. No representa un SO Android ni un launcher; no fabrica reloj, aplicaciones ni servicios. La pantalla es el modelo aproximado que `apkc preview` realmente genera. No promete compatibilidad universal.

## Construcción y uso
Con Go 1.24, módulos disponibles y la composición Web `bcf6b20`, Studio `7333393`, emulador rama `chatgpt/dalvik-development` materializada, ejecutar:

```sh
sh laboratorio/preparar.sh /ruta/apkc-web /ruta/dist-apkc-lab
python3 laboratorio/servir.py /ruta/dist-apkc-lab
```

Abrir la dirección loopback que imprime. Servir en la raíz de un origen exclusivo (el worker original usa rutas absolutas). Requiere contexto seguro, OPFS y COOP/COEP. El APK se guarda en raíz OPFS propia `apkc-laboratorio-v1`, no en la de Studio. No se habilita puente de red. Máximo 128 MiB. Reiniciar o apagar reinicia el estado de la instancia; no implica borrar archivos OPFS. La sesión conserva los objetos del intérprete mientras permanece abierta. Pulsaciones, campos de texto y desplazamiento se traducen al contrato existente; no todos los gestos o diálogos están soportados. Sin APK válida, negro. Error de carga visible.

`vendor/{vista-previa.js,lienzo.js,hospedador.js,fs-fragmento.js,LICENSE}` copiados byte a byte de Studio `7333393a6403f2f892d7e98b2c530a37aef1ddbe`; `interaccion.js` extrae funciones de hit-test de Studio; CSS reutiliza su marco y añade disposición independiente. No se modifica Studio. Los archivos WASM, `wasm_exec.js` y manifiesto de hash se generan, no se versionan.

## Prueba de referencia
`fixtures/contador/build.sh /ruta/contador.apk` usa SDK34, Build Tools 34 y JDK17 reales. APK sin firmar para lectura por el emulador, no para instalación en Android. `node fixtures/prueba-sesion.cjs /ruta/dist-apkc-lab/apkc.wasm /ruta/contador.apk /ruta/evidencias $(go env GOROOT)` ejecuta siete órdenes en una sola instancia del binario de producción, verifica contador, texto Unicode y borrado. Crear el directorio de evidencias antes. `fixtures/prueba-render.py` prueba por separado el pintor de Studio en Chromium con modelos generados por esta sesión. No sustituye prueba integrada HTTP/OPFS/worker; esta última queda pendiente por bloqueo de navegación local del entorno de ChatGPT.

## D3: prueba integrada del teléfono

En el entorno restringido de ChatGPT, la navegación HTTP local está bloqueada. El arnés `fixtures/prueba-integrada.py` carga los mismos módulos de pantalla, protocolo del hospedador, FS y binario WASM en memoria. Crea un **worker clásico auténtico** y sustituye únicamente la raíz de archivos por un adaptador volátil acotado; las sustituciones comprobadas del arnés no se incorporan a producción. No se cambia ninguna política del navegador ni se intercepta HTTP. No es OPFS, no prueba el aislamiento de origen ni persiste al recargar. La prueba observa texto del canvas y pulsa físicamente sus coordenadas; no fabrica modelos o eventos del intérprete.

Con Python/Playwright, Chromium y Node disponibles, construir los tres fixtures usando el mismo SDK/JDK de D2:

```sh
node laboratorio/fixtures/prueba-raiz-volatil.cjs
bash laboratorio/fixtures/contador/build.sh /ruta/contador.apk
bash laboratorio/fixtures/navegacion/build.sh /ruta/navegacion.apk
bash laboratorio/fixtures/semantica/build.sh /ruta/semantica.apk
python3 laboratorio/fixtures/prueba-integrada.py /ruta/dist /ruta/contador.apk /ruta/capturas contador
python3 laboratorio/fixtures/prueba-integrada.py /ruta/dist /ruta/navegacion.apk /ruta/capturas-nav navegacion
python3 laboratorio/fixtures/prueba-integrada.py /ruta/dist /ruta/semantica.apk /ruta/capturas-sem semantica
```

En un entorno donde esté permitida la navegación a loopback, iniciar `servir.py` y añadir `--url http://127.0.0.1:8765/` al mismo arnés (origen exclusivo). Esa modalidad abre los módulos originales y comprueba contexto seguro, aislamiento, OPFS y hash del APK conservado después de recargar. **No ejecutada en el entorno restringido**. No activar flags para deshabilitar políticas de origen. La prueba volátil no sustituye ese gate. Los diálogos de la app reciben ahora sus botones positivo/negativo/neutro a través de la sesión viva; los clics de fondo quedan bloqueados.

La sesión publica `ejecucion.relojPendiente` solo mientras la máquina delantera tiene tareas lógicas por ejecutar y no está cortada. El laboratorio envía `--avanzar 50` secuencialmente (sin inferirlo del texto de una app); pausa los latidos al ocultarse, al apagar y cuando ya no hay trabajo. Tiempo lógico, no garantía de tiempo real ni reloj del sistema Android.
