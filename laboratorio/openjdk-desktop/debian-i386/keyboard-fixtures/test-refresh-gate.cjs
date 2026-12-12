'use strict';
const assert=require('node:assert/strict');
const {makeRefreshGate}=require('./refresh-gate.cjs');
let now=0,callbacks=new Map(),seq=0;
const out=[];
const g=makeRefreshGate(x=>out.push([now,x]),()=>now,
  (f,ms)=>{const id=++seq;callbacks.set(id,[now+ms,f]);return id;}, id=>callbacks.delete(id), 8);
for(let i=0;i<100;i++)g.probe(i);
assert.deepEqual(out,[[0,0]]);
assert.equal(callbacks.size,1);
function tick(n) {
  now=n;
  for(const [id,[at,f]] of callbacks)if(at<=n){callbacks.delete(id);f();}
}
tick(7);assert.equal(out.length,1);
tick(8);assert.deepEqual(out,[[0,0],[8,99]]);
g.probe(100);g.close();tick(16);g.probe(101);
assert.equal(out.length,2);assert.equal(callbacks.size,0);
console.log('REFRESH_GATE_100_REQUEST_TRAILING_AND_CLOSE_OK');
