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
mkdir -p "$scratch"/{abi,src/android/{app,content/pm,os,view,widget}}
cat >"$scratch/src/android/os/Bundle.java" <<'JAVA'
package android.os;
public class Bundle {}
JAVA
cat >"$scratch/src/android/view/View.java" <<'JAVA'
package android.view;
public class View {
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
}
JAVA
cat >"$scratch/src/android/app/Activity.java" <<'JAVA'
package android.app;
public class Activity {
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
"$jdk/bin/jmod" extract --dir "$scratch/base" "$base"
"$jdk/bin/jar" --create --file "$scratch/abi.jar" -C "$scratch/abi" . -C "$scratch/base/classes" java/lang
cp "$scripts/hosted-menu-fixture_test.go" "$fixture"
mkdir "$out/multidex"
(cd "$web/apkc"; GOTOOLCHAIN=local GOWORK=off APKC_ANDROID_JAR="$scratch/abi.jar" APKC_MENU_FIXTURES="$out" PERMISSION_FIXTURE_DIR="$out" \
  APKC_EXACT_MULTIDEX_FIXTURES="$out/multidex" go test -mod=readonly -count=1 \
  -run '^(TestEmit(StandaloneMenuFixtures|BrowserVirtualPermissionFixture)|TestSesionIntercambiaMetodoExactoEnSegundoDex)$' .)
test -s "$out/menu.apk" && test -s "$out/plain.apk" && test -s "$out/simulated-permission.apk"
test -s "$out/multidex/start.apk" && test -s "$out/multidex/modified.dex"
