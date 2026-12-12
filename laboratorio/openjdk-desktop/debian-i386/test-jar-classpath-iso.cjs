'use strict';
const assert=require('node:assert/strict');
const {readFileSync}=require('node:fs');
const {join}=require('node:path');
(async()=>{
  const {localJarIso}=await import('data:text/javascript;base64,'+
   readFileSync(join(__dirname,'local-jar-iso.js')).toString('base64'));
  const bytes=size=>Buffer.alloc(size,0x3a).fill(Buffer.from([80,75,3,4]),0,4);
  const main=bytes(4097), a=bytes(5000), b=bytes(870), sector=2048;
  const image=Buffer.from(localJarIso(main,[{name:'colors-1.1.jar',bytes:a},{name:'other.jar',bytes:b}]));
  const items=[];
  for(let at=20*sector;image[at];at+=image[at]){
    const name=image.subarray(at+33,at+33+image[at+32]).toString();
    if(name==='\0'||name==='\x01')continue;
    const start=image.readUInt32LE(at+2)*sector,size=image.readUInt32LE(at+10);
    items.push([name,start,size,image.subarray(start,start+size)]);
  }
  assert.deepEqual(items,[
    ['APP.JAR;1',21*sector,main.length,main],
    ['COLORS-1.1.JAR;1',24*sector,a.length,a],
    ['OTHER.JAR;1',27*sector,b.length,b],
  ]);
  for(const name of ['app.jar','APP.JAR','../a.jar','a..b.jar','x y.jar','ab%2e.jar','a/b.jar','bad.exe']){
    assert.throws(()=>localJarIso(main,[{name,bytes:a}]),/nombres únicos/);
  }
  assert.throws(()=>localJarIso(main,Array.from({length:13},(_,i)=>({name:'d'+i+'.jar',bytes:a}))),/máximo 12/);
  assert.throws(()=>localJarIso(main,[{name:'a.jar',bytes:a},{name:'a.jar',bytes:b}]),/nombres únicos/);
  console.log('JAR_LOCAL_BUNDLE_ISO_RECORDS_EXACT_NO_ALIASES_OK');
})().catch(err=>{console.error(err);process.exitCode=1;});
