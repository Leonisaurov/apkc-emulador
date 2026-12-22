#!/usr/bin/env bash
set -euo pipefail
aapt2=$(realpath -e "${1:?aapt2 local}")
jar=$(realpath -e "${2:?android.jar local}")
out=$(realpath -m "${3:?APK output}")
work=$(mktemp -d)
trap 'rm -rf -- "$work"' EXIT
mkdir -p "$work/res"
cat >"$work/AndroidManifest.xml" <<'XML'
<manifest xmlns:android="http://schemas.android.com/apk/res/android" package="com.hola.pantalla"><application android:label="Synthetic screen resource fixture"/></manifest>
XML
indice=0
for v in base:BASE port:PORT land:LAND w900dp:W900 w450dp-h500dp:SUM sw600dp:SW sw600dp-land:SW_LAND; do
 qualifier=${v%:*}; marca=${v#*:}; suffix=""
 indice=$((indice+1)); color=$(printf "#%02x2233" "$indice")
 [[ "$qualifier" == base ]] || suffix="-$qualifier"
 mkdir -p "$work/res/"{layout,drawable,values}"$suffix"
 cat >"$work/res/layout$suffix/probe.xml" <<XML
<TextView xmlns:android="http://schemas.android.com/apk/res/android" android:layout_width="match_parent" android:layout_height="wrap_content" android:text="$marca"/>
XML
 cat >"$work/res/drawable$suffix/probe.xml" <<XML
<shape xmlns:android="http://schemas.android.com/apk/res/android"><solid android:color="$color"/></shape>
XML
 cat >"$work/res/values$suffix/probe.xml" <<XML
<resources><string name="probe">$marca</string><dimen name="probe">${indice}dp</dimen><style name="probe"><item name="android:textColor">$color</item></style><string-array name="probe"><item>$marca</item></string-array></resources>
XML
done
cat >"$work/res/values/base_only.xml" <<'XML'
<resources><string name="only_base">BASE_ONLY</string><string name="other_locale">base</string><string name="other_density">base</string><string name="other_night">base</string></resources>
XML
for v in es:other_locale mdpi:other_density night:other_night; do
 qualifier=${v%:*}; nombre=${v#*:}; mkdir -p "$work/res/values-$qualifier"
 printf '<resources><string name="%s">unsupported</string></resources>\n' "$nombre" >"$work/res/values-$qualifier/probe.xml"
done
"$aapt2" compile --dir "$work/res" -o "$work/res.zip"
"$aapt2" link --manifest "$work/AndroidManifest.xml" -I "$jar" --min-sdk-version 13 --target-sdk-version 34 -o "$out" "$work/res.zip"
