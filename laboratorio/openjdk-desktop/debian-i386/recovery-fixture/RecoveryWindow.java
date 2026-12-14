import java.io.BufferedReader;
import java.io.InputStreamReader;
import java.nio.charset.StandardCharsets;
import javax.swing.JFrame;
import javax.swing.JPanel;
import javax.swing.SwingUtilities;
import java.awt.Color;

public final class RecoveryWindow {
    public static void main(String[] args) throws Exception {
        long pid = ProcessHandle.current().pid();
        System.out.println("RECOVERY BEFORE PID " + pid);
        System.out.flush();
        BufferedReader input = new BufferedReader(new InputStreamReader(System.in, StandardCharsets.UTF_8));
        if (!"abrir".equals(input.readLine())) System.exit(1);
        SwingUtilities.invokeAndWait(() -> {
            JFrame f = new JFrame("APKC recovery witness");
            JPanel pane = new JPanel();
            pane.setBackground(new Color(0xC2, 0x31, 0xBE));
            f.setContentPane(pane);
            f.setBounds(32, 42, 240, 120);
            f.setVisible(true);
        });
        System.out.println("RECOVERY GUI PID " + pid);
        System.out.flush();
        if (!"Después".equals(input.readLine())) System.exit(2);
        System.out.println("RECOVERY AFTER PID " + ProcessHandle.current().pid());
        System.out.flush();
        System.exit(0);
    }
}
