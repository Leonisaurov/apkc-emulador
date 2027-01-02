# Checkpoint: listener identity and XML rebind

Review branch: `work/event-listener-inspector-api-20270103`

Starting commit: `3fc730e479c1c22f6a423be9d40c007d302051d4`

Current commit: `d211e280360f691265580ca24f8303d0c915c3a2`

## Implemented

- `setOnClickListener` replacement is keyed by the actual `View` object. Two attached buttons with the same resource ID no longer delete each other's callback; idless attached views keep their own callback.
- Read-only listener rows carry a per-session View instance ID and an exact `vista-codigo-0...` target when the live programmatic tree proves the path. Detached or ambiguous rows are explicitly nonselectable.
- Resource-only HotSwap validates the complete candidate XML callback set and candidate rendering before mutating the live session. It then replaces XML callbacks, removes callbacks whose XML attribute disappeared, and retains explicit programmatic listeners including `setOnClickListener(null)`.
- Invalid or unresolved `android:onClick` methods reject the swap and preserve the previous APK, callback, and session state.

## Evidence

The original historical rebind APK/DEX from the owner handoff was not present in this workspace. The new first-party test is an explicitly separate equivalent fixture: its `classes.dex` is emitted from the checked-in Java test source by the repository's DEX fixture builder. It verifies XML `sumar` (+1), resource-only layout rebind to `sumarDiez` (+10), then removal: the same live session reports Pulsos 1, then 11, then no further callback. Separate cases check a programmatic override, explicit null, and invalid callback rollback. Same-ID A/B and no-ID C callbacks are separately dispatched and all three rows have distinct instance targets; a detached View is nonselectable.

Focused command passed on Go 1.24.4 with SDK API 34:

```sh
APKC_ANDROID_JAR=/tmp/apkc-sdk34/platforms/android-34/android.jar \
GOCACHE=/tmp/apkc-event-listener-gocache \
GOPATH=/tmp/apkc-event-listener-gopath \
/tmp/go1244/bin/go test ./... -run 'TestElInterpreteEjecutaOnCreateYCapturaElSetText|TestHotSwapRecursosReenlazaOnClickXMLEnSesionViva|TestHotSwapRecursosPreservaOverrideProgramaticoYNulidadExplicita|TestHotSwapRecursosInvalidoConservaCallbackYEstado|TestListenersDistintasInstanciasNoSePisanPorResourceID|TestListenerDeVistaDesconectadaNoQuedaSeleccionable|TestElPreviewEnlazaElOnClickDeclarativoDelLayout|TestElPreviewOnClickProgramaticoGanaAlDelLayout|TestSetOnClickListenerNullQuitaElDeclarativoYNoSeInvoca' -count=1
```

The SDK `android.jar` SHA-256 was `6cea1df3efb77103ac3e2beb9bf4718964b0e0869ab16d39d29d5cbae1c147ad`. The materializer used the exact 62 `preview*.go` files from this Emulator checkout in the existing Web `apkc` module.

The full `go test ./...` was attempted. It did not qualify cleanly in this environment: unrelated suites require `JAVAC17` and `APKC_STUB_JAR`; other tests require writable `/home/agent/.cache/apkc-web`; one test's nested Go build failed VCS stamping because this materialized module has no matching Git metadata. Focused listener and session tests pass, but that result is not a full package qualification.

## Remaining work

- No Studio UI was changed. Studio currently renders `ejecucion.oyentes`; wiring the richer `oyentesEvento` snapshot, exact method/prototype display, and source navigation still needs artifact/project-source digest binding and real Chromium/Firefox UI tests.
- A DEX source basename alone is not enough to enable navigation. Imported or stale APKs must remain nonnavigable unless the loaded artifact and project-source mapping are verified.
- The owner supplied no exact historical APK for the original resource-rebind reproduction here, so this checkpoint does not claim an exact historical-fixture match.
