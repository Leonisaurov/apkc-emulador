# Dalvik Java `String.split` checkpoint

**Date:** 2026-12-28 UTC  
**Starting base:** `integracion-apkc-emulador` at `6d7b6269b1b624a46d89f383ce590436468b9619`  
**Work branch:** `work/dalvik-string-split-java` (dedicated; push only this branch)

## Fault and change

The Dalvik `String.split` stub used Go's regex engine and always emitted an empty prefix when the first delimiter match was zero-width at offset 0. Java omits that prefix for a zero-width initial match, while retaining it for a positive-width match. The fixture also checks Java's `\\Q...\\E` literal quoting and positive split limits.

The stub now compiles with the existing Java-regex translator and skips only an initial zero-width delimiter. Positive-width delimiters and positive split limits keep their previous behavior. The quoted-literal case was already accepted before the change; it remains a regression check for the shared translator. No native, framework, gitlink, or shared API changes.

## Evidence

- Before fix: a focused test entered `maquinaDalvik.invoca` for `String.split("^")` on `"abc"`; it returned two elements instead of one.
- D8 fixture: first-party Java source in `laboratorio/fixtures/string-split/`, compiled with D8 8.2.2-dev to DEX 035. DEX SHA-256: `9f6b163285dd5e9f5a57e332cadc387f655e27e4a63231e6673d0f1a1070aa49`.
- OpenJDK 21 source-file oracle in `OpenJdkOracle.java`: `"abc".split("^")` → `[abc]`; `"abc".split("a")` → `[, bc]`; `"a.b.".split("\\Q.\\E")` → `[a, b]`; `"a.b.c".split("\\Q.\\E", 2)` → `[a, b.c]`.
- Negative control: the exact D8 test against the original integrated-base interpreter fails only the zero-width case (2 results instead of 1). The fixed interpreter passes all four decoded-DEX cases.
- The matching synthetic and D8-decoded tests pass on Go 1.24.4 after exact materialization into `apkc-web` `c4bf75ac322aebd5e45c5da8fe8194d8c7c5e4a5`.
- Regex coverage is limited to the cases exercised and the existing Java-regex translator subset; this change does not claim complete `java.util.regex.Pattern` compatibility. Lookbehind, backreferences, and other unsupported Java regex features remain outside this checkpoint.
- `go test -count=1 -run '^(TestStringSplitMatchesJavaLeadingZeroWidthAndQuotedPatterns|TestCompose)' .` passed. Compose APK and SDK-backed cases skipped because their real APK/Android SDK inputs are absent; these skips do not qualify Compose, browser, OPFS, or device behavior.
- Added `.github/workflows/dalvik-string-split.yml`: branch-scoped, read-only, nonpublishing CI that pins the Web source, hashes the SDK downloads, builds the fixture, checks the OpenJDK oracle, and runs only the two split tests. No production secrets are requested.
- CI run `52224244918` passed on source SHA `2f898156ca03bfccdddcdd5582de5e4aa68e2f52`; evidence artifact `18021138564` (2,261 bytes, retained through 2027-01-04 UTC).

## Next milestone

Keep the fixture as the gate for these exact `String.split` cases. Add any broader regex behavior only with a separate OpenJDK + D8 oracle and tests that identify the supported subset. Keep D21.28 candidate and PR #1 coordination separate.
