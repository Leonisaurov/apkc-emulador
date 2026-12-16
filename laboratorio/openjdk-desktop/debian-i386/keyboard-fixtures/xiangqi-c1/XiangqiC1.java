import java.lang.management.ManagementFactory;
import java.nio.file.Path;
import java.util.List;

/** Fixed guest-only launcher. No shell, supplied commands, or host execution. */
public final class XiangqiC1 {
    private static final String JAVA="/usr/lib/jvm/java-17-openjdk-i386/bin/java";
    private static final String INPUT="/mnt/apkc-input/app.jar";

    public static void main(String[] args) throws Exception {
        if(!Path.of("").toAbsolutePath().equals(Path.of("/tmp/apkc-user")) ||
            !System.getProperty("java.home").equals("/usr/lib/jvm/java-17-openjdk-i386") ||
            !":81".equals(System.getenv("DISPLAY")) || args.length!=0)
            throw new IllegalStateException("expected fixed guest invocation");
        var command=List.of(JAVA,"-Xmixed","-XX:TieredStopAtLevel=1","-XX:ActiveProcessorCount=1",
            "-Xmx96m","-Djava.awt.headless=false","-cp",INPUT,"XiangqiC1$Trial");
        ProcessBuilder local=new ProcessBuilder(command).inheritIO();
        local.environment().remove("JAVA_TOOL_OPTIONS");
        local.environment().remove("JDK_JAVA_OPTIONS");
        local.environment().remove("_JAVA_OPTIONS");
        System.exit(local.start().waitFor());
    }

    public static final class Trial {
        public static void main(String[] args) throws Exception {
            // Require the requested JVM mode and HotSpot compilation service.
            var vm=ManagementFactory.getRuntimeMXBean();
            if(ManagementFactory.getCompilationMXBean()==null ||
                !vm.getInputArguments().contains("-Xmixed") ||
                !vm.getInputArguments().contains("-XX:TieredStopAtLevel=1"))
                throw new IllegalStateException("guest does not provide calibrated C1 mode");
            XiangqiTrace.main(new String[0]);
        }
    }
}
