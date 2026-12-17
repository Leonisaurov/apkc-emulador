#!/usr/bin/env bash
set -euo pipefail
if [[ $# != 3 ]]; then printf 'Uso: %s apkc android.jar salida.apk\n' "$0" >&2; exit 2; fi
base=$(cd "$(dirname "$0")" && pwd)
apkc=$(realpath "$1"); jar=$(realpath "$2"); salida=$(realpath -m "$3")
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
cp -r "$base/../fixtures/contador" "$tmp/proyecto"
cd "$tmp/proyecto"
cat >src/com/apkc/lab/MainActivity.java <<'JAVA'
package com.apkc.lab;
import android.app.Activity;
import android.os.Bundle;
import android.view.View;
import android.view.Menu;
import android.view.MenuItem;
import android.widget.TextView;
public class MainActivity extends Activity {
  private int count = 0;
  private TextView counter;
  @Override public void onCreate(Bundle state) {
    super.onCreate(state);
    setContentView(R.layout.main);
    counter = (TextView)findViewById(R.id.contador);
    findViewById(R.id.sumar).setOnClickListener(new View.OnClickListener() {
      public void onClick(View v) { count++; counter.setText("Count " + count); }
    });
  }
  @Override public boolean onCreateOptionsMenu(Menu menu) {
    menu.add(0, 5, 0, "Hidden guest item").setVisible(false);
    menu.add(0, 7, 0, "Guest action " + count);
    menu.add(0, 9, 0, "Disabled guest item").setEnabled(false);
    return true;
  }
  @Override public boolean onOptionsItemSelected(MenuItem item) {
    if (item.getItemId() == 7) { counter.setText("MENU_OK " + count); return true; }
    counter.setText("ANDROID_MENU_UNEXPECTED"); return false;
  }
}
JAVA
"$apkc" debug-keystore --out "$tmp/key" --storepass android --keyalias androiddebugkey
"$apkc" build --compiler go --linker go --android-jar "$jar" --sdk-version 34 --codename 14 \
  --keystore "$tmp/key" --storepass android --keyalias androiddebugkey
cp build/app.apk "$salida"
