#!/usr/bin/env python3
"""Agrega a una distribución los recursos de escritorio ya preparados, sin acceso de red."""
import argparse
import hashlib
import os
import re
from pathlib import Path
import shutil

from desktop_pins import V86, KERNEL

C1_PROFILE = 'mixed-x11-c1-profile.sha256'
C1_REQUIRES = ('terminal-profile.sha256', 'mixed-x11-profile.sha256')
C1_EXCLUDES = ('terminal-argv-profile.sha256', 'mixed-x11-argv-profile.sha256',
               'jar-intake-v2.sha256', 'javafx-profile.sha256',
               'native-profile.sha256', 'xcalc-profile.sha256')

def digest(path):
    with path.open('rb') as file:
        return hashlib.file_digest(file, 'sha256').hexdigest()

def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument('dist', type=Path)
    p.add_argument('v86', type=Path)
    p.add_argument('kernel', type=Path)
    p.add_argument('artifacts', type=Path)
    args = p.parse_args()
    dest = args.dist.resolve() / 'java-desktop'
    if not (dest / 'index.html').is_file() or dest.is_relative_to(Path(__file__).resolve().parent):
        p.error('primero prepara una distribución fuera de laboratorio/')
    assets = {name: args.v86 / name for name in V86}
    assets.update({'guest-kernel': args.kernel, 'guest-initrd': args.artifacts / 'boot.gz',
                   'guest-disk': args.artifacts / 'desktop.ext2'})
    try:
        for name, source in assets.items():
            if not source.is_file() or not 0 < source.stat().st_size <= 512 * 1024 * 1024:
                raise ValueError(f'recurso ausente o inválido: {source}')
            if name in V86 and digest(source) != V86[name]:
                raise ValueError(f'hash incorrecto: {name}')
        if digest(args.kernel) != KERNEL:
            raise ValueError('hash incorrecto: guest-kernel')
        pin = args.artifacts / 'native-profile.sha256'
        if pin.is_file():
            if pin.stat().st_size != 65 or not re.fullmatch(r'[0-9a-f]{64}\n', pin.read_text(encoding='ascii')):
                raise ValueError('perfil ELF inválido')
            assets['native-profile.sha256'] = pin
        xcalc = args.artifacts / 'xcalc-profile.sha256'
        if xcalc.is_file():
            if ('native-profile.sha256' not in assets
                    or pin.read_text(encoding='ascii') != 'da07d780ffa8bd651d7ccfb3b8523233f7fd636c7bd9f121c8646ce7ab325362\n'
                    or xcalc.stat().st_size != 65
                    or xcalc.read_text(encoding='ascii') != digest(assets['guest-disk']) + '\n'):
                raise ValueError('perfil incorporado de XCalc no corresponde al disco')
            assets['xcalc-profile.sha256'] = xcalc
        terminal = args.artifacts / 'terminal-profile.sha256'
        if terminal.is_file():
            if (terminal.stat().st_size != 65 or
                terminal.read_text(encoding='ascii') != digest(assets['guest-disk']) + '\n'):
                raise ValueError('perfil de terminal no corresponde al disco')
            assets['terminal-profile.sha256'] = terminal
        argv = args.artifacts / 'terminal-argv-profile.sha256'
        if argv.is_file():
            if ('terminal-profile.sha256' not in assets or argv.stat().st_size != 65
                    or argv.read_text(encoding='ascii') != terminal.read_text(encoding='ascii')):
                raise ValueError('el perfil de argumentos no corresponde al disco de terminal')
            assets['terminal-argv-profile.sha256'] = argv
        mixed = args.artifacts / 'mixed-x11-profile.sha256'
        if mixed.is_file():
            if ('terminal-profile.sha256' not in assets or mixed.stat().st_size != 65
                    or mixed.read_text(encoding='ascii') != terminal.read_text(encoding='ascii')):
                raise ValueError('el perfil mixto no corresponde al disco de terminal')
            assets['mixed-x11-profile.sha256'] = mixed
        mixed_argv = args.artifacts / 'mixed-x11-argv-profile.sha256'
        if mixed_argv.is_file():
            if ('mixed-x11-profile.sha256' not in assets or 'terminal-argv-profile.sha256' not in assets
                    or mixed_argv.stat().st_size != 65
                    or mixed_argv.read_text(encoding='ascii') != mixed.read_text(encoding='ascii')):
                raise ValueError('perfil de argumentos mixtos no corresponde al disco mixto X11')
            assets['mixed-x11-argv-profile.sha256'] = mixed_argv
        fx = args.artifacts / 'javafx-profile.sha256'
        if fx.is_file():
            if terminal.is_file() or pin.is_file() or fx.stat().st_size != 130:
                raise ValueError('perfil JavaFX inválido o combinado')
            disk_pin, demo_pin = fx.read_text(encoding='ascii').splitlines()
            demo = args.artifacts / 'fxcolor.jar'
            if (disk_pin != digest(assets['guest-disk']) or not re.fullmatch(r'[0-9a-f]{64}', demo_pin)
                    or not demo.is_file() or not 0 < demo.stat().st_size <= 1024 * 1024
                    or demo_pin != digest(demo)):
                raise ValueError('el perfil JavaFX no corresponde al disco y al demo')
            # Install only the authored fixture verified by the disk's exact pin.
            assets['fxcolor.jar'] = demo
            assets['javafx-profile.sha256'] = fx
        x11_wide = args.artifacts / 'x11-wide-profile.sha256'
        if x11_wide.is_file():
            if (fx.is_file() or x11_wide.stat().st_size != 65
                    or x11_wide.read_text(encoding='ascii') != digest(assets['guest-disk']) + '\n'):
                raise ValueError('el perfil X11 amplio no corresponde al disco')
            assets['x11-wide-profile.sha256'] = x11_wide
        mixed_wide = args.artifacts / 'mixed-x11-wide-profile.sha256'
        if mixed_wide.is_file():
            if ('mixed-x11-profile.sha256' not in assets or 'x11-wide-profile.sha256' not in assets
                    or mixed_wide.stat().st_size != 65
                    or mixed_wide.read_text(encoding='ascii') != mixed.read_text(encoding='ascii')):
                raise ValueError('el perfil mixto amplio no corresponde al disco mixto X11')
            assets['mixed-x11-wide-profile.sha256'] = mixed_wide
        jar_intake = args.artifacts / 'jar-intake-v2.sha256'
        if jar_intake.is_file():
            if (fx.is_file() or jar_intake.stat().st_size != 65
                    or jar_intake.read_text(encoding='ascii') != digest(assets['guest-disk']) + '\n'):
                raise ValueError('el perfil JAR v2 no corresponde al disco')
            assets['jar-intake-v2.sha256'] = jar_intake
        c1 = args.artifacts / C1_PROFILE
        if c1.exists() or c1.is_symlink():
            exact = digest(assets['guest-disk']) + '\n'
            pins = (c1, *(args.artifacts / name for name in C1_REQUIRES))
            if (assets['guest-disk'].is_symlink()
                    or any(path.exists() or path.is_symlink()
                           for path in (args.artifacts / name for name in C1_EXCLUDES))
                    or not all(path.is_file() and not path.is_symlink()
                               and path.stat().st_size == 65
                               and path.read_text(encoding='ascii') == exact for path in pins)):
                raise ValueError('el perfil C1 no corresponde a un disco mixto estándar sin extensiones')
            assets[C1_PROFILE] = c1
        # While replacing a disk, do not advertise stale optional profiles.
        for name in (C1_PROFILE, 'native-profile.sha256', 'xcalc-profile.sha256',
                     'x11-wide-profile.sha256', 'jar-intake-v2.sha256'):
            (dest / name).unlink(missing_ok=True)
        (dest / 'javafx-profile.sha256').unlink(missing_ok=True)
        (dest / 'fxcolor.jar').unlink(missing_ok=True)
        (dest / 'terminal-profile.sha256').unlink(missing_ok=True)
        (dest / 'terminal-argv-profile.sha256').unlink(missing_ok=True)
        (dest / 'mixed-x11-profile.sha256').unlink(missing_ok=True)
        (dest / 'mixed-x11-wide-profile.sha256').unlink(missing_ok=True)
        (dest / 'mixed-x11-argv-profile.sha256').unlink(missing_ok=True)
        for name, source in assets.items():
            tmp = dest / ('.staging-' + name)
            try:
                shutil.copyfile(source, tmp)
                os.replace(tmp, dest / name)
            finally:
                tmp.unlink(missing_ok=True)
    except (ValueError, OSError) as exc:
        p.error(str(exc))
    print(f'Recursos instalados en {dest}; inicia servir.py')

if __name__ == '__main__':
    main()
