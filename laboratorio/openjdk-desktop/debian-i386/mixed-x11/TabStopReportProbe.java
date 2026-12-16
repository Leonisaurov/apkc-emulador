import java.io.IOException;
import java.nio.charset.StandardCharsets;
import java.util.ArrayList;
import java.util.Arrays;
import java.util.List;

/** Test guest-side round trip of a saved tab-stop report, not just model output. */
public final class TabStopReportProbe {
    private static String stty(String... arg) throws Exception {
        var command = new ArrayList<>(List.of("/bin/busybox", "stty"));
        command.addAll(List.of(arg));
        var p = new ProcessBuilder(command).redirectInput(ProcessBuilder.Redirect.INHERIT)
                .redirectErrorStream(true).start();
        var output = p.getInputStream().readNBytes(256);
        if (p.waitFor() != 0) throw new IOException("guest stty failed");
        return new String(output, StandardCharsets.US_ASCII).trim();
    }

    private static String exact(String expected) throws IOException {
        var match = expected.getBytes(StandardCharsets.US_ASCII);
        var actual = System.in.readNBytes(match.length);
        if (!Arrays.equals(match, actual))
            throw new IOException("unexpected PTY bytes: " + java.util.HexFormat.of().formatHex(actual));
        return new String(actual, StandardCharsets.US_ASCII);
    }

    private static void send(String value) {
        System.out.print(value);
        System.out.flush();
    }

    public static void main(String[] args) throws Exception {
        if (System.console() == null) throw new IllegalStateException("fixture needs a real PTY");
        var initial = stty("-g");
        stty("raw", "-echo", "min", "1", "time", "0");
        long pid = ProcessHandle.current().pid();
        try {
            send("MIXED_START pid=" + pid + " count=1\r\n");
            exact("s");
            send("\033[5W\033[1;4H\033H\033[1;12H\033H\033[2$w");
            String saved = exact("\033P2$u4/12\033\\");
            send("\033[5W\033[2$w");
            exact("\033P2$u\033\\");
            send(saved.replace("$u", "$t") + "\033[2$w");
            exact(saved);
            // The tapped Tab is a real UART2 input. Echo it from the app,
            // then ask for the virtual cursor to prove the restored stop acted.
            send("\033[5;1HTAB_REPORT_READY\033[6;1H");
            send(exact("\t"));
            send("\033[6n");
            exact("\033[6;4R");
        } finally {
            send("\033[?5W\033[7;1H");
            stty(initial);
        }
        if (!initial.equals(stty("-g"))) throw new IOException("PTY flags changed");
        System.out.println("TAB_REPORT_RESTORED pid=" + pid);
    }
}
