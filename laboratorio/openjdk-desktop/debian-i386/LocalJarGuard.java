import java.nio.file.Files;
import java.nio.file.Path;
import java.util.HashSet;
import java.util.Locale;
import java.util.jar.JarFile;

/** Bounded guest-side preflight, not a sandbox or a JVM security manager. */
public final class LocalJarGuard {
    private static final Path APP = Path.of("/mnt/apkc-input/app.jar");

    public static void main(String[] args) {
        String phase = "isolation";
        try {
            String proc = Files.readString(Path.of("/proc/self/status"));
            if (!proc.matches("(?s).*\\nUid:\\s*1000\\s+1000\\s+1000\\s+1000\\n.*")
                    || !proc.matches("(?s).*\\nGid:\\s*1000\\s+1000\\s+1000\\s+1000\\n.*")
                    || !proc.matches("(?s).*\\nCapEff:\\s*0+\\n.*")
                    || !proc.matches("(?s).*\\nNoNewPrivs:\\s*1\\n.*")) {
                throw new IllegalArgumentException();
            }
            System.out.println("APKC_LOCAL_JAR_UID_CAPS_GUARD_OK");
            phase = "media-file";
            if (!Files.isRegularFile(APP) || !Files.isReadable(APP) || Files.size(APP) > 1_048_576) {
                throw new IllegalArgumentException();
            }
            phase = "archive";
            try (JarFile jar = new JarFile(APP.toFile(), false)) {
                if (jar.size() > 256) throw new IllegalArgumentException();
                long total = 0;
                var names = new HashSet<String>();
                for (var it = jar.entries(); it.hasMoreElements();) {
                    var entry = it.nextElement();
                    String name = entry.getName();
                    if (!name.matches("[ -~]{1,240}") || name.startsWith("/") || name.contains("\\")
                            || name.contains(":") || name.matches("(^|.*/)\\.\\.?(/.*|$)")
                            || !names.add(name.toLowerCase(Locale.ROOT))) {
                        throw new IllegalArgumentException();
                    }
                    if (entry.getSize() < 0 || entry.getSize() > 4_194_304
                            || (total += entry.getSize()) > 8_388_608) throw new IllegalArgumentException();
                }
                phase = "manifest";
                var manifestEntry = jar.getEntry("META-INF/MANIFEST.MF");
                if (manifestEntry == null || manifestEntry.getSize() > 16384) throw new IllegalArgumentException();
                var attrs = jar.getManifest().getMainAttributes();
                String main = attrs.getValue("Main-Class");
                if (attrs.getValue("Class-Path") != null || attrs.getValue("Launcher-Agent-Class") != null ||
                        main == null || !main.matches("[A-Za-z_$][A-Za-z0-9_$]*(\\.[A-Za-z_$][A-Za-z0-9_$]*)*")
                        || jar.getJarEntry(main.replace('.', '/') + ".class") == null) {
                    throw new IllegalArgumentException();
                }
            }
            System.out.println("APKC_LOCAL_JAR_VALIDATED");
        } catch (Exception e) {
            System.out.println("APKC_LOCAL_JAR_REJECTED " + phase);
            System.exit(1);
        }
    }
}
