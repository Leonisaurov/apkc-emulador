#!/usr/bin/env python3
"""Render and edit authored XML with the shared component and real Chromium canvas."""
import argparse
from functools import partial
from http.server import SimpleHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path
from threading import Thread

from playwright.sync_api import sync_playwright

p = argparse.ArgumentParser()
p.add_argument("modules_root", type=Path, help="directory containing android-diseno/ and vendor/")
p.add_argument("--chromium")
a = p.parse_args()
with ThreadingHTTPServer(("127.0.0.1", 0), partial(
    SimpleHTTPRequestHandler, directory=a.modules_root
)) as server:
    Thread(target=server.serve_forever, daemon=True).start()
    origin = f"http://127.0.0.1:{server.server_port}"
    with sync_playwright() as pw:
        b = pw.chromium.launch(executable_path=a.chromium, args=["--disable-background-networking"])
        for touch in (False, True):
            ctx = b.new_context(has_touch=touch, viewport={"width": 320, "height": 480})
            ctx.route("**/*", lambda r: r.continue_() if r.request.url.startswith(origin + "/") else r.abort())
            page = ctx.new_page()
            ctx.route(origin + "/__test__", lambda r: r.fulfill(
                content_type="text/html", body="<!doctype html><title>Android designer fixture</title>"
            ))
            page.goto(origin + "/__test__")
            output = page.evaluate("""async () => {
              const r = await import('/vendor/vista-previa.js');
              const d = await import('/android-diseno/index.mjs');
              const canvas = document.createElement('canvas');
              canvas.style.width='100px';
              canvas.style.height='100px';
              document.body.replaceChildren(canvas);
              const motor = d.crearDisenoAndroid(r, {pantalla:{ancho:100,alto:100}});
              const original = '<FrameLayout xmlns:android="http://schemas.android.com/apk/res/android" android:layout_width="match_parent" android:layout_height="match_parent" android:background="#102030"><View android:id="@+id/chip" android:layout_width="40dp" android:layout_height="20dp" android:background="#cc2244"/></FrameLayout>';
              const leer = (x,y) => Array.from(canvas.getContext('2d').getImageData(x,y,1,1).data);
              const primero = motor.pintarLayout(canvas,original);
              if (!primero.pintado?.valida) throw new Error('No se pintó el layout');
              const ruta = motor.golpeEn(primero.modelo, 20, 10)?.ruta;
              const previo = leer(20, 10);
              const cambio = d.escribirPropiedad(original,ruta,'android:layout_width','10dp');
              if (!cambio.ok) throw new Error(cambio.error);
              motor.pintarLayout(canvas,cambio.xml);
              const cambiado = leer(20,10), interior = leer(5,10);
              if (motor.pintarLayout(canvas,'<FrameLayout').ok) throw new Error('XML incompleto aceptado');
              const estable = leer(20,10);
              const margen = d.escribirPropiedad(cambio.xml,ruta,'android:layout_marginTop','15dp');
              if (!margen.ok) throw new Error(margen.error);
              motor.pintarLayout(canvas,margen.xml);
              const arriba = leer(5,10), debajo = leer(5,20);
              const quitar = d.escribirPropiedad(margen.xml,ruta,'android:layout_marginTop','');
              if (!quitar.ok || quitar.xml !== cambio.xml) throw new Error('Quitar margen cambió otros atributos');
              motor.pintarLayout(canvas,quitar.xml);
              return {ruta,previo,cambiado,interior,estable,arriba,debajo,restaurado:leer(5,10)};
            }""")
            assert output == {
                "ruta": [0],
                "previo": [204, 34, 68, 255],
                "cambiado": [16, 32, 48, 255],
                "interior": [204, 34, 68, 255],
                "estable": [16, 32, 48, 255],
                "arriba": [16, 32, 48, 255],
                "debajo": [204, 34, 68, 255],
                "restaurado": [204, 34, 68, 255],
            }, (touch, output)
            ctx.close()
        b.close()
print("APKC_ANDROID_DISENO_DESKTOP_AND_TOUCH_LAYOUT_EDIT_PIXELS_OK")
