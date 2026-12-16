import java.io.IOException;
import java.nio.charset.StandardCharsets;
import java.util.ArrayList;
import java.util.Arrays;
import java.util.List;

/** Verifies raw bytes read by an application in the guest PTY, not the browser's serial queue. */
public final class BracketedPasteProbe {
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
            exact("a"); // A paste before enabling ?2004 must not arrive.
            send("\033[?2004hPASTE_ENABLED\r\n");
            exact("\033[200~uno\ndos🙂\n\033[201~");
            send("PASTE_EXACT\r\n");
            exact("\r\003"); // Nothing was injected by the rejected paste.
            send("\033[?2004lPASTE_DISABLED\r\n");
            exact("z"); // No later multiline content may arrive.
        } finally {
            send("\033[?2004l");
            stty(initial);
        }
        if (!initial.equals(stty("-g"))) throw new IOException("PTY flags changed");
        System.out.println("PASTE_RESTORED");
    }
}
