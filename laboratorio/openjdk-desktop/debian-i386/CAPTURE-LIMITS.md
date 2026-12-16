# Límites comprobables de captura X11

La imagen representa la ventana raíz de Xvfb; ampliar el lienzo en CSS no amplía
el escritorio ni recupera píxeles fuera de la raíz. En el perfil grande el
escritorio mide 1024 × 768. El detector actual comprueba que alguna ventana
interseca la raíz, no que esté visible completa: por ejemplo una aplicación con
ventana de 1280 px puede aparecer recortada. La geometría de ventana y el
tamaño comprimido de captura son problemas independientes.

`SwingGuestCaptureBudgetHarness` usa el mismo codificador y caché de producción,
con una superficie negra y un recuadro de color de 220 × 220 generado con semilla
12. El resultado de OpenJDK de escritorio, sin arrancar X11, fue:

| Raíz | PNG negro | PNG con recuadro denso |
|---|---:|---:|
| 640 × 480 | 972 B | 148 851 B |
| 800 × 600 | 1 476 B | 149 486 B |
| 1024 × 768 | 2 367 B | 150 601 B |

Los tres PNG densos se rechazan con el límite existente de 140 000 B y la
caché conserva el último cuadro válido. La prueba no mide tiempo UART ni
representa la densidad de una aplicación concreta.

```sh
tmp=$(mktemp -d)
javac -d "$tmp" SwingGuestCaptureBudgetHarness.java SwingGuestSerialDisplay.java \
  X11VisibleWindow.java ../OpenJdkSwingDesktop.java
java -Djava.awt.headless=true -cp "$tmp" SwingGuestCaptureBudgetHarness
rm -r "$tmp"
```

No se aumentó el límite ni la resolución del invitado. Si una captura
correlacionada supera el presupuesto, el puente reconstruido devuelve
un aviso corto con el mismo número de solicitud. La vista conserva la
última captura válida y descarta su reintento en cola. Los clientes
anteriores todavía reciben el cierre de la solicitud. Se comprobó el
mensaje con el codificador Java y el comportamiento de la vista en
Chromium con transporte simulado; no es prueba de un invitado completo
ni recupera píxeles fuera de la pantalla X11.
