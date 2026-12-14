import java.io.ByteArrayOutputStream;
import java.io.DataOutputStream;
import java.nio.charset.StandardCharsets;
import java.nio.file.Files;
import java.nio.file.Path;
import java.util.Arrays;

final class CheckTerminalArgv {
    static byte[] pack(String... args) throws Exception {
        var buffer = new ByteArrayOutputStream();
        var out = new DataOutputStream(buffer);
        out.writeBytes("ARGV1");
        out.writeByte(args.length);
        for (String arg : args) {
            byte[] bytes = arg.getBytes(StandardCharsets.UTF_8);
            out.writeShort(bytes.length);
            out.write(bytes);
        }
        return buffer.toByteArray();
    }

    static void rejected(Path media, boolean flag) throws Exception {
        try {
            LocalJarGuard.checkBundle(media, false, flag);
            throw new AssertionError("invalid frame admitted");
        } catch (IllegalArgumentException expected) {
            var msg = LocalJarGuard.rejectionLine("bundle", expected);
            if (!msg.equals("APKC_LOCAL_JAR_REJECTED bundle " + (flag ? "argv" : "classpath")))
                throw new AssertionError(msg, expected);
        }
    }

    public static void main(String... args) throws Exception {
        Path media = Path.of(args[0]); // contains only untouched pinned Picocli app.jar
        var file = media.resolve("apkcargv.bin");
        Files.deleteIfExists(file);
        LocalJarGuard.checkBundle(media);
        rejected(media, true);
        byte[] valid = pack("--help", "", "@file", " two words ", "México🙂", "x".repeat(192), "$(echo not-shell)", "-Xmx1g");
        Files.write(file, valid);
        rejected(media, false);
        LocalJarGuard.checkBundle(media, false, true);
        LocalJarGuard.checkBundle(media, true, true);
        byte[] malformed = pack("x");
        malformed[8] = (byte) 255;
        byte[][] bad = {pack(), pack("\u0000"), pack("\n"), pack("\u0085"), malformed,
            pack("x".repeat(193)), Arrays.copyOf(valid, valid.length - 1), Arrays.copyOf(valid, valid.length + 1),
            pack("", "", "", "", "", "", "", "", ""), new byte[1025]};
        for (byte[] raw : bad) {
            Files.write(file, raw);
            rejected(media, true);
        }
        Files.delete(file);
        Files.createSymbolicLink(file, media.resolve("app.jar"));
        rejected(media, true);
        Files.delete(file);
        System.out.println("APKC_TERMINAL_ARGV_GUARD_PINNED_PICOCLI_AND_NEGATIVES_OK");
    }
}
