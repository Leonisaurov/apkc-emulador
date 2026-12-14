import java.awt.Color;
import javax.swing.*;

public final class IdleViewsProbe {
    public static void main(String[] args) throws Exception {
        var terminal = System.console();
        if (terminal == null) throw new IllegalStateException("needs a real PTY");
        long pid = ProcessHandle.current().pid();
        terminal.printf("VIEWS_START pid=%d%n",pid).flush();
        var command = terminal.readLine("Comando: ");
        boolean wide = "ventana amplia".equals(command);
        if (!wide && !"ventana".equals(command)) throw new IllegalArgumentException();
        var marker = new JPanel();
        var window = new JFrame[1];
        var heartbeat = new Timer(2100, event -> System.out.printf("VIEWS_GUI_LOG pid=%d%n",pid).flush());
        SwingUtilities.invokeAndWait(() -> {
            var f=new JFrame("APKC vistas");
            window[0]=f;
            f.setUndecorated(true);
            var p=new JPanel(null);p.setBackground(new Color(15,22,31));
            var title=new JLabel("Ventana Java");
            title.setForeground(Color.WHITE);title.setBounds(30,20,145,40);p.add(title);
            marker.setBounds(30,75,80,45);
            marker.setBackground(new Color(38,73,186));p.add(marker);
            f.setContentPane(p);f.setBounds(wide ? 760 : 70, wide ? 540 : 70,220,155);f.setVisible(true);heartbeat.start();
        });
        if (!"cambiar".equals(terminal.readLine("Comando: "))) throw new IllegalArgumentException();
        SwingUtilities.invokeAndWait(() -> {heartbeat.stop();marker.setBackground(new Color(191,45,166));});
        terminal.printf("VIEWS_CHANGED_WHILE_HIDDEN pid=%d%n",pid).flush();
        if (!"salir".equals(terminal.readLine("Comando: "))) throw new IllegalArgumentException();
        terminal.printf("VIEWS_EXIT pid=%d%n",pid).flush();
        SwingUtilities.invokeAndWait(window[0]::dispose);
    }
}
