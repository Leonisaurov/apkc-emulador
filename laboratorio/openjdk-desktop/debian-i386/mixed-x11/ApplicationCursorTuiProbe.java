import java.io.IOException;
import java.nio.charset.StandardCharsets;
import java.util.ArrayList;
import java.util.Arrays;
import java.util.List;

/** Exercises application cursor keys and the alternate screen on the actual guest PTY. */
public final class ApplicationCursorTuiProbe {
    private static String stty(String... arguments) throws Exception {
        var command = new ArrayList<>(List.of("/bin/busybox", "stty"));
        command.addAll(List.of(arguments));
        var child = new ProcessBuilder(command).redirectInput(ProcessBuilder.Redirect.INHERIT)
                .redirectErrorStream(true).start();
        byte[] output = child.getInputStream().readNBytes(256);
        if (child.waitFor() != 0) throw new IOException("guest stty failed");
        return new String(output, StandardCharsets.US_ASCII).trim();
    }

    private static void exact(String text) throws IOException {
        byte[] expected = text.getBytes(StandardCharsets.UTF_8);
        if (!Arrays.equals(System.in.readNBytes(expected.length), expected))
            throw new IOException("unexpected PTY bytes");
    }

    private static void send(String text) {
        System.out.print(text);
        System.out.flush();
    }

    public static void main(String[] args) throws Exception {
        if (System.console() == null) throw new IllegalStateException("fixture needs a real PTY");
        String initial = stty("-g");
        stty("raw", "-echo", "min", "1", "time", "0");
        try {
            send("MIXED_START pid=" + ProcessHandle.current().pid() + " count=1\r\n");
            exact("s");
            send("\033[?1049h\033[?1h\033[H> Rojo\r\n  Verde");
            exact("\033OB");
            send("\033[H  Rojo\r\n> Verde");
            exact("\033OA");
            send("\033[H> Rojo\r\n  Verde\r\nTUI_VERIFIED");
            exact("\r");
            send("\033[?1l\033[?1049lCURSOR_NORMAL\r\n");
            exact("\033[B");
        } finally {
            send("\033[?1l\033[?1049l");
            stty(initial);
        }
        if (!initial.equals(stty("-g"))) throw new IOException("PTY flags changed");
        System.out.println("TUI_RESTORED pid=" + ProcessHandle.current().pid());
    }
}
