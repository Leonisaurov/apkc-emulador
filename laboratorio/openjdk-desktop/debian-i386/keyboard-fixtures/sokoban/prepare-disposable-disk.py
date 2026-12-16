import pathlib, subprocess, sys
root=pathlib.Path(sys.argv[1]).resolve()
disk=pathlib.Path(sys.argv[2]).resolve()
exe=sys.argv[3] if len(sys.argv)>3 else 'debugfs'
if any(' ' in str(p) or '\n' in str(p) for p in [root,disk,pathlib.Path.cwd()]): raise SystemExit('paths must not contain spaces/newlines')
if not disk.name.endswith(".sokoban-test.img") or not disk.is_file():
    raise SystemExit("Pass only a new, disposable copy named *.sokoban-test.img")
if (subprocess.check_output(["git","-C",str(root),"rev-parse","HEAD"],text=True).strip()
        != "b2747abca7b2ae6e88739c4bb7c06f9bbd39dab7"
        or subprocess.check_output(["git","-C",str(root),"status","--porcelain"],text=True).strip()):
    raise SystemExit("Use the exact unmodified author checkout")
sha='a147c7de0af6b32e493906cb1f6474632052a59f25ac47f1f166b3eb43242683'
import tempfile
with tempfile.TemporaryDirectory(dir=pathlib.Path.cwd()) as folder:
 p=pathlib.Path(folder)
 subprocess.run([exe,'-R',f'dump /init {p/"raw"}', str(disk)],check=True)
 s=(p/'raw').read_text()
 needle='$B chmod 700 /tmp/apkc-user\n'
 if s.count(needle)!=1: raise SystemExit('wrong guest init')
 insert=r'''if [ -r /mnt/apkc-input/app.jar ]; then
    sokoban_sha=$($B sha256sum /mnt/apkc-input/app.jar)
    if [ "${sokoban_sha%% *}" = "PIN" ]; then
        $B cp -R /opt/sokoban-fixture/font /opt/sokoban-fixture/img /opt/sokoban-fixture/levels /tmp/apkc-user/ || exit 1
        $B chown -R 0:0 /tmp/apkc-user/font /tmp/apkc-user/img /tmp/apkc-user/levels || exit 1
        $B chmod -R go-w /tmp/apkc-user/font /tmp/apkc-user/img /tmp/apkc-user/levels || exit 1
        echo APKC_SOKOBAN_AUTHOR_DATA_READY
    fi
fi
'''.replace('PIN',sha)
 (p/'init').write_text(s.replace(needle,needle+insert))
 cmds=['rm /init',f'write {p/"init"} /init','set_inode_field /init mode 0100755','mkdir /opt/sokoban-fixture']
 for dir, files in {
 'font':['Lostar.ttf'], 'img':['Rangement.jpg','Background.jpg','Caisse.jpg','browser.png','Joueur.jpg','CaisseRangee.jpg','JoueurRangement.jpg','Mur.jpg','Vide.jpg'],
 'levels':[f'level{i}.txt' for i in range(1,11)]}.items():
  dest=f'/opt/sokoban-fixture/{dir}'; cmds.append(f'mkdir {dest}')
  for f in files:
   src=root/dir/f
   if not src.is_file() or src.is_symlink() or src.stat().st_size>131072: raise SystemExit('invalid fixture asset')
   cmds += [f'write {src} {dest}/{f}', f'set_inode_field {dest}/{f} mode 0100444']
 (p/'cmds').write_text('\n'.join(cmds)+'\n')
 subprocess.run([exe,'-w','-f',str(p/'cmds'),str(disk)],check=True)
