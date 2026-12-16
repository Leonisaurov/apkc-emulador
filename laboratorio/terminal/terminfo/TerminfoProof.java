import java.nio.charset.StandardCharsets;
import java.util.*;
import java.util.concurrent.TimeUnit;

public final class TerminfoProof {
    static byte[] cap(String... args) throws Exception {
        var command = new ArrayList<String>();
        command.add("/opt/apkc-proof/tput");
        command.addAll(List.of(args));
        var process = new ProcessBuilder(command);
        process.environment().put("TERMINFO","/opt/apkc-terminfo");
        process.environment().put("TERM","apkc-256color");
        var child=process.start();
        try {
            byte[] bytes = child.getInputStream().readNBytes(1025);
            if (!child.waitFor(15,TimeUnit.SECONDS) || child.exitValue()!=0 || bytes.length>1024)
                throw new IllegalStateException("tput");
            return bytes;
        } finally { if(child.isAlive())child.destroyForcibly(); }
    }
    static void eq(byte[] real, String expected) {
        if(!Arrays.equals(real,expected.getBytes(StandardCharsets.US_ASCII)))
            throw new IllegalStateException("output");
    }
    public static void main(String[] args) throws Exception {
        eq(cap("colors"),"256\n");
        byte[] move=cap("cup","2","3");
        byte[] red=cap("setaf","196");
        byte[] bg=cap("setab","25");
        eq(move,"\u001b[3;4H");
        eq(red,"\u001b[38;5;196m");
        eq(bg,"\u001b[48;5;25m");
        System.out.write(move);System.out.write(red);System.out.write(bg);
        System.out.print("TERMINFOPROOF");
        System.out.print("\u001b[0m\u001b[5;1HAPKC_REAL_I386_TERMINFO_BYTES_OK");
        System.out.flush();
    }
}
