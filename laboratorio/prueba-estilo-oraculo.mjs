import assert from "node:assert/strict";
import {mkdtempSync,mkdirSync,copyFileSync,readFileSync,rmSync} from "node:fs";
import {tmpdir} from "node:os";
import {join} from "node:path";
import {fileURLToPath} from "node:url";
import {execFileSync} from "node:child_process";
import {crearCatalogoEstilos,atributosAndroidConEstilo,analizarXml} from "./android-diseno/vista-xml.mjs";
const aapt=process.env.APKC_AAPT2,sdk=process.env.APKC_ANDROID_JAR;
if(!aapt||!sdk)throw Error("Faltan APKC_AAPT2 y APKC_ANDROID_JAR para el oráculo");
const fixture=fileURLToPath(new URL("pruebas-estilos/",import.meta.url));
const dir=mkdtempSync(join(tmpdir(),"apkc-style-oracle-")),run=args=>execFileSync(aapt,args,{encoding:"utf8"});
const paquete="org.apkc.stylefixture";
try{
 mkdirSync(join(dir,"res/values"),{recursive:true});mkdirSync(join(dir,"res/layout"),{recursive:true});
 copyFileSync(join(fixture,"values.xml"),join(dir,"res/values/styles.xml"));
 copyFileSync(join(fixture,"layout.xml"),join(dir,"res/layout/main.xml"));
 const zip=join(dir,"resources.zip"),apk=join(dir,"style.apk");
 run(["compile","--dir",join(dir,"res"),"-o",zip]);
 run(["link","-I",sdk,"--manifest",join(fixture,"manifest.xml"),"-o",apk,zip]);
 const raw=run(["dump","resources",apk]),axml=run(["dump","xmltree","--file","res/layout/main.xml",apk]);
 console.log(raw,axml);
 const attrs={
  "0x010103b4":"android:paddingEnd","0x010103b6":"android:layout_marginEnd","0x010100d6":"android:paddingLeft",
  "0x010100f7":"android:layout_marginLeft","0x010103b2":"android:layoutDirection","0x010103b3":"android:paddingStart",
 };
 const bags=new Map();let b=null;
 for(const line of raw.split("\n")){
   let m=/^\s*resource (0x[0-9a-f]+) style\/(\S+)$/.exec(line);
   if(m){b={id:m[1],items:{}};bags.set(m[2],b);continue;}
   if(!b)continue;
   m=/^\s*\(\) \(style\) size=\d+(?: parent=style\/(\S+) \(0x[0-9a-f]+\))?$/.exec(line);
   if(m){b.parent=m[1];continue;}
   m=/^\s*(0x[0-9a-f]+|paddingStart\(0x[0-9a-f]+\))=(\S+)$/.exec(line);
   if(m){
     const key=m[1].startsWith("paddingStart")?paquete+":paddingStart":attrs[m[1]];
     assert.ok(key,"ID no reconocido: "+m[1]);
     const val=key==="android:layoutDirection"&&m[2]==="1"?"rtl":m[2].replace(/\.0+dp$/,"dp");
     b.items[key]=val;
   }
 }
 assert.equal(bags.size,4);assert.equal(bags.get("Alternate").parent,"Base.Child");
 assert.equal(bags.get("Base.Child").parent,"Base");assert.equal(bags.get("Alternate.Reset").parent,undefined);
 const flat=name=>({...((bags.get(name)?.parent&&flat(bags.get(name).parent))||{}),...bags.get(name).items});
 const cat=crearCatalogoEstilos([{ruta:"res/values/styles.xml",xml:readFileSync(join(fixture,"values.xml"),"utf8")}],{paquete});
 for(const name of bags.keys()){
   const b=cat.resolver("@style/"+name);assert.equal(b.estado,"resuelto");
   assert.deepEqual(Object.fromEntries(b.items.map(i=>[i.paquete+":"+i.nombre,i.valor])),flat(name));
 }
 assert.match(axml,new RegExp("style=@"+bags.get("Alternate").id));
 assert.match(axml,new RegExp("style=@"+bags.get("Alternate.Reset").id));
 assert.match(axml,/paddingEnd\(0x010103b4\)=14\.000000dp/);
 const xml=analizarXml(readFileSync(join(fixture,"layout.xml"),"utf8"),{estricto:true});
 const ns=new Map([["android",xml.atributos["xmlns:android"]]]);
 const actual=atributosAndroidConEstilo(xml.hijos[0].atributos,cat,ns).efectivos;
 assert.equal(actual.get("paddingEnd"),"14dp");assert.equal(actual.get("paddingStart"),"0dp");
 assert.equal(actual.get("layoutDirection"),"rtl");assert.equal(actual.get("layout_marginEnd"),"9dp");
 console.log("AAPT2: 4 bolsas, padres, IDs, namespaces y atributo explícito AXML coinciden");
}catch(e){console.error(e);process.exitCode=1}
finally{rmSync(dir,{recursive:true,force:true});}
