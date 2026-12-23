# APKC Emulador: Java SE experimental

Esta modalidad ejecuta JARs Java 8 sin Android en la [vista de navegador
del laboratorio](../laboratorio/README.md#consola-java-vista-previa) o
en una [ventana X11 nativa](cmd/jar-x11/README.md). Ambas son opciones
independientes. El modo Android, APKC Web y Studio no se modifican.

`InspectJar` valida la entrada declarada; no ejecuta el programa.
`RunConsole`, `RunPreview` y `StartSwing` ejecutan perfiles acotados,
no todas las API de una JVM de escritorio. Usa la biblioteca estándar de Go.

```sh
cd javase
go test ./...
go run -buildvcs=false ./cmd/jar-inspect ejemplo.jar
GOOS=js GOARCH=wasm go test -exec "$(go env GOROOT)/lib/wasm/go_js_wasm_exec" ./...
```

La salida describe la clase declarada en el manifiesto, la versión y la
longitud de su método de entrada. Se puede reutilizar `InspectJar` desde
un adaptador en el laboratorio sin conceder al invitado archivos, red ni JNI.

Perfil experimental: Java 8 exacto (52.0), nombres de entrada ASCII y
`public static void main(String[])` concreto declarado directamente en la
clase indicada. El lector valida límites de archivo, entradas, manifiesto
y clase; detecta rutas ambiguas y duplicadas; rechaza JAR modulares,
multiversión o con un Class-Path externo. La suma descomprimida que se
declara no puede superar 16 MiB, y solo se leen e inspeccionan los bytes
limitados del manifiesto y de la clase seleccionada.

No verifica firmas digitales, tipos, instrucciones, dependencias, flujo
del programa ni todas las referencias de la clase. Aceptar un JAR
**no** equivale a afirmar que se puede ejecutar.


## Ejecutar el subconjunto de consola

```sh
go run -buildvcs=false ./cmd/jar-run ejemplo.jar
```

`RunConsole` interpreta directamente las instrucciones de la clase; no hay
APK, DEX, invocaciones Java externas ni acceso del invitado a archivos, red o
JNI. El comando solo abre el JAR solicitado. El perfil ejecuta un `main` sin
inicialización ni campos de usuario, herencia distinta de Object, interfaces
ni manejadores de excepciones. Admite enteros JVM de 32 bits (constantes,
locales, suma, resta, multiplicación e incremento), saltos y comparaciones,
constantes de texto ASCII, y un conjunto explícito de métodos simulados:
`StringBuilder` vacío, `append(int|String)`, `toString()` y
`System.out.println(int|String)`. Los argumentos existen pero todavía no se
pueden leer. No se verifica todo el classfile al estilo de una JVM completa.

Los límites incluyen 8 KiB de código, 128 locales y operandos por separado,
100 000 instrucciones y 64 KiB de texto. La salida queda retenida hasta el
retorno correcto; una operación, referencia o forma no admitida no devuelve
un resultado parcial. El mismo motor funciona en un Worker del navegador, sin enviar el JAR al servidor.

### Experimental browser image

`RunPreview` adds one exact `java.awt.image.BufferedImage(width, height, TYPE_INT_RGB)`
construction (1–128 pixels per side) and pixel `setRGB(int,int,int)` /
`getRGB(int,int)`. Alpha is discarded on writes; reads and the RGBA result are
opaque. The image starts black. Unsupported types, allocations, APIs and
out-of-bounds pixels fail the whole run without publishing text or image.
This image profile renders to Canvas in the browser or to a native X11
window through `jar-x11`. It does not load JNI.

The same image can open one `createGraphics()` context. The only operations
are `setColor(new Color(int))`, `fillRect(int,int,int,int)` and `dispose()`.
An explicit opaque color is required before drawing (the high input byte is
ignored), and the context must be disposed before returning from main.
Rectangles clip to the image; non-positive dimensions draw nothing.
Arguments are limited to signed 16-bit values, with per-run limits on
colors and total pixels painted. Transforms, strokes, compositing/alpha,
text, windows and all other Graphics2D operations are outside the profile.

### Vista previa Swing

El laboratorio acepta un perfil pequeño de Java 8: un `JFrame` con título y
un `JButton`, usando `add` y `pack` o un `setSize` acotado. El botón puede
registrar un único `ActionListener` con una referencia a un método estático
de la misma clase (`ActionEvent → void`) sin capturas. El navegador dibuja
controles accesibles en HTML, y el intérprete ejecuta el bytecode invitado
al recibir el clic. El texto puede leerse y cambiar desde el método. Si falla
el callback, no se publica su estado parcial. Se conserva la instancia
entre clics; cerrar o ejecutar otro JAR termina el Worker anterior. También
admite la forma habitual `SwingUtilities.invokeLater(Clase::mostrar)` con un
método estático `void mostrar()` de la misma clase, sin capturas. El arranque
se despacha después de `main` y antes de aceptar clics. Dentro de esa tarea
y del callback, `isEventDispatchThread()` devuelve `true`; en `main` devuelve
`false`. Solo hay una tarea inicial: no es una cola AWT de uso general.
El único acceso del Worker es a los archivos de arranque del mismo origen;
los JAR y sus resultados no salen del navegador.

No es el Swing completo ni corre librerías Java de escritorio reales en
Wasm: sin hilos Java ni EDT completo, otros widgets, diálogos, layouts, acceso a
propiedades del sistema ni JNI. Los métodos y constantes no cubiertos
se rechazan al ejecutarse. El aspecto visual es del navegador, no del
Look & Feel instalado en otra máquina.

Prueba de navegador real, desde la raíz del repositorio (JDK con `javac` y
`jar`, Playwright instalado y ruta a Chrome/Chromium en `CHROME`):

```sh
lab=$(mktemp -d)
javac --release 8 -d "$lab" laboratorio/fixtures/JavaPreviewSwing*.java
(cd "$lab" && jar cfe swing.jar JavaPreviewSwing JavaPreviewSwing.class)
(cd "$lab" && jar cfe reject.jar JavaPreviewSwingReject JavaPreviewSwingReject.class)
(cd "$lab" && jar cfe edt.jar JavaPreviewSwingEdt JavaPreviewSwingEdt.class)
(cd "$lab" && jar cfe edt-reject.jar JavaPreviewSwingEdtReject JavaPreviewSwingEdtReject.class)
java -Djava.awt.headless=true -cp "$lab" JavaPreviewSwingReference
java -Djava.awt.headless=true -cp "$lab" JavaPreviewSwingEdtReference
sh laboratorio/preparar-java.sh "$lab/dist"
node laboratorio/fixtures/prueba-java-swing-chrome.cjs \
  "$lab/dist" "$CHROME" "$lab/swing.jar" "$lab/reject.jar" "" "" "$lab/edt.jar" "$lab/edt-reject.jar"
```

El oráculo OpenJDK imprime `Pulsa!`, `Pulsa!!` y `Pulsa!!!`, el mismo texto
que el navegador muestra en los tres clics. Para probar el mismo JAR en una
ventana de X.Org con ratón y teclado, consulta [la prueba X11](cmd/jar-x11/README.md#swing-en-una-ventana-x11-real).
El caso negativo prueba un
callback que primero cambia el texto y después intenta leer una propiedad
no soportada: la ventana se cierra sin mostrar el estado incompleto.

La prueba de `invokeLater` compara `En EDT`, `En EDT!` y `En EDT!!`
con el botón Swing en el EDT real de OpenJDK. El caso negativo usa una
lambda con captura y no abre ninguna ventana. Con un OpenJDK de escritorio
y un display X11, puede ejecutarse el mismo oráculo sin
`-Djava.awt.headless=true` para arrancar también su JFrame real.

### Pantalla X11 experimental en el navegador

Marca **Usar pantalla X11 local** para el mismo JAR Swing. Dentro del Worker,
el cliente y el servidor virtual intercambian paquetes binarios de X11 11.0:
inicio de sesión privado en memoria, `CreateWindow`, `ChangeProperty(WM_NAME)`,
`OpenFont(6x13)`, `CreateGC`, `MapWindow`, `ChangeGC`, `ClearArea`,
`PolyFillRectangle`, `ImageText8` y la respuesta `GetInputFocus`. Los clics y las
teclas Enter/Espacio recorren registros X11 de 32 bytes antes de invocar el
`ActionListener` del invitado. El servidor no conoce el JAR; solo expone al
Canvas la imagen lógica que decodificó. El texto se rasteriza con la fuente
monoespaciada del navegador y no se promete equivalencia visual con X.Org.

No hay sockets invitados, cookies externas, WebSocket, acceso a displays
locales/remotos ni extensión X11. Es un subconjunto privado con una sola
ventana y un botón ASCII, **no X.Org en Wasm ni soporte para cualquier
aplicación X11**. La opción [X11 nativa](cmd/jar-x11/README.md) sí conecta a
un servidor X real, mediante una autorización explícita en loopback.

Pruebas: `cd javase && go test ./...` valida vectores binarios escritos a
mano y rechazos acotados. Con los JAR compilados arriba:

```sh
node laboratorio/fixtures/prueba-java-x11-chrome.cjs \
  "$lab/dist" "$CHROME" "$lab/swing.jar" "$lab/reject.jar" "" "" "$lab/edt.jar"
```

La sonda comprueba solicitudes X11, cambios de píxeles por clic y tecla,
foco, arrastre fuera, reinicio y un callback fallido; no abre WebSocket ni
hace peticiones fuera de los archivos locales de arranque.

### Una casilla de verificación Swing

Además de la ventana de un botón, la vista Java 8 admite alternativamente
un `JFrame` con un único `JCheckBox(String)` o
`JCheckBox(String,boolean)`. Tiene `getText`, `setText`,
`isSelected`, `setSelected` y un `ActionListener` opcional de la
misma clase, con las restricciones anteriores sobre referencias a
método estático, EDT y presupuesto. No se admite combinar un botón y
una casilla, ni el modelo completo de Swing, grupos, otros listeners,
widgets o layouts compuestos.

El clic o Espacio cambia primero la selección y después ejecuta el
listener, igual que el modelo Swing. `setSelected` no invoca por sí
mismo un ActionListener. Si el callback falla, ni la selección ni el
texto de su borrador se publican. Sin listener, la casilla se puede
seleccionar igualmente. No se cambia el comportamiento de JButton.
La vista HTML usa un input checkbox con etiqueta y estado confirmado
por el invitado; la vista X11 privada muestra `[ ]` o `[x]` delante
del texto mediante el mismo protocolo de pintura y expone semántica de
casilla a tecnologías de asistencia. Enter no activa una casilla.
Esto no implementa el toolkit completo de Swing ni X.Org dentro de
Wasm. No agrega acceso de Java a archivos del anfitrión, red o JNI.

Prueba reproducible con JDK 17 (compila bytecode Java 8), Go y Chromium:

```sh
lab=$(mktemp -d)
javac --release 8 -d "$lab" laboratorio/fixtures/JavaPreviewCheckbox*.java
java -Djava.awt.headless=true -cp "$lab" JavaPreviewCheckboxReference
for name in JavaPreviewCheckbox JavaPreviewCheckboxPlain JavaPreviewCheckboxRollback; do
  jar cfe "$lab/$name.jar" "$name" -C "$lab" "$name.class"
done
sh laboratorio/preparar-java.sh "$lab/dist"
node laboratorio/fixtures/prueba-java-checkbox-chrome.cjs "$lab/dist" "$CHROME" \
  "$lab/JavaPreviewCheckbox.jar" "$lab/JavaPreviewCheckboxPlain.jar" "$lab/JavaPreviewCheckboxRollback.jar"
```

El oráculo OpenJDK usa un control Swing real sin abrir ninguna ventana:
imprime `true:Activado`, `false:Desactivado`, `true:Activado`.
La comprobación de navegador usa el JAR local original en el nuevo
Wasm y compara ese estado, la casilla sin listener, la activación por
Espacio y el rechazo sin publicar cambios parciales. Se ejecuta en
escritorio y viewport táctil, tanto en HTML como en X11 privado.

Para validar de forma determinista que la activación HTML no publica un
estado prematuro mientras espera al Worker, sin compilar Go, usa:

```sh
node laboratorio/fixtures/prueba-java-checkbox-transaccion.cjs laboratorio "$CHROME"
```

Ese test usa un Worker simulado deliberadamente lento y comprueba que una
segunda pulsación no se encola, que la casilla conserva su selección y
foco y que sólo la respuesta confirmada cambia el valor.

### JSlider horizontal acotado (HTML y X11 privado)

El perfil Java Preview admite un único JFrame con un JSlider horizontal:
constructores sin argumentos, mínimo/máximo y mínimo/máximo/valor (rango
entero de amplitud hasta 2³¹−1). Incluye consulta de mínimo, máximo, valor,
`getValueIsAdjusting()` (false: se confirman cambios completos), `setValue`
con saturación y un ChangeListener sin capturas. Los cambios del usuario
ejecutan el listener en el EDT modelado; las notificaciones síncronas
anidadas tienen un límite de ocho en la misma transacción. Si se agota o
falla el bytecode, no se publica ningún valor parcialmente modificado.
No es Swing completo: no incluye el modelo de arrastre continuo, orientación
vertical, etiquetas o ticks. En X11 privado, el track y el thumb se pintan con
rectángulos del protocolo, el puntero confirma al soltar y las flechas
izquierda/derecha e Inicio/Fin se procesan como registros X11 de eventos.
No se ofrece este control en el cliente X11 externo.

Pruebas reproducibles (JDK 17, Go 1.24, Chromium con Playwright):

```sh
lab=$(mktemp -d)
javac --release 8 -d "$lab" laboratorio/fixtures/JavaPreviewSlider*.java
java -Djava.awt.headless=true -cp "$lab" JavaPreviewSliderReference
for name in JavaPreviewSlider JavaPreviewSliderRollback; do
  jar cfe "$lab/$name.jar" "$name" -C "$lab" "$name.class"
done
(cd javase && APKC_SLIDER_JARS="$lab" go test ./...)
sh laboratorio/preparar-java.sh "$lab/dist"
node laboratorio/fixtures/prueba-java-slider-chrome.cjs "$lab/dist" "$CHROME" \
  "$lab/JavaPreviewSlider.jar" "$lab/JavaPreviewSliderRollback.jar"
```

El oráculo OpenJDK imprime valor y número acumulado de notificaciones:
30:1, 80:3, 80:3, 79:4, 10:6, 10:6. Los tests de Go comparan los valores
de los JARs, la saturación y la reversión ante recursión. Chromium prueba
la interacción real con el motor Wasm en escritorio y viewport táctil,
incluido el foco de teclado y el perfil X11 privado.

### JTextField (una línea, HTML y X11 privado local)

Un JFrame con un JTextField acepta los constructores sin argumentos, texto,
columnas, texto/columnas (0–80); `getText()`, `setText(String)` y
`getColumns()`. El texto Unicode está limitado a 160 bytes UTF-8, sin
controles ni saltos de línea. Editar sin Enter no llama al ActionListener;
Enter confirma una edición y ejecuta el listener sin capturas en el EDT
modelado. El comando del ActionEvent conserva el texto al iniciar el evento,
aunque el listener cambie el campo. Si el bytecode es rechazado, no se
confirma ningún cambio parcial. La presentación HTML conserva el mismo
elemento de entrada y el foco; el controlador espera la respuesta del Worker.
El perfil X11 privado dibuja el borde e interior vía rectángulos del
protocolo y confirma con la barrera del servidor. El mismo control HTML
accesible se ancla al interior decodificado para preservar caret, selección,
entrada UTF-8 e IME del navegador. Este puente de texto local es explícito:
no es XIM, no codifica Unicode falsamente como ImageText8, no tiene sockets,
y no inyecta teclas al anfitrión. Enter enfocado genera un par KeyPress/
KeyRelease X11 antes de la transacción Java; otros gestos del canvas no
duplican la acción. La edición ordinaria requiere foco, se confirma al
cambiar/salir y no dispara listener. Enter durante composición o repetición
no se entrega como acción Java. El X11 externo aún rechaza este control.
No se promete DocumentListener, múltiples componentes, IME dentro de Java
ni Swing completo.

```sh
lab=$(mktemp -d)
javac --release 8 -d "$lab" laboratorio/fixtures/JavaPreviewTextField*.java
java -Djava.awt.headless=true -cp "$lab" JavaPreviewTextFieldReference
for name in JavaPreviewTextField JavaPreviewTextFieldPlain JavaPreviewTextFieldRollback; do
  jar cfe "$lab/$name.jar" "$name" -C "$lab" "$name.class"
done
(cd javase && APKC_TEXTFIELD_JARS="$lab" go test ./...)
sh laboratorio/preparar-java.sh "$lab/dist"
node laboratorio/fixtures/prueba-java-textfield-chrome.cjs "$lab/dist" "$CHROME" \
  "$lab/JavaPreviewTextField.jar" "$lab/JavaPreviewTextFieldPlain.jar" "$lab/JavaPreviewTextFieldRollback.jar"
```

### JComboBox de cadenas (HTML y X11 privado local)

La regla JVM `java/lang/String.equals(Ljava/lang/Object;)Z` se comparte
entre los perfiles: compara valores String y devuelve false frente a otra
referencia modelada; rechaza operandos primitivos. El cast a String también
usa el tipo del operando, no el nombre de la aplicación. El modelo aún no
representa objetos null ni todas las operaciones de String.

El perfil acotado admite un JFrame con un JComboBox no editable:
constructor sin argumentos, hasta 16 opciones String de una línea (160 bytes
UTF-8 por opción), `addItem` antes del listener y de adjuntar el control,
`getItemCount`, `getSelectedIndex`, `setSelectedIndex`, y lectura de
`getSelectedItem`/`getItemAt` cuando existe el elemento. El estado vacío
tiene índice −1; se puede quitar la selección por código. No se modelan
objetos arbitrarios, null devuelto por una lectura sin selección, edición,
renderizadores ni cambios del modelo después de adjuntarlo. Se admite un
ActionListener estático sin capturas. La selección del usuario se confirma
tras ejecutar bytecode; un fallo revierte el cambio. `setSelectedIndex`
programático vuelve a notificar incluso el mismo índice, pero un cambio
anidado dentro del ActionListener cambia el modelo sin notificación
recursiva. Cadenas repetidas devuelven el primer índice igual, tal como
OpenJDK. El selector nativo conserva foco y no publica valores especulativos.
En X11 privado, los rectángulos y la barrera del protocolo dibujan el
interior; el select nativo se ancla a esa geometría decodificada. El popup
y las etiquetas Unicode pertenecen al compositor local del navegador;
el cambio de selección completado viaja por un puente explícito de índice
acotado y solo con foco. No se inventan registros X11 de rueda, ratón o
teclado para una selección del picker. Gestos crudos del canvas y una
selección del mismo índice son no-op de usuario; un setSelectedIndex
programático en Java sí puede notificar. La frontera de modelo admite UTF-8 y el cargador de literales JVM decodifica
modified UTF-8; se conservan los límites de texto de cada control.
No se afirma XIM ni compatibilidad
con un servidor X.Org externo, que todavía rechaza este control.

```sh
lab=$(mktemp -d)
javac --release 8 -d "$lab" laboratorio/fixtures/JavaPreviewCombo*.java
java -Djava.awt.headless=true -cp "$lab" JavaPreviewComboReference
for name in JavaPreviewCombo JavaPreviewComboPlain JavaPreviewComboRollback JavaPreviewComboUnicode; do
  jar cfe "$lab/$name.jar" "$name" -C "$lab" "$name.class"
done
(cd javase && APKC_COMBO_JARS="$lab" go test ./...)
sh laboratorio/preparar-java.sh "$lab/dist"
node laboratorio/fixtures/prueba-java-combo-chrome.cjs "$lab/dist" "$CHROME" \
  "$lab/JavaPreviewCombo.jar" "$lab/JavaPreviewComboPlain.jar" "$lab/JavaPreviewComboRollback.jar" "$lab/JavaPreviewComboUnicode.jar"
```

### Literales String de clase (modified UTF-8)

LDC/LDC_W CONSTANT_String decodifican el modified UTF-8 de
CONSTANT_Utf8 (JVMS 4.4.7) en UTF-8 escalar del modelo: ASCII, NUL codificado
como C0 80, BMP y pares surrogate válidos. El NUL y los caracteres Unicode
son datos de texto, sin cambio de las políticas de cada componente; por
ejemplo, JTextField/JComboBox siguen limitando longitud y controles y el
ImageText8 X11 conserva su frontera ASCII. Los símbolos y nombres de
clase/manifest siguen las restricciones anteriores. Un literal malformado
(p. ej. NUL crudo, secuencia demasiado larga o UTF-8 de cuatro bytes en el
classfile) se rechaza al cargarlo, sin publicar salida parcial. Java permite
surrogates solitarios en un String UTF-16; el modelo escalar aún no los
representa sin pérdida, por tanto los rechaza explícitamente en vez de
sustituirlos con un carácter distinto. No es un verificador de todo el
classfile ni amplía las APIs de acceso al sistema.

```sh
lab=$(mktemp -d)
javac --release 8 -encoding UTF-8 -d "$lab" laboratorio/fixtures/JavaPreviewModifiedUTF8*.java
java -Dfile.encoding=UTF-8 -cp "$lab" JavaPreviewModifiedUTF8 >"$lab/jdk-valid.bin"
for name in JavaPreviewModifiedUTF8 JavaPreviewModifiedUTF8Surrogate; do
  jar cfe "$lab/$name.jar" "$name" -C "$lab" "$name.class"
done
python3 laboratorio/fixtures/mutate-mutf8-fixture.py "$lab/JavaPreviewModifiedUTF8Malformed.class" "$lab"
(cd javase && APKC_MUTF8_JARS="$lab" go test ./...)
sh laboratorio/preparar-java.sh "$lab/dist"
node laboratorio/fixtures/prueba-java-mutf8-chrome.cjs "$lab/dist" "$CHROME" "$lab"
```

### JList de cadenas, selección simple (HTML y X11 privado del navegador)

El mismo perfil Java SE acotado permite un `JList<String>` con constructor
`JList(new String[]{...})`, hasta 16 cadenas válidas, y selección explícita
`ListSelectionModel.SINGLE_SELECTION` antes de adjuntar a JFrame. Solo una
matriz String de inicialización por ejecución, sin elementos null, y sin
mutaciones posteriores a la construcción. No hay soporte general de arrays,
ListModel, renderer personalizado, selección múltiple ni JScrollPane. No hay soporte de servidor X.Org externo: el cliente jar-x11 externo sigue rechazando JList.
HTML y el compositor X11 privado presentan filas visibles, con desplazamiento nativo del navegador, y no deduplican cadenas iguales.

Los métodos getSelectedIndex, getSelectedValue (solo selección no nula),
setSelectedIndex, clearSelection y un ListSelectionListener sin captura forman
el contrato. La re-selección del mismo índice no dispara evento; los índices
duplicados siguen siendo distintos. El rango del evento refleja selección
anterior y nueva: clearSelection conserva el anchor previo, como OpenJDK.
getValueIsAdjusting devuelve false para las transacciones completas; se
comprueban getSource, getFirstIndex, getLastIndex y ejecución EDT. La vista
solo publica una transacción completada; un callback rechazado revierte la
selección. No se modelan gestos de ajuste intermedio, null de retorno ni
excepciones Java completas.

En X11 privado, la geometría de la lista se deriva de los rectángulos reales
decodificados por el compositor (ventana packed más alta que JComboBox, hasta
ocho filas visibles). Los rótulos UTF-8, el foco y la selección visible los
presenta el listbox nativo, no ImageText8 ni una ventana/picker externo. Una
selección completa por teclado/toque lleva solo el índice al VM mediante un
puente local enfocado: no inventa paquetes input X11. Los gestos del canvas,
selección fuera de foco y re-selección son no-op; una transacción rechazada
no repinta ni compromete el estado. Ventanas explícitas menores de 64 dp
de alto quedan fuera del perfil X11 JList.
