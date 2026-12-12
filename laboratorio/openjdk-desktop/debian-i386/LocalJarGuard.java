import java.io.IOException;
import java.nio.file.Files;
import java.nio.file.Path;
import java.util.HashSet;
import java.util.Locale;
import java.util.Set;
import java.util.jar.Attributes;
import java.util.jar.JarFile;
import java.util.zip.ZipFile;

/** Bounded guest-side preflight, not a sandbox or a JVM security manager. */
public final class LocalJarGuard {
    private static final Path MEDIA = Path.of("/mnt/apkc-input");
    private static final String MAIN = "app.jar";
    private static final int MAX_LIBRARIES = 12;
    private static final long MAX_ARCHIVE_BYTES = 1_048_576;
    private static final long MAX_ENTRY_BYTES = 4_194_304;
    private static final long MAX_BUNDLE_BYTES = 32_000_000;
    private static final int MAX_BUNDLE_ENTRIES = 2_048;

    record CheckedJar(Attributes attributes, long expandedBytes, int entries) {}

    private static CheckedJar check(Path file, boolean mainJar) throws IOException {
        if (!Files.isRegularFile(file) || Files.isSymbolicLink(file) || !Files.isReadable(file)
                || Files.size(file) > MAX_ARCHIVE_BYTES) throw new IllegalArgumentException("media-file");
        try (JarFile jar = new JarFile(file.toFile(), false, ZipFile.OPEN_READ, Runtime.version())) {
            if (jar.size() > 256) throw new IllegalArgumentException("archive");
            long total = 0;
            var names = new HashSet<String>();
            for (var it = jar.entries(); it.hasMoreElements();) {
                var entry = it.nextElement();
                String name = entry.getName();
                if (!name.matches("[ -~]{1,240}") || name.startsWith("/") || name.contains("\\")
                        || name.contains(":") || name.matches("(^|.*/)\\.\\.?(/.*|$)")
                        || !names.add(name.toLowerCase(Locale.ROOT))) throw new IllegalArgumentException("archive");
                if (entry.getSize() < 0 || entry.getSize() > MAX_ENTRY_BYTES
                        || (total += entry.getSize()) > 8_388_608) throw new IllegalArgumentException("archive");
            }
            var manifestEntry = jar.getEntry("META-INF/MANIFEST.MF");
            if ((manifestEntry == null && mainJar) || (manifestEntry != null && manifestEntry.getSize() > 16_384))
                throw new IllegalArgumentException("manifest");
            var manifest = jar.getManifest();
            var attrs = manifest == null ? new Attributes() : manifest.getMainAttributes();
            String entry = attrs.getValue("Main-Class");
            if (attrs.getValue("Launcher-Agent-Class") != null || (!mainJar && attrs.getValue("Class-Path") != null)
                    || (mainJar && (entry == null
                    || !entry.matches("[A-Za-z_$][A-Za-z0-9_$]*(\\.[A-Za-z_$][A-Za-z0-9_$]*)*")
                    || jar.getJarEntry(entry.replace('.', '/') + ".class") == null))) {
                throw new IllegalArgumentException("manifest");
            }
            return new CheckedJar(attrs,total,jar.size());
        }
    }

    static int checkBundle(Path media) throws IOException {
        CheckedJar app = check(media.resolve(MAIN), true);
        String manifest = app.attributes().getValue("Class-Path");
        Set<String> libraries = new HashSet<>();
        if (manifest != null) {
            for (String file : manifest.trim().split("\\s+")) {
                // Same directory on readonly media only: no path or URL
                // syntax, escaping, absolute URI, aliases, or transitive manifest.
                if (!file.matches("[a-z0-9][a-z0-9._-]{0,22}\\.jar") || file.contains("..") || file.equals(MAIN)
                        || !libraries.add(file) || libraries.size() > MAX_LIBRARIES)
                    throw new IllegalArgumentException("classpath");
            }
        }
        var actual = new HashSet<String>();
        try (var stream = Files.list(media)) {
            for (var it = stream.iterator(); it.hasNext();) {
                if (!actual.add(it.next().getFileName().toString()) || actual.size() > MAX_LIBRARIES + 1)
                    throw new IllegalArgumentException("classpath");
            }
        }
        var expected = new HashSet<>(libraries);
        expected.add(MAIN);
        if (!actual.equals(expected)) throw new IllegalArgumentException("classpath");
        long expanded = app.expandedBytes();
        int entries = app.entries();
        for (String library : libraries) {
            CheckedJar dep = check(media.resolve(library),false);
            expanded += dep.expandedBytes();
            entries += dep.entries();
            if (expanded > MAX_BUNDLE_BYTES || entries > MAX_BUNDLE_ENTRIES)
                throw new IllegalArgumentException("bundle-size");
        }
        return libraries.size();
    }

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
            phase = "bundle";
            int dependencies = checkBundle(MEDIA);
            System.out.println("APKC_LOCAL_JAR_LOCAL_LIBRARIES " + dependencies);
            System.out.println("APKC_LOCAL_JAR_VALIDATED");
        } catch (Exception e) {
            System.out.println("APKC_LOCAL_JAR_REJECTED " + phase);
            System.exit(1);
        }
    }
}
