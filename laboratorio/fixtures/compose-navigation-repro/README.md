# Compose navigation reproduction fixture

This is a new first-party source fixture. It is separate from the historical
`navigation-fixture.apk` (SHA-256
`fe55cf2d3f473064996bcbcf172758e283233acd124d34457d12b9721b5d1284`). It pins
Android Gradle Plugin 8.6.1, Kotlin 2.0.20, Compose BOM 2024.09.03, Navigation
Compose 2.8.2, and Lifecycle 2.8.6. Dependency locking is enabled and
`app/gradle.lockfile` is checked in.

Build with JDK 21, Gradle 8.7, Android API 34 and build-tools 34.0.0:

```sh
cd laboratorio/fixtures/compose-navigation-repro
gradle --no-daemon :app:assembleDebug
sha256sum app/build/outputs/apk/debug/app-debug.apk
```

Run the focused test from the integrated APKC-Web Go package after materializing
this emulator source into its checkout:

```sh
sh laboratorio/materializar-preview.sh /path/to/apkc-emulador /path/to/apkc-web
cd /path/to/apkc-web/apkc
APKC_ANDROID_JAR=/path/to/android-stub-34-full.jar \
APKC_COMPOSE_REPRO_APK=/path/to/compose-navigation-repro/app/build/outputs/apk/debug/app-debug.apk \
go test -count=1 -run '^TestComposeNavigationReproFixture(Real|PublishesTypedRoute)$' .
```

The test runs the APK through the same preview model entry point used by
`apkc preview --pulsar`. The fixture covers initial Compose text, eight
lazy-list rows, a remembered counter click, and a Navigation button with
integer route argument 7. The counter click and `home` → `details/7` transition
pass. `Volver` renders, but its `popBackStack` click does not return to `home`
yet: this preview path leaves Navigation's internal `backQueue` empty.
Navigation is only partially qualified. This fixture also does not establish
general Compose compatibility, Android ART equivalence, scroll geometry or
animation fidelity.
