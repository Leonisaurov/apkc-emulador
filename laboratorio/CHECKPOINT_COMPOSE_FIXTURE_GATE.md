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

The real DEX's `Volver` callback runs, but `popBackStack()` leaves the rendered
output on `details/7`. A same-session trace shows the captured callback
NavController and its `backQueue` are the same objects across forward and pop.
After forward navigation the Kotlin `ArrayDeque` has raw `size=3`, with
`elementData[0..2]` holding the graph, `home`, and detail entries. The first
pop does not take an empty-queue path. DEX execution proceeds through
`NavHostController.popBackStack()Z`, `NavController.popBackStack()Z`,
`NavController.popBackStack(IZZ)Z`, `NavController.popBackStackInternal(IZZ)Z`,
`NavController.executePopOperations(Ljava/util/List;Landroidx/navigation/NavDestination;ZZ)Z`,
and `NavController.popBackStackInternal(Landroidx/navigation/Navigator;Landroidx/navigation/NavBackStackEntry;ZLkotlin/jvm/functions/Function1;)V`.
That calls the `Navigator.popBackStack(NavBackStackEntry,Z)V` implementation on
`ComposeNavGraphNavigator`, which throws
`IllegalStateException: popBackStack was called with androidx.navigation.NavBackStackEntry which does not exist in back stack java.util.ArrayList`.
No queue removal follows that exception. The provider maps `navigation` to
`ComposeNavGraphNavigator` and `composable` to `ComposeNavigator`; both have a
`NavControllerNavigatorState`. After forward navigation, the controller's
current stack contains graph/home/detail, the graph navigator state's list
contains the graph entry, and the Compose navigator state's list contains
home/detail. The failure therefore occurs during navigator-owned membership,
not because the controller deque is empty.

A temporary trace confirmed that the failing path calls `List.contains` on an
`ArrayList`-backed state list with a distinct `NavBackStackEntry` reference.
The interpreter's old contains stub compared map-key representations, which
can use identity rather than the guest `List.equals` contract. A trial change
made `List.contains` delegate to the guest `indexOf` implementation (identity,
then guest `equals(Object)`); the actual same-session DEX sequence
increment -> `Detalle 7` -> `Volver` still threw the same exception and rendered
`[Detalle 7, Volver]`. The change was reverted because it did not establish a
repair. The exact entry object/equals result at the failing membership call
remains unproven, so no safe fix or return-to-home pass is claimed.

The historical APK was unavailable in the authorized workspace, so its exact
behavior remains unverified. No device/browser/full Compose claim is made.

## Next milestone

Trace the exact `NavBackStackEntry` passed into `ComposeNavGraphNavigator`'s
membership check, the navigator-owned list contents, and the invoked DEX
`equals(Object)` path. Identify the first mismatch before changing semantics.
Do not rebuild the list from StateFlow data. Keep the same-session return-to-home
regression as a diagnostic until that membership fix is demonstrated; require
`Compose fixture`, `Pulsos: 1`, and absence of `Detalle 7`/`Volver` after pop.
Re-run the historical APK only if its authorized artifact becomes available;
keep broader device/browser qualification separate.

## Combined candidate

`work/apkc-compose-string-split-integration` merges the Compose forward fix
(`c236b306b8b652d5fa03abe16895d98103488e5d`) with the verified Java
`String.split` line ending at `42c99bfec9185483e413f22536c8c2c634b8a0a0`.
Their common emulator base is `6d7b6269b1b624a46d89f383ce590436468b9619`.
The edits to `previewinterprete.go` are in separate regions; the merge was
clean. The combined candidate passes six existing Compose DEX gates, both
real-APK state/route gates, and the synthetic plus four D8-decoded String.split
cases. It remains an isolated candidate, not a pin change or merge to main.
