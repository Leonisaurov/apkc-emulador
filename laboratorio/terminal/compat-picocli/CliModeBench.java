import java.nio.file.Path;
import java.nio.charset.StandardCharsets;
import java.security.MessageDigest;
import java.util.Arrays;
import java.util.HexFormat;
import java.util.Locale;
import java.util.concurrent.TimeUnit;

public final class CliModeBench {
    private static final String JAVA = "/usr/lib/jvm/java-17-openjdk-i386/bin/java";
    private static final String CLI = "/mnt/apkc-input/picocli.jar";
    private static byte[] check(boolean c1) throws Exception {
        var cmd = new ProcessBuilder(JAVA, c1?"-Xmixed":"-Xint",
            c1?"-XX:TieredStopAtLevel=1":"-Dapkc.bench.interpreted=true",
            "-XX:ActiveProcessorCount=1","-Xmx96m","-Djava.awt.headless=true",
            "-Dfile.encoding=UTF-8","-jar",CLI,"--help");
        cmd.redirectErrorStream(true);
        long t = System.nanoTime();
        Process p = cmd.start();
        byte[] out;
        try {
            out = p.getInputStream().readNBytes(8193);
            if (!p.waitFor(35, TimeUnit.SECONDS) || p.exitValue()!=0 || out.length>8192)
                throw new IllegalStateException("child");
            String text = new String(out, StandardCharsets.UTF_8);
            if (!text.contains("Generates a bash completion script for the specified command class.")
                || text.contains("Missing required parameter:")) throw new IllegalStateException("oracle");
        } finally { if (p.isAlive()) p.destroyForcibly(); }
        long ms = (System.nanoTime()-t)/1_000_000;
        String sha = HexFormat.of().formatHex(MessageDigest.getInstance("SHA-256").digest(out));
        System.out.printf(Locale.ROOT,"APKC_PICOCLI_MODE_%s %d %s%n",c1?"C1":"INT",ms,sha);
        return out;
    }
    public static void main(String[] args) throws Exception {
        if(args.length!=0)throw new IllegalArgumentException();
        byte[] first = null;
        for(boolean c1: new boolean[]{false,true,true,false,false,true}){
            byte[] out=check(c1);
            if(first==null)first=out;
            else if(!Arrays.equals(first,out))throw new IllegalStateException("output");
        }
        System.out.println("APKC_PICOCLI_MODES_SIX_EXACT_OUTPUTS_OK");
    }
}
