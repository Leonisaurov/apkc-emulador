#!/usr/bin/env python3
"""Verify 11 GTK3 add-ons, compile schemas, emit debugfs script (no disk write)."""
from pathlib import Path
import argparse,hashlib,json,os,re,subprocess

parser=argparse.ArgumentParser(description=__doc__)
for arg in ('manifest','addons','overlay','init'): parser.add_argument(arg,type=Path)
a=parser.parse_args()
overlay=a.overlay.resolve()
init=a.init.resolve()
allowed=r'[A-Za-z0-9./_+@~-]+'
assert re.fullmatch(allowed,str(overlay)) and re.fullmatch(allowed,str(init))
assert init.is_file() and init.stat().st_mode&0o111
overlay.mkdir()
entries=[p for p in json.loads(a.manifest.read_bytes())['packages'] if p['role']=='addon']
assert len(entries)==11
for row in entries:
    name=row['package']
    assert re.fullmatch(r'[a-z0-9+.~-]+',name)
    p=a.addons/(name+'.deb')
    data=p.read_bytes()
    assert len(data)==int(row['size']) and hashlib.sha256(data).hexdigest()==row['sha256'],name
    subprocess.check_call(['dpkg-deb','-x',str(p),str(overlay)])
schemas=overlay/'usr/share/glib-2.0/schemas'
subprocess.check_call(['glib-compile-schemas','--strict',str(schemas)])
print('rm /init')
print('write',init,'/init')
print('mkdir /opt/apkc-gtk3-schemas')
for prefix in ('etc/gtk-3.0','usr/share/gtk-3.0','usr/lib/i386-linux-gnu'):
    if prefix!='usr/lib/i386-linux-gnu': print('mkdir /'+prefix)
    for p in sorted((overlay/prefix).rglob('*')):
        relative=str(p.relative_to(overlay))
        if relative.startswith('usr/lib/i386-linux-gnu/libgtk-3-0/'): continue
        assert re.fullmatch(allowed,str(p)),p
        dst='/'+relative
        if p.is_symlink():
            target=os.readlink(p)
            assert re.fullmatch(allowed,target),p
            print('symlink',dst,target)
        elif p.is_dir(): print('mkdir',dst)
        elif p.is_file(): print('write',p,dst)
for p in sorted(schemas.glob('*')):
    assert not p.is_symlink() and p.is_file() and re.fullmatch(allowed,str(p))
    print('write',p,'/opt/apkc-gtk3-schemas/'+p.name)
for dst in ('/init','/usr/lib/i386-linux-gnu/libgtk-3.so.0.2406.32',
            '/usr/lib/i386-linux-gnu/libgtk-3.so.0','/opt/apkc-gtk3-schemas/gschemas.compiled'):
    print('stat',dst)
