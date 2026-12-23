#!/usr/bin/env bash
# Source-level checks with optional Chromium and prepared distribution gates.
set -euo pipefail
lab=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
desktop="$lab/openjdk-desktop/debian-i386"
browser=0
dist=
help() {
    echo "Usage: bash laboratorio/verify-java-desktop.sh [--browser] [--dist DIRECTORY]"
}
while (($#)); do
    case "$1" in
        --browser) browser=1; shift ;;
        --dist) [[ $# -ge 2 && -z "$dist" ]] || { help >&2; exit 2; }
                dist=$2; shift 2 ;;
        -h|--help) help; exit ;;
        *) help >&2; exit 2 ;;
    esac
done
for script in \
    "$desktop"/test-desktop-{session,live-refresh,refresh-receipt,click-receipt,suspend}.cjs \
    "$desktop"/test-{local-jar,jar-classpath,local-elf}-iso.cjs \
    "$desktop/test-gamepad-input.cjs" \
    "$lab"/terminal/test-{terminal,graphics-model,sixel,iterm-image,iterm-multipart,kitty-image,kitty-multipart,kitty-png}.mjs; do
    node "$script"
done
node "$lab/terminal/terminfo/test-terminfo.mjs"
for script in "$desktop"/test-{mixed-x11-wide-profile,mixed-x11-capture-lifecycle,terminal-argv-profile,desktop-terminfo-cli}.py \
    "$desktop"/javafx-fixture/test-{prepare,profile,build-cli}.py "$desktop"/test-mixed-x11-c1-{gate,profile}.py \
    "$desktop"/swt-fixture/gtk3-dialog/test-{prepare-local,build-cli}.py; do
    python3 "$script"
done
printf '%s\n' 'APKC_DESKTOP_SOURCE_CHECKS_OK'
if ((browser)); then
    node "$desktop/test-desktop-suspend-browser.cjs"
    node "$desktop/probar-controles-moviles.cjs"
    node "$desktop/test-desktop-navigation-browser.cjs"
    node "$desktop/test-desktop-pointer-layout-browser.cjs"
    node "$desktop/test-desktop-wheel-browser.cjs"
    node "$desktop/test-desktop-editing-browser.cjs"
    node "$desktop/test-desktop-case-browser.cjs"
    node "$desktop/test-mixed-view-browser.cjs" --wide --live
    node "$desktop/test-mixed-view-browser.cjs" --gamepad --sticky-actions --enter-focus
    node "$desktop/test-terminal-host-focus-browser.cjs"
    node "$desktop/test-gamepad-browser.cjs"
    node "$desktop/test-mixed-view-browser.cjs" --c1
    node "$desktop/javafx-fixture/test-chooser.cjs"
    node "$lab/terminal/test-terminal-browser.mjs"
    node "$lab/terminal/test-screen-flash-browser.mjs"
    node "$lab/terminal/test-classic-mouse-browser.mjs"
    node "$lab/terminal/test-utf8-mouse-browser.mjs"
    node "$lab/terminal/test-area-attributes-browser.mjs"
    node "$lab/terminal/test-xtgettcap-browser.mjs"
    printf '%s\n' 'APKC_DESKTOP_CHROMIUM_COMPONENT_CHECKS_OK (no guest boot)'
fi
if [[ -n "$dist" ]]; then
    python3 "$lab/verify-java-desktop-dist.py" "$dist"
fi
