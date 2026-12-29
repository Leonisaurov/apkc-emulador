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
DEX gates plus the real-APK state and route tests passed using the integrated
Web preview source after exact materialization of all 52 `preview*.go` files.
The fixture tests exercise the preview entry point with actual DEX, verifying
`Pulsos: 1`, rows 1–8, and the rendered route argument `Detalle 7`.

Negative mutation control: removing the known-empty singleton model makes the
same APK test fail in the observed Navigation path at
`LinkedHashSet.addAll` with `Set.addAll: collection without modeled elements`.
Restoring the model makes the focused suite pass.

A two-click CLI run now renders `details/7`. Before the fix, `_currentBackStack`
already held the `details/{itemId}` entry while `_visibleEntries` still held
only `home`; preview selected that stale transition flow. Preferring the
current back stack is the smallest synchronous preview fix. The new real-APK
route test failed before the change and passes after it.

The real DEX's `Volver` callback now returns to home in the same session. The
trace narrowed the previous exception to reversed queue processing. Before the
fix, `NavController.popBackStackInternal(IZZ)Z` saw the live Kotlin `ArrayDeque`
in graph/home/detail order and called the DEX method
`kotlin.collections.CollectionsKt.reversed(Iterable): List`. Its returned list
still had graph/home/detail order. The method then built navigator operations
`[ComposeNavGraphNavigator, ComposeNavigator, ComposeNavigator]` and passed the
top detail entry (`details/{itemId}`, navigator `composable`) with the first,
graph navigator to `executePopOperations`. That navigator's DEX state only
owned the graph entry, so `List.contains(detailEntry)` threw the observed
`IllegalStateException`.

A temporary trace also confirmed provider lookups themselves were correct:
`navigation` returned `ComposeNavGraphNavigator`, and `composable` returned
`ComposeNavigator`. The controller queue was not empty and the failure was not
an entry-equality defect. A generic `List.contains`/`indexOf` trial did not
change the failing result and was reverted. The narrow production fix now
implements Kotlin `CollectionsKt.reversed(Iterable): List` over modeled
collections by copying their live elements and reversing that copy; unknown
collections continue through the existing DEX path. This preserves the
collection contents and order contract without rebuilding navigation state.

Regression evidence: before the fix, the new pinned-APK test failed on the
same-session sequence increment -> `Detalle 7` -> `Volver`, leaving
`[Detalle 7, Volver]`. After the fix it passes and asserts home, `Pulsos: 1`,
and no `Detalle 7` or `Volver`. The APK SHA-256 is
`bb31c50b762aea3587a719abfd6aed28f4a7cb86951ce20712e04d9e51a00bb2`.

The historical APK was unavailable in the authorized workspace, so its exact
behavior remains unverified. No device/browser/full Compose claim is made.

## Next milestone

The locally focused DEX/preview gate now covers the same-session return path.
The historical APK artifact is still unavailable, and this does not qualify a
browser or Android device. Keep Studio/Web pins unchanged until those separate
integration gates are run against this source.

## Combined candidate

`work/apkc-compose-string-split-integration` merges the Compose forward fix
(`c236b306b8b652d5fa03abe16895d98103488e5d`) with the verified Java
`String.split` line ending at `42c99bfec9185483e413f22536c8c2c634b8a0a0`.
Their common emulator base is `6d7b6269b1b624a46d89f383ce590436468b9619`.
The edits to `previewinterprete.go` are in separate regions; the merge was
clean. The combined candidate passes six existing Compose DEX gates, real-APK state,
route, and same-session pop gates, and the synthetic plus four D8-decoded
String.split cases from DEX SHA-256
`9f6b163285dd5e9f5a57e332cadc387f655e27e4a63231e6673d0f1a1070aa49` (see
`CHECKPOINT_STRING_SPLIT.md`). It remains an isolated candidate, not a pin
change or merge to main.
