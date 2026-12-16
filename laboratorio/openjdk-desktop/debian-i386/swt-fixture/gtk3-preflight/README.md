# Preflight SWT 4.9 / GTK3 i386

Laboratorio APKC Emulador sobre `88ba488be3ead1f897c211b8eab0cc0a3aea1833`.
No toca la admisión de JAR, el APK, el frontend ni la VM Chromium.

[SWT oficial 4.9 Linux x86](https://archive.eclipse.org/eclipse/downloads/drops4/R-4.9-201809060745/)
contiene JNI ELF32 i386 para GTK2 y GTK3 en el mismo ZIP. Se verifica el
SHA512 publicado por Eclipse sobre el ZIP y el SHA256 de su JAR interno.
[Debian Bookworm SWT](https://packages.debian.org/bookworm/libswt-gtk-4-java)
no publica i386 pero sí las bibliotecas GTK3 i386 de la siguiente etapa.
Los hashes y tamaños de cada paquete se vinculan a índices firmados.

## Reproducir

Dos snapshots reproducen los hashes de InRelease y
main/binary-i386/Packages.xz, ya comprobados:
* https://snapshot.debian.org/archive/debian/20260711T120000Z/dists/bookworm/
  (archivos locales `bookworm.InRelease` y `bookworm.Packages.xz`).
* https://snapshot.debian.org/archive/debian-security/20261212T170000Z/dists/bookworm-security/
  (archivos locales `security-current.InRelease` y
  `security-current.Packages.xz`).

Obtener los 51 .deb base y 11 adicionales de los pools del manifiesto,
o usando el prefijo del snapshot correspondiente. Guardar cada paquete
como `<package>.deb` en el directorio de su role. El verificador rechaza
cualquier byte distinto. Descargar el ZIP oficial sin ejecutar nada.
Requiere python3, gpg, debian-archive-keyring, dpkg-deb y GNU readelf:

    python3 preflight.py metadata cached-debs addon-debs swt-4.9-gtk-linux-x86.zip --fetch > observed.json
    cmp manifest.json observed.json

--fetch es opcional; solo obtiene los 11 extras firmados que falten del
pool original. La auditoría no instala paquetes ni ejecuta código i386.
Verifica el DT_NEEDED transitivo, etiquetas de versión y símbolos
fuertes versionados, incluso los exports trasladados a libc dentro del
mismo paquete glibc. No prueba dlopen, render, los temas ni GSettings.

## Prueba nativa opcional (no acreditada)

    bash run-native.sh manifest.json cached-debs addon-debs gtk3-version-i386.c

Intenta consultar versión y registrar los GTypes de Entry y Button,
en chroot temporal dentro de namespaces de red/usuario/PID/montaje, sin
Chromium, APKC ni Eclipse SWT. En este runner falló la ejecución del
cargador i386. Un ELF i386 estático de control sin intérprete también
falló (ENOENT/127); el control amd64 estático en el mismo chroot salió
42 como se esperaba. No se completó la prueba nativa y no se atribuye
el fallo a GTK.

## Próximo check de runtime

En sustrato privado: extraer los 11 .deb al sysroot con dpkg-deb -x (sin
scripts), preservar la base y preparar sus schemas GSettings si faltan.
Usar el fixture SWT ya fijado y establecer SWT_GTK3=1, GDK_BACKEND=x11,
GSETTINGS_BACKEND=memory y NO_AT_BRIDGE=1. SWT puede recurrir silenciosamente
a GTK2: comprobar en el mapa del proceso exacto que cargó
`libgtk-3.so.0.2406.32`, `libgdk-3.so.0.2406.32` y
`libswt-pi3-gtk-4919.so`, sin `libgtk-x11-2.0.so`. Después exigir
18 900 píxeles azules antes de entrada, la recepción de `apkc` y un clic
nativo en Apply, y una captura nueva con 18 900 píxeles verdes. No cambia
el producto ni confunde GTK3 con el GTK2 previamente demostrado.
