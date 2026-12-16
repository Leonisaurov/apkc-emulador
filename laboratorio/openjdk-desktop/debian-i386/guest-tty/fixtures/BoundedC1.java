import com.sun.management.HotSpotDiagnosticMXBean;
import java.lang.management.ManagementFactory;
import java.util.List;

/** Tests fixed options only; no AWT connection, network or filesystem access. */
final class BoundedC1 {
    public static void main(String[] args) {
        var runtime = ManagementFactory.getRuntimeMXBean();
        var vm = ManagementFactory.getPlatformMXBean(HotSpotDiagnosticMXBean.class);
        var fixedJvmOptions = List.of("-Xmixed", "-XX:TieredStopAtLevel=1", "-XX:CICompilerCount=1",
            "-XX:ReservedCodeCacheSize=16m", "-XX:ActiveProcessorCount=1", "-Xmx96m",
            "-Djava.awt.headless=false", "-Dfile.encoding=UTF-8", "-Dsun.stdout.encoding=UTF-8",
            "-Dsun.stderr.encoding=UTF-8");
        if (args.length != 0 || !runtime.getInputArguments().equals(fixedJvmOptions)
                || !"1".equals(vm.getVMOption("TieredStopAtLevel").getValue())
                || !"1".equals(vm.getVMOption("CICompilerCount").getValue())
                || !"16777216".equals(vm.getVMOption("ReservedCodeCacheSize").getValue())
                || !"100663296".equals(vm.getVMOption("MaxHeapSize").getValue())
                || Runtime.getRuntime().availableProcessors() != 1
                || !":81".equals(System.getenv("DISPLAY"))
                || !"/tmp/apkc-user/.Xauthority".equals(System.getenv("XAUTHORITY"))
                || System.getenv("JDK_JAVA_OPTIONS") != null || System.getenv("JAVA_TOOL_OPTIONS") != null
                || System.getenv("_JAVA_OPTIONS") != null || System.getenv("LD_PRELOAD") != null)
            throw new AssertionError("not the bounded C1 launch");
        System.out.println("APKC_OPTIONAL_C1_FIXED_VM_OPTIONS_PTY_OK");
    }
}
