# Paridad de cajas con el modelo compilado

El mismo XML de esta carpeta se codifica a AXML mediante los escritores
existentes del compilador y se pasa a `modeloVistaDeAPK` real. No contiene DEX
ni depende de un dispositivo físico. El modelo de diseño y el motor Go son
aproximaciones; este arnés aísla la igualdad de sus cajas sin las métricas de
texto dependientes de la fuente de Chromium.

1. Materializar el motor del commit del emulador en un checkout **desechable**
   de APKC Web (igual que los arneses existentes). Copiar
   `espaciado-modelo.go.txt` a `web/apkc/diseno_espaciado_fixture_test.go`.
2. Desde la raíz de trabajo, con Go fijado por el checkout Web:
   ```sh
   ESPACIADO_XML="$PWD/emulator/laboratorio/pruebas-diseno-espaciado/espaciado.xml" \
   ESPACIADO_MODELO="$PWD/modelo-espaciado.json" \
   GOWORK=off GOTOOLCHAIN=local go -C web/apkc test -mod=readonly -count=1 -run '^TestEmitDisenoEspaciado$' .
   node emulator/laboratorio/pruebas-diseno-espaciado/prueba-espaciado.cjs modelo-espaciado.json
   CHROME=/ruta/chrome node emulator/laboratorio/pruebas-diseno-espaciado/prueba-espaciado-browser.cjs modelo-espaciado.json
   APKC_PRUEBA_TACTIL=1 CHROME=/ruta/chrome node emulator/laboratorio/pruebas-diseno-espaciado/prueba-espaciado-browser.cjs modelo-espaciado.json
   ```
3. Quitar exclusivamente la copia temporal de la prueba Go de ese checkout.

El fixture comprueba relleno por eje, margen por eje, precedencia de lados
físicos frente a relativos en LTR, valores cero explícitos, avance del cursor
del layout lineal en ambos ejes, gravity de FrameLayout y texto wrap_content.
Los atributos del namespace tools se ignoran. El arnés no certifica RTL,
tipografía del framework Android ni todas las reglas RelativeLayout.


## Regla relativa al borde inferior

Repetir la generación con `ESPACIADO_XML=.../relativa-inferior.xml` y un
archivo JSON distinto de salida. Añadir `relativa-inferior.xml` como segundo
argumento después del JSON a ambos scripts Node (y al perfil táctil).
El mismo AXML auténtico permite comparar `layout_alignParentBottom` con
padding y margen inferior, padre anidado, combinación con centerInParent
y alignParentRight, bandera false y atributo tools de diseño no ejecutable.
Se verifica que false y tools no cambian el rectángulo inicial, y un alias
del namespace Android sí activa la regla. Ocho cajas. No generaliza esta
corrección a otras relaciones sibling o RTL.


## Visibilidad y reparto de peso

Generar otro modelo con `peso-visibilidad.xml` y pasar ese nombre después
del JSON a los dos scripts, también en Chromium táctil. GONE no ocupa espacio,
ni cuenta en el reparto de peso o en la medición de un contenedor; INVISIBLE
sí ocupa su caja pero no se pinta ni se selecciona. Se conserva el árbol XML,
incluso los descendientes de un contenedor GONE. Quince cajas: reparto vertical
y horizontal, weightSum, gravedad, contenedor de marco y relativo. Se excluye
`tools:visibility` y se acepta el prefijo alternativo de Android. Los dos
canvas muestran ocho nodos y únicamente cuatro textos visibles; el punto
central de un nodo invisible no selecciona el nodo oculto.
