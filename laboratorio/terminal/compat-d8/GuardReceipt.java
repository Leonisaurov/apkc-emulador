import java.nio.file.Path;

final class GuardReceipt {
    public static void main(String[] args) throws Exception {
        Path media = Path.of(args[0]);
        String expected = args[1];
        boolean wide = args.length==3 && args[2].equals("wide");
        try {
            var admission = LocalJarGuard.checkBundle(media, wide);
            if (!expected.equals("one-library") || admission.libraries()!=1 || !admission.module().isEmpty()) {
                throw new AssertionError("Unexpected admission: " + admission);
            }
            System.out.println("APKC_LUAJ_EXACT_ARCHIVE_PLUS_LAUNCHER_PREFLIGHT_ONLY");
        } catch (IllegalArgumentException problem) {
            String reason = LocalJarGuard.rejectionLine("bundle", problem);
            if (!reason.equals("APKC_LOCAL_JAR_REJECTED bundle "+expected)) {
                throw new AssertionError("Unexpected preflight reason", problem);
            }
            System.out.println(reason + " profile=" + (wide ? "2MiB" : "1MiB"));
        }
    }
}
