# Dirección declarada en texto Android (alcance parcial)

El modelo APK publica los enums de `layoutDirection`, `textDirection` y
`textAlignment` declarados en AXML/estilo y los cambios que deja el huésped.
No presenta `firstStrong`, `anyRtl` o `locale` como una dirección resuelta.
La vista de Diseño entrega las mismas declaraciones cuando están en el XML
(incluido un prefijo vinculado al espacio Android). El árbol compartido hereda
cada política independientemente.

AOSP distingue dos ejes en
[TextView.getLayoutAlignment](https://android.googlesource.com/platform/frameworks/base/+/24aba4b/core/java/android/widget/TextView.java):
`viewStart/viewEnd` se resuelven respecto de la dirección de la vista;
`textStart/textEnd` y `Gravity.START/END` respecto de la dirección del párrafo.
Sólo se alinean los segundos cuando el párrafo fue declarado explícitamente
LTR/RTL; el navegador recibe esa dirección, pero no se afirma equivalencia
de shaping o bidi de Android. `left/right/center` siguen siendo físicos.

El manifiesto APK publica `soporteRTL`; cuando es falso, las declaraciones de
dirección/alineación se conservan como datos, sin cambiar la pintura respecto
del modo compatible. Véase [View.resolveTextAlignment](https://android.googlesource.com/platform/frameworks/base/+/3552312/core/java/android/view/View.java).
El editor puede pasar el XML de `AndroidManifest.xml` como opción
`manifiesto` a `modeloDeLayout`. El helper exportado
`soporteRTLDeManifiesto` interpreta sólo atributos del namespace Android,
`supportsRtl` y target/min SDK numéricos. Sin opt-in el modo es compatible;
sin manifiesto legible/ante un conflicto o referencia no resuelta, se
conserva el modo compatible provisional y se marca
`soporteRTLDesconocido` para que el host avise. El editor independiente
que no pasa la opción sigue siendo una vista exploratoria de la declaración
del layout, no un resultado ejecutado.

## Padding relativo declarado

Para nodos con dirección LTR/RTL explícita o heredada conocida y al menos
un `paddingStart/End` resoluble, se conserva la declaración hasta medir el
árbol. La prioridad física se toma del constructor de
[View](https://android.googlesource.com/platform/frameworks/base/+/refs/heads/android13-gsi/core/java/android/view/View.java):
`padding` general, luego eje, luego lado físico. `resolvePadding`
aplica inicio/fin sobre el lado correspondiente en una app compatible.
En modo compatible legacy un relativo sólo rellena el lateral físico LTR
si éste no se declaró. El cero es un valor declarado, no ausencia.
Los ids de estilo de los cuatro atributos relativos/eje se verificaron
contra `android.R.attr` del SDK 34.

**No es mirroring de Android completo:** el orden de contenedores,
`layout_marginStart/End`, la dirección `locale` y los nodos que no tienen
dirección de layout conocida conservan su aproximación anterior.
No se modifica la precedencia de nodos sin padding relativo, ni se
afirma resolución del padding de drawables o de `setPaddingRelative`
programático. Los cambios declarados del huésped se proyectan por ID,
o por árbol programático; no todos los getters de View están cubiertos.
No se extrapola a EditText, selección de texto o fuentes Android.

## Prueba reproducible

El fixture XML en `previewdirecciontexto_test.go` se compila a AXML dentro de
un APK sintético; no contiene DEX ni datos de terceros. Materializar los
`preview*.go` en Web según el inventario y ejecutar:

```sh
APKC_DIRECCION_MODELO=/tmp/direccion.json \
APKC_DIRECCION_MODELO_LEGACY=/tmp/direccion-legacy.json \
go test -run '^TestDireccionTexto' -count=1 .
node laboratorio/prueba-direccion-texto.mjs
node laboratorio/prueba-manifiesto-rtl.mjs
node laboratorio/prueba-relleno-relativo.mjs
CHROMIUM=/ruta/chromium node laboratorio/pages/test-direccion-texto.cjs \
  laboratorio /tmp/direccion.json /tmp/direccion-legacy.json
```

El último comando, desde la raíz del emulador, compara el XML real con
el modelo AXML real y un manifiesto compatible/no compatible en Chromium de
escritorio y táctil. La validación no invoca un dispositivo Android.


El fixture `previewrellenorelativo_test.go` compara dos APK sintéticos
del mismo XML, compatibles y legacy, con nueve cajas; también comprueba
los ids reales de estilo. Tras materializar el mismo inventario:

```sh
APKC_RELLENO_MODELO=/tmp/relleno.json \
APKC_RELLENO_MODELO_LEGACY=/tmp/relleno-legacy.json \
go test -run '^TestRellenoRelativo' -count=1 .
CHROMIUM=/ruta/chromium node laboratorio/pages/test-relleno-relativo.cjs \
  laboratorio /tmp/relleno.json /tmp/relleno-legacy.json
```

## Margen relativo declarado

[MarginLayoutParams de AOSP](https://android.googlesource.com/platform/frameworks/base/+/master/core/java/android/view/ViewGroup.java)
no trata el margen como padding: si `layout_margin` es no negativo,
no lee inicio/fin. Sin ese valor general, cada eje no negativo tiene
prioridad sobre su pareja física. En una app con soporte RTL, si se
declara al menos un relativo, se usan ambos relativos por dirección;
el que falta queda a cero. En modo compatible, sólo se usa inicio/fin
(LTR) si el lateral físico correspondiente estaba ausente. El margen
puede ser cero explícito. [View.resolveLayoutParams](https://android.googlesource.com/platform/frameworks/base/+/master/core/java/android/view/View.java)
resuelve los parámetros por la dirección de esa vista, no por su texto.

Se aplica esta resolución en Diseño y el modelo APK a un nodo con
inicio/fin resoluble y dirección LTR/RTL declarada o heredada conocida.
El margen resuelto participa en la medida (incluyendo match_parent) y
posicionamiento físico existentes. No se invierte el orden de los hijos,
no se adivina la dirección de `locale`, no se cambia el comportamiento
anterior sin relativo y no se afirma paridad de márgenes escritos
programáticamente ni de todos los parámetros de todos los ViewGroups.

## LinearLayout horizontal declarado RTL

El recorrido de colocación horizontal sigue
[LinearLayout.layoutHorizontal](https://android.googlesource.com/platform/frameworks/base/+/master/core/java/android/widget/LinearLayout.java):
en RTL el índice de los hijos desciende mientras la posición física
aumenta. La gravedad de la fila resuelve START/END según su dirección;
el valor por defecto es START (también si falta el eje horizontal).
LEFT/RIGHT y CENTER siguen siendo absolutos. Se conserva el orden del
árbol XML/DEX, la medida de pesos en ese orden, los márgenes físicos
ya resueltos y la identidad de los nodos; GONE no ocupa hueco e
INVISIBLE sí. La pila vertical no se invierte.

El cambio sólo se activa cuando el manifiesto permite RTL y la dirección
de la fila es RTL explícita/heredada conocida. No se adivina locale ni
se generaliza a RelativeLayout, FrameLayout, divisores/baselines,
dirección de texto, alineación vertical ni todos los casos de medida.
