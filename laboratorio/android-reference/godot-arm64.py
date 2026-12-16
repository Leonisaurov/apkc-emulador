#!/usr/bin/env python3
"""Official ARM64 Android guest reference; TCG, not an APKC or x86 translation run."""
import hashlib, json, os, pathlib, re, shutil, subprocess, sys, time, traceback, signal
import xml.etree.ElementTree as ET
E=pathlib.Path("evidence-godot").resolve()
E.mkdir(exist_ok=True)
T=pathlib.Path(os.environ["RUNNER_TEMP"])
PKG="com.yepgoryo.EggReturnsHome"
COMP=PKG+"/com.godot.game.GodotAppLauncher"
HASH="74220e46faec9517e49d4472720577904ed80152d6d757d83bfd66a8ed4801b9"
EMU=None
stage="host"
def record(name, value):
    (E/name).write_text(str(value)+"\n")
def cmd(args, name=None, limit=30, required=True, stdin=None):
    args=list(map(str,args))
    print("+", " ".join(args), flush=True)
    p=subprocess.run(args,input=stdin,stdout=subprocess.PIPE,stderr=subprocess.STDOUT,timeout=limit)
    s=p.stdout.decode("utf-8","replace")
    if name: record(name,s)
    if required and p.returncode: raise RuntimeError(f"rc={p.returncode}: {args}: {s[-3000:]}")
    return s.strip()
def adb(*args, **kw):
    return cmd([ADB,"-s","emulator-5554",*args],**kw)
def prop(key):
    return adb("shell","getprop",key,limit=30)
def capture(d,name):
    p=subprocess.run([ADB,"-s","emulator-5554","exec-out","screencap","-p"],stdout=subprocess.PIPE,stderr=subprocess.PIPE,timeout=90)
    if p.returncode or p.stdout[:8]!=b"\x89PNG\r\n\x1a\n":
        raise RuntimeError("screencap failed: "+p.stderr.decode(errors="replace"))
    f=d/name
    f.write_bytes(p.stdout)
    return {"name":name,"sha256":hashlib.sha256(p.stdout).hexdigest(),"bytes":len(p.stdout),"width":int.from_bytes(p.stdout[16:20],"big"),"height":int.from_bytes(p.stdout[20:24],"big")}
def tap(x,y):
    return adb("shell","input","tap",str(x),str(y),limit=90)
def focused_window():
    out=adb("shell","dumpsys","window","windows",limit=90,required=False)
    return "\n".join(line.strip() for line in out.splitlines() if "mCurrentFocus=" in line or "mFocusedApp=" in line)
def resolve_system_anr(run, attempt):
    focus=focused_window()
    (run/f"focus-{attempt}.txt").write_text(focus+"\n")
    if "Application Not Responding:" not in focus:
        return False
    capture(run,f"anr-{attempt}.png")
    target="/data/local/tmp/godot-anr.xml"
    adb("shell","rm","-f",target,limit=30,required=False)
    try:
        adb("shell","uiautomator","dump",target,limit=90,required=False)
        xml=adb("shell","cat",target,limit=45,required=False)
        (run/f"anr-{attempt}.xml").write_text(xml)
        nodes=list(ET.fromstring(xml).iter("node"))
        texts=" ".join(n.get("text","") for n in nodes)
        # Never close an app and never dismiss an ANR attributed to the game.
        if "isn't responding" not in texts or PKG.lower() in texts.lower() or "egg returns" in texts.lower():
            return False
        for n in nodes:
            if n.get("text","").strip()=="Wait" and n.get("resource-id","").endswith("/aerr_wait"):
                coords=re.findall(r"\d+",n.get("bounds",""))
                if len(coords)==4:
                    x1,y1,x2,y2=map(int,coords)
                    tap((x1+x2)//2,(y1+y2)//2)
                    (run/f"anr-{attempt}-choice.txt").write_text("Wait on observed Android system dialog\n")
                    time.sleep(8)
                    return True
    except (RuntimeError,subprocess.TimeoutExpired,ValueError,ET.ParseError) as exc:
        (run/f"anr-{attempt}-error.txt").write_text(str(exc))
    return False
def main():
    global ADB,EMU,stage
    arch=cmd(["uname","-m"],"host-arch.txt")
    if arch!="arm64": raise RuntimeError("host must be native arm64: "+arch)
    cmd(["sysctl","kern.hv_support"],"hypervisor.txt",required=False)
    cmd(["df","-h"],"disk.txt")
    old=pathlib.Path(os.environ.get("ANDROID_HOME",str(pathlib.Path.home()/"Library/Android/sdk")))
    managers=list(old.glob("cmdline-tools/*/bin/sdkmanager"))
    sdkmanager=old/"cmdline-tools/latest/bin/sdkmanager"
    if not sdkmanager.exists():
        if not managers: raise RuntimeError("No preinstalled official SDK manager")
        sdkmanager=sorted(managers)[-1]
    stage="apk"
    apk=T/"egg-original.apk"
    cmd(["curl","-fL","--retry","2","--max-time","240","https://f-droid.org/repo/com.yepgoryo.EggReturnsHome_1.apk","-o",apk],"apk-download.txt",limit=260)
    actual=hashlib.sha256(apk.read_bytes()).hexdigest()
    record("apk-sha256.txt",actual)
    if actual!=HASH: raise RuntimeError("original APK hash mismatch")
    stage="sdk"
    sdk=T/"apkc-sdk-next"
    sdk.mkdir(exist_ok=True)
    if (old/"licenses").is_dir(): shutil.copytree(old/"licenses",sdk/"licenses",dirs_exist_ok=True)
    os.environ.update(ANDROID_HOME=str(sdk),ANDROID_SDK_ROOT=str(sdk),ANDROID_I_WANT_MY_TCG="yes")
    os.environ.pop("ANDROID_SDK_HOME",None)
    listing=cmd([sdkmanager,"--sdk_root="+str(sdk),"--channel=3","--list"],"sdk-list.txt",limit=180)
    ids={line.split("|")[0].strip() for line in listing.splitlines() if "|" in line}
    image=next((x for x in ["system-images;android-37.0;default;arm64-v8a","system-images;android-37;default;arm64-v8a","system-images;android-37.0;google_apis;arm64-v8a","system-images;android-35;google_apis;arm64-v8a"] if x in ids),None)
    if not image or "emulators;latest" not in ids: raise RuntimeError("official preview package or suitable ARM64 image not listed")
    record("selected-packages.txt",f"emulators;latest\n{image}")
    cmd([sdkmanager,"--sdk_root="+str(sdk),"--channel=3","--licenses"],"licenses.txt",limit=120,required=False,stdin=b"y\n"*200)
    if (old/"platform-tools/adb").exists():
        (sdk/"platform-tools").symlink_to(old/"platform-tools",target_is_directory=True)
    else:
        cmd([sdkmanager,"--sdk_root="+str(sdk),"platform-tools"],"platform-tools-install.txt",limit=300)
    ADB=str(sdk/"platform-tools/adb")
    cmd([sdkmanager,"--sdk_root="+str(sdk),"--channel=3","emulators;latest",image],"sdk-install.txt",limit=1200)
    em=sdk/"emulators/latest/emulator"
    qemu=sdk/"emulators/latest/bin/qemu-system-aarch64"
    if not em.exists() or not qemu.exists(): raise RuntimeError("preview binaries missing")
    # The preview launcher sets ANDROID_EMULATOR_LIBRARY_DIR for QEMU's modules.
    # Direct QEMU --version is diagnostic only, not a precondition for launcher execution.
    cmd([qemu,"--version"],"qemu-version-direct.txt",required=False)
    cmd([em,"-version"],"emulator-version.txt",required=False)
    record("preview-tree.txt","\n".join(str(p.relative_to(sdk)) for p in (sdk/"emulators/latest").glob("*")))
    cmd(["file",qemu],"qemu-architecture.txt")
    stage="avd"
    user=T/"android-user"
    home=user/"avd"
    d=home/"APKC_Godot_ARM64.avd"
    d.mkdir(parents=True)
    os.environ.update(ANDROID_USER_HOME=str(user),ANDROID_AVD_HOME=str(home),PATH=str(sdk/"platform-tools")+":"+os.environ["PATH"])
    _,api,tag,abi=image.split(";")
    (home/"APKC_Godot_ARM64.ini").write_text("avd.ini.encoding=UTF-8\npath="+str(d)+"\npath.rel=avd/APKC_Godot_ARM64.avd\ntarget="+api+"\n")
    (d/"config.ini").write_text("\n".join(["AvdId=APKC_Godot_ARM64","avd.ini.displayname=APKC_Godot_ARM64","image.sysdir.1="+image.replace(";","/")+"/","target="+api,"tag.id="+tag,"abi.type="+abi,"hw.cpu.arch=arm64","hw.ramSize=4096","disk.dataPartition.size=6G","hw.lcd.width=360","hw.lcd.height=640","hw.lcd.density=160","hw.gpu.enabled=yes","hw.keyboard=yes"])+"\n")
    shutil.copyfile(d/"config.ini",E/"avd-config.ini")
    shutil.copyfile(home/"APKC_Godot_ARM64.ini",E/"avd-location.ini")
    stage="boot"
    cmd([ADB,"start-server"],"adb-start.txt",limit=45)
    args=[str(em),"-avd","APKC_Godot_ARM64","-port","5554","-accel","off","-gpu","lavapipe","-no-window","-no-audio","-no-boot-anim","-no-snapshot","-wipe-data","-cores","2","-memory","4096","-verbose","-show-kernel"]
    record("emulator-command.txt"," ".join(args))
    with (E/"emulator.log").open("wb") as log:
        EMU=subprocess.Popen(args,stdout=log,stderr=subprocess.STDOUT,start_new_session=True)
        start=time.monotonic()
        while time.monotonic()-start<1200:
            if EMU.poll() is not None: raise RuntimeError(f"emulator exited {EMU.returncode}")
            try:
                boot=adb("shell","getprop","sys.boot_completed",limit=20,required=False)
                if boot=="1":
                    size=adb("shell","wm","size",limit=30,required=False)
                    if "size:" in size: break
            except subprocess.TimeoutExpired: pass
            time.sleep(5)
        else: raise RuntimeError("guest boot did not complete within 1200 s")
    record("boot-seconds.txt",time.monotonic()-start)
    print("BOOT_COMPLETED",time.monotonic()-start,flush=True)
    stage="device"
    props={k:prop(k) for k in ["ro.build.fingerprint","ro.build.version.sdk","ro.product.cpu.abi","ro.product.cpu.abilist","ro.kernel.qemu","ro.hardware","ro.opengles.version","ro.hardware.vulkan","ro.dalvik.vm.native.bridge"]}
    props["uname"]=adb("shell","uname","-m")
    record("device.json",json.dumps(props,indent=2))
    if props["ro.product.cpu.abi"]!="arm64-v8a" or props["uname"]!="aarch64": raise RuntimeError("guest is not actual ARM64")
    if int(props["ro.build.version.sdk"])<35: raise RuntimeError("guest API below 35")
    adb("shell","dumpsys","SurfaceFlinger",name="surfaceflinger.txt",limit=90)
    vk=adb("shell","cmd","gpu","vkjson",name="vulkan.txt",limit=120,required=False)
    adb("shell","pm","list","features",name="features.txt",limit=60)
    try: parsed=json.loads(vk)
    except Exception: raise RuntimeError("Vulkan vkjson is not valid JSON")
    # Android 37 vkjson serializes uint32 values as integral JSON floats.
    # Require a physical device's properties, not merely the instance API version.
    devices=[]
    for device in parsed.get("devices",[]):
        p=device.get("properties",{})
        v=p.get("apiVersion")
        if isinstance(v,(int,float)) and not isinstance(v,bool) and 0<=v<=0xffffffff and int(v)==v:
            devices.append({"apiVersion":int(v),"deviceName":p.get("deviceName"),"deviceType":p.get("deviceType")})
    record("vulkan-physical-devices.json",json.dumps(devices,indent=2))
    if not devices or max(d["apiVersion"] for d in devices)<0x400003:
        raise RuntimeError("Vulkan physical device version not verified")
    print("DEVICE_PREFLIGHT PASS",json.dumps(props),json.dumps(devices),flush=True)
    adb("shell","input","keyevent","82",limit=60,required=False)
    capture(E,"android-home.png")
    # This offline game does not require phone or radio services. Standard
    # Android airplane mode (not disabling system packages) reduces activity.
    adb("shell","cmd","connectivity","airplane-mode","enable",name="airplane-mode.txt",limit=90,required=False)
    adb("shell","settings","get","global","airplane_mode_on",name="airplane-mode-confirm.txt",limit=60,required=False)
    # Slow-device timeouts: official AOSP property, deliberately separate
    # from stock baseline. Do not suppress ANR dialogs or change APK.
    stage="slow-device-timeouts"
    old_multiplier=prop("ro.hw_timeout_multiplier")
    record("timeout-multiplier-before.txt",old_multiplier)
    if not old_multiplier:
        original_system=adb("shell","pidof","system_server",limit=30)
        record("system-server-before.txt",original_system)
        cmd([ADB,"root"],"adb-root.txt",limit=60,required=False)
        adb("wait-for-device",limit=120)
        adb("shell","setprop","ro.hw_timeout_multiplier","5",name="set-timeout-multiplier.txt",limit=60,required=False)
        got=prop("ro.hw_timeout_multiplier")
        record("timeout-multiplier-after.txt",got)
        if got=="5":
            adb("shell","stop",name="framework-stop.txt",limit=90)
            adb("shell","start",name="framework-start.txt",limit=90)
            deadline=time.monotonic()+900
            while time.monotonic()<deadline:
                try:
                    new_system=adb("shell","pidof","system_server",limit=20,required=False)
                    if new_system and new_system!=original_system and prop("sys.boot_completed")=="1":
                        size=adb("shell","wm","size",limit=30,required=False)
                        if "size:" in size:
                            record("system-server-after.txt",new_system)
                            break
                except (RuntimeError,subprocess.TimeoutExpired): pass
                time.sleep(5)
            else: raise RuntimeError("framework did not restart within 900 s")
        cmd([ADB,"unroot"],"adb-unroot.txt",limit=60,required=False)
        adb("wait-for-device",limit=120)
    else:
        record("timeout-multiplier-after.txt",old_multiplier)
    time.sleep(60)
    stage="install"
    installed=adb("install",str(apk),name="install.txt",limit=300)
    if "Success" not in installed: raise RuntimeError("installation not confirmed")
    adb("shell","dumpsys","package",PKG,name="package.txt",limit=90)
    stage="launch"
    results=[]
    for n in (1,2):
        run=E/f"godot-run-{n}"
        run.mkdir()
        def save(name,s): (run/name).write_text(s+"\n")
        cleared=adb("shell","pm","clear",PKG,limit=120)
        save("pm-clear.txt",cleared)
        if "Success" not in cleared: raise RuntimeError("pm clear failed")
        adb("shell","am","force-stop",PKG,limit=60)
        for attempt in range(1,4):
            if not resolve_system_anr(run,f"pre-{attempt}"): break
        adb("logcat","-c",limit=30)
        capture(run,"before-launch.png")
        started=time.monotonic()
        start_out=adb("shell","am","start","-W","-n",COMP,limit=240,required=False)
        save("am-start-W.txt",start_out)
        images=[]
        for i,wait in enumerate([1,5,15,30,45,30]):
            time.sleep(wait)
            m=capture(run,f"screen-{i+1}.png")
            m["elapsed_ms"]=round((time.monotonic()-started)*1000,1)
            images.append(m)
        save("activity-before.txt",adb("shell","dumpsys","activity","activities",limit=90))
        for attempt in range(1,5):
            if not resolve_system_anr(run,attempt):
                break
        before=capture(run,"before-menu-tap.png")
        images.append(before)
        focus=focused_window()
        save("focus-before-menu-tap.txt",focus)
        if "Application Not Responding:" not in focus and PKG in focus:
            # Based on the actual original menu from CI 49077882718: first red button.
            # Screenshot is retained for manual verification before claiming interaction.
            w,h=before["width"],before["height"]
            if w>h:
                # F-Droid build commit 88e9beb649e52ed2a4e8bb9bcc6db10ac7e2ef49:
                # NewGame bounds x=174..627, y=290..391 in a 1280x720 canvas.
                # Center x=640 is the gap between New Game and Continue.
                x,y=round(w*400.5/1280),round(h*340.5/720)
                save("gesture.txt",f"tap {x} {y}; New Game center from exact source; review images and New game pressed log")
                tap(x,y)
                for i,wait in enumerate([5,15,30]):
                    time.sleep(wait)
                    images.append(capture(run,f"after-menu-tap-{i+1}.png"))
            else:
                save("gesture.txt","Not attempted: landscape screenshot not confirmed")
        else:
            save("gesture.txt","Not attempted: focused window blocked or unconfirmed")
        images.append(capture(run,"after-tap.png"))
        save("activity-after.txt",adb("shell","dumpsys","activity","activities",limit=90))
        save("pid.txt",adb("shell","pidof",PKG,required=False))
        raw_log=adb("logcat","-d","-v","threadtime",limit=120,required=False)
        save("logcat.txt",raw_log)
        pid=(run/"pid.txt").read_text().strip()
        if pid.isdigit():
            app_log=adb("logcat","-d","-v","threadtime","--pid",pid,limit=90,required=False)
            save("logcat-pid.txt",app_log)
            save("new-game-event.txt","\n".join(line for line in app_log.splitlines() if "New game pressed" in line) or "Not observed")
        else:
            save("new-game-event.txt","No app PID confirmed")
        save("surfaceflinger.txt",adb("shell","dumpsys","SurfaceFlinger",limit=90,required=False))
        save("layers.txt",adb("shell","dumpsys","SurfaceFlinger","--list",limit=60,required=False))
        save("gfxinfo.txt",adb("shell","dumpsys","gfxinfo",PKG,"framestats",limit=90,required=False))
        results.append({"run":n,"captures":images,"launch_output":start_out})
    record("manifest.json",json.dumps({"variant":"reduced resolution 360x640, 2 cores, airplane mode, slow-device timeout multiplier attempted if unset; exact New Game center; no APK change; ANR Wait only if observed","apk_sha256":actual,"device":props,"runs":results,"status":"COLLECTED_REVIEW_REQUIRED","timing":"TCG software CPU and Vulkan software GPU; not comparable to real device"},indent=2))
    record("classification.txt","COLLECTED_REVIEW_REQUIRED")
try:
    main()
except Exception as exc:
    traceback.print_exc()
    record("classification.txt",f"NO EJECUTABLE / REVIEW REQUIRED — stage={stage}: {exc}")
    if (E/"emulator.log").exists():
        print((E/"emulator.log").read_text(errors="replace")[-6000:])
    sys.exit(20)
finally:
    if EMU is not None and EMU.poll() is None:
        try: os.killpg(EMU.pid,signal.SIGTERM); EMU.wait(timeout=10)
        except Exception:
            try: os.killpg(EMU.pid,signal.SIGKILL)
            except ProcessLookupError: pass
