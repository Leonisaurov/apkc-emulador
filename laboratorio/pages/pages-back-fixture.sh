#!/usr/bin/env bash
# The Android declarations below are test-only ABI shapes, not a platform SDK.
# All Java bodies here are unused; the browser executes only the synthetic app.
set -euo pipefail
scripts=$(dirname "$(realpath "$0")")
web=$(realpath "${1:?materialized disposable APKC Web checkout}")
out=$(realpath -m "${2:?private fixture output directory}")
# Do not use the runner's ambient PATH/JRE: a javac can be present even
# when the matching java.base.jmod was omitted from that installation.
fail_jdk() { printf 'Studio Back fixture: %s\n' "$*" >&2; exit 2; }
test -n "${JAVA_HOME:-}" || fail_jdk 'set JAVA_HOME to a complete JDK (CI uses Temurin 17)'
jdk=$(realpath -e "$JAVA_HOME") || fail_jdk "JAVA_HOME does not exist: $JAVA_HOME"
for tool in java javac jar jmod; do
  test -x "$jdk/bin/$tool" || fail_jdk "missing executable $jdk/bin/$tool"
done
base="$jdk/jmods/java.base.jmod"
test -s "$base" || fail_jdk "JAVA_HOME lacks java.base.jmod: $base"
java_version=$("$jdk/bin/java" -XshowSettings:properties -version 2>&1 |
  awk '$1=="java.version" && $2=="=" {print $3}') || fail_jdk 'cannot identify java version'
javac_version=$("$jdk/bin/javac" -version 2>&1 |
  awk '$1=="javac" {print $2}') || fail_jdk 'cannot identify javac version'
jmod_version=$("$jdk/bin/jmod" --version) || fail_jdk 'cannot identify jmod version'
base_version=$("$jdk/bin/jmod" describe "$base" | awk 'NR==1 {print $1}') ||
  fail_jdk 'cannot identify java.base module version'
test -n "$java_version" && test "$java_version" = "$javac_version" &&
  test "$java_version" = "$jmod_version" &&
  test "$base_version" = "java.base@$java_version" ||
  fail_jdk "inconsistent JDK: java=$java_version javac=$javac_version jmod=$jmod_version module=$base_version"
expected="${STUDIO_BACK_JDK_MAJOR:-}"
if [ -n "$expected" ]; then
  case "$java_version" in "$expected"|"$expected".*) ;; *)
    fail_jdk "expected JDK $expected, found $java_version in JAVA_HOME" ;;
  esac
fi
printf 'Studio Back fixture: full JDK %s verified (java.base.jmod)\n' "$java_version"
test ! -e "$out"
mkdir -p "$out"
scratch=$(mktemp -d)
fixture="$web/apkc/studio_pages_callback_fixture_test.go"
test ! -e "$fixture"
trap 'rm -rf -- "$scratch"; rm -f -- "$fixture"' EXIT
mkdir -p "$scratch"/{classes,src/android/{app,content,os,view,widget}}
cat > "$scratch/src/android/os/Bundle.java" <<'JAVA'
package android.os;
public class Bundle {}
JAVA
cat > "$scratch/src/android/content/Context.java" <<'JAVA'
package android.content;
public class Context {}
JAVA
cat > "$scratch/src/android/content/Intent.java" <<'JAVA'
package android.content;
public class Intent {
    public Intent(Context owner, Class<?> destination) {}
}
JAVA
cat > "$scratch/src/android/view/View.java" <<'JAVA'
package android.view;
public class View {
    public interface OnClickListener { void onClick(View view); }
    public void setOnClickListener(OnClickListener callback) {}
}
JAVA
cat > "$scratch/src/android/widget/TextView.java" <<'JAVA'
package android.widget;
public class TextView extends android.view.View {
    public void setText(CharSequence text) {}
}
JAVA
cat > "$scratch/src/android/app/Activity.java" <<'JAVA'
package android.app;
public class Activity extends android.content.Context {
    protected void onCreate(android.os.Bundle bundle) {}
    public void setContentView(int id) {}
    public <T extends android.view.View> T findViewById(int id) { return null; }
    public void startActivity(android.content.Intent intent) {}
    public void finish() {}
    public void onBackPressed() {}
}
JAVA
"$jdk/bin/javac" --release 8 -d "$scratch/classes" "$scratch/src/android/"*/*.java
# The emitter also resolves java/lang against its supplied classpath. Reuse the
# runner's OpenJDK base signatures in the temporary JAR; do not package either
# library into the emitted fixture.
"$jdk/bin/jmod" extract --dir "$scratch/jdk-base" "$base"
"$jdk/bin/jar" --create --file "$scratch/android-abi.jar" -C "$scratch/classes" . \
  -C "$scratch/jdk-base/classes" java/lang
cp "$scripts/pages-back-fixture.go.txt" "$fixture"
(cd "$web/apkc"; GOTOOLCHAIN=local GOWORK=off APKC_ANDROID_JAR="$scratch/android-abi.jar" \
  STUDIO_BACK_APK="$out/callback.apk" go test -mod=readonly -count=1 -run '^TestStudioPagesBackFixture$' .)
test -s "$out/callback.apk"
