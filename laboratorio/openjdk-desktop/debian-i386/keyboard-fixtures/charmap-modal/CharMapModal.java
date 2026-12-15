import java.nio.file.Path;
import java.util.List;

/** Guest-only C1 launcher for the pinned, unmodified original application. */
public final class CharMapModal {
    public static void main(String[] args) throws Exception {
        String home = "/usr/lib/jvm/java-17-openjdk-i386";
        if (args.length != 0 || !home.equals(System.getProperty("java.home"))
                || !Path.of("").toAbsolutePath().equals(Path.of("/tmp/apkc-user"))
                || !":81".equals(System.getenv("DISPLAY")))
            throw new IllegalStateException("expected fixed guest invocation");
        ProcessBuilder launch = new ProcessBuilder(List.of(home + "/bin/java",
                "-Xmixed", "-XX:TieredStopAtLevel=1", "-XX:ActiveProcessorCount=1",
                "-Xmx96m", "-Djava.awt.headless=false", "-cp", "/mnt/apkc-input/app.jar",
                "CharMap4")).inheritIO();
        launch.environment().remove("JAVA_TOOL_OPTIONS");
        launch.environment().remove("JDK_JAVA_OPTIONS");
        launch.environment().remove("_JAVA_OPTIONS");
        Process child = launch.start();
        try {
            System.exit(child.waitFor());
        } finally {
            child.destroy();
        }
    }
}
