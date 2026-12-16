import java.awt.Color;
import java.awt.EventQueue;
import java.awt.GraphicsEnvironment;
import java.util.concurrent.atomic.AtomicInteger;
import javax.swing.JButton;
import javax.swing.JFrame;

public final class ConsoleWindow {
    public static void main(String[] args) throws Exception {
        var console = System.console();
        if (console == null || GraphicsEnvironment.isHeadless()) throw new AssertionError("missing PTY or X11");
        long pid = ProcessHandle.current().pid();
        var clicks = new AtomicInteger();
        console.printf("MIXED_START %d%n", pid);
        String first = console.readLine("MIXED_COMMAND> ");
        if ("window".equals(first) || "wide".equals(first)) {
            EventQueue.invokeAndWait(() -> {
                var frame = new JFrame("APKC Mixed Mode");
                frame.setDefaultCloseOperation(JFrame.DISPOSE_ON_CLOSE);
                var button = new JButton("Presiona una vez");
                button.setOpaque(true);
                button.setBackground(Color.BLUE);
                button.addActionListener(e -> {
                    button.setText("Presionado");
                    button.setBackground(Color.GREEN);
                    System.out.printf("MIXED_CLICK %d %d%n", pid, clicks.incrementAndGet());
                });
                frame.add(button);
                if ("wide".equals(first)) frame.setBounds(760, 540, 220, 120);
                else frame.setBounds(50, 80, 250, 120);
                frame.setVisible(true);
            });
        } else if (!"cli".equals(first)) {
            throw new AssertionError("invalid test command");
        }
        String again = console.readLine("MIXED_RETURN> ");
        console.printf("MIXED_END %d %d %s%n", pid, clicks.get(), again);
        System.exit(0);
    }
}
