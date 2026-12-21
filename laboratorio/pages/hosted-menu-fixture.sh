#!/usr/bin/env bash
# Standalone Pages browser fixtures: no Google SDK, external APK or signing keys.
set -euo pipefail
scripts=$(dirname "$(realpath "$0")")
web=$(realpath "${1:?disposable materialized APKC Web checkout}")
out=$(realpath -m "${2:?new private fixture output}")
jdk=$(realpath -e "${JAVA_HOME:?Temurin 17 full JDK required}")
for tool in java javac jar jmod; do
  test -x "$jdk/bin/$tool" || { echo "Missing JDK executable: $tool" >&2; exit 2; }
done
base="$jdk/jmods/java.base.jmod"
test -s "$base" || { echo "Missing full JDK 17 module: $base" >&2; exit 2; }
v=$("$jdk/bin/javac" -version)
j=$("$jdk/bin/jmod" --version)
m=$("$jdk/bin/jmod" describe "$base" | awk 'NR==1 {print $1}')
[[ "$v" == 'javac 17.'* && "$v" == "javac $j" && "$m" == "java.base@$j" ]] ||
  { echo "Expected one full JDK 17, found: $v | $j | $m" >&2; exit 2; }
test ! -e "$out"
mkdir -m 700 -p "$out"
scratch=$(mktemp -d)
fixture="$web/apkc/pages_menu_fixture_test.go"
test ! -e "$fixture"
trap 'rm -rf -- "$scratch"; rm -f -- "$fixture"' EXIT
mkdir -p "$scratch"/{abi,src/android/{app,content/pm,graphics,os,view,widget}}
cat >"$scratch/src/android/os/Bundle.java" <<'JAVA'
package android.os;
public class Bundle {}
JAVA
cat >"$scratch/src/android/content/Context.java" <<'JAVA'
package android.content;
public class Context { public Object getSystemService(String name) { return null; } }
JAVA
cat >"$scratch/src/android/content/DialogInterface.java" <<'JAVA'
package android.content;
public interface DialogInterface {
  interface OnCancelListener { void onCancel(DialogInterface dialog); }
  interface OnDismissListener { void onDismiss(DialogInterface dialog); }
}
JAVA
cat >"$scratch/src/android/app/Dialog.java" <<'JAVA'
package android.app;
public class Dialog implements android.content.DialogInterface {
  public Dialog(android.content.Context context) {}
  public boolean requestWindowFeature(int feature) { return false; }
  public void setContentView(int id) {}
  public <T extends android.view.View> T findViewById(int id) { return null; }
  public void setCanceledOnTouchOutside(boolean enabled) {}
  public void setOnCancelListener(OnCancelListener listener) {}
  public void setOnDismissListener(OnDismissListener listener) {}
  public void show() {}
}
JAVA
cat >"$scratch/src/android/graphics/Canvas.java" <<'JAVA'
package android.graphics;
public class Canvas {
  public void drawColor(int color) {}
  public void drawRect(float left, float top, float right, float bottom, Paint paint) {}
  public void drawCircle(float cx, float cy, float radius, Paint paint) {}
}
JAVA
cat >"$scratch/src/android/graphics/Paint.java" <<'JAVA'
package android.graphics;
public class Paint {
  public enum Style { FILL, STROKE, FILL_AND_STROKE }
  public void setColor(int color) {}
  public void setStyle(Style style) {}
  public void setStrokeWidth(float width) {}
}
JAVA
cat >"$scratch/src/android/view/View.java" <<'JAVA'
package android.view;
public class View {
  public View() {}
  public View(android.content.Context context) {}
  protected void onDraw(android.graphics.Canvas canvas) {}
  public interface OnClickListener { void onClick(View view); }
  public void setOnClickListener(OnClickListener callback) {}
}
JAVA
cat >"$scratch/src/android/view/Menu.java" <<'JAVA'
package android.view;
public interface Menu {
  MenuItem add(int group, int item, int order, CharSequence title);
}
JAVA
cat >"$scratch/src/android/view/MenuItem.java" <<'JAVA'
package android.view;
public interface MenuItem {
  int getItemId();
  MenuItem setVisible(boolean visible);
  MenuItem setEnabled(boolean enabled);
}
JAVA
cat >"$scratch/src/android/content/pm/PackageManager.java" <<'JAVA'
package android.content.pm;
public class PackageManager {
  public int checkPermission(String permission, String packageName) { return -1; }
}
JAVA
cat >"$scratch/src/android/widget/Button.java" <<'JAVA'
package android.widget;
public class Button extends TextView {}
JAVA
cat >"$scratch/src/android/widget/TextView.java" <<'JAVA'
package android.widget;
public class TextView extends android.view.View {
  public void setText(CharSequence text) {}
  public CharSequence getText() { return null; }
}
JAVA
cat >"$scratch/src/android/app/Activity.java" <<'JAVA'
package android.app;
public class Activity extends android.content.Context {
  protected void onCreate(android.os.Bundle bundle) {}
  public void setContentView(int id) {}
  public <T extends android.view.View> T findViewById(int id) { return null; }
  public void finish() {}
  public void requestPermissions(String[] permissions, int requestCode) {}
  public android.content.pm.PackageManager getPackageManager() { return null; }
  public boolean onCreateOptionsMenu(android.view.Menu menu) { return false; }
  public boolean onOptionsItemSelected(android.view.MenuItem item) { return false; }
}
JAVA
"$jdk/bin/javac" --release 8 -d "$scratch/abi" "$scratch/src/android/"*/*.java "$scratch/src/android/content/pm/"*.java
# The compiler fixture only uses java.lang; avoid expanding the whole JDK.
python3 - "$base" "$scratch/base" <<'PYJMOD'
import sys
import zipfile

with zipfile.ZipFile(sys.argv[1]) as mod:
    classes = [name for name in mod.namelist()
               if name.startswith("classes/java/lang/") and name.endswith(".class")]
    if "classes/java/lang/Object.class" not in classes:
        raise SystemExit("java.base missing Object.class")
    mod.extractall(sys.argv[2], classes)
PYJMOD
"$jdk/bin/jar" --create --file "$scratch/abi.jar" -C "$scratch/abi" . -C "$scratch/base/classes" java/lang
cp "$scripts/hosted-menu-fixture_test.go" "$fixture"
mkdir "$out/multidex"
(cd "$web/apkc"; GOTOOLCHAIN=local GOWORK=off APKC_ANDROID_JAR="$scratch/abi.jar" APKC_MENU_FIXTURES="$out" PERMISSION_FIXTURE_DIR="$out" \
  APKC_EXACT_MULTIDEX_FIXTURES="$out/multidex" go test -mod=readonly -count=1 \
  -run '^(TestEmit(StandaloneMenuFixtures|BrowserVirtualPermissionFixture|StandalonePaintFixture|StandaloneEditTextFixture)|TestSesionIntercambiaMetodoExactoEnSegundoDex)$' .)
test -s "$out/paint.apk" && test -s "$out/edittext.apk"
test -s "$out/menu.apk" && test -s "$out/plain.apk" && test -s "$out/simulated-permission.apk"
test -s "$out/multidex/start.apk" && test -s "$out/multidex/modified.dex"
