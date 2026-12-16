import java.nio.file.Files;
import java.nio.file.Path;
final class CheckAdmission {
    public static void main(String[] args) throws Exception {
        var fixtures = Path.of(args[0]);
        var media = Files.createTempDirectory("apkc-module-admission-");
        try {
            String[][] rows = {
                {"gui.jar","example.desktoppulse"},
                {"cli.jar","example.commandline"},
                {"no-module-main.jar", "reject"}
            };
            for (var row : rows) {
                Path target = media.resolve("app.jar");
                Files.copy(fixtures.resolve(row[0]),target);
                try {
                    var launched = LocalJarGuard.checkBundle(media);
                    if (!launched.module().equals(row[1]) || launched.libraries()!=0) throw new AssertionError(row[0]);
                    Files.copy(fixtures.resolve("cli.jar"),media.resolve("extra.jar"));
                    try {
                        try { LocalJarGuard.checkBundle(media); throw new AssertionError("undeclared module dependency accepted"); }
                        catch (IllegalArgumentException expected) { /* fail closed */ }
                    } finally {
                        Files.delete(media.resolve("extra.jar"));
                    }
                } catch(IllegalArgumentException failure) {
                    if(!row[1].equals("reject")) throw failure;
                } finally {
                    Files.delete(target);
                }
            }
            System.out.println("JAVA_JPMS_DESCRIPTOR_CLASSPATH_BOUNDARY_CONTRACT_OK");
        } finally {
            Files.delete(media);
        }
    }
}
