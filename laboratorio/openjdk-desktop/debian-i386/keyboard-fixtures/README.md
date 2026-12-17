# Teclas reales del escritorio Java

El arnés abre un JAR local desde `Java de escritorio` y envía `apkcproof` una sola vez por el formulario. Comprueba exactamente una orden `T` en la UART de la VM. No usa la máquina anfitriona para ejecutar el JAR, y verifica el montaje de solo lectura, el usuario no privilegiado, el hash y la ausencia de NIC.

`KeyboardProbe` pinta verde solo si su campo real recibió el texto completo y observó un evento de pulsar, escribir y soltar (en ese orden) para cada carácter. Las cadenas de eventos también son visibles, para distinguir una sola tecla sostenida de nueve pulsaciones reales. En Rune, un JAR externo distinto y sin cambios, se cotejan los caracteres pintados por el editor (requiere Tesseract).

Prepara la distribución y los recursos locales con la receta superior. En un directorio privado que contiene esa distribución como `dist/`, construye la prueba con un JDK 17:

```sh
javac --release 17 -d /ruta/privada/clases KeyboardProbe.java
jar --create --file /ruta/privada/keyboard.jar --main-class KeyboardProbe -C /ruta/privada/clases .
CHROME=/ruta/al/chromium node probar-teclado.cjs /ruta/privada /ruta/servir.py keyboard base
```

Para el control de terceros usa el asset original `rune.jar` de la [publicación Rune 1.0.5](https://github.com/gungwald/rune/releases/tag/1.0.5). Colócalo fuera del repositorio como `/ruta/privada/rune-1.0.5.jar` (el arnés verifica el SHA-256 conocido), y sustituye `keyboard` por `rune` en la orden. El arnés no descarga nada. Chromium y Playwright deben estar instalados.

### Rune: abrir una pestaña y diagnosticar el foco

```sh
CHROME=/ruta/al/chromium node probar-rune-pestanas.cjs /ruta/privada /ruta/servir.py /ruta/privada/rune-1.0.5.jar
```

El caso normal comprueba el puntero y las dos pestañas con capturas reales. Con `--verify-writing`, el arnés espera además que el campo de la segunda pestaña dibuje el cursor de texto después del clic, no solo que aparezca su título. Luego envía exactamente un `T` y comprueba visualmente el texto. En la ejecución de referencia el cursor se vio después de 9 s y el texto exacto en el 15.º cuadro de comprobación; el antiguo límite de 12 cuadros no era suficiente para ese caso. La prueba no demuestra que esperar al cursor sea necesario ni explica toda la latencia.

Con `--diagnose-tab-retention` se verifica que la primera pestaña quede activa y vacía y que, tras volver a la segunda, siga visible el mismo texto, sin reenviarlo. La selección se verifica por los píxeles del tab activo, no por el mero número de cuadros. En una pasada real el texto se vio a los 48.5 s, el primer cambio a los 52.5 s y el regreso a la segunda pestaña a los 62.9 s; cada comprobación queda acotada por 90 s. El caso termina pulsando «Cerrar sesión». Son mediciones de esta sesión, no una garantía de rendimiento; no se prueba guardado en disco ni persistencia tras reiniciar.

### Segunda aplicación gráfica pública: ImageJ 1.36b

Obtén `ij136b.jar` del [archivo oficial de ImageJ](https://imagej.net/ij/download/jars/) y consérvalo fuera del repositorio. El arnés verifica el SHA-256 `28dad2da5c0231beb7bcba050050f4458a9e0ea8b1d3981e8cc609f053233b26`. ImageJ usa AWT para esta ventana. No lo ejecutes en el anfitrión para esta prueba.

```sh
CHROME=/ruta/al/chromium node probar-imagej.cjs /ruta/privada /ruta/servir.py /ruta/privada/ij136b.jar
```

En una pasada real, el JAR original abrió su ventana, descartó el aviso por falta de plugins y, en **File → New**, aceptó 64×64 y el relleno negro para una imagen de 8 bits. Pulsar **OK** abrió la ventana de la imagen y los 4096 píxeles medidos dentro del borde fueron RGB(0,0,0). El subtítulo del programa recorta el tipo al dibujar la ventana de 64 píxeles de ancho, así que se comprueba el tipo en el diálogo antes de crearla, no en el subtítulo truncado.

`--invert` también verifica que el menú real de AWT muestre **Edit → Invert**, activa ese elemento con el puntero y confirma que los mismos 4096 píxeles cambien de negro puro a blanco puro. La ejecución de referencia completó el cierre de sesión (la VM quedó nula) y salió con código cero. El menú tardó aproximadamente 99 segundos en aparecer en esa ejecución; el resultado demuestra la operación, no buen rendimiento ni compatibilidad de todas las funciones de ImageJ.

Con `--mobile-histogram`, usa un huésped 640×480 servido desde
`WORK/dist` y Chromium con pantalla táctil emulada de 390×844.
El arnés toca **Analyze → Histogram** y exige que aparezcan los controles
List, Copy y Log junto con el recuento 4096, la media 0 y la moda 0
(4096 ocurrencias). Sin pulsar la opción, el menú no contiene esas
estadísticas. La [documentación de Histogram](https://imagej.net/ij/docs/menus/analyze.html#hist)
describe el cálculo. En la pasada de referencia se observaron las cifras
exactas en la ventana original; el recorte no incluía el título y el
criterio inicial que lo exigía no llegó a completar el cierre de sesión.
No se probó exportar el histograma ni ejecutar en un teléfono físico.

Con `--mobile-edit-fields`, el diálogo AWT debe comenzar con ancho 200 y
alto 400. El arnés toca la ventana y envía dos valores distintos con el
control de texto: ancho **73** y alto **41**. En la ejecución de
referencia se observaron ambos valores en sus recortes reales; un
recuento posterior con Tesseract limitado a dígitos leyó 73 y 41, incluso
cuando el OCR general interpretó el cursor como una barra. Esta prueba
se limita a los campos; no pulsa **OK**, no crea la imagen ni verifica
el histograma para esas dimensiones.

Con `--mobile-edit-image`, el mismo caso elige relleno negro y pulsa
**OK**. En la prueba con ImageJ original, la ventana mostró **73×41**
y las capturas posteriores dieron exactamente 2 993 píxeles negros
dentro del borde. Antes de crearla, el recorte también podía ser negro,
pero carecía del borde. La prueba toma como evidencia el área y el
borde, no solo el subtítulo que el OCR corta. No se verificó el
histograma de ese tamaño.

Una repetición con Chromium táctil y el invitado sin NIC mostró
`73x41 pixels` y los mismos 2 993 píxeles negros después de pulsar
**OK**. El borde apareció en las coordenadas anteriores, pero blanco
y negro en lugar de dos tonos grises. El arnés admite ambos relieves
sin aceptar el fondo negro: los cuadros anterior al clic y anterior
al dibujo se rechazaron. En esta comprobación no se abrió el histograma.

Con `--mobile-roi`, el mismo arnés usa Chromium con pantalla táctil
emulada de 390×844. Toca el aviso, el menú y el diálogo AWT, crea
el lienzo negro de 64×64 y arrastra sobre él para seleccionar una
región. La pasada verificada registró ocho entradas con
`pointerType=touch`, y para el arrastre salieron exactamente
`P 1 20 123`, `M 38 142` y `R 1 55 160`. La ventana del invitado
dibujó el contorno correspondiente, con 128 píxeles visibles de
selección y el centro negro. No se ejecutó el JAR en el anfitrión.
Se mantuvieron las comprobaciones de hash, UID no privilegiado,
disco óptico de solo lectura, ausencia de NIC y cierre de sesión.
Esto verifica una interacción táctil con AWT en Chromium emulado,
no un teléfono físico, otros gestos o todas las aplicaciones AWT.

`probar-imagej.cjs --mobile-histogram-list` (último argumento) pulsa
`List` en el histograma de 64×64 de ImageJ 1.36b. El verificador
posicional (Python, Pillow y Tesseract) localiza los encabezados
`Value` y `Count` y lee cada celda por separado: bin 0 = 4096 y
bins 1 a 5 = 0. En cuatro capturas reales de Chromium táctil e
invitado OpenJDK sin NIC coincidieron los seis valores. Dos cuadros
anteriores, una columna sin encabezado y controles con conteos o
índices incorrectos se rechazaron. Se verificaron capturas históricas;
no se repitió el arranque completo ni se comprobó el cierre normal.

En una segunda pasada nueva con `734cf14`, Chromium táctil de 390×844
abrió el JAR original en el invitado OpenJDK sin red. Después de crear
la imagen negra de 64×64, **Analyze → Histogram → List** produjo esos
seis conteos. En esa misma pasada se rechazaron dos cuadros anteriores
a la tabla y la sesión cerró normalmente. El guion salió con código
cero y la suma SHA-256 del disco inmutable no cambió.

Se puede verificar localmente el recorte PNG de escala 6× de esta prueba
con `python3 verify-imagej-histogram-list.py /ruta/captura.png`. No se
incluyen capturas ni binarios en el repositorio. Es evidencia de la
imagen negra de 64×64, no del histograma de 73×41.

La opción `--mobile-measure-c1` de `probar-imagej.cjs` usa el disco
preparado fijado para C1 y el JAR ImageJ 1.36b original, sin auxiliar.
Sobre una imagen negra 64 × 64, pulsar **Ctrl + letra** con **m**
desde la interfaz táctil envía un solo Ctrl+M. La ventana de
resultados de ImageJ mostró Área 4096 y media, mínimo y máximo 0.
El cuadro previo no tenía la tabla. El predicado estricto se comprobó
con un recorte de esos cuadros reales. No se repitió el arranque
con el recorte ni se comprobó el cierre normal del invitado.
