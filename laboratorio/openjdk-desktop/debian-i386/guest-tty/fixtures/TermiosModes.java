import java.io.ByteArrayOutputStream;
import java.nio.charset.StandardCharsets;
import java.util.ArrayList;
import java.util.List;

/** Exercises actual guest Linux line discipline; no browser-side mode switch. */
public final class TermiosModes {
    private static String stty(String... args) throws Exception {
        var command = new ArrayList<>(List.of("/bin/busybox", "stty"));
        command.addAll(List.of(args));
        var child = new ProcessBuilder(command).redirectInput(ProcessBuilder.Redirect.INHERIT)
                .redirectErrorStream(true).start();
        String result = new String(child.getInputStream().readAllBytes(), StandardCharsets.UTF_8);
        if (child.waitFor() != 0) throw new IllegalStateException("stty failed: " + result);
        return result.trim();
    }

    private static void expect(int value, String message) {
        if (value < 0) throw new IllegalStateException(message);
    }

    public static void main(String[] args) throws Exception {
        if (System.console() == null) throw new IllegalStateException("not a controlling terminal");
        System.out.println("TERM_INITIAL=" + stty("-g"));
        stty("sane");
        String sane = stty("-g");
        System.out.println("TERM_SANE=" + sane);
        System.out.println("TERM_COOKED_READY");
        var line = new ByteArrayOutputStream();
        int b;
        while ((b = System.in.read()) != '\n') {
            expect(b, "unexpected cooked EOF");
            line.write(b);
        }
        System.out.println("TERM_COOKED_VALUE=" + line.toString(StandardCharsets.UTF_8));
        stty("raw", "-echo", "min", "1", "time", "0");
        try {
            System.out.print("TERM_RAW_READY\r\n");
            System.out.flush();
            int a = System.in.read(), control = System.in.read(), cr = System.in.read();
            expect(cr, "unexpected raw EOF");
            System.out.printf("TERM_RAW=%02x,%02x,%02x\r\n", a, control, cr);
            stty("sane");
            stty("-icanon", "-echo", "min", "1", "time", "0");
            System.out.println("TERM_CBREAK_READY");
            System.out.printf("TERM_CBREAK=%02x%n", System.in.read());
        } finally {
            stty("sane");
            // BusyBox sane need not restore unrelated bits from a previous snapshot.
            stty(sane);
        }
        if (!sane.equals(stty("-g"))) throw new IllegalStateException("termios snapshot not restored");
        System.out.println("TERM_RESTORED");
    }
}
