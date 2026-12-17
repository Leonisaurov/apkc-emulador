#!/usr/bin/env bash
# Synthetic and project-authored; no retail APK or SDK goes into Pages.
set -euo pipefail
if [[ $# != 3 ]]; then
  printf 'Uso: %s apkc android.jar salida.apk\n' "$0" >&2
  exit 2
fi
base=$(cd "$(dirname "$0")" && pwd)
apkc=$(realpath "$1"); jar=$(realpath "$2"); salida=$(realpath -m "$3")
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
cp -r "$base/../fixtures/contador" "$tmp/proyecto"
cd "$tmp/proyecto"
grep -q 'android:text="SUMAR"' res/layout/main.xml
sed -i 's|android:text="SUMAR"|android:text="PULSAR"|;s|</LinearLayout>|<TextView android:id="@+id/locale_probe" android:layout_width="match_parent" android:layout_height="56dp" android:text="@string/locale_probe"/></LinearLayout>|' res/layout/main.xml
for par in values:BASE values-es:ESPANA values-es-rMX:MEXICO; do
  dir=${par%:*}; valor=${par#*:}
  mkdir -p "res/$dir"
  printf '<resources><string name="locale_probe">LOCALE_%s</string></resources>\n' "$valor" >"res/$dir/strings.xml"
done
"$apkc" debug-keystore --out "$tmp/key" --storepass android --keyalias androiddebugkey
"$apkc" build --compiler go --linker go --android-jar "$jar" --sdk-version 34 --codename 14 \
  --keystore "$tmp/key" --storepass android --keyalias androiddebugkey
cp build/app.apk "$salida"
