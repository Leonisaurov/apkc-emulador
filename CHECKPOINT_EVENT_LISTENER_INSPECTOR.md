# Event listener snapshot checkpoint

Base: `d493e3b377bbf8d9f5546d0021de9db620c71431` (the isolated
`work/event-listener-inspector-api-20270103` review branch).

This slice adds a read-only `ejecucion.oyentes_evento` snapshot and
`ejecucion.generacion_oyentes`. Rows identify the view resource, event, registration
kind, runtime listener class, resolved callback class/method/prototype, and DEX
debug source file/line when those data exist. The snapshot does not call callbacks.
The generation is a listener-registry revision; Studio must pair it with the active
session identity before using a row.

The runtime now removes prior click registrations when `setOnClickListener` replaces
them, treats Dalvik zero as a null listener, and does not restore XML `android:onClick`
after an explicit programmatic null. `removeTextChangedListener` removes the matching
registered object and republishes the remaining watchers. Source positions come from
the resolved callback method's own DEX and `debug_info_item`, including after DEX
replacement.

## Evidence

Focused first-party Java-to-DEX tests passed through the Web integration materializer
with Go `1.24.4` and Android SDK Platform 34 rev 3. The `android.jar` SHA-256 was
`6cea1df3efb77103ac3e2beb9bf4718964b0e0869ab16d39d29d5cbae1c147ad`.

Passing tests: `TestElPreviewEscribeYMarcaLoQueSeLePide`,
`TestElPreviewEnlazaElOnClickDeclarativoDelLayout`,
`TestElPreviewOnClickProgramaticoGanaAlDelLayout`,
`TestSetOnClickListenerNullQuitaElDeclarativoYNoSeInvoca`,
`TestListenerEventoEsSnapshotReadOnlyYQuitarTextWatcherEsEfectivo`, and
`TestListenerEventoNoAnunciaAndroidOnClickSinMetodoResoluble`.

The synthetic fixture proves XML and programmatic click metadata, last click
registration wins, explicit null removes the effective click, one of two TextWatchers
can be removed while the other continues receiving input, unresolved XML callbacks
are not advertised, and repeated live-session reads do not execute or duplicate rows.

## Limits and next work

Studio UI and source navigation are not wired here. `SourceFile` can be only a basename;
Studio must require matching installed-artifact and project-source manifest/digests,
and decline ambiguous or stale mappings. This runtime response does not mint a session
identifier, so Studio must bind it to its own live session key. Callback activation
from the inspector is outside this slice.

The separate live XML resource-rebind defect remains open. Root's reproduced three-layout
fixture had DEX SHA-256
`8facdd5be749a0dff3e2d3071f225c1c4a65f4e74565adc203f7211c399a6e1d`: after a resource-only
swap, the declared callback stayed stale (count `1` became `2`, rather than `11`); removing
the attribute still invoked it (count `3`) and left it advertised. Root's characterization
archive is `libfile_8955011c5648819197c423b545eb74f9`, SHA-256
`fe653dfe763b4a2e0fc83a3d88cbf39af84c8e60a34f2b5998eb619bc80cbe69`. This checkpoint
does not claim to fix resource-only live rebind.
