// Guest-only experiment: never send the next click before this reader has
// observed the previous one complete. A receipt is not proof of a game move.
function clickReceipt(serial,id,[x,y]){
 const prefix="APKC_POINTER_C "+id+" ";
 const lines=serial.split(/\r?\n/).filter(l=>l.startsWith(prefix));
 const exact=[`RX ${x} ${y}`,"MOVE_RETURNED","PRESS_RETURNED","RELEASE_RETURNED"];
 return lines.length===exact.length&&exact.every((suffix,i)=>lines[i]===prefix+suffix);
}
async function pacedPair({input,serial,cells,pause},[from,to],{attempts=60,probes=4}={}){
 async function confirmed(id,point){
  for(let i=0;i<attempts;i++){
   if(clickReceipt(await serial(),id,point))return true;
   await pause(1000);
  }
  return false;
 }
 await input(...from);
 if(!await confirmed(1,from))return {first:false,selected:null,second:false};
 let selected=null;
 for(let i=0;i<probes;i++){
  const marks=await cells();
  if(marks[0].yellow>20){selected=marks;break;}
  await pause(1500);
 }
 await input(...to);
 return {first:true,selected,second:await confirmed(2,to)};
}
module.exports={clickReceipt,pacedPair};
