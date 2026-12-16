const fs = require("node:fs");
const path = require("node:path");
const assert = require("node:assert/strict");

(async () => {
  const js = fs.readFileSync(path.join(__dirname, "local-jar-iso.js"));
  const {localJarIso, terminalArgvBytes, MAX_LOCAL_JAR, MAX_MAIN_JAR_V2, MAX_LOCAL_COMPRESSED} = await import("data:text/javascript;base64," + js.toString("base64"));
  for (const bytes of [new Uint8Array(0), Uint8Array.of(0,0,0,0), new Uint8Array(MAX_LOCAL_JAR+1)]) {
    assert.throws(() => localJarIso(bytes));
  }
  const input = Uint8Array.of(80,75,3,4,240,1,78,111,0,255);
  const image = Buffer.from(localJarIso(input));
  const block = 2048;
  assert.equal(image.length,22*block);
  assert.equal(image.toString("ascii",16*block+1,16*block+6),"CD001");
  assert.equal(image.readUInt32LE(16*block+80),22);
  assert.equal(image.readUInt32BE(16*block+84),22);
  assert.equal(image[17*block],255);
  const entry = 20*block+68;
  assert.equal(image.readUInt32LE(entry+2),21);
  assert.equal(image.readUInt32LE(entry+10),input.length);
  assert.equal(image.toString("ascii",entry+33,entry+33+image[entry+32]),"APP.JAR;1");
  assert.deepEqual(image.subarray(21*block,21*block+input.length),Buffer.from(input));
  assert(image.subarray(21*block+input.length).every(n=>n===0));
  const zip=size=>{const bytes=new Uint8Array(size);bytes.set([80,75,3,4]);return bytes;};
  const big=zip(MAX_MAIN_JAR_V2), dep=zip(MAX_LOCAL_JAR);
  assert.throws(()=>localJarIso(big));
  assert.throws(()=>localJarIso(zip(MAX_MAIN_JAR_V2+1),[],true));
  assert.equal(Buffer.from(localJarIso(big,[],true)).readUInt32LE(entry+10),MAX_MAIN_JAR_V2);
  const deps=Array.from({length:11},(_,i)=>({name:`lib${i}.jar`,bytes:dep}));
  assert.equal(localJarIso(big,deps,true).byteLength,MAX_LOCAL_COMPRESSED+21*block);
  assert.throws(()=>localJarIso(big,[...deps,{name:"extra.jar",bytes:zip(4)}],true),/13 MiB/);
  assert.throws(()=>localJarIso(big,[{name:"bad.jar",bytes:zip(MAX_LOCAL_JAR+1)}],true));
  const argv = ["--help","dos palabras","","México🙂","; \$PATH * > file"];
  const args = Buffer.from(terminalArgvBytes(argv));
  assert.equal(args.toString("ascii",0,5),"ARGV1");assert.equal(args[5],argv.length);
  let at=6;
  for(const arg of argv){
    const n=args.readUInt16BE(at);at+=2;
    assert.deepEqual(args.subarray(at,at+n),Buffer.from(arg));at+=n;
  }
  assert.equal(at,args.length);
  const withArgs=Buffer.from(localJarIso(input,[],false,argv));
  const argEntry=entry+withArgs[entry];
  assert.equal(withArgs.toString("ascii",argEntry+33,argEntry+33+withArgs[argEntry+32]),"APKCARGV.BIN;1");
  const start=withArgs.readUInt32LE(argEntry+2)*block;
  assert.deepEqual(withArgs.subarray(start,start+withArgs.readUInt32LE(argEntry+10)),args);
  assert.deepEqual(Buffer.from(localJarIso(input,[],false,null)),image,"legacy ISO is byte identical");
  for(const bad of ["--help",[],Array(9).fill(""),["a\x00b"],["a\nb"],["\x85"],["\ud800"],
    ["é".repeat(97)], [...Array(5).fill("a".repeat(192)),"b".repeat(47)]]) {
    assert.throws(()=>terminalArgvBytes(bad));
  }
  assert.equal(terminalArgvBytes([...Array(5).fill("a".repeat(192)),"b".repeat(46)]).length,1024);
  console.log("LOCAL_JAR_TERMINAL_ARGV_FIXED_FILE_LITERAL_UTF8_AND_LIMITS_OK");
  console.log("LOCAL_JAR_RAM_ISO_BOUNDED_FIXED_NAME_EXACT_OK");
})().catch(error=>{console.error(error);process.exitCode=1;});
