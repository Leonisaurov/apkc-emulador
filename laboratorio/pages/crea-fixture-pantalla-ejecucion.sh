#!/usr/bin/env bash
set -euo pipefail
aapt2=$(realpath -e "${1:?aapt2 local}")
jar=$(realpath -e "${2:?android.jar local}")
d8=$(realpath -e "${3:?d8 local}")
out=$(realpath -m "${4:?APK output}")
jdk=$(realpath -e "${JAVA_HOME:?JDK local}")
work=$(mktemp -d)
trap 'rm -rf -- "$work"' EXIT
mkdir -p "$work/res" "$work/gen" "$work/classes" "$work/dex"
cat >"$work/AndroidManifest.xml" <<'XML'
<manifest xmlns:android="http://schemas.android.com/apk/res/android" package="com.hola.medida"><application android:label="Screen fixture"><activity android:name=".MainActivity" android:exported="true"><intent-filter><action android:name="android.intent.action.MAIN"/><category android:name="android.intent.category.LAUNCHER"/></intent-filter></activity></application></manifest>
XML
indice=0
for v in base:BASE port:PORT land:LAND sw600dp:SW sw600dp-land:SW_LAND; do
 q=${v%:*}; marca=${v#*:}; suf=""; [[ "$q" == base ]] || suf="-$q"
 indice=$((indice+1)); color=$(printf "#%02x2233" "$indice")
 mkdir -p "$work/res/"{layout,drawable,values}"$suf"
 cat >"$work/res/layout$suf/main.xml" <<XML
<LinearLayout xmlns:android="http://schemas.android.com/apk/res/android" android:orientation="vertical" android:layout_width="match_parent" android:layout_height="match_parent">
 <TextView android:id="@+id/main_probe" android:layout_width="match_parent" android:layout_height="wrap_content" android:text="$marca"/>
 <TextView android:id="@+id/metrics" android:layout_width="match_parent" android:layout_height="wrap_content"/>
 <include layout="@layout/included"/>
 <TextView android:id="@+id/style_probe" style="@style/Probe" android:layout_width="match_parent" android:layout_height="@dimen/probe" android:background="@drawable/probe" android:text="STYLED"/>
 <Button android:id="@+id/pulsar" android:layout_width="match_parent" android:layout_height="wrap_content" android:text="PULSAR"/>
</LinearLayout>
XML
 cat >"$work/res/layout$suf/included.xml" <<XML
<TextView xmlns:android="http://schemas.android.com/apk/res/android" android:id="@+id/inc_probe" android:layout_width="match_parent" android:layout_height="wrap_content" android:text="INCLUDE_$marca"/>
XML
 cat >"$work/res/drawable$suf/probe.xml" <<XML
<shape xmlns:android="http://schemas.android.com/apk/res/android"><solid android:color="$color"/></shape>
XML
 cat >"$work/res/values$suf/probe.xml" <<XML
<resources><string name="probe">$marca</string><dimen name="probe">${indice}0dp</dimen><style name="Probe"><item name="android:textColor">$color</item><item name="android:textSize">${indice}0sp</item></style><string-array name="probe"><item>$marca</item></string-array></resources>
XML
done
if [[ "${APKC_PREFLIGHT_NEGATIVO:-}" == 1 ]]; then
 mkdir -p "$work/res/values-night"
 printf '<resources><string name="probe">NIGHT_UNSUPPORTED</string></resources>\n' >"$work/res/values-night/probe.xml"
fi
"$aapt2" compile --dir "$work/res" -o "$work/res.zip"
"$aapt2" link --manifest "$work/AndroidManifest.xml" -I "$jar" --min-sdk-version 13 --target-sdk-version 34 --java "$work/gen" -o "$work/base.apk" "$work/res.zip"
cat >"$work/MainActivity.java" <<'JAVA'
package com.hola.medida;
import android.app.Activity;
import android.content.res.Configuration;
import android.os.Bundle;
import android.os.Build;
import android.util.DisplayMetrics;
import android.view.View;
import android.widget.TextView;
public class MainActivity extends Activity {
 int n=0;
 public void onCreate(Bundle b){
  super.onCreate(b);setContentView(R.layout.main);show();
  findViewById(R.id.pulsar).setOnClickListener(new View.OnClickListener(){
   public void onClick(View v){n++;show();}
  });
 }
 void show(){
  Configuration c=getResources().getConfiguration();
  DisplayMetrics d=getResources().getDisplayMetrics();
  DisplayMetrics w=new DisplayMetrics();getWindowManager().getDefaultDisplay().getMetrics(w);
  String s=getResources().getString(R.string.probe);
  String a=getResources().getStringArray(R.array.probe)[0];
  ((TextView)findViewById(R.id.metrics)).setText(s+"/"+a+":"+c.screenWidthDp+"x"+c.screenHeightDp+":"+c.smallestScreenWidthDp+":"+c.orientation+":"+d.densityDpi+":"+d.widthPixels+"x"+d.heightPixels+":"+w.widthPixels+"x"+w.heightPixels+":"+Build.VERSION.SDK_INT+":"+n);
 }
}
JAVA
"$jdk/bin/javac" --release 8 -cp "$jar" -d "$work/classes" "$work/gen/com/hola/medida/R.java" "$work/MainActivity.java"
"$jdk/bin/jar" --create --file "$work/classes.jar" -C "$work/classes" .
JAVA_HOME="$jdk" "$d8" --lib "$jar" --min-api 13 --output "$work/dex" "$work/classes.jar"
python3 - "$work/base.apk" "$work/dex/classes.dex" "$out" <<'PY'
import sys, zipfile
with zipfile.ZipFile(sys.argv[1]) as src,zipfile.ZipFile(sys.argv[3],"w") as dst:
 for item in src.infolist():
  dst.writestr(item,src.read(item.filename))
 dst.write(sys.argv[2],"classes.dex",compress_type=zipfile.ZIP_STORED)
PY
