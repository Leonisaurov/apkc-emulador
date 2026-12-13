# JLabel anidado: gesto X11 propio, ratón y toque

En la misma ventana Swing y sesión Debian i386/OpenJDK17 con Xvfb,
la celda es un JLabel dentro de un JPanel, dentro de otro JPanel.
El caso de control activa el mismo centro mediante `java.awt.Robot`
del huésped; luego se intenta el ratón y el toque reales de
Chromium con Playwright. El modo de cliente emulado mide 425 × 825;
la pantalla de invitado es 640 × 480.

Cada fila de tres testigos pertenece a un solo gesto. Los testigos
registran `mousePressed`, `mouseReleased` y `mouseClicked` en orden;
dan (x,y,botón + 16 × clickCount) en RGB. Un evento fuera de rango
o de orden pinta blanco y falla el arnés; un testigo sin evento
queda gris. El arnés descodifica y compara las ternas completas
contra Robot, sin presuponer el contador de AWT. El color de la
celda cambia sólo en `mouseClicked`. Un botón Swing no serviría como
sustituto de esta sonda: su ActionListener puede actuar al soltarlo sin
que el JLabel reciba necesariamente un mouseClicked.

```sh
bash build-fixture.sh /ruta/nueva/label.jar
CHROME=/ruta/chromium node verify.cjs http://127.0.0.1:8765 /ruta/nueva/label.jar
```

Sirve una distribución Java local normal, sin activar el perfil amplio.
No cambia el puente ni permisos. El arnés sólo admite GET al origen HTTP
local, verifica SHA-256 y los marcadores de huésped sin red, disco óptico
de sólo lectura y UID aislado. No se incluye JAR ni capturas.

Límite de diagnóstico: stdout del JAR gráfico se redirige al archivo
privado de la aplicación dentro del huésped; no aparece necesariamente
en la consola serie del navegador. Por eso se comprueban los testigos
RGB, no se deduce nada de la ausencia de mensajes Java en UART. Esto
también aplica al registro `Moved Soldier` de Xiangqi.

## Resultado observado

Los tres gestos recibieron P → R → C, botón 1, contador 1, y
repintaron la celda a verde, morado y naranja respectivamente. Ratón
y toque de Chromium coincidieron exactamente en (90,70) al tocar
el centro por píxeles: la pantalla del huésped lo mostró en (228,197).
Robot usó `getLocationOnScreen()` para apuntar al centro, pero AWT
registró (82,58). Los −8,−12 coinciden con la posición configurada
del JFrame; no prueban por sí solos su causa. La primera aserción de
igualdad absoluta del piloto falló de forma visible después del cierre
del huésped. El arnés registra y distingue los resultados reales
en vez de ocultar ese desplazamiento; la aserción actualizada pasó
comprobación de sintaxis y se contrastó con el recibo de la corrida,
sin repetir el arranque. JAR de esa corrida:
SHA-256 `247c5ddc2fa63e0a5ead61a9b70e424c324736dddc64fb4f4c8143cb567f51a2`.

Esto prueba el camino de eventos para el JLabel anidado experimental;
no prueba coordenadas absolutas de Robot en cualquier X11, ni una
jugada de Xiangqi, ni disponibilidad en un teléfono físico.
