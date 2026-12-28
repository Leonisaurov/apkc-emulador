# Checkpoint: Compose fixture provenance gate

Base: `integracion-apkc-emulador` at
`6d7b6269b1b624a46d89f383ce590436468b9619`.
Dedicated branch: `work/compose-navigation-gate`.

## Change

`TestComposeNavigationFixtureReal` now checks the historical navigation APK's SHA-256
`fe55cf2d3f473064996bcbcf172758e283233acd124d34457d12b9721b5d1284` before parsing DEX.
This closes a provenance gap: previously any file supplied through `APKC_COMPOSE_APK` could
be presented as the historical Compose result. The added negative control proves that a
different input is rejected and reports the expected hash.

## Evidence

- Canonical Web source composition: `c4bf75ac322aebd5e45c5da8fe8194d8c7c5e4a5`.
- Emulator files materialized and byte-compared from this branch: 51/51, using
  `laboratorio/materializar-preview.sh`.
- Focused Go run on Go 1.24.4: 3 PASS and 7 SKIP. The hash rejection and two tests not
  requiring an Android SDK passed. Six synthetic Compose DEX tests skipped because
  `/sdk/android.jar` is absent. `TestComposeNavigationFixtureReal` skipped because the
  exact APK is absent.
- Negative control through `TestComposeNavigationFixtureReal` using a temporary wrong APK:
  failed as intended, reporting actual SHA-256
  `0ec3aa085f273de997de4cafd422199a90146a88e7f5c1fecbed159854b29c92` and the expected
  historical SHA above.
- Local workspace and accessible Library files did not contain the historical APK or its
  original source project. Integrated CI run `49918882543` has no downloadable artifacts.

This is a fixture identity gate, not a new Compose compatibility result. No real APK DEX
execution, touch path, Chromium/OPFS run, or physical-device comparison was performed.

## Next milestone

Recover the exact owner artifact with the recorded SHA and a compatible Android SDK stub,
then run `TestComposeNavigationFixtureReal` and the emulator's actual preview entry point
with the two recorded interactions. Keep any newly rebuilt source fixture separately named,
pinned and evidenced; never use it to satisfy this hash gate.
