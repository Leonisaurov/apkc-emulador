# Two native Swing windows across the console switch

This locally authored fixture tests the production browser input/presentation
path with the sealed optional C1 disk. It opens two real Swing top-level
windows. Their fields have different colors; a right arrow changes only the
receiving field's color and prints its identity. Two tactile clicks move
focus from ALPHA to BETA. The browser switches to the console and back before
sending exactly one focus-tagged arrow. The guest should leave the existing
BETA owner alone, and ALPHA must remain unchanged.

Build from this directory using the configured OpenJDK 21 compiler:

    mkdir -p "$WORK/classes"
    javac -source 8 -target 8 -d "$WORK/classes" TwoWindows.java
    jar --create --file "$WORK/two-windows.jar" --date=2026-01-01T00:00:00Z --main-class TwoWindows -C "$WORK/classes" .

Serve the prepared direct C1 distribution with the repository server:

    python3 ../../../../servir.py "$DIST" --java-desktop-only --port 0

Use the printed loopback *origin*, without the `/java-desktop/` suffix:

    CHROME=/path/to/chrome-headless-shell node verify.cjs "$ORIGIN" "$DIST/java-desktop/guest-disk" "$WORK/two-windows.jar"

The verifier pins both local inputs. It uses a 425×825 touch viewport,
blocks non-loopback requests, and requires the guest NIC-free, read-only CD,
UID/capabilities and optional C1 receipts. The test covers an opted-in
Chromium/v86 run with existing X11 focus, not all window managers or physical
mobile devices. The browser, launcher, guest, and default profile are not changed.

Initial result: both windows painted and emitted real focus transitions
BETA→ALPHA→BETA for tactile commands `C2 1 100 145` and `C2 2 450 145`.
The first verifier had only compared unchanged pixels after switching back,
which are supposed to remain cached until a fresh capture. Its early arrow
was blocked by the input gate (no command reached the guest). The verifier
then awaited a strictly newer presented frame. In the second run, the
first new capture arrived (frame 1→2), the browser sent exactly one
`F N right`, and frame 3 remained unchanged while frame 4 changed only
BETA to `[222,154,34,255]`. ALPHA stayed `[32,100,188,255]`.
The guest reported exactly one `TWO_WINDOWS_ARROW BETA` and no ALPHA arrow,
with no forced focus receipt. Normal UI close disposed the VM and Chromium
reported no page errors or external requests.
