package proof.drag;
import java.awt.Color;
import java.awt.event.MouseAdapter;
import java.awt.event.MouseEvent;
import javax.swing.JFrame;
import javax.swing.JPanel;
import javax.swing.SwingUtilities;
public final class DragPad {
    public static void main(String[] args) {
        SwingUtilities.invokeLater(() -> {
            JFrame window = new JFrame("Isolated Swing Drag");
            JPanel panel = new JPanel();
            panel.setBackground(new Color(20,70,170));
            MouseAdapter events = new MouseAdapter() {
                private int releases;
                @Override public void mouseDragged(MouseEvent e) {
                    panel.setBackground(releases == 0 ? new Color(25,155,75) : new Color(95,55,155));
                }
                @Override public void mouseReleased(MouseEvent e) {
                    releases++;
                    panel.setBackground(releases == 1 ? new Color(170,75,25)
                        : releases == 2 ? new Color(145,30,45) : new Color(220,160,35));
                }
            };
            panel.addMouseMotionListener(events);
            panel.addMouseListener(events);
            window.add(panel);
            window.setBounds(80,70,420,330);
            window.setVisible(true);
        });
    }
}
