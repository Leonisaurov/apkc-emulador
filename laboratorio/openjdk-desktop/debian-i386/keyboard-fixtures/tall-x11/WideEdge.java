import java.awt.Color;
import javax.swing.JButton;
import javax.swing.JFrame;
import javax.swing.JPanel;
import javax.swing.SwingUtilities;

public final class WideEdge {
    public static void main(String[] args) {
        SwingUtilities.invokeLater(() -> {
            var w = new JFrame("APKC X11 wide edge test");
            w.setUndecorated(true);
            w.setDefaultCloseOperation(JFrame.EXIT_ON_CLOSE);
            var panel = new JPanel(null);
            panel.setBackground(new Color(15, 22, 31));
            var indicator = new JPanel();
            indicator.setBackground(new Color(38, 73, 186));
            indicator.setBounds(910, 710, 45, 40);
            panel.add(indicator);
            var button = new JButton("Cambiar");
            button.setBounds(855, 662, 130, 40);
            button.addActionListener(event -> indicator.setBackground(new Color(42, 165, 76)));
            panel.add(button);
            w.setContentPane(panel);
            w.setBounds(0, 0, 1024, 768);
            w.setVisible(true);
        });
    }
}
