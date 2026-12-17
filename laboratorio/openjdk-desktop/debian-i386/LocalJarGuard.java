import java.io.IOException;
import java.lang.module.ModuleDescriptor;
import java.lang.module.ModuleFinder;
import java.nio.ByteBuffer;
import java.nio.charset.CharacterCodingException;
import java.nio.file.Files;
import java.nio.file.Path;
import java.nio.charset.StandardCharsets;
import java.text.Normalizer;
import java.util.HashSet;
import java.util.Locale;
import java.util.Set;
import java.util.jar.Attributes;
import java.util.jar.JarEntry;
import java.util.jar.JarFile;
import java.util.zip.ZipFile;
import java.util.zip.ZipException;

/** Bounded guest-side preflight, not a sandbox or a JVM security manager. */
public final class LocalJarGuard {
    private static final Path MEDIA = Path.of("/mnt/apkc-input");
    private static final String MAIN = "app.jar";
    private static final String ARGV = "apkcargv.bin";
    private static final int MAX_LIBRARIES = 12;
    private static final long MAX_ARCHIVE_BYTES = 1_048_576;
    private static final long MAX_MAIN_V2_BYTES = 2 * MAX_ARCHIVE_BYTES;
    private static final long MAX_COMPRESSED_BUNDLE = 13 * MAX_ARCHIVE_BYTES;
    private static final long MAX_ENTRY_BYTES = 4_194_304;
    private static final long MAX_BUNDLE_BYTES = 32_000_000;
    private static final int MAX_JAR_ENTRIES = 512;
    private static final int MAX_MAIN_V2_ENTRIES = 1_024;
    private static final int MAX_BUNDLE_ENTRIES = 2_048;

    private static final class IntakeProblem extends IllegalArgumentException {
        final String tag;
        IntakeProblem(String tag){super(tag);this.tag=tag;}
    }

    // Publish only our fixed tags. Never reflect a filename, manifest value or JVM error.
    static String rejectionLine(String phase,Exception problem) {
        if(!phase.equals("bundle"))return "APKC_LOCAL_JAR_REJECTED isolation";
        String base="APKC_LOCAL_JAR_REJECTED bundle";
        if(problem instanceof IntakeProblem intake)return base+" "+intake.tag;
        if(problem instanceof ZipException)return base+" archive";
        return base;
    }

    record CheckedJar(Attributes attributes, long expandedBytes, int entries, String module) {}
    record Admission(int libraries, String module) {}
    private static final String MODULE = "[A-Za-z_][A-Za-z0-9_]*(\\.[A-Za-z_][A-Za-z0-9_]*)*";

    private static boolean unsafeNameCodePoint(int cp) {
        int type = Character.getType(cp);
        return type == Character.CONTROL || type == Character.FORMAT ||
                type == Character.SURROGATE || type == Character.UNASSIGNED ||
                type == Character.LINE_SEPARATOR || type == Character.PARAGRAPH_SEPARATOR ||
                cp == 0xfffd;
    }

    private static boolean safeMainClass(String name) {
        if (name.isEmpty() || name.length() > 240) return false;
        boolean first = true;
        for (int i = 0; i < name.length();) {
            int cp = name.codePointAt(i);
            i += Character.charCount(cp);
            if (cp == '.') {
                if (first) return false;
                first = true;
                continue;
            }
            if (unsafeNameCodePoint(cp) || Character.isIdentifierIgnorable(cp) ||
                    !(first ? Character.isJavaIdentifierStart(cp) : Character.isJavaIdentifierPart(cp))) return false;
            first = false;
        }
        return !first;
    }

    // JVMS §4.1: read only the selected entry's fixed-size header, without
    // loading classes or inferring the Java requirements of untouched entries.
    private static void checkEntryVersion(JarFile jar, JarEntry entry, String invalid) throws IOException {
        byte[] bytes;
        try (var in = jar.getInputStream(entry)) {
            bytes = in.readNBytes(8);
        }
        if (bytes.length != 8 || bytes[0] != (byte) 0xca || bytes[1] != (byte) 0xfe ||
                bytes[2] != (byte) 0xba || bytes[3] != (byte) 0xbe) throw new IntakeProblem(invalid);
        int major = (Byte.toUnsignedInt(bytes[6]) << 8) | Byte.toUnsignedInt(bytes[7]);
        int minor = (Byte.toUnsignedInt(bytes[4]) << 8) | Byte.toUnsignedInt(bytes[5]);
        int maxMajor = 44 + Runtime.version().feature();
        if (major > maxMajor) throw new IntakeProblem("java-version");
        if (major >= 56 && minor == 65535) throw new IntakeProblem("java-preview");
        if (major < 45 || (major >= 56 && minor != 0))
            throw new IntakeProblem(invalid);
    }

    private static String manifestClassPath(Attributes attrs) {
        String value = attrs.getValue("Class-Path");
        // Some build tools emit an empty attribute for a standalone JAR.
        // Only ASCII spaces and tabs are ignored; a real path still needs validation.
        return value != null && !value.matches("[ \\t]*") ? value : null;
    }

    private static long archiveSize(Path file, long cap) throws IOException {
        if (!Files.isRegularFile(file) || Files.isSymbolicLink(file) || !Files.isReadable(file)) throw new IntakeProblem("media-file");
        long size = Files.size(file);
        if (size < 4 || size > cap) throw new IntakeProblem("media-file");
        return size;
    }

    private static CheckedJar check(Path file, boolean mainJar, int maxEntries) throws IOException {
        try (JarFile jar = new JarFile(file.toFile(), false, ZipFile.OPEN_READ, Runtime.version())) {
            if (jar.size() > maxEntries) throw new IntakeProblem("archive");
            long total = 0;
            var names = new HashSet<String>();
            for (var it = jar.entries(); it.hasMoreElements();) {
                var entry = it.nextElement();
                String name = entry.getName();
                String normalized = Normalizer.normalize(name, Normalizer.Form.NFC);
                if (name.isEmpty() || name.length() > 240 ||
                        name.getBytes(StandardCharsets.UTF_8).length > 240 ||
                        name.startsWith("/") ||
                        name.contains("\\") || name.contains(":") ||
                        name.matches("(^|.*/)\\.\\.?(/.*|$)") ||
                        name.codePoints().anyMatch(LocalJarGuard::unsafeNameCodePoint) ||
                        !names.add(Normalizer.normalize(normalized.toLowerCase(Locale.ROOT), Normalizer.Form.NFC)))
                    throw new IntakeProblem("archive");
                if (entry.getSize() < 0 || entry.getSize() > MAX_ENTRY_BYTES
                        || (total += entry.getSize()) > 8_388_608) throw new IntakeProblem("archive");
            }
            var manifestEntry = jar.getEntry("META-INF/MANIFEST.MF");
            if (manifestEntry != null && manifestEntry.getSize() > 16_384)
                throw new IntakeProblem("manifest");
            var manifest = jar.getManifest();
            var attrs = manifest == null ? new Attributes() : manifest.getMainAttributes();
            String entry = attrs.getValue("Main-Class");
            if (attrs.getValue("Launcher-Agent-Class") != null || (!mainJar && manifestClassPath(attrs) != null))
                throw new IntakeProblem("manifest");
            String module = "";
            if (mainJar) {
                if (entry == null) {
                    // Only named, self-contained explicit modules as a fallback. No
                    // automatic module, module-main argument from browser, external
                    // module path, or mixed classpath/module graph is admitted.
                    var info = jar.getJarEntry("module-info.class");
                    if (info == null || info.getSize() <= 0 || info.getSize() > 65_536 ||
                            manifestClassPath(attrs) != null) throw new IntakeProblem("module");
                    checkEntryVersion(jar, info, "module");
                    ModuleDescriptor descriptor;
                    try (var stream = jar.getInputStream(info)) {
                        descriptor = ModuleDescriptor.read(stream);
                    }
                    module = descriptor.name();
                    if (descriptor.isAutomatic() || !module.matches(MODULE) || module.length() > 128 ||
                            ModuleFinder.ofSystem().find(module).isPresent() ||
                            descriptor.requires().stream().anyMatch(r -> ModuleFinder.ofSystem().find(r.name()).isEmpty()))
                        throw new IntakeProblem("module");
                    entry = descriptor.mainClass().orElseThrow(() -> new IntakeProblem("module"));
                }
                if (!safeMainClass(entry)) throw new IntakeProblem("manifest");
                var classEntry = jar.getJarEntry(entry.replace('.', '/') + ".class");
                if (classEntry == null) throw new IntakeProblem("manifest");
                checkEntryVersion(jar, classEntry, "manifest");
            }
            return new CheckedJar(attrs,total,jar.size(),module);
        }
    }

    private static void checkArgv(Path file) throws IOException {
        if (Files.isSymbolicLink(file) || !Files.isRegularFile(file)) throw new IntakeProblem("argv");
        byte[] raw;
        try (var in = Files.newInputStream(file)) {
            raw = in.readNBytes(1025);
        }
        if (raw.length < 8 || raw.length > 1024 ||
                !new String(raw, 0, 5, StandardCharsets.US_ASCII).equals("ARGV1") ||
                raw[5] < 1 || raw[5] > 8) throw new IntakeProblem("argv");
        int at = 6;
        for (int i = 0; i < raw[5]; i++) {
            if (raw.length - at < 2) throw new IntakeProblem("argv");
            int size = (Byte.toUnsignedInt(raw[at]) << 8) | Byte.toUnsignedInt(raw[at + 1]);
            at += 2;
            if (size > 192 || raw.length - at < size) throw new IntakeProblem("argv");
            try {
                var arg = StandardCharsets.UTF_8.newDecoder().decode(ByteBuffer.wrap(raw, at, size));
                if (arg.codePoints().anyMatch(Character::isISOControl)) throw new IntakeProblem("argv");
            } catch (CharacterCodingException invalid) {
                throw new IntakeProblem("argv");
            }
            at += size;
        }
        if (at != raw.length) throw new IntakeProblem("argv");
    }

    static Admission checkBundle(Path media) throws IOException {
        return checkBundle(media, false);
    }

    static Admission checkBundle(Path media, boolean wideMain) throws IOException {
        return checkBundle(media, wideMain, false);
    }

    static Admission checkBundle(Path media, boolean wideMain, boolean terminalArgv) throws IOException {
        Path main = media.resolve(MAIN);
        long compressed = archiveSize(main, wideMain ? MAX_MAIN_V2_BYTES : MAX_ARCHIVE_BYTES);
        CheckedJar app = check(main, true, wideMain ? MAX_MAIN_V2_ENTRIES : MAX_JAR_ENTRIES);
        String manifest = manifestClassPath(app.attributes());
        Set<String> libraries = new HashSet<>();
        if (manifest != null) {
            for (String file : manifest.trim().split("\\s+")) {
                // Same directory on readonly media only: no path or URL
                // syntax, escaping, absolute URI, aliases, or transitive manifest.
                if (!file.matches("[a-z0-9][a-z0-9._-]{0,22}\\.jar") || file.contains("..") || file.equals(MAIN)
                        || !libraries.add(file) || libraries.size() > MAX_LIBRARIES)
                    throw new IntakeProblem("classpath");
            }
        }
        var actual = new HashSet<String>();
        try (var stream = Files.list(media)) {
            for (var it = stream.iterator(); it.hasNext();) {
                if (!actual.add(it.next().getFileName().toString()) || actual.size() > MAX_LIBRARIES + 1 + (terminalArgv ? 1 : 0))
                    throw new IntakeProblem("classpath");
            }
        }
        var expected = new HashSet<>(libraries);
        expected.add(MAIN);
        if (terminalArgv) {
            expected.add(ARGV);
            checkArgv(media.resolve(ARGV));
        }
        if (!actual.equals(expected)) throw new IntakeProblem("classpath");
        long expanded = app.expandedBytes();
        int entries = app.entries();
        for (String library : libraries) {
            Path dependency = media.resolve(library);
            compressed += archiveSize(dependency, MAX_ARCHIVE_BYTES);
            if (compressed > MAX_COMPRESSED_BUNDLE) throw new IntakeProblem("bundle-size");
            CheckedJar dep = check(dependency, false, MAX_JAR_ENTRIES);
            expanded += dep.expandedBytes();
            entries += dep.entries();
            if (expanded > MAX_BUNDLE_BYTES || entries > MAX_BUNDLE_ENTRIES)
                throw new IntakeProblem("bundle-size");
        }
        return new Admission(libraries.size(),app.module());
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
            boolean wide = args.length > 0 && args[0].equals("2");
            int index = wide ? 1 : 0;
            boolean terminalArgv = args.length > index && args[index].equals("argv");
            if (args.length != index + (terminalArgv ? 1 : 0))
                throw new IllegalArgumentException("mode");
            Admission admission = checkBundle(MEDIA, wide, terminalArgv);
            if (wide) System.out.println("APKC_LOCAL_JAR_INTAKE_V2");
            if (terminalArgv) System.out.println("APKC_LOCAL_JAR_ARGV_VALIDATED");
            System.out.println("APKC_LOCAL_JAR_LOCAL_LIBRARIES " + admission.libraries());
            if (!admission.module().isEmpty()) System.out.println("APKC_LOCAL_JAR_MODULE " + admission.module());
            System.out.println("APKC_LOCAL_JAR_VALIDATED");
        } catch (Exception e) {
            System.out.println(rejectionLine(phase,e));
            System.exit(1);
        }
    }
}
