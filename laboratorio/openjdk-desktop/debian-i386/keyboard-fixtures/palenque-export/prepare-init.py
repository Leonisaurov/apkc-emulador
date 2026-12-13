"""Prepare only the isolated, throwaway Palenque witness image's /init."""
from pathlib import Path
import sys

source, destination = map(Path, sys.argv[1:])
text = source.read_text(encoding='utf-8')
home = '$B chown 1000:1000 /tmp/apkc-user'
start = 'echo APKC_LOCAL_JAR_STARTED_AS_UID_1000\n$B stty'
permissions = '$B chmod 660 /tmp/.X11-unix/X81'
if text.count(home) != 1 or text.count(start) != 1 or text.count(permissions) != 1:
    raise SystemExit('unexpected guest init recipe')
text = text.replace(home,
    '$B mount -t tmpfs -o nosuid,nodev,noexec,size=16m,mode=0700 tmpfs /tmp/apkc-user\n' + home)
text = text.replace(permissions, permissions + """
if [ "$tall" = 1 ] && [ "$native" = 0 ] &&
 [ "${digest%% *}" = 9f12ee258faba76efe54ce1ca0247d3c4ec91e28084f85375c1f8528502ad48a ]; then
 [ ! -e /tmp/apkc-user/movie.gif ] || exit 126
 $B cp /opt/apkc-palenque-authored-state.pqg /tmp/apkc-user/state.pqg
 $B chown 1000:1000 /tmp/apkc-user/state.pqg
 $B chmod 600 /tmp/apkc-user/state.pqg
 echo APKC_PALENQUE_AUTHORED_SETTINGS_ONLY
fi""")
text = text.replace(start, '''if [ "$tall" = 1 ] && [ "$native" = 0 ] &&
 [ "${digest%% *}" = 9f12ee258faba76efe54ce1ca0247d3c4ec91e28084f85375c1f8528502ad48a ]; then
 echo APKC_PALENQUE_PRIVATE_TMPFS_WITNESS_ARMED
 as_user "$JAVA" -Xint -XX:ActiveProcessorCount=1 -Xmx32m -Djava.awt.headless=true -jar /opt/apkc-gif-witness.jar </dev/null &
fi
''' + start)
with destination.open('x', encoding='utf-8') as out:
    out.write(text)
