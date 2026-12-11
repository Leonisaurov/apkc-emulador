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

## D12 — InputManager

El inventario pertenece al programa invitado; empieza vacío. `Context.getSystemService("input")` y la variante por Class devuelven el mismo gestor. `getInputDeviceIds`, `getInputDevice` y los equivalentes estáticos de InputDevice consultan fuentes explícitamente anunciadas. `--input-device set:7:mouse` añade la fuente virtual 7; repetirlo no cambia nada; `--input-device set:7:keyboard` cambia su configuración; `--input-device remove:7` la retira. Identificadores positivos, máximo 32 fuentes y 128 listeners por máquina. No se enumeran dispositivos físicos del anfitrión. Los callbacks Added/Changed/Removed se despachan por la cola lógica de la pantalla activa; registrar dos veces el mismo listener no lo duplica y retirar invalida mensajes pendientes. El Handler se conserva, pero el modelo tiene un solo Looper lógico. El inventario sobrevive a recreación/navegación dentro del proceso; no se garantiza entrega a pantallas cubiertas.

El laboratorio anuncia cada fuente virtual la primera vez que observa un evento confiable de mouse/touch/pen o una tecla en el canvas; no utiliza el número de dedos ni UA para inventar hardware, no registra teclas pulsadas, no detecta desconexión física, no anuncia gamepads, no entrega KeyEvent/MotionEvent a callbacks Android. Los punteros mantienen el hit-test existente. No hay ejes calibrados. Studio y los pins no se modifican.

```sh
bash laboratorio/fixtures/input/build.sh /tmp/input.apk
python3 laboratorio/fixtures/prueba-integrada.py /tmp/dist /tmp/input.apk /tmp/capturas input
apkc preview --input-device set:7:mouse --input-device set:7:keyboard --input-device remove:7 /tmp/input.apk
apkc preview --input-device set:7:mouse --input-device set:7:mouse --pulsar id/stop --input-device set:7:keyboard --input-device remove:7 --pulsar id/query /tmp/input.apk
```

El fixture real de Java/D8 imprime identidad, inventario y contadores de callbacks. El primer comando CLI debe dejar ADD=1 CHANGE=1 REMOVE=1 y COUNT=0; el segundo ADD=1 CHANGE=0 REMOVE=0 y COUNT=0. Chromium prueba ratón, teclado y toque por el canal de la UI, sin inyectar modelos de pantalla. `--url` prueba el worker de módulos y OPFS en CI.

### D13: conjuntos, charset y trazas administradas

Fixture `fixtures/d13/build.sh /ruta/absoluta/d13.apk` (JDK 17, SDK 34). La actividad llama a código Java compilado a DEX: conjunto vacío inmutable, traza del hilo actual, traza de Throwable con copias defensivas y lectura UTF-8 con LF/CRLF/CR. `apkc preview d13.apk` debe emitir los cuatro PASS; `python3 fixtures/prueba-integrada.py /ruta/dist /ruta/d13.apk /ruta/capturas d13` verifica texto realmente pintado. El arnés por defecto usa worker clásico y raíz volátil; no certifica OPFS. El marco del hilo actual procede de la ejecución DEX, no hay pila de hilos nativos ni paridad completa de stack traces Java. UTF-8 inválido sigue siendo una aproximación y otros charsets no se certifican. Godot llega a `System.loadLibrary("godot_android")`, aún bloqueado por el límite de tamaño de biblioteca; no modificar ese contrato sin coordinación nativa.

### D14: constructores de vistas incluidas, replace(char,char) y archivo fuente

Fixture `fixtures/d14/build.sh /ruta/absoluta/d14.apk` (JDK 17, SDK 34). La actividad comprueba dos inflados independientes del mismo XML con `<include>`/`<merge>` y una vista DEX propia: el constructor lee el AttributeSet real, inicializa su Rect y cada instancia conserva su propio estado. `apkc preview d14.apk` y `python3 fixtures/prueba-integrada.py /ruta/dist /ruta/d14.apk /ruta/capturas d14` deben mostrar siete PASS. `Casos.java` ejecutado en OpenJDK 17 sirve de referencia para seis grupos Java (el grupo INCLUDE requiere Android). La construcción de vistas DEX localizadas por id todavía es diferida hasta `findViewById`; no implementa toda la semántica de inflación, factories, attach, orden de constructores ni IDs sobrescritos por include. La traza obtiene el nombre de archivo de `class_def.source_file_idx` y `DBG_SET_FILE`; si falta la información no deduce un nombre. `String.replace(char,char)` trabaja sobre unidades UTF-16, conserva identidad sin cambio; la representación global de String sigue sin conservar surrogates aislados. No hay todavía pilas independientes completas por hilo. Las APK originales de Solitaire y F-Droid avanzan pero no completan su arranque; el motor nativo de Godot queda en la línea ARM64/JNI.

## D15: identidad de clases primitivas y vistas adjuntas

Con SDK34 y JDK17: `bash laboratorio/fixtures/d15/build.sh /tmp/d15.apk`. Ejecutar `apkc preview /tmp/d15.apk` y `python3 laboratorio/fixtures/prueba-integrada.py dist /tmp/d15.apk evidence/d15 d15`. El fixture exige nueve resultados PASS (SET, THREAD, THROWABLE, UTF8, REPLACE, SOURCE, CLASS, INCLUDE, WINDOW). Los constructores DEX declarados se recuperan de forma diferida; esto no constituye inflación Android completa.
