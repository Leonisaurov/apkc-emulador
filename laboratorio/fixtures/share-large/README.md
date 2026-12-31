# Emulator sharing 16 MiB acceptance fixture
Adapted from the owner's 79385156dbf37134b59f246771ad2f535263fb49 fixture. The three ternaries were expanded to ordinary conditionals to compile with APKC's native Java frontend. It generates 64 blocks of 262,144 bytes, with each block's first byte i+1 (i starts at 0); all remaining bytes are zero. The small buttons generate the original 12-byte text and include the negative no-read-grant case.
The local FileProvider type is a compiler shim for the emulator's recognized framework bridge, not a real Android ContentProvider. This fixture is only for testing the emulator, not installable Android functionality. No private APK or dependencies or credentials are required. From this project directory:
```sh
apkc build --compiler go --linker go --signer go --android-jar /path/to/qualified/android.jar --sdk-version 34 --codename 14 --keystore /path/to/test-only.keystore
```
Expected large payload hash independently computed by streaming the 64 fixed blocks (see acceptance log). The browser must not materialize the file until affirmative user consent, must reject tampering and stale/malformed capabilities, and must only download following the second trusted gesture.
