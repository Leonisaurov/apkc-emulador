# Navegación de foco y Escape en SWT

Usa el mismo perfil privado SWT 4.9 / GTK3 i386 que [el laboratorio
de diálogo](../gtk3-dialog/README.md), con el mismo runtime fijado y
sin red. Compila este `SwtProbe.java` igual que en ese laboratorio
y cambia solo el pin del fixture en la copia de `/init`. El JAR
compilado con JDK 21.0.13.1 tiene SHA-256
`6d1ba0daef2768414650acbf9aba423e6a624e8364d5b1cf90198c66e407962b`.
En la copia del disco instala también el puente actual, empaquetado
con `compile-bridge.py`, en `/opt/swing-frame.jar`; presenta los
controles del visor solo al negociar la versión de teclas disponible.

Sirve los recursos normales de escritorio e invitado mediante el
servidor local en 127.0.0.1:

```sh
CHROME=/ruta/chromium node verify.cjs http://127.0.0.1:8765 swt-probe.jar
```

El navegador emula una pantalla táctil de 425 × 825. Los botones de
la página deben enviar Tab y Mayús + Tab a SWT para pasar del campo al
botón de la muestra y volver al campo. Luego un Enter sobre el texto
esperado abre un diálogo modal nativo. En el diálogo, el botón Esc
de la página debe cerrar la ventana sin activar Aceptar. El arnés
exige identidad de GTK3, aislamiento del invitado y cierre limpio.
No es una prueba de Android físico, captura global del teclado ni
compatibilidad con JAR arbitrarios.

Comprobado con Chromium/v86, OpenJDK 17 y SWT/GTK3 i386. Tab enfocó
el botón nativo, Mayús + Tab devolvió el foco y el texto esperado se
escribió en el campo. Después de abrir el diálogo, Esc lo cerró sin
ejecutar Aceptar. Los píxeles (azul, rojo, verde) pasaron de
(18 900, 0, 0) a (18 900, 10 240, 0) y (0, 0, 18 900). Terminó con
`APKC_REAL_SWT49_GTK3_TAB_BACKTAB_ESCAPE_OK` y cerró el huésped sin
peticiones externas, WebSockets ni errores de página.
