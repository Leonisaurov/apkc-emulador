const assert=require("node:assert/strict");
const {clickReceipt,pacedPair}=require("./pace.cjs");
const from=[206,457],to=[206,390];
function marks(id,[x,y]){
 return [`RX ${x} ${y}`,"MOVE_RETURNED","PRESS_RETURNED","RELEASE_RETURNED"]
  .map(x=>`APKC_POINTER_C ${id} ${x}`);
}
const a=marks(1,from),b=marks(2,to);
assert(!clickReceipt(a.slice(0,3).join("\n"),1,from));
assert(!clickReceipt([...a].reverse().join("\n"),1,from));
assert(!clickReceipt(marks(1,to).join("\n"),1,from));
assert(clickReceipt([...a,"other serial traffic",...b].join("\r\n"),1,from));
(async()=>{
 for(const scenario of ["missing","no-ring","selected"]){
  const clicks=[];
  let reads=0,checks=0;
  const result=await pacedPair({
   input:(...p)=>clicks.push(p),
   serial:()=>{
    reads++;
    if(scenario==="missing"||reads===1)return a.slice(0,3).join("\n");
    return (clicks.length===2?[...a,...b]:a).join("\n");
   },
   cells:()=>{
    assert.equal(clicks.length,1);
    checks++;
    return [{yellow:scenario==="selected"?22:0}];
   },
   pause:()=>{}
  },[from,to],{attempts:4,probes:3});
  if(scenario==="missing"){
   assert.deepEqual(clicks,[from]);assert.deepEqual(result,{first:false,selected:null,second:false});
   assert.equal(checks,0);
  }else{
   assert.deepEqual(clicks,[from,to]);assert.equal(result.first,true);assert.equal(result.second,true);
   assert.equal(checks,scenario==="selected"?1:3);
  }
 }
 console.log("APKC_XIANGQI_PACED_PAIR_HOST_CONTROL_OK");
})().catch(e=>{console.error(e);process.exitCode=1;});
