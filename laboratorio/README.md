# Laboratorio APKC

Marco y canvas de Studio, independientes del editor. Negro hasta cargar un APK. No representa un SO Android ni un launcher; no fabrica reloj, aplicaciones ni servicios. La pantalla es el modelo aproximado que `apkc preview` realmente genera. No promete compatibilidad universal.

## Qué puedes probar

Estas rutas son distintas. Para **X11**, empieza por XCalc: no hace falta
construir APKC Web. Para **tus aplicaciones Java**, abre Java de escritorio
con un JAR local de confianza. Ninguna de las dos rutas es un servicio
alojado: primero se preparan los recursos en tu equipo.

| Quiero abrir… | Ruta | Evidencia y límite |
| --- | --- | --- |
| **XCalc de Debian** | [Preparar y abrir XCalc](openjdk-desktop/debian-i386/LOCAL-JAR.md#preparar-y-abrir-xcalc-sin-construir-apkc-web) | Aplicación X11 nativa en Chromium. No admite cualquier ejecutable Linux. |
| **Un JAR de Swing o AWT** | [Java de escritorio y selector de JAR](#java-de-escritorio-linux-y-openjdk-dentro-de-chromium) | OpenJDK 17 real. Probados Rune (pestañas y texto) e ImageJ (crear e invertir una imagen); no son pruebas completas de ambas aplicaciones. |
| **Un JAR de consola o TUI** | [Terminal del laboratorio](terminal/README.md) | Terminal propia y PTY del invitado. Probados Rhino y 2048 con entrada real. |
| **JavaFX o SWT** | [Demo JavaFX](openjdk-desktop/debian-i386/javafx-fixture/README.md) · [SWT con GTK3](openjdk-desktop/debian-i386/swt-fixture/gtk3-preflight/runtime/README.md) | Imágenes separadas; las demos verificadas no acreditan JAR arbitrarios de esos frameworks. |
| **Una APK Android** | [Laboratorio Android](#construcción-y-uso) | Entorno distinto; no necesita el invitado Java de escritorio. |

El modo de escritorio mantiene el invitado sin red y el archivo elegido no
sale del navegador. Las pruebas táctiles se hicieron en Chromium con
pantalla móvil emulada; no acreditan iOS ni Android físico.

## Construcción y uso
Para esta rama de integración, usa Go 1.24.4, módulos disponibles y un
checkout de prueba separado de APKC Web. La referencia fijada es
`c4bf75ac322aebd5e45c5da8fe8194d8c7c5e4a5` (Native N10), que declara las
interfaces `nativearm64.GuestClass` e `IsAndroidSystemLibrary` que usa
el emulador integrado. El pin Web histórico de la rama Dalvik no tiene
esas interfaces. El ensamblado escribe los archivos del emulador en
ese checkout de prueba; no apuntes a un árbol de trabajo en uso. No se
cambian los pins oficiales de Web ni de Studio.

El CI de esta rama comprueba el ensamblado, la interfaz del emulador,
`nativearm64` y los arneses locales de Java y Android de referencia.
La suite completa del compilador Web requiere además sus propias
dependencias (SDK Android, javac 17 y el checkout de Studio); estas
pruebas no arrancan un AVD o una máquina invitada, ni certifican
la compatibilidad con todas las APK.

Con ese checkout, ejecutar:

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

### Consola Java (vista previa)

La distribución normal incluye un enlace **Consola Java**. Es una pantalla
independiente con su propio Worker/Wasm; no usa el SDK de Android, archivos
DEX, permisos de Android ni sus componentes de ejecución. Elige un JAR local
Java 8 (hasta 16 MiB, con `Main-Class`) y pulsa **Ejecutar**. Solo se muestran
resultados al finalizar sin errores. Las instrucciones/API no admitidas
detienen la ejecución: consulta el [perfil actual](../javase/README.md).
La imagen y Swing tienen perfiles gráficos reducidos. No hay JNI de escritorio
ni subida del JAR a un servidor.

Para preparar solo la consola (sin reconstruir Android):

```sh
sh laboratorio/preparar-java.sh /tmp/dist-java
python3 -m http.server 8765 --bind 127.0.0.1 --directory /tmp/dist-java
# Abre http://127.0.0.1:8765/java-preview.html (el enlace Android requiere la distribución completa)
```

Si no hay navegador disponible, `node laboratorio/fixtures/prueba-java-worker.cjs
/tmp/dist-java Main.jar` prueba el Worker/Wasm con el JAR de muestra que escribe
`APKC_JAVA_SE=21`, más cuatro entradas rechazadas. No prueba el HTML.

La misma pantalla puede mostrar una imagen de 1–128 píxeles por lado. El
[ejemplo de píxeles](fixtures/JavaPreviewImage.java) dibuja con
`BufferedImage.TYPE_INT_RGB`, `setRGB` y `getRGB`; no abre ventanas Swing.
Para crear el JAR y obtener la referencia por píxel en OpenJDK:

```sh
mkdir -p /tmp/java-preview-classes
javac --release 8 -d /tmp/java-preview-classes laboratorio/fixtures/JavaPreviewImage.java
jar cfe /tmp/JavaPreviewImage.jar JavaPreviewImage -C /tmp/java-preview-classes JavaPreviewImage.class
java -Djava.awt.headless=true -jar /tmp/JavaPreviewImage.jar
```

El [ejemplo de rectángulos](fixtures/JavaPreviewRect.java) también funciona
con esta receta sustituyendo la clase por `JavaPreviewRect`. Usa un contexto
Graphics2D limitado a color opaco, rectángulo con recorte y cierre del contexto.

El mismo Java 8 de prueba puede usar **Usar pantalla X11 local**. El
Worker/Wasm ejecuta un cliente X11 reducido y un servidor virtual de la
misma sesión: el cliente envía solicitudes X11 y recibe eventos X11.
Canvas es la salida del servidor, no una conexión a un escritorio
externo. No necesita X.Org, un proxy WebSocket ni puertos. El modo
normal de Swing usa HTML y sigue siendo el predeterminado.

### Rutas hacia Java de escritorio y X11 general

- [OpenJDK y X.Org del anfitrión](x11-host/README.md): visor opcional en loopback,
  con ventanas y eventos de aplicaciones de escritorio reales.
- [Linux gráfico dentro de Chromium](linux-guest/README.md): prueba reproducible
  de X11 en una máquina invitada. Para lanzar JAR con OpenJDK, usa el modo
  de escritorio que se explica a continuación.

## Java de escritorio (Linux y OpenJDK dentro de Chromium)

En el laboratorio, abre **Java de escritorio**. Es un modo independiente de
**Consola Java (vista previa)** y **Abrir APK**. Requiere preparar los recursos
en el propio computador; no los descarga al abrir la página. Si faltan,
explica cómo habilitarlo y deja desactivado el botón **Abrir JAR**.

1. Prepara la distribución con `preparar.sh` como arriba.
2. Sigue la [receta de OpenJDK i386](openjdk-desktop/debian-i386/README.md) y
   [del JAR local](openjdk-desktop/debian-i386/LOCAL-JAR.md) para generar
   `vmlinuz`, `boot.gz` y `desktop.ext2` en modo `--local-jar-loader`.
   Usa los [recursos v86 fijados](linux-guest/README.md).
3. Instálalos en la carpeta de distribución (sin red ni Java del anfitrión
   al ejecutarlos en el navegador):

   ```sh
   python3 laboratorio/preparar-java-desktop.py /ruta/dist-apkc-lab \
       "$PINNED" "$tmp/vmlinuz" "$tmp/artifacts"
   python3 laboratorio/servir.py /ruta/dist-apkc-lab
   ```

El invitado utiliza Java 17 y X11 con Swing real, sin adaptador de red.
Elige manualmente un JAR **de confianza** de hasta 1 MiB con clase
principal; no se sube y no se guarda entre sesiones. Este modo usa 512
MiB de RAM virtual y el arranque inicial puede tardar varios minutos;
lee por rangos el disco local en lugar de transferirlo completo de golpe.
La interfaz experimental admite clics y teclas alfanuméricas/Enter, no
promete compatibilidad universal ni reemplaza la consola o el arnés X11.

## GitHub Pages

La rama `github-pages-preview` construye dos modos: vista previa Android (APK) y
la vista previa Java 8 (JAR) desde un mismo espacio. Cada modo conserva su
sesión al cambiar de pestaña o usar atrás/adelante; recargar la página vuelve
a iniciar las sesiones. Las rutas directas `android/` y `java/` siguen disponibles.
No publica un escritorio OpenJDK ni disco invitado.
El propietario habilita **Settings → Pages → Source → GitHub Actions** y, si el
entorno tiene restricciones de ramas, permite `github-pages-preview`. Un nuevo
commit en esa rama con `[deploy-pages]` en el mensaje despliega el artefacto.
Los demás pushes solo lo construyen. La salida vive bajo el prefijo del repo,
usa un service worker limitado a este proyecto y no incluye APK/JAR de usuarios,
SDK, imágenes Linux ni recortes de pantalla de terceros.

Para comprobar un artefacto ya construido, usa
`python3 laboratorio/pages/smoke.py DIST/apkc-emulador APK_DE_PRUEBA JAR_DE_PRUEBA`
con Playwright y Chromium. El APK Contador de prueba necesita clases DEX y
pinta «Pulsos: 0» junto a «PULSAR»; el JAR ejecutable Java 8
imprime `PAGES_JAVA_OK`. El arnés no sirve estos dos archivos desde el sitio.
Comprueba el mismo contador Android con OPFS tras cambiar de modo, la salida
real de Java y el alcance del service worker
sin agregar cabeceras manuales al servidor. Usa archivos de confianza: OPFS y
los permisos del navegador pertenecen al origen, no a cada sitio de proyectos
que comparta ese origen.

### Controles Android de la vista independiente

- **Apagar / Encender** termina el worker y vacía el lienzo. Encender vuelve a abrir la última APK correcta, sin reanudar la actividad anterior. No borra los archivos virtuales ni la APK de la biblioteca.
- **Reiniciar** inicia la APK activa desde `onCreate` sin abrir otro archivo. **Usar última APK** también funciona después de recargar si la APK pasó a la biblioteca; el navegador recuerda su huella SHA-256. Si la biblioteca no estaba disponible, la última APK solo dura lo que dure la página.
- **Pantalla completa** conserva los controles y la misma sesión. Si el navegador niega el modo nativo, expande la vista dentro de la página. **⋮** agrupa el registro y el permiso de almacenamiento virtual; no pide acceso al almacenamiento del equipo.

**Tamaño del marco** cambia la proporción de la vista sin reiniciar ni cambiar los dp internos de Android. El panel **Permisos simulados** solo concede o revoca los permisos de almacenamiento compatibles que declara la APK; no otorga acceso al navegador, a Android real ni al equipo. La opción **Idioma de la app** se aplica en el siguiente arranque; no cambia el idioma del sitio. Cambiar los dp internos de Android sigue siendo un trabajo aparte. Hot Reload y el intercambio de DEX son flujos diferentes: dependen de artefactos locales y del protocolo de sesión, y no se ofrecen aquí como botones sin un resultado comprobable.
