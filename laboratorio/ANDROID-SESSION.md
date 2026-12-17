# Sesión Android compartida: contrato v1 (solo fuente)

`android-session.mjs` no está montado en Pages ni Studio todavía. El
controlador no importa la UI, el Worker, el almacenamiento ni el SDK. Un
anfitrión crea una instancia con `crearSesionAndroid({clave, transporte})`
y pasa la misma versión del contrato junto con su implementación del
transporte. La clave de montaje debe ser única entre las instancias que
compartan un mismo Worker; los identificadores generados distinguen
reaperturas. El anfitrión sigue validando origen, permisos y bytes de la APK.

## Obligaciones del adaptador

- `abrir({sesion, referencia, signal})`: abre un APK validado bajo **ese** ID
  y devuelve su primer modelo real; comprueba la señal antes de registrar
  recursos que pudieran sobrevivir al aborto. Si comienza a abrir, debe
  tolerar que llegue `cerrar` para el mismo ID antes de completar.
- `orden({sesion, accion, datos, signal})`: valida la acción/payload de su
  lista admitida y la ejecuta únicamente sobre ese ID. No reenvía un evento a
  un APK sustituto. La referencia puede ser un hash comprobado o una ficha
  privada de Studio, pero módulo no la lee ni la persiste.
- `cerrar({sesion})`: libera solo ese ID, nunca reinicia el compilador/Worker
  compartido ni borra el registro o Saved State. Devuelve un resultado
  únicamente al liberar ese ID. Si falla, esta instancia no abre otra APK:
  primero el anfitrión debe resolver el cierre.
- El modelo se trata como instantánea de solo lectura. El anfitrión conserva
  trazas, persistencia de permisos, reloj pendiente, límites y opt-in de
  recursos; este módulo no los inventa ni añade comandos.

`ordenar` siempre recibe el ID que vio el botón o el canvas. Una orden de un
ID anterior se rechaza. Solo hay una orden simultánea; ocultar bloquea órdenes
nuevas pero conserva el proceso y su último modelo, incluso si una operación
ya enviada termina mientras se encuentra oculto. La vista decide si repinta
al volver. `destruir` aborta la petición propia, desuscribe y usa el mismo
cierre por ID; no desmonta ninguna otra instancia.

## Pruebas y siguiente integración

`node --test laboratorio/test-android-session.mjs` controla un reloj de
transporte simulado, superpone cierres y aperturas, y entrega una respuesta
tardía que no sustituye el nuevo modelo. Esto no certifica el navegador.

Antes de sustituir un montaje real, probar transporte WASM, OPFS y puntero
real con el mismo APK, módulo fijado y rutas actuales; ver que un callback
Android, sus píxeles y su contador son idénticos tras ocultar/mostrar o
alternar con Java, y que desprender Android no cierra el Worker del editor
ni el Worker Java. Verificar SHA y registro intactos, retorno del foco y
medidas en Chromium de escritorio y táctil bajo aislamiento COOP/COEP.
Ninguna ruta Pages ni iframe se modifica en este primer paso.

### Test aislado del transporte real

Con un artefacto Pages ya construido y la APK sintética `callback.apk` del
test de Atrás (por ejemplo, la que genera `pages-back-fixture.sh` de Studio
sin SDK de Google), ejecutar:

```sh
CHROME=/ruta/chromium node laboratorio/verify-android-session-browser.cjs \
  /ruta/al/artefacto/apkc-emulador /ruta/privada/callback.apk
```

El servidor temporal solo escucha en loopback, con COOP/COEP; no cambia el
Service Worker ni las rutas publicadas. Monta dos controladores sobre
**dos Workers reales**, porque el hospedador standalone guarda una sola
sesión viva por Worker. Comparten el directorio OPFS del origen de prueba,
pero se monta un fichero distinto por controlador y se limpia al cerrar.
La prueba observa el pintor y el modelo del Worker: A y B abren la misma
APK, mantienen estados independientes, B conserva el contador y sigue
ejecutando órdenes después de cerrar A. Tras reabrir A, la entrega tardía
del resultado de la Activity anterior no se aplica. No se termina ningún
Worker hasta que el arnés recoge el resultado y limpia. No es todavía
prueba del Worker combinado del editor/compilador, de un montaje en
producción, de pestañas Android/Java reales ni de pulsación física.

### Test aislado del Worker compartido de Studio

Con Studio Pages ya empaquetado, su SDK34 oficial ya obtenido localmente
y la misma APK sintética de Atrás, ejecutar:

```sh
CHROME=/ruta/chromium node laboratorio/verify-android-session-studio.cjs \
  /ruta/artefacto/apkc-studio /ruta/sdk34.zip /ruta/privada/callback.apk
```

La prueba compila **Contador** en el navegador y verifica su firma v2.
Sobre el mismo Worker, con el preview inicialmente inactivo, ejecuta una
APK de prueba y cierra **solo su sesión Android** mediante el protocolo
existente. Comprueba que el Worker no se termina, aún crea un proyecto
temporal, y vuelve a abrir exactamente la misma referencia de APK. Se
comparan las siete huellas de SDK/proyecto/build/última APK antes y después.
El perfil y los archivos temporales de prueba se descartan. Esto no
certifica la propiedad simultánea de dos vistas Studio sobre el Worker, ni
la compilación concurrente con una actividad Android viva, ni un cambio
de pestaña con Java. No modifica el producto ni su UI.

`APKC_STUDIO_CONCURRENT_WITNESS=1` activa además la prueba del puente actual.
Una actividad hija de la APK sintética sigue viva mientras una orden
`build` firma la APK de otro proyecto de prueba y se encola el callback
Android. El Worker atiende ambas órdenes sin reiniciar la actividad; no
se supone que ejecuta ambas en paralelo. Después, el mismo arnés reproduce
el límite de propiedad con dos nombres de sesión del mismo APK sintético:
el RPC antiguo `cerrar-sesion` carece de identificador esperado. Una orden
de cierre emitida por el dueño anterior también puede cerrar la sesión
sustituta (el reemplazo vuelve al contador cero). No se cambian APIs ni
rutas productivas en este arnés. Antes de conectar el controlador a la
vista real de Studio hacen falta comandos del Worker con una concesión
verificable (generación del Worker, ID de sesión e instancia de esa
sesión) para abrir, enviar órdenes y cerrar sin desplazar a otro dueño.

`APKC_STUDIO_GUARDED_WITNESS=1` añade la prueba de los mensajes opcionales
del Worker en un artefacto Studio que incluya ese parche. El test usa el
transporte original del mismo Worker, con IDs de petición separados del
anfitrión. Protocolo v1:

- `android-sesion-capacidad` emite la época de ese Worker.
- `android-sesion-abrir` recibe la época, ID y ruta local de una APK. Solo
  abre cuando no hay otra sesión activa. Devuelve la concesión con época,
  ID e instancia única de esa máquina.
- `android-sesion-orden` admite solo la concesión existente y una orden
  acotada: `modelo`, `pulsar` (con ID de vista) o `atras`.
- `android-sesion-cerrar` cierra solo la máquina de la concesión vigente.
  La validación ocurre al ejecutar en la cola, no al enviar. Otra época,
  otra instancia o una concesión cerrada se rechazan sin reemplazar nada.

Combinado con la prueba concurrente, se ve la pérdida de estado mediante
el RPC anterior (que se conserva por compatibilidad) y el rechazo de la
misma clase de cierre mediante el RPC nuevo. Abrir con una sesión viva
es un rechazo explícito. Al encolar cierre, reapertura con **el mismo ID**,
y orden de la concesión anterior, la nueva instancia queda intacta y
conserva `Pulsos: 1` tras el callback. El Worker original y las siete
huellas siguen iguales. Ninguna interfaz activa aún el nuevo protocolo.
