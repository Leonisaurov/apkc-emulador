# Diagnóstico privado de un panel Swing añadido después de mostrar la ventana

No se instala ni se modifica el producto. La orden de diagnóstico `N`
sólo existe en un puente compilado de una copia de laboratorio. No es un
comando público de la app y no debe habilitarse para JAR arbitrarios.
Limita el cambio a una ventana con uno de dos títulos fijos, un único
aumento de un píxel de ancho y la sesión X11 autenticada del invitado.

La aplicación externa de referencia es [Simple Shooter 1.0 del autor](https://github.com/johnvictorfs/simple-shooter/releases/tag/1.0),
asset `SimpleShooter.jar`, SHA-256
`caa8f522db7e7304d48eeca28ef3948ac04c9d89d64db2e4ae4bc56e041b676c`.
La fuente del tag es `5aa54569b2091208854829ca6e0d9c76a16aad01` (MIT). Su
bytecode agrega un JPanel a su JFrame después de hacerlo visible y no
llama a `validate`. Nada de este JAR se ejecuta en el anfitrión ni se
incluye en Git.

## Reproducción acotada

1. Copia `OpenJdkSwingDesktop.java` y el directorio `debian-i386` fuera
   del repositorio. En la copia, aplica `guest-only-diagnostic.patch`
   con `patch -p1` y compila el puente con `compile-bridge.py`. Prepara
   un invitado local y sin NIC con ese puente y `stage.py --offline
   --local-jar-loader`. Nunca reutilices para trabajo real este puente.
2. Compila `LateLayoutProbe.java` con destino Java 17, empaqueta su clase
   con `Main-Class: LateLayoutProbe` y ejecuta `diagnose-shooter.cjs`
   con argumentos `directorio-que-contiene-dist ruta/servir.py
   ruta/layout-probe.jar positive` y `CHROME` apuntando a Chromium.
   Sólo cuando el control muestre el panel temprano verde y el tardío
   pase de gris a azul tras el cambio de ancho, considera útil el ensayo.
3. Usa `original` en lugar de `positive` y el JAR oficial para observar
   si cambia la captura normal o se alcanza el límite de bytes de PNG.
   Para muestras de píxel previas al encoder aplica también
   `pre-png-sample.patch` **en la copia**, vuelve a reconstruir el
   puente y usa el modo `raw-original`. Esta variante sólo informa el
   número de colores del muestreo; no emite un PNG alternativo.
4. Opcionalmente ejecuta `java -Djava.awt.headless=true
   EstimateBackgroundCap.java ruta/SimpleShooter.jar`. Sólo lee
   el recurso del ZIP para estimar el PNG de su fondo; no inicia sus
   clases ni reemplaza una medida del invitado real.

Se usan las mismas verificaciones de hash y aislamiento del invitado.
Este trabajo no agrega un gestor de ventanas, no cambia la compresión y
no amplía el límite de 140000 bytes.

## Resultados en Chromium / OpenJDK 17 i386

- **Control propio:** el panel temprano mostró RGB(18,180,109) antes y
  después. El tardío pasó de RGB(238,238,238) a RGB(28,115,228) después
  del cambio de ancho. Se vieron los dos colores en la captura real.
- **Shooter original, monitor normal:** cuatro cuadros mostraron gris
  RGB(238,238,238). X11 confirmó el cambio de tamaño, pero durante el
  límite de 120 s no apareció otro cuadro útil ni se emitió el marcador
  de límite del encoder. No se llegó a jugar.
- **Shooter original, muestra antes de comprimir:** después de confirmar
  el mismo cambio de tamaño, cuatro muestreos de Robot en X11, separados
  por 450 ms dentro del invitado, observaron un único color cada uno.
  No se necesitó codificar un PNG para observar la falta de detalles.
  Eso no identifica qué impidió pintar, y no prueba que el programa
  nunca pintaría con más tiempo u otro entorno.
- **Cálculo independiente del recurso:** la composición aproximada del
  fondo 700×600 a una captura 640×480 tomó 745880 bytes de PNG en OpenJDK
  del anfitrión. Sería mayor que el límite si apareciera una captura
  comparable, pero **no** demuestra que el JAR haya alcanzado dicho
  límite en el invitado.
