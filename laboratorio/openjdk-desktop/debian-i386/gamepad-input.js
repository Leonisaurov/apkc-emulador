// Opt-in standard browser Gamepad to discrete guest key pulses. No repeats,
// device permissions or guest-held keys. Select the surface through isActive.
export function gamepadInput({window: win, document: doc, isActive, onKey}) {
  let enabled=false, disposed=false, frame=null, selected=null, ready=false, previous=null, stick=null;

  function reset(){
    if(frame!==null)win.cancelAnimationFrame(frame);
    frame=null;
    selected=null;
    ready=false;
    previous=null;
    stick=null;
  }
  function active(){return !disposed&&enabled&&!doc.hidden&&doc.hasFocus()&&isActive();}
  function available(){
    try{return Array.from(win.navigator.getGamepads?.()??[]).filter(
      pad=>pad?.connected&&pad.mapping==="standard"&&Number.isInteger(pad.index));
    }catch{return [];}
  }
  function tick(){
    frame=null;
    if(!active()){reset();return;}
    const pads=available();
    const pad=selected!==null ? pads.find(p=>p.index===selected.index&&p.id===selected.id) : pads[0];
    if(!pad){reset();sync();return;}
    if(selected===null)selected={index:pad.index,id:pad.id};
    const [x,y]=pad.axes??[];
    const pressed=i=>pad.buttons?.[i]?.pressed===true;
    const neutralAxis=a=>a===undefined||(Number.isFinite(a)&&Math.abs(a)<.33);
    const neutral=neutralAxis(x)&&neutralAxis(y)&&![0,1,12,13,14,15].some(pressed);
    let key=null,nextStick=null;
    const dpad=["ArrowUp","ArrowDown","ArrowLeft","ArrowRight"].filter((_,i)=>pressed(12+i));
    if(dpad.length===1)key=dpad[0];
    else if(!dpad.length){
      if (pressed(0)!==pressed(1))key=pressed(0)?"Enter":"Escape";
      else if(!pressed(0)&&Number.isFinite(x)&&Number.isFinite(y)){
        const horizontal=Math.abs(x)>Math.abs(y);
        const axis=horizontal?x:y;
        if(Math.abs(axis)>=.62)nextStick=horizontal?(axis<0?"ArrowLeft":"ArrowRight"):(axis<0?"ArrowUp":"ArrowDown");
        // Only an analog threshold crossing can seed hysteresis. Retain
        // that direction while its own signed axis stays above release.
        else if((stick==="ArrowLeft"&&x<=-.33)||(stick==="ArrowRight"&&x>=.33)||
                (stick==="ArrowUp"&&y<=-.33)||(stick==="ArrowDown"&&y>=.33))nextStick=stick;
        key=nextStick;
      }
    }
    stick=ready?nextStick:null;
    if(!ready){if(neutral)ready=true;}
    else if(key!==previous){
      previous=key;
      if(key!==null)onKey(key);
    }
    sync();
  }
  function sync(){
    if(!active()){reset();return;}
    if(frame===null)frame=win.requestAnimationFrame(tick);
  }
  function disconnect(event){
    if(selected?.index===event.gamepad?.index)reset();
    sync();
  }
  const listeners=[[win,"blur",reset],[win,"focus",sync],
    [doc,"visibilitychange",sync],[win,"gamepaddisconnected",disconnect]];
  for(const [target,name,listener] of listeners)target.addEventListener(name,listener);
  return {
    enable(value){if(disposed)return;enabled=value===true;reset();sync();},
    sync,
    dispose(){disposed=true;reset();for(const [target,name,listener] of listeners)target.removeEventListener(name,listener);},
  };
}
