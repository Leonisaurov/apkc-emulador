import java.nio.ByteBuffer;
import java.nio.ByteOrder;
import java.nio.charset.StandardCharsets;
import java.nio.file.Files;
import java.nio.file.Path;
import java.security.MessageDigest;
import java.util.Arrays;
import java.util.HexFormat;
import java.util.zip.Adler32;

public final class D8GuestWitness {
    static final Path PROFILE=Path.of("/opt/apkc-d8");
    static final Path HOME=Path.of("/tmp/apkc-user");

    private static void require(boolean ok,String why) {
        if(!ok)throw new AssertionError(why);
    }
    public static void main(String[] args) throws Exception {
        require(args.length==0,"no arguments permitted");
        String status=Files.readString(Path.of("/proc/self/status"));
        require(status.matches("(?s).*\\nUid:\\s+1000\\s+1000\\s+1000\\s+1000\\n.*") &&
                status.matches("(?s).*\\nGid:\\s+1000\\s+1000\\s+1000\\s+1000\\n.*") &&
                status.matches("(?s).*\\nCapEff:\\s*0+\\n.*") &&
                status.matches("(?s).*\\nNoNewPrivs:\\s*1\\n.*"),"guest process isolation unknown");
        Path source=PROFILE.resolve("Hello.class");
        require(!Files.isWritable(PROFILE) && !Files.isWritable(source) &&
                !Files.isWritable(PROFILE.resolve("witness.jar")) &&
                !Files.isWritable(PROFILE.resolve("r8lib.jar")),"profile must be immutable to guest app");
        System.out.println("APKC_D8_UID1000_IMMUTABLE_INPUT");
        Path out=Files.createTempDirectory(HOME,"d8-output-");
        Path dex=out.resolve("classes.dex");
        String digest;
        try {
            // Exactly one authored offline class; never forward browser data, flags or file paths.
            com.android.tools.r8.D8.main(new String[]{"--min-api","21","--output",out.toString(),source.toString()});
            require(Files.isRegularFile(dex)&&Files.size(dex)==656,"unexpected DEX size");
            byte[] data=Files.readAllBytes(dex);
            ByteBuffer h=ByteBuffer.wrap(data).order(ByteOrder.LITTLE_ENDIAN);
            require(Arrays.equals(Arrays.copyOf(data,8),new byte[]{100,101,120,10,48,51,53,0})
                    &&h.getInt(32)==data.length&&h.getInt(36)==112&&h.getInt(40)==0x12345678
                    &&h.getInt(96)==1,"unexpected DEX structure");
            MessageDigest s=MessageDigest.getInstance("SHA-1");
            s.update(data,32,data.length-32);
            require(Arrays.equals(s.digest(),Arrays.copyOfRange(data,12,32)),"DEX SHA-1 mismatch");
            Adler32 adler=new Adler32();
            adler.update(data,12,data.length-12);
            require((int)adler.getValue()==h.getInt(8),"DEX Adler32 mismatch");
            String content=new String(data,StandardCharsets.ISO_8859_1);
            require(content.contains("Lwitness/Hello;\0")&&content.contains("answer\0"),"DEX omitted target");
            digest=HexFormat.of().formatHex(MessageDigest.getInstance("SHA-256").digest(data));
        } finally {
            Files.deleteIfExists(dex);
            Files.delete(out);
        }
        require(!Files.exists(out),"temporary output not erased");
        System.out.println("APKC_D8_GUEST_DEX_656_SHA256 "+digest);
    }
}
