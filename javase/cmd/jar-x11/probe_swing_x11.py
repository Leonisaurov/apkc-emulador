import ctypes as C
import os
import subprocess
import re
import tempfile
import sys
from pathlib import Path

x=C.CDLL('libX11.so.6')
t=C.CDLL('libXtst.so.6')
p=C.c_void_p
u=C.c_ulong
i=C.c_int
x.XOpenDisplay.argtypes=[C.c_char_p]
x.XOpenDisplay.restype=p
x.XCloseDisplay.argtypes=[p]
x.XSync.argtypes=[p,i]
x.XSetInputFocus.argtypes=[p,u,i,u]
x.XKeysymToKeycode.argtypes=[p,u]
x.XKeysymToKeycode.restype=C.c_ubyte
t.XTestFakeMotionEvent.argtypes=[p,i,i,i,u]
t.XTestFakeButtonEvent.argtypes=[p,C.c_uint,i,u]
t.XTestFakeKeyEvent.argtypes=[p,C.c_uint,i,u]
if len(sys.argv) != 3:
    raise SystemExit("usage: probe_swing_x11.py HOST_EXECUTABLE FIXTURE_JAR")
display = re.fullmatch(r"127\.0\.0\.1:(\d+)", os.environ.get("DISPLAY", ""))
if not display or int(display[1]) > 59535 or not os.environ.get("XAUTHORITY"):
    raise SystemExit("set DISPLAY and XAUTHORITY for an isolated loopback X11 test server")
d=x.XOpenDisplay(None)
assert d
def check(fn,*args):
    assert fn(*args) != 0
def capture(window, path):
    subprocess.run(['import','-silent','-window',window,'-depth','8','rgb:'+str(path)],check=True)
    return path.read_bytes()
def position(xpos,ypos):
    check(t.XTestFakeMotionEvent,d,-1,xpos,ypos,0)
def button(down):
    check(t.XTestFakeButtonEvent,d,1,down,0)
def key(c,down):
    check(t.XTestFakeKeyEvent,d,c,down,0)
def sync(): x.XSync(d,0)
with tempfile.TemporaryDirectory(prefix="apkc-x11-probe-") as tmp:
    path=Path(tmp)

    cmd = [sys.argv[1], '-swing', '-display', display[1], '-xauthority',
           os.environ['XAUTHORITY'], '-duration', '5s', sys.argv[2]]
    with subprocess.Popen(cmd,stdout=subprocess.PIPE,text=True) as proc:
        first=proc.stdout.readline().strip()
        assert 'label="Pulsa"' in first,first
        wid=re.search(r'window=(0x[0-9a-f]+)',first).group(1)
        print(first)
        print(subprocess.check_output(['xwininfo','-id',wid],text=True).splitlines()[1])
        pre=capture(wid,path/'0.rgb')
        # Click entirely outside the button; then drag out before release.
        position(22,22);button(1);button(0);sync()
        position(180,70);button(1);position(22,22);button(0);sync()
        assert capture(wid,path/'unchanged.rgb')==pre
        # Click at the center; the guest callback changes text (Java logic).
        position(180,70);button(1);button(0);sync()
        second=proc.stdout.readline().strip()
        assert 'label="Pulsa!"' in second,second
        print(second)
        after=capture(wid,path/'1.rgb')
        assert after!=pre
        # A genuine key sequence to the focused X window uses the same handler.
        x.XSetInputFocus(d,int(wid,16),1,0)
        c=x.XKeysymToKeycode(d,0xff0d)
        assert c
        key(c,1);key(c,0);sync()
        third=proc.stdout.readline().strip()
        assert 'label="Pulsa!!"' in third,third
        print(third)
        after2=capture(wid,path/'2.rgb')
        assert after2 not in (after,pre)
        # Only a compact area of the screenshot changed: text rather than the
        # window disappearing or whole background changing.
        for a,b in [(pre,after),(after,after2)]:
            assert len(a)==len(b)==320*100*3
            n=sum(a[i:i+3]!=b[i:i+3] for i in range(0,len(a),3))
            assert 5<=n<=400,n
            print(f'APKC_JAVA_X11_CHANGED_GLYPH_PIXELS={n}')
        assert proc.wait(timeout=7)==0
        assert not proc.stdout.read()
        assert subprocess.run(['xwininfo','-id',wid],stdout=subprocess.DEVNULL,stderr=subprocess.DEVNULL).returncode!=0
    x.XCloseDisplay(d)
    print('APKC_JAVA_X11_SWING_CLICK_KEY_PIXELS_OK')
