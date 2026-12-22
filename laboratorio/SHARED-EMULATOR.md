# Componente Android para anfitriones web

APKC Emulador publica el componente. El emulador independiente y Studio lo
consumen sin iframe en sus superficies directas. El selector Android/Java de la
portada del Emulador todavía usa marcos para conservar vivos ambos modos; no es
la misma integración que la superficie Android de Studio.

## Contratos

- `shared-emulator.mjs` monta controles nuevos o conecta los que ya tiene el
  anfitrión. `state.read()` publica las acciones disponibles y `subscribe()`
  permite actualizarlas. El anfitrión conserva los permisos, el worker, los
  archivos y la identidad de la aplicación.
- `android-superficie.mjs` monta la superficie autónoma opcional. Su transporte
  tipado jamás recibe una línea de órdenes genérica. `android-session.mjs`
  vigila el dueño y el ciclo de la superficie; cerrar no borra la biblioteca.
- `campo-editable.js` mantiene el campo nativo sobre el lienzo. Al abrir un
  EditText que ya tiene texto, deja un cursor colapsado en vez de reemplazar
  toda la selección. El anfitrión puede pasar `origenX` en píxeles CSS del
  viewport a `abrir`, para aproximar el cursor mediante los avances del primer
  renglón (sin partir grafemas). Sin puntero, o si no hay un mapeo LTR fiable,
  el cursor queda al final. Las selecciones y pulsaciones posteriores, y la
  composición, siguen siendo las del input. No es un motor de hit-test
  bidireccional ni de composición nativa Android.
- El coordinador compartido `montarGestosAndroid` diferencia el puntero
  primario del botón que realmente se pulsó. Solo el botón principal o el
  toque normal abre una ruta de pulsación; los botones secundario y central
  (también el botón lateral de un lápiz) no se convierten en clics ordinarios.
  Una liberación secundaria de una combinación cancela el gesto pendiente.
  Esto no emula aún menús contextuales Android, clics auxiliares ni un evento
  de entrada completo para cada combinación de botones.
- `menu-app.js` dibuja el menú publicado por la aplicación, no el de ajustes
  del emulador. Oculta ítems no publicados y distingue deshabilitados. El
  anfitrión vuelve a autorizar el ID contra el modelo vivo antes de enviarlo.
- `vendor/lienzo.js` decodifica imágenes cuyas dimensiones de muestreo pueden
  diferir de sus dimensiones Android. `vendor/vista-previa.js` define el
  contrato de modelo y la geometría, con medición de texto para el editor. No
  ejecuta APKs, abre archivos ni controla el OPFS del anfitrión.

## Integración sin pérdida de estado

Una acción de Android requiere comprobar la aplicación, la generación del
worker y la sesión todavía activas. Abrir la última APK no significa abrir la
que el usuario acaba de seleccionar en la lista. Actualizar recursos en caliente
tampoco equivale a reiniciar o intercambiar un método. El bytecode, el acceso a
archivos locales y los permisos virtuales siguen siendo responsabilidad del
anfitrión y de su intérprete, no del componente visual.

Studio construye sus proyectos y conserva el enlace entre una vista ejecutada y
su XML. El montaje directo no debe crear un segundo intérprete para la misma
aplicación, convertir un clic de selección de XML en una pulsación del juego ni
restablecer el historial al cambiar de modo. El compilador no es dependencia
de la barra o del pintor.

## Pruebas que deben mantenerse

- `test-shared-emulator.cjs`: dos anfitriones, suscripciones y desmontaje.
- `pages/verify-active-apk.cjs`: dos APKs distinguibles por digest real, una
  sesión por ejecución; Atrás no cambia de sesión y reiniciar usa la APK activa.
- `pages/verify-shared-android.cjs` y `pages/smoke-menu-compartido.py`: menú
  real, pantalla completa, entrada, apertura, cierre y conservación de la sesión.
- `pages/verify-image-padding.cjs`: bitmap en raíz, área de contenido y
  geometría de entrada. Studio debe pasar también su prueba de selección de XML
  en runtime, con cambio real, deshacer/rehacer y la misma partida.

Estas pruebas cubren las operaciones que ejercen. No demuestran paridad
universal de Java, de permisos de Android o de todas las APK.


### Limitaciones observadas en Android

`montarLimitacionesAndroid(raiz)` añade un botón discreto y un panel asociado solo
si el modelo aporta una categoría reconocida o indica un error. Se llama con
`actualizar(modelo)`, `actualizar(null)` al ocultar o limpiar sesión, y
`dispose()` al desmontar. No copia mensajes, rutas ni nombres del invitado.
La ausencia del botón no demuestra compatibilidad total.
`montarSuperficieAndroid` lo monta automáticamente; el laboratorio habitual
usa el mismo controlador. La interfaz usa `.apkc-abrir-limitaciones` y
`.apkc-limitaciones` para estilos opcionales del host.
