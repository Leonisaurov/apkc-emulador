'use strict';
const assert=require('node:assert/strict');
const {readFileSync}=require('node:fs');
const {createHash,webcrypto}=require('node:crypto');
const {join}=require('node:path');
const src=readFileSync(join(__dirname,'local-jar-iso.js')).toString('base64');
(async()=>{
  const {localPinnedElfIso,XCALC_I386_SHA256}=await import('data:text/javascript;base64,'+src);
  const bytes=Buffer.alloc(52);
  bytes.set([0x7f,69,76,70,1,1,1]);
  bytes.writeUInt16LE(2,16);
  bytes.writeUInt16LE(3,18);
  bytes.writeUInt32LE(1,20);
  const sum=x=>createHash('sha256').update(x).digest('hex');
  const disc=Buffer.from(await localPinnedElfIso(bytes,sum(bytes),webcrypto));
  assert(disc.subarray(20*2048,21*2048).includes('APP.ELF;1'));
  assert(!disc.includes('APP.JAR;1'));
  assert.deepEqual(disc.subarray(21*2048,21*2048+52),bytes);
  const mutant=Buffer.from(bytes);mutant[51]^=1;
  await assert.rejects(()=>localPinnedElfIso(mutant,sum(bytes),webcrypto),/no coincide/);
  for(const [position,value] of [[4,2],[5,2],[16,3],[18,62]]) {
    const bad=Buffer.from(bytes);bad[position]=value;
    await assert.rejects(()=>localPinnedElfIso(bad,sum(bad),webcrypto),/ELF i386/);
  }
  await assert.rejects(()=>localPinnedElfIso(Buffer.alloc(51),sum(bytes),webcrypto));
  await assert.rejects(()=>localPinnedElfIso(Buffer.alloc(1048577),sum(bytes),webcrypto));
  await assert.rejects(()=>localPinnedElfIso(bytes,'not-a-pin',webcrypto));
  const pie=Buffer.from(bytes);pie.writeUInt16LE(3,16);
  await assert.rejects(()=>localPinnedElfIso(pie,sum(pie),webcrypto),/ELF i386/);
  await assert.rejects(()=>localPinnedElfIso(pie,XCALC_I386_SHA256,webcrypto),/no coincide/);
  await assert.rejects(()=>localPinnedElfIso(bytes,XCALC_I386_SHA256,webcrypto),/ELF i386/);
  console.log('ELF_I386_PIE_HEADER_REQUIRES_XCALC_PIN_AND_REAL_DIGEST_OK');
  console.log('ELF_I386_HEADER_HASH_AND_FIXED_READONLY_DISC_CONTRACT_OK');
})().catch(error=>{console.error(error);process.exitCode=1;});
