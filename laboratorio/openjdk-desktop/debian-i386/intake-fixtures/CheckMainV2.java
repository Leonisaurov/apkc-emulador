import java.io.*;
import java.nio.file.*;
import java.util.jar.*;
import java.util.zip.CRC32;

/** Authored archives only. Exercise preflight without launching a selected JAR. */
final class CheckMainV2 {
    static final int MIB = 1_048_576;
    static void write(Path file,int padding,String libs,boolean compressed)throws Exception{
        var manifest=new Manifest();
        var attrs=manifest.getMainAttributes();
        attrs.putValue("Manifest-Version","1.0");
        attrs.putValue("Main-Class","CheckMainV2");
        if(libs!=null)attrs.putValue("Class-Path",libs);
        try(var jar=new JarOutputStream(Files.newOutputStream(file),manifest);
            var cls=CheckMainV2.class.getResourceAsStream("/CheckMainV2.class")){
            jar.putNextEntry(new JarEntry("CheckMainV2.class"));cls.transferTo(jar);jar.closeEntry();
            var bytes=new byte[padding];var entry=new JarEntry("resource.bin");
            if(!compressed){
                var crc=new CRC32();crc.update(bytes);
                entry.setMethod(JarEntry.STORED);entry.setSize(bytes.length);entry.setCrc(crc.getValue());
            }
            jar.putNextEntry(entry);jar.write(bytes);jar.closeEntry();
        }
    }
    static void writeEntries(Path file,int count,String libs,boolean main)throws Exception{
        if(count<2)throw new AssertionError("test count");
        var manifest=new Manifest();
        var attrs=manifest.getMainAttributes();
        attrs.putValue("Manifest-Version","1.0");
        if(main)attrs.putValue("Main-Class","CheckMainV2");
        if(libs!=null)attrs.putValue("Class-Path",libs);
        try(var jar=new JarOutputStream(Files.newOutputStream(file),manifest);
            var cls=CheckMainV2.class.getResourceAsStream("/CheckMainV2.class")){
            jar.putNextEntry(new JarEntry("CheckMainV2.class"));cls.transferTo(jar);jar.closeEntry();
            for(int i=2;i<count;i++){jar.putNextEntry(new JarEntry("item"+i));jar.closeEntry();}
        }
    }
    static void checkEntryBudgets(Path root,Path main)throws Exception{
        writeEntries(main,512,null,true);admit(root,false,0);
        writeEntries(main,513,null,true);reject(root,false,"archive");admit(root,true,0);
        writeEntries(main,1_024,null,true);admit(root,true,0);
        writeEntries(main,1_025,null,true);reject(root,true,"archive");
        Path dep1=root.resolve("a.jar"),dep2=root.resolve("b.jar"),dep3=root.resolve("c.jar");
        writeEntries(main,1_024,"a.jar b.jar",true);
        writeEntries(dep1,513,null,false);writeEntries(dep2,512,null,false);reject(root,true,"archive");
        writeEntries(dep1,512,null,false);admit(root,true,2); // Exactly 2,048 entries.
        writeEntries(main,1_024,"a.jar b.jar c.jar",true);
        writeEntries(dep2,511,null,false);writeEntries(dep3,2,null,false); // Exactly 2,049 entries.
        reject(root,true,"bundle-size");
        Files.delete(dep1);Files.delete(dep2);Files.delete(dep3);
    }
    static void sized(Path file,int size,String libs)throws Exception{
        write(file,0,libs,false);
        int base=(int)Files.size(file);
        write(file,size-base,libs,false);
        if(Files.size(file)!=size)throw new AssertionError("not exact size");
    }
    static void reject(Path root,boolean v2,String reason)throws Exception{
        try{LocalJarGuard.checkBundle(root,v2);throw new AssertionError("accepted "+reason);}
        catch(IllegalArgumentException actual){if(!reason.equals(actual.getMessage()))throw actual;}
    }
    static void admit(Path root,boolean v2,int deps)throws Exception{
        if(LocalJarGuard.checkBundle(root,v2).libraries()!=deps)throw new AssertionError("wrong dependency count");
    }
    public static void main(String[] args)throws Exception{
        Path root=Files.createTempDirectory("apkc-jar-v2-"),main=root.resolve("app.jar");
        try{
            checkEntryBudgets(root,main);
            sized(main,MIB,null);admit(root,false,0);
            sized(main,MIB+1,null);reject(root,false,"media-file");admit(root,true,0);
            sized(main,2*MIB,null);admit(root,true,0);
            sized(main,2*MIB+1,null);reject(root,true,"media-file");
            write(main,4*MIB+1,null,true);reject(root,true,"archive");
            StringBuilder libs=new StringBuilder();
            for(int i=0;i<11;i++){
                String name="l"+i+".jar";if(!libs.isEmpty())libs.append(' ');libs.append(name);
                sized(root.resolve(name),MIB,null);
            }
            sized(main,2*MIB,libs.toString());admit(root,true,11);
            sized(root.resolve("l0.jar"),MIB+1,null);reject(root,true,"media-file");
            sized(root.resolve("l0.jar"),MIB,null);
            var last=root.resolve("l11.jar");write(last,0,null,false);
            sized(main,2*MIB,libs+" l11.jar");reject(root,true,"bundle-size");
            System.out.println("APKC_JAR_V2_GUEST_INTAKE_ABSOLUTE_COMPRESSED_AND_EXPANDED_BOUNDS_OK");
        }finally{
            try(var entries=Files.list(root)){for(Path p:entries.toList())Files.delete(p);}
            Files.delete(root);
        }
    }
}
