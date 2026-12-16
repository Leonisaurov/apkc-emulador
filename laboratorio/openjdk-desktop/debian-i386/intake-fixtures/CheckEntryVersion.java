import java.io.IOException;
import java.nio.file.Files;
import java.nio.file.Path;
import java.util.jar.JarEntry;
import java.util.jar.JarOutputStream;
import java.util.jar.Manifest;

final class CheckEntryVersion {
    static final String MAIN="méxico.Inicio", CLASS="méxico/Inicio.class";

    static void write(Path file, String name, byte[] base, String version, byte[] alternative, boolean mr)
            throws IOException {
        var manifest = new Manifest();
        var header = manifest.getMainAttributes();
        header.putValue("Manifest-Version", "1.0");
        header.putValue("Main-Class", name);
        if (mr) header.putValue("Multi-Release", "true");
        try (var jar = new JarOutputStream(Files.newOutputStream(file),manifest)) {
            put(jar,CLASS,base);
            if (alternative != null) put(jar,"META-INF/versions/" + version + "/" + CLASS,alternative);
        }
    }

    static void put(JarOutputStream jar, String name, byte[] content) throws IOException {
        jar.putNextEntry(new JarEntry(name));
        jar.write(content);
        jar.closeEntry();
    }

    static byte[] version(byte[] original, int major, int minor) {
        var revised = original.clone();
        revised[4] = (byte)(minor >>> 8);
        revised[5] = (byte)minor;
        revised[6] = (byte)(major >>> 8);
        revised[7] = (byte)major;
        return revised;
    }

    public static void main(String[] args) throws Exception {
        byte[] original;
        try (var in = CheckEntryVersion.class.getResourceAsStream("/"+CLASS)) {
            original = in.readAllBytes();
        }
        int feature = Runtime.version().feature(), major = 44+feature;
        var media = Files.createTempDirectory("apkc-entry-header-");
        var jar = media.resolve("app.jar");
        try {
            write(jar, MAIN, original, "", null, false);
            if (args.length == 1 && args[0].equals("baseline")) {
                CheckArchiveLimits.rejects(media,"manifest");
                System.out.println("BASELINE_REJECTS_UNICODE_MAIN");
                return;
            }
            CheckArchiveLimits.admits(media,0);
            String launcher = Path.of(System.getProperty("java.home"),"bin","java").toString();
            var process = new ProcessBuilder(launcher,"-jar",jar.toString()).redirectErrorStream(true).start();
            if (!process.waitFor(15,java.util.concurrent.TimeUnit.SECONDS)) {
                process.destroyForcibly();
                throw new AssertionError("Unicode fixture did not exit");
            }
            var result = new String(process.getInputStream().readAllBytes(), java.nio.charset.StandardCharsets.UTF_8);
            if (process.exitValue()!=0 || !result.strip().equals("APKC_UNICODE_JAR_MAIN_LAUNCH_OK"))
                throw new AssertionError(result);
            write(jar,MAIN,version(original,major+1,0),"",null,false);
            CheckArchiveLimits.rejects(media,"java-version");
            write(jar,MAIN,version(original,major,65535),"",null,false);
            CheckArchiveLimits.rejects(media,"java-preview");
            write(jar,MAIN,version(original,major,17),"",null,false);
            CheckArchiveLimits.rejects(media,"manifest");
            write(jar,MAIN,new byte[8],"",null,false);
            CheckArchiveLimits.rejects(media,"manifest");
            write(jar,MAIN,new byte[0],"",null,false);
            CheckArchiveLimits.rejects(media,"manifest");
            for (String name : new String[]{".méxico.Inicio","méxico..Inicio","méxico.Inicio.","méxico.Inicio\u200d","méxico/Inicio","méxico.Inicio "}) {
                write(jar,name,original,"",null,false);
                CheckArchiveLimits.rejects(media,"manifest");
            }

            // The actual Java-version lookup wins over the root class only when
            // the archive declares multi-release and the JVM can select the row.
            byte[] future = version(original,major+1,0);
            write(jar,MAIN,original,Integer.toString(feature+1),future,true);
            CheckArchiveLimits.admits(media,0);
            write(jar,MAIN,original,Integer.toString(feature),future,false);
            CheckArchiveLimits.admits(media,0);
            write(jar,MAIN,original,Integer.toString(feature),future,true);
            CheckArchiveLimits.rejects(media,"java-version");
            write(jar,MAIN,future,Integer.toString(feature),original,true);
            CheckArchiveLimits.admits(media,0);
            System.out.println(result.strip());
            System.out.println("APKC_SELECTED_JAR_ENTRY_VERSION_AND_MULTI_RELEASE_OK");
        } finally {
            Files.deleteIfExists(jar);
            Files.deleteIfExists(media);
        }
    }
}
