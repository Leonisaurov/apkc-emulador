import java.io.*;
import java.nio.file.*;
import java.util.*;
import java.util.jar.*;

/** Tests the guest preflight without loading or executing any selected JAR. */
final class CheckArchiveLimits {
    static void jar(Path target, int count, String dependencies, String extra, boolean agent, String... additional) throws IOException {
        Manifest m = new Manifest();
        var a=m.getMainAttributes();
        a.putValue("Manifest-Version","1.0");a.putValue("Main-Class","CheckArchiveLimits");
        if(dependencies!=null)a.putValue("Class-Path",dependencies);
        if(agent)a.putValue("Launcher-Agent-Class","CheckArchiveLimits");
        try (var jar=new JarOutputStream(Files.newOutputStream(target),m);
             var cls=CheckArchiveLimits.class.getResourceAsStream("/CheckArchiveLimits.class")) {
            jar.putNextEntry(new JarEntry("CheckArchiveLimits.class"));cls.transferTo(jar);jar.closeEntry();
            for(int i=2;i<count-(extra==null?0:1);i++){
                jar.putNextEntry(new JarEntry("resource-"+i+".txt"));
                jar.write("Ordinary static resource.".getBytes(java.nio.charset.StandardCharsets.US_ASCII));jar.closeEntry();
            }
            if(extra!=null){jar.putNextEntry(new JarEntry(extra));jar.closeEntry();}
            for (String name : additional) { jar.putNextEntry(new JarEntry(name));jar.closeEntry(); }
        }
    }
    static void rejects(Path media,String reason)throws IOException{
        try{LocalJarGuard.checkBundle(media);throw new AssertionError("Accepted "+reason);}
        catch(IllegalArgumentException e){
            if(!reason.equals(e.getMessage())||
                    !LocalJarGuard.rejectionLine("bundle",e).equals("APKC_LOCAL_JAR_REJECTED bundle "+reason))
                throw new AssertionError(e);
        }
    }
    static void admits(Path media,int libraries)throws IOException{
        var admitted=LocalJarGuard.checkBundle(media);
        if(admitted.libraries()!=libraries||!admitted.module().isEmpty())throw new AssertionError(admitted);
    }
    public static void main(String[] args)throws Exception{
        Path media=Files.createTempDirectory("apkc-archive-intake-"),app=media.resolve("app.jar");
        try{
            if(args.length==2&&args[0].equals("external")){
                Files.copy(Path.of(args[1]),app);admits(media,0);
                try (var contents=new JarFile(app.toFile(),false)) {
                    System.out.printf("EXTERNAL_JAR_PREFLIGHT_ONLY %d entries, %d bytes, Main-Class %s%n",
                        contents.size(),Files.size(app),contents.getManifest().getMainAttributes().getValue("Main-Class"));
                }
                return;
            }
            jar(app,256,null,null,false);admits(media,0);
            if(args.length==1&&args[0].equals("baseline")){
                jar(app,257,null,null,false);rejects(media,"archive");
                System.out.println("BASELINE_256_ENTRIES_CONFIRMED");return;
            }
            jar(app,344,null,null,false);admits(media,0);
            jar(app,512,null,null,false);admits(media,0);
            jar(app,513,null,null,false);rejects(media,"archive");
            jar(app,512,null,"RESOURCE-2.TXT",false);rejects(media,"archive");
            jar(app,512,null,"a".repeat(241),false);rejects(media,"archive");
            jar(app,4,null,"assets/canción.txt",false,"assets/日本語.txt","assets/icono-😀.png");
            admits(media,0);
            try (var installed = new JarFile(app.toFile())) {
                if (installed.getJarEntry("assets/canción.txt") == null ||
                    installed.getJarEntry("assets/日本語.txt") == null ||
                    installed.getJarEntry("assets/icono-😀.png") == null)
                    throw new AssertionError("Resource lookup changed the bytes");
            }
            jar(app,4,null,"assets/canción.txt",false,"assets/cancio\u0301n.txt");
            rejects(media,"archive");
            for (String name : List.of("/tmp/日本", "../日本", "assets/../日本", "assets/./日本",
                    "a\\日本", "https:日本", "assets/hola\u202E.txt",
                    "assets/hola\u007F.txt", "assets/hola\u2028.txt", "é".repeat(121))) {
                jar(app,4,null,name,false);rejects(media,"archive");
            }
            jar(app,4,null,"é".repeat(120),false);admits(media,0);
            jar(app,512,null,null,true);rejects(media,"manifest");
            jar(app,8,"",null,false);admits(media,0);
            jar(app,8," \t ",null,false);admits(media,0);
            for (String path : List.of(".", "../other.jar", "https://example.invalid/other.jar", "\u2003")) {
                jar(app,8,path,null,false);rejects(media,"classpath");
            }
            jar(app,512,"a.jar b.jar c.jar",null,false);
            for(var name:List.of("a.jar","b.jar","c.jar"))jar(media.resolve(name),512,null,null,false);
            admits(media,3); // exactly 2048 total archive entries
            jar(app,512,"a.jar b.jar c.jar d.jar",null,false);
            jar(media.resolve("d.jar"),2,null,null,false);rejects(media,"bundle-size");
            Files.delete(media.resolve("d.jar"));
            jar(app,512,"a.jar b.jar c.jar",null,false);
            jar(media.resolve("a.jar"),513,null,null,false);rejects(media,"archive");
            jar(media.resolve("a.jar"),512,"undeclared.jar",null,false);rejects(media,"manifest");
            jar(media.resolve("a.jar"),512,null,null,false);admits(media,3);
            try(var file=new RandomAccessFile(app.toFile(),"rw")){file.setLength(1_048_577);}
            rejects(media,"media-file");
            Files.writeString(app,"not a ZIP; fixture-private.jar");
            try{LocalJarGuard.checkBundle(media);throw new AssertionError("Invalid ZIP admitted");}
            catch(java.util.zip.ZipException invalid){
                if(!LocalJarGuard.rejectionLine("bundle",invalid).equals("APKC_LOCAL_JAR_REJECTED bundle archive"))
                    throw new AssertionError(invalid);
            }
            if(!LocalJarGuard.rejectionLine("bundle",new IllegalArgumentException("archive"))
                    .equals("APKC_LOCAL_JAR_REJECTED bundle"))throw new AssertionError("non-guard message reflected");
            System.out.println("APKC_JAVA_JAR_REJECTION_REASON_EXACT_SAFE_OK");
            System.out.println("JAVA_JAR_ARCHIVE_INTAKE_BOUNDS_OK");
        } finally{
            try(var paths=Files.list(media)){for(Path p:paths.toList())Files.delete(p);}
            Files.delete(media);
        }
    }
}
