#!/usr/bin/env python3
"""Audit SWT/GTK3 i386 binary files and signed metadata; never execute a guest binary."""
import argparse, collections, concurrent.futures, hashlib, io, json, lzma, os
from pathlib import Path
import re, subprocess, sys, tarfile, urllib.request, zipfile

EXTRA = ('libgtk-3-0', 'libgtk-3-common', 'libatk-bridge2.0-0', 'libatspi2.0-0',
         'libcairo-gobject2', 'libcolord2', 'libepoxy0', 'libwayland-client0',
         'libwayland-cursor0', 'libwayland-egl1', 'libxkbcommon0')
SWT = 'swt-4.9-gtk-linux-x86.zip'
SWT_URL = 'https://archive.eclipse.org/eclipse/downloads/drops4/R-4.9-201809060745/'+SWT
SWT_HASH = 'dac3b7199e15e1ee49df39fd0744ccffddfa13bf23cc0e6d0058481fb106b07e493b9d97b4158dcaeb8fffa2691cdb7c8f3a9a72683600724c9a28f847ab12f6'
SWT_JAR_HASH = 'f1bc65241dbb0291d2e5da108943963e88d1e0765703573a5db5e7e368e1dfae'
SWT_FILES = ('libswt-gtk-4919.so','libswt-pi3-gtk-4919.so','libswt-atk-gtk-4919.so','libswt-cairo-gtk-4919.so')
IDX_PIN = {
    'bookworm':('900739f3ad35b689d23f4a97ee2dc7943bebb3763c7c41f9a03072d639444e4d',
        'B8B80B5B623EAB6AD8775C45B7C5D7D6350947F8','https://deb.debian.org/debian/'),
    'security-current':('c6d15a615bfa6e05b4411c872880fadb3a0fa7fa802b2e6db6a840afeb61b6ec',
        'AC530D520F2F3269F5E98313A48449044AAD5C5D','https://deb.debian.org/debian-security/'),
}
def digest(raw): return hashlib.sha256(raw).hexdigest()
def run(args, **kw): return subprocess.check_output(args, **kw)
def download(url, limit):
    with urllib.request.urlopen(url,timeout=35) as f:
        data=f.read(limit+1)
    assert len(data)<=limit,(url,'exceeds bound')
    return data
def records(raw):
    for chunk in lzma.decompress(raw).decode().split('\n\n'):
        fields=dict(re.findall(r'^([A-Za-z0-9-]+): (.*)$',chunk,re.M))
        if fields.get('Architecture') in ('i386','all') and 'SHA256' in fields: yield fields
def authenticated_indexes(meta,keyring):
    root, matches, provenance={}, {}, []
    for name,(sha,key,url) in IDX_PIN.items():
        statement=meta/(name+'.InRelease')
        archive=meta/(name+'.Packages.xz')
        signed=run(['gpg','--no-options','--no-default-keyring','--no-auto-check-trustdb',
                    '--trust-model','always','--keyring',keyring,'--status-fd','1','--verify',str(statement)],stderr=subprocess.DEVNULL,text=True)
        assert any(row.endswith(key) for row in signed.splitlines() if row.startswith('[GNUPG:] VALIDSIG ')),name
        raw=archive.read_bytes()
        text=statement.read_text()
        section=text.split('\nSHA256:\n')[1].split('\n-----BEGIN PGP SIGNATURE-----',1)[0]
        assert [sha,str(len(raw)),'main/binary-i386/Packages.xz'] in [line.split() for line in section.splitlines()]
        assert digest(raw)==sha,name
        date=re.search(r'^Date: (.*)$',text,re.M)[1]
        provenance.append({'id':name,'index_sha256':sha,'signer_primary_fingerprint':key,'release_date':date,
                           'release_sha256':digest(statement.read_bytes())})
        for row in records(raw):
            row.update(origin=name,url=url+row['Filename'])
            matches[(row['Package'],row['SHA256'])]=row
            if name=='bookworm': root[row['Package']]=row
    return root,matches,provenance
def resolve_tar(t):
    members={}
    for m in t:
        filename=m.name.removeprefix('./')
        if Path(filename).parent.as_posix() not in ('lib','lib/i386-linux-gnu','usr/lib/i386-linux-gnu'): continue
        if '.so' not in Path(filename).name: continue
        b=t.extractfile(m).read() if m.isfile() else m.linkname if m.issym() else None
        if b is not None: members[filename]=b
    return members
def extract_selected(deb):
    # A streamed ar/tar reader. No install or maintainer script.
    proc=subprocess.Popen(['dpkg-deb','--fsys-tarfile',str(deb)],stdout=subprocess.PIPE)
    with tarfile.open(fileobj=proc.stdout,mode='r|') as t: data=resolve_tar(t)
    while proc.stdout.read(65536): pass
    assert proc.wait()==0,deb.name
    return data
def details(b):
    fd=os.memfd_create('apkc-elf')
    try:
        os.write(fd,b)
        text=run(['readelf','-W','-h','-d','-V','--dyn-syms',f'/proc/self/fd/{fd}'],text=True,pass_fds=(fd,))
    finally: os.close(fd)
    assert 'ELF32' in text and 'Intel 80386' in text,'not i386 ELF'
    dep=re.findall(r'\(NEEDED\).*\[([^]]+)\]',text)
    soname=re.findall(r'\(SONAME\).*\[([^]]+)\]',text)
    provides, needs, need_index, section, current=set(),collections.defaultdict(set),{},None,None
    for s in text.splitlines():
        if s.startswith('Version definition section'): section='def'
        elif s.startswith('Version needs section'): section='need'
        elif s.startswith('Version symbols section'): section='symbols'
        elif section=='def': provides.update(re.findall(r'\bName:\s+(\S+)',s))
        elif section=='need':
            x=re.search(r'\bFile:\s+(\S+)',s)
            if x: current=x[1]
            for label,index in re.findall(r'\bName:\s+(\S+).*?\bVersion:\s+(\d+)',s):
                needs[current].add(label)
                need_index[index]=(current,label)
    exports, imports=set(),set()
    for line in text.splitlines():
        # GNU readelf -W --dyn-syms: required non-weak tagged imports include
        # the same numeric version index as the version needs table.
        hit=re.match(r'^\s*\d+:\s+[0-9a-f]+\s+\d+\s+\S+\s+(\S+)\s+\S+\s+(\S+)\s+(\S+)(?:\s+\((\d+)\))?$',line)
        if not hit: continue
        binding,index,qualified,vindex=hit.groups()
        if '@' not in qualified: continue
        name, label=qualified.replace('@@','@').rsplit('@',1)
        if index=='UND' and binding!='WEAK':
            provider,needed_label=need_index[vindex]
            assert label==needed_label,(qualified,needed_label)
            imports.add((provider,name,label))
        elif index!='UND' and index!='ABS' and binding in ('GLOBAL','WEAK','UNIQUE'):
            exports.add((name,label))
    return {'needed':dep,'soname':soname,'provided':provides,'versions':needs,
            'exports':exports,'imports':imports}
def row_output(row):
    return {k.lower():row[k] for k in ('Package','Version','Architecture','Size','SHA256','Filename','origin','url')}
def main():
    parser=argparse.ArgumentParser(description=__doc__)
    for x in ('metadata','base_debs','extra_debs','eclipse_zip'): parser.add_argument(x,type=Path)
    parser.add_argument('--fetch',action='store_true')
    parser.add_argument('--keyring',default='/usr/share/keyrings/debian-archive-keyring.gpg')
    args=parser.parse_args()
    root,matches,provenance=authenticated_indexes(args.metadata,args.keyring)
    for pkg in EXTRA:
        row=root[pkg]
        p=args.extra_debs/(pkg+'.deb')
        if not p.is_file() and args.fetch:
            raw=download(row['url'],int(row['Size']))
            assert digest(raw)==row['SHA256'] and len(raw)==int(row['Size']),pkg
            p.write_bytes(raw)
        raw=p.read_bytes()
        assert digest(raw)==row['SHA256'] and len(raw)==int(row['Size']),pkg
    z=args.eclipse_zip.read_bytes()
    assert hashlib.sha512(z).hexdigest()==SWT_HASH
    eclipse_zip=zipfile.ZipFile(io.BytesIO(z))
    rt=eclipse_zip.read('swt.jar')
    assert digest(rt)==SWT_JAR_HASH
    swt=zipfile.ZipFile(io.BytesIO(rt))
    source=eclipse_zip.read('src.zip')
    archive=zipfile.ZipFile(io.BytesIO(source))
    os_java=next((archive.read(n).decode() for n in archive.namelist() if n.endswith('/OS.java') and b'SWT_GTK3' in archive.read(n)),None)
    assert os_java and 'Library.loadLibrary("swt-pi3")' in os_java and 'Library.loadLibrary("swt-pi")' in os_java
    files={}; by_basename={}
    inventory={p.stem:p for p in args.base_debs.glob('*.deb') if not p.stem.startswith('openjdk')}
    inventory.update({name:args.extra_debs/(name+'.deb') for name in EXTRA})
    with concurrent.futures.ThreadPoolExecutor(max_workers=4) as ex:
        for (pkg,p), lib in zip(inventory.items(),ex.map(extract_selected,inventory.values())):
            for key,v in lib.items():
                if key in files: raise AssertionError(('same path',key,pkg,files[key][0]))
                files[key]=(pkg,v)
                name=Path(key).name
                if name in by_basename:
                    old_pkg, old = files[by_basename[name]]
                    assert old_pkg == pkg and not (isinstance(old,bytes) and isinstance(v,bytes)),('same name',name,pkg,by_basename[name])
                    if isinstance(old,bytes): continue
                by_basename[name]=key
    for name in SWT_FILES:
        k='swt/'+name
        assert name not in by_basename
        by_basename[name]=k
        files[k]=('Eclipse SWT',swt.read(name))
    def provider(name):
        key=by_basename[name]
        for _ in range(12):
            pkg,value=files[key]
            if isinstance(value,bytes):return key,pkg,value
            normalized=os.path.normpath(os.path.join(str(Path(key).parent),value)).lstrip('/')
            key=normalized
        raise AssertionError(('symlink loop',name))
    reached={}; detail={}
    def add(name):
        key,pkg,blob=provider(name)
        if name in reached:return
        info=details(blob)
        reached[name]={'package':pkg,'path':key,'sha256':digest(blob),
                       'needed':info['needed'],'versions':{d:sorted(v) for d,v in info['versions'].items()}}
        detail[name]=info
        for dep in info['needed']:add(dep)
    for name in SWT_FILES:add(name)
    for name,info in detail.items():
        for dep,need in info['versions'].items():
            assert dep in detail and need <= detail[dep]['provided'],(name,dep,need-detail[dep]['provided'])
    imports_checked=0
    libc_merged=0
    for name,info in detail.items():
        for dep,sym,label in info['imports']:
            if (sym,label) not in detail[dep]['exports']:
                # glibc 2.34 folded older libdl/libpthread/librt into libc.
                # Their compatibility DSOs retain version definitions but not
                # the relocated implementations. Verify the same-package
                # libc export rather than permitting an arbitrary fallback.
                assert dep in ('libdl.so.2','libpthread.so.0','librt.so.1') and reached[dep]['package']=='libc6' and reached['libc.so.6']['package']=='libc6' and (sym,label) in detail['libc.so.6']['exports'], (name,dep,sym,label)
                libc_merged+=1
            imports_checked+=1
    used={r['package'] for r in reached.values()}-{'Eclipse SWT'}
    package_rows=[]
    for pkg in sorted(used|set(EXTRA)):
        p=inventory[pkg]; raw=p.read_bytes()
        row=matches[(pkg,digest(raw))]
        assert len(raw)==int(row['Size']),pkg
        package_rows.append(dict(row_output(row),role='addon' if pkg in EXTRA else 'cached-base'))
    print(json.dumps({'scope':'ELF DT_NEEDED and version requirements only, no GTK/JNI execution',
         'eclipse':{'url':SWT_URL,'zip_bytes':len(z),'sha512':SWT_HASH,'jar_bytes':len(rt),'jar_sha256':SWT_JAR_HASH},
         'index_pins':provenance,'required_tagged_dynamic_imports_checked':imports_checked,'glibc_merged_imports_resolved_in_libc':libc_merged,'packages':package_rows,'elf':dict(sorted(reached.items()))},indent=2,sort_keys=True))
if __name__=='__main__':main()
