"use strict";
const assert=require("node:assert/strict"), fs=require("node:fs"), os=require("node:os"),
  path=require("node:path"), crypto=require("node:crypto"), {spawnSync}=require("node:child_process");
const [jar]=process.argv.slice(2);
assert(process.argv.length===3,"usage: node check.cjs /path/to/picocli-4.7.7.jar");
const app=fs.realpathSync(jar);
const size=417640,digest="f86e30fffd10d2b13b8caa8d4b237a7ee61f2ffccf5b1941de718b765d235bf8";
assert.equal(fs.statSync(app).size,size);
assert.equal(crypto.createHash("sha256").update(fs.readFileSync(app)).digest("hex"),digest);
const cwd=fs.mkdtempSync(path.join(os.tmpdir(),"apkc-picocli-"));
const missing="Missing required parameter: '<commandLineFQCN>'", usage="Usage: picocli.AutoComplete";
try{
  function observe(args){
    const {stderr,stdout,error,signal,status}=spawnSync("java",
      ["-Xmx64m","-Duser.home="+cwd,"-jar",app,...args],{
        cwd, env:{PATH:"/usr/bin:/bin",HOME:cwd,LC_ALL:"C.UTF-8",TERM:"dumb"},
        encoding:"utf8",timeout:10000,maxBuffer:16384});
    assert.ifError(error);
    assert.equal(signal,null);
    assert.equal(status,0);
    assert.deepEqual(fs.readdirSync(cwd),[],"help/error must not write completion scripts");
    return {stderr,stdout};
  }
  const blank=observe([]);
  assert(blank.stderr.includes(missing) && blank.stderr.includes(usage));
  assert.equal(blank.stdout,"");
  const help=observe(["--help"]);
  assert(help.stdout.includes(usage));
  assert.equal(help.stderr,"");
  // Control: a bare token with a literal space isn't reinterpreted as --help.
  const raw=observe(["--help extra"]);
  assert(!raw.stdout.includes(usage));
  assert(raw.stderr.includes(missing) && raw.stderr.includes(usage));
  console.log("PASS official Picocli: no argv vs --help vs one literal argument, zero files created",digest);
}finally{fs.rmSync(cwd,{recursive:true,force:true});}
