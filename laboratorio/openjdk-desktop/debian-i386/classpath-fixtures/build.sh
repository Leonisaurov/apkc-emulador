#!/bin/sh
# Source-only fixture: build a standard thin JAR + explicitly selected multi-release library.
set -eu
here=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
mkdir -p "${1:?output directory}"
cd "$1"
mkdir -p classes-v8 classes-v17 classes-app
javac --release 8 -d classes-v8 "$here/v8/Palette.java"
javac --release 17 -d classes-v17 "$here/v17/Palette.java"
javac --release 8 -cp classes-v8 -d classes-app "$here/App.java"
jar --create --file palette.jar -C classes-v8 . --release 17 -C classes-v17 .
printf 'Manifest-Version: 1.0\nMain-Class: example.app.App\nClass-Path: palette.jar\n\n' > app.mf
jar cfm thin.jar app.mf -C classes-app .
# Authored controls: missing library, foreign URL or nested classpath are rejected before main.
printf 'Manifest-Version: 1.0\nMain-Class: example.app.App\nClass-Path: https://invalid.invalid/palette.jar\n\n' > foreign.mf
jar cfm foreign.jar foreign.mf -C classes-app .
printf 'Manifest-Version: 1.0\nClass-Path: adjacent.jar\n\n' > transitive.mf
jar cfm transitive.jar transitive.mf -C classes-v8 .
