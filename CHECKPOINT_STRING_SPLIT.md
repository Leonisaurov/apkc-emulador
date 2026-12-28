# Dalvik Java `String.split` checkpoint

**Date:** 2026-12-28 UTC  
**Starting base:** `integracion-apkc-emulador` at `6d7b6269b1b624a46d89f383ce590436468b9619`  
**Work branch:** `work/dalvik-string-split-java` (local, dedicated; no push or merge)

## Fault and change

The Dalvik `String.split` stub used Go's regex compiler and always emitted an empty prefix when the first delimiter match was zero-width at offset 0. Java omits that prefix for a zero-width initial match, while retaining it for a positive-width match. Java also accepts `\\Q...\\E` literal quoting, which the Go regex compiler rejected.

The stub now compiles with the existing Java-regex translator and skips only an initial zero-width delimiter. Positive-width delimiters and positive split limits keep their previous behavior. No native, framework, gitlink, or shared API changes.

## Evidence

- Before fix: a focused test entered `maquinaDalvik.invoca` for `String.split("^")` on `"abc"`; it returned two elements instead of one.
- OpenJDK 21 source-file oracle: `"abc".split("^")` → `[abc]`; `"abc".split("a")` → `[, bc]`; `"a.b.".split("\\Q.\\E")` → `[a, b]`; `"a.b.c".split("\\Q.\\E", 2)` → `[a, b.c]`.
- After fix: matching four-case Dalvik invoke regression passes on Go 1.24.4 after exact materialization into `apkc-web` `c4bf75ac322aebd5e45c5da8fe8194d8c7c5e4a5`.
- `go test -count=1 -run '^(TestStringSplitMatchesJavaLeadingZeroWidthAndQuotedPatterns|TestCompose)' .` passed. Compose APK and SDK-backed cases skipped because their real APK/Android SDK inputs are absent; these skips do not qualify Compose, browser, OPFS, or device behavior.

## Next milestone

Use a fixed, user-authorized real APK or a checked-in self-contained D8 fixture to verify the same split behavior through decoded DEX rather than a synthetic `method_id`, then run the matching nonpublishing CI gate. Keep D21.28 candidate and PR #1 coordination separate.
