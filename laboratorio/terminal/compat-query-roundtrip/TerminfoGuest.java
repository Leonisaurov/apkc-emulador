import java.nio.charset.StandardCharsets;
import java.nio.file.Files;
import java.nio.file.LinkOption;
import java.nio.file.Path;
import java.nio.file.attribute.PosixFilePermissions;
import java.security.MessageDigest;
import java.util.HexFormat;

public final class TerminfoGuest {
    private static void readOnlyRootFile(Path file, String expectedMode) throws Exception {
        if (Files.isSymbolicLink(file) || Files.isWritable(file)
                || !Files.getAttribute(file, "unix:uid", LinkOption.NOFOLLOW_LINKS).equals(0)
                || !PosixFilePermissions.toString(Files.getPosixFilePermissions(file, LinkOption.NOFOLLOW_LINKS)).equals(expectedMode))
            throw new IllegalStateException("Unexpected terminfo ownership or permissions: " + file);
    }

    public static void main(String[] args) throws Exception {
        if (System.console() == null) throw new IllegalStateException("No controlling PTY");
        String term=System.getenv("TERM"), info=System.getenv("TERMINFO");
        if (!"apkc-256color".equals(term) || !"/opt/apkc-terminfo".equals(info))
            throw new IllegalStateException("Unexpected guest TERM/TERMINFO");
        Path root=Path.of(info), dir=root.resolve("a"), entry=dir.resolve(term), pin=root.resolve("v1.sha256");
        readOnlyRootFile(root,"r-xr-xr-x");
        readOnlyRootFile(dir,"r-xr-xr-x");
        readOnlyRootFile(entry,"r--r--r--");
        readOnlyRootFile(pin,"r--r--r--");
        if (!Files.isRegularFile(entry) || !Files.isRegularFile(pin)
                || Files.size(entry)<2 || Files.size(entry)>4096 || Files.size(pin)!=65)
            throw new IllegalStateException("Unexpected terminfo record size");
        byte[] raw=Files.readAllBytes(entry);
        String actual=HexFormat.of().formatHex(MessageDigest.getInstance("SHA-256").digest(raw));
        String expected=Files.readString(pin,StandardCharsets.US_ASCII);
        if (raw[0]!=0x1e || raw[1]!=0x02 || !expected.equals(actual+"\n"))
            throw new IllegalStateException("Guest terminfo integrity check failed");
        System.out.println("PTY-TERMINFO:"+term+":"+info+":"+actual);
        QueryRoundtrip.main(args);
    }
}
