import java.awt.Color;
import java.io.Console;
import java.util.concurrent.CountDownLatch;
import java.util.concurrent.atomic.AtomicInteger;
import javax.swing.JButton;
import javax.swing.JFrame;
import javax.swing.JPanel;
import javax.swing.SwingUtilities;

public final class MixedModeProbe {
    public static void main(String[] args) throws Exception {
        var terminal = System.console();
        if (terminal == null) throw new IllegalStateException("fixture needs a real PTY");
        long pid = ProcessHandle.current().pid();
        var counter = new AtomicInteger(1);
        terminal.printf("MIXED_START pid=%d count=%d%n", pid, counter.get()).flush();
        var line = terminal.readLine("Comando: ");
        if ("solo".equals(line)) {
            terminal.printf("MIXED_STAYS_TERMINAL pid=%d count=%d%n", pid, counter.get()).flush();
            if (!"salir".equals(terminal.readLine("Comando: "))) throw new IllegalArgumentException();
            terminal.printf("MIXED_TERMINAL_EXIT pid=%d%n", pid).flush();
            return;
        }
        if (!"ventana".equals(line)) throw new IllegalArgumentException("fixture expects ventana or solo");
        boolean wide = args.length==1 && "borde".equals(args[0]);
        var clicked = new CountDownLatch(1);
        var window = new JFrame[1];
        SwingUtilities.invokeAndWait(() -> {
            var f = new JFrame("APKC: misma aplicación");
            window[0]=f;
            f.setUndecorated(true);
            f.setDefaultCloseOperation(JFrame.DISPOSE_ON_CLOSE);
            var panel = new JPanel(null);
            panel.setBackground(new Color(15,22,31));
            var button = new JButton("Sumar una vez");
            button.setBounds(30,20,145,40);
            var status = new JPanel();
            status.setBounds(30,75,80,45);
            status.setBackground(new Color(38,73,186));
            button.addActionListener(event -> {
                if (!counter.compareAndSet(1,2)) return;
                status.setBackground(new Color(42,165,76));
                terminal.printf("MIXED_FROM_GUI pid=%d count=%d%n", pid, counter.get()).flush();
                clicked.countDown();
            });
            panel.add(button);
            panel.add(status);
            f.setContentPane(panel);
            f.setBounds(wide?735:70,70,220,155);
            f.setVisible(true);
        });
        clicked.await();
        if (!"volver".equals(terminal.readLine("Comando: "))) throw new IllegalArgumentException("fixture expects volver");
        terminal.printf("MIXED_RESUMED pid=%d count=%d%n", pid, counter.get()).flush();
        SwingUtilities.invokeAndWait(window[0]::dispose);
    }
}
