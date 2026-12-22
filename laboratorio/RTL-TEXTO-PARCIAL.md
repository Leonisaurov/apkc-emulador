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
El editor puede indicar esa opción a `modeloDeLayout`; sin manifiesto disponible
es una vista de la declaración del layout, no un resultado ejecutado.

**No es mirroring de Android completo:** medidas, márgenes y espaciado
relativo (`paddingStart/End`) aún tienen la aproximación LTR anterior. El
fixture declara padding físico y tamaños fijos. Los cambios del huésped se proyectan por ID, o por árbol programático;
no se afirma resolución de todos los getters de View. No se extrapola a EditText,
botones, selección de texto, locale/first-strong, ni fuentes Android.

## Prueba reproducible

El fixture XML en `previewdirecciontexto_test.go` se compila a AXML dentro de
un APK sintético; no contiene DEX ni datos de terceros. Materializar los
`preview*.go` en Web según el inventario y ejecutar:

```sh
APKC_DIRECCION_MODELO=/tmp/direccion.json \
APKC_DIRECCION_MODELO_LEGACY=/tmp/direccion-legacy.json \
go test -run '^TestDireccionTexto' -count=1 .
node laboratorio/prueba-direccion-texto.mjs
CHROMIUM=/ruta/chromium node laboratorio/pages/test-direccion-texto.cjs \
  laboratorio /tmp/direccion.json /tmp/direccion-legacy.json
```

El último comando, desde la raíz del emulador, compara el XML real con
el modelo AXML real y un manifiesto compatible/no compatible en Chromium de
escritorio y táctil. La validación no invoca un dispositivo Android.
