# Controles Android importables

`shared-emulator.mjs` es la primera pieza, sin dependencias ni iframe. Un anfitrión
llama a `mountEmulatorControls(root, adapters)` y conserva su canvas, proceso y
almacenamiento. La ruta Android independiente conecta únicamente su botón
de pantalla completa existente al módulo, con la misma acción nativa/fallback.
Studio y la navegación Android/Java del índice se mantienen sin cambios.

`test-shared-emulator.cjs` prueba dos montajes y su desmontaje con adaptadores
simulados. `pages/smoke-shared-controls.cjs` prueba la ruta real, con una APK
sintética Contador: misma sesión WASM y registro OPFS, clic en el juego antes y
después de entrar y salir de fullscreen. Esto no certifica paridad del motor.

- `state: {read, subscribe}`: disponibilidad actual de cada acción (por
  ejemplo, Atrás solo con sesión abierta). `subscribe(cb)` devuelve la baja.
- `actions`: operaciones del anfitrión; una ausente se muestra deshabilitada.
- `registry`, `storage`: referencias explícitas del anfitrión, nunca se leen
  automáticamente ni se replican entre orígenes.
- `compiler.buildRun`: exclusiva de un anfitrión con compilación; no instala
  un compilador en el emulador autónomo.
- `dispose()`: quita únicamente las vistas propias y desuscribe. Aborta la
  señal de las acciones; no destruye el canvas ni borra la sesión o los datos.

## Host audit

Studio Pages `b0d6912` ejecuta el panel sin iframe. `previa-panel.js` conserva
el modelo, identidad APK/ROM/sesión y modo; `pestana.js` crea el Worker y
`hospedador.js` negocia el protocolo de sesión. Los ficheros OPFS del proyecto,
las APKs instaladas y el compilador no deben mudarse ni mezclarse al usar el
módulo. Studio ya requiere aislamiento de documento para sus handles OPFS
síncronos, con cabeceras COOP/COEP en servidor o su SW de Pages.

Emulador Pages `d8f706`: el índice crea iframes perezosos, uno por motor, les
delega aislamiento y fullscreen, y los oculta sin quitar para no recrear la
sesión Android, sus handles OPFS ni el Worker Java. Las rutas independientes
también funcionan. El iframe no es un requisito de COOP/COEP: actualmente aísla
ciclo de vida, selectores, CSS y rutas de assets de páginas completas. Antes de
quitarlo hay que acotar sus listeners al host y ofrecer assets y Workers con
URLs explícitas; las cabeceras/aislamiento del documento superior siguen.
Inyectar HTML de una ruta existente en el documento no constituye integración.

| Acción | Android autónomo auditado | Studio auditado |
| --- | --- | --- |
| Apagar y reiniciar | botones y lifecycle propios en `app.js` | operaciones del panel y anfitrión |
| Atrás | no está en la barra de este commit; no emularlo con historial web | `atrasAndroid` usa la sesión viva |
| Última APK | selector de instaladas/sesión actual; no implica autoabrir última al cargar | el registro vive en la sesión de Studio; no cruzar rutas con el autónomo |
| Permisos | toggle de almacenamiento virtual; no un gestor general | permisos virtuales/respuestas ligados a la APK/ROM activa |
| Recargar | reinicio sobre APK actual; no confundirlo con reabrir sin perder estado | compilación/actualización y sesión son capas distintas |
| Idioma y tamaño | no hay controles de barra equivalentes; no fingirlos | `cambiarLocale` y ajuste del panel |
| Pantalla completa | API fullscreen; conservar activación del usuario y acotar a la superficie | presentación ajustada del panel; adaptador fullscreen por comprobar |
| DEX y menú | no expuestos por esa barra | DEX vivo y menú desde panel; no exponer si la sesión no los admite |

Siguiente integración: enlazar primero controles comunes sobre ambas rutas
reales conservando los workers (no compartir estado). Demostrar con APK
sintética por ruta que abrir, pulsar, ir al otro modo y volver conserva el
mismo contador y el registro; después extraer el canvas/listeners y montar
Android en el índice sin iframe. Java conserva aislamiento y ruta propios
hasta tener un contrato equivalente; no es una JVM completa por añadidura.
