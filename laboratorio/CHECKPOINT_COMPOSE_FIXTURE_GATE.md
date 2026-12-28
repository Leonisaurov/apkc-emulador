# Compose fixture gate checkpoint

**Branch/base:** `work/compose-navigation-gate`, starting at
`fcbe609ee2db0f8ffcb5179a0b6464b105f7edef` (integrated emulator base). This
checkpoint covers emulator interpreter behavior, focused DEX tests, and a new
first-party Compose source fixture. It does not change integration pins.

## SDK provenance

Retrieved owner APKC-Web workflow artifact `18021108296` from
`Leonisaurov/apkc-web`. The API34 full jar SHA-256 is
`747c4824e9205e64347ba7fc137e7c9b9661adc220ec03b008eb802af85d4674`; the
minimal jar SHA-256 is
`5718408e5f2908831ef2d19acb5eb82aa28d7e32dea4456f655fd7ee187f8841`.
Both match the requested artifact hashes. These test inputs are not checked in.

## Changes and fixture

The fixture source is `fixtures/compose-navigation-repro/`. It is built with
Kotlin/D8 and pinned Compose/Navigation dependencies. The APK used for the
local test had SHA-256
`bb31c50b762aea3587a719abfd6aed28f4a7cb86951ce20712e04d9e51a00bb2`.
This is a separate reproducible fixture, not the historical APK whose hash is
`fe55cf2d3f473064996bcbcf172758e283233acd124d34457d12b9721b5d1284`.

Focused interpreter changes:

- Recognize only known Kotlin/JDK empty collection singleton descriptors as
  empty sources; unknown collections remain unmodeled.
- Model the observed `Set.addAll`, map/set `isEmpty`, and read `Map.get` values
  from the backing store written by modeled `Map.put`.
- Format a boxed `Integer` passed to `StringBuilder.append(Object)` using its
  numeric string value.

## Evidence and limits

With the authenticated API34 jar and generated APK, the six existing focused
DEX gates plus `TestComposeNavigationReproFixtureReal` passed using the
integrated Web preview source after exact materialization of all 51
`preview*.go` files. The new fixture test exercises the preview entry point
with the actual DEX and one Compose state click, verifying `Pulsos: 1`, rows
1–8, and the Navigation button in the rendered model.

Negative mutation control: removing the known-empty singleton model makes the
same APK test fail in the observed Navigation path at
`LinkedHashSet.addAll` with `Set.addAll: collection without modeled elements`.
Restoring the model makes the focused suite pass.

A two-click CLI run records both pulsations, but the final rendered content
remains at `home`; `details/7` is not published. Navigation is therefore not
qualified. The historical APK was unavailable in the authorized workspace,
so its exact behavior remains unverified. No device/browser/full Compose claim
is made.

## Next milestone

Trace the second click through Navigation Compose 2.8.2 and identify the first
state transition the preview fails to publish. Add an actual-D8 regression for
that transition. Re-run the historical APK only if its authorized artifact
becomes available; keep broader device/browser qualification separate.
