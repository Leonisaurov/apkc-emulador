import java.io.BufferedReader;
import java.nio.file.Files;
import java.nio.file.Path;
import java.util.regex.Pattern;
import javax.swing.SwingUtilities;
import javax.swing.JFrame;
import javax.swing.JPanel;
import java.awt.Color;

public final class GuestC1Witness {
    public static void main(String[] args) throws Exception {
        BoundedC1.main(args);
        var status = Files.readString(Path.of("/proc/self/status"));
        for(String expression: new String[] {
            "^Uid:\\s+1000\\s+1000\\s+1000\\s+1000$", "^NoNewPrivs:\\s+1$",
            "^Cap(Inh|Prm|Eff|Bnd|Amb):\\s+0{16}$"
        }) {
            long count = Pattern.compile(expression, Pattern.MULTILINE).matcher(status).results().count();
            if (count != (expression.startsWith("^Cap")?5:1)) throw new AssertionError(expression);
        }
        if (!Files.readString(Path.of("/proc/mounts")).contains("/dev/sr0 /mnt/apkc-input iso9660 ro,")
                || Files.isWritable(Path.of("/opt/apkc-mixed-x11-c1-v1")) || System.console() == null)
            throw new AssertionError("guest PTY or read-only media is missing");
        long pid = ProcessHandle.current().pid();
        System.out.println("APKC_MIXED_C1_GUEST_BEFORE " + pid);
        var words = new BufferedReader(new java.io.InputStreamReader(System.in, java.nio.charset.StandardCharsets.UTF_8));
        if (!"abrir".equals(words.readLine())) throw new AssertionError("no PTY open signal");
        SwingUtilities.invokeAndWait(() -> {
            var frame = new JFrame("APKC C1 probe");
            var pane = new JPanel(); pane.setBackground(new Color(42, 177, 122));
            frame.add(pane); frame.setBounds(95, 90, 215, 145); frame.setVisible(true);
        });
        if (!"cerrar".equals(words.readLine())) throw new AssertionError("no PTY close signal");
        System.out.println("APKC_MIXED_C1_GUEST_AFTER " + ProcessHandle.current().pid());
        System.out.flush();
        System.exit(0);
    }
}
