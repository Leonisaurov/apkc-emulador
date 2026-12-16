# Un JAR que de verdad requiere el modo mixto v2

Se genera un JAR propio sin bibliotecas, con 1.5 MiB de datos
deterministas almacenados **sin compresión**. El JAR exacto rebasa el tope
normal de 1 MiB y cabe en el de 2 MiB. Java lee todos esos bytes desde el
recurso de su propio JAR, verifica su patrón y calcula SHA-256. No basta
con que la interfaz acepte el selector ni con que aparezca el primer texto.

```sh
bash laboratorio/terminal/compat-intake-v2/build.sh /tmp/intake.jar
CHROME=/ruta/chromium node laboratorio/terminal/compat-intake-v2/probar.cjs \
  http://127.0.0.1:8101 http://127.0.0.1:8102 /tmp/intake.jar
```

Sirve la distribución estándar en la primera dirección y otra, preparada
con `--jar-intake-v2`, en la segunda. El arnés usa el modo mixto
predeterminado en ambas. Antes de iniciar cualquier huésped, comprueba que
el selector normal rechaza los mismos bytes y prohíbe solicitar recursos
de arranque. Luego abre sólo el modo v2, exige la huella exacta y código de
salida 0, y valida el marcador de admisión v2, UID sin privilegios, PTY,
CD de sólo lectura y ausencia de NIC y de tráfico fuera del origen
local. La prueba cubre este recurso y tamaño, no otros JARs ni todos los
límites del perfil.
