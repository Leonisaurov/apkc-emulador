import java.awt.Color;
import java.awt.Dimension;
import java.awt.event.FocusAdapter;
import java.awt.event.FocusEvent;
import java.awt.event.KeyAdapter;
import java.awt.event.KeyEvent;
import javax.swing.JFrame;
import javax.swing.JTextField;
import javax.swing.SwingUtilities;

public final class TwoWindows {
    private static void show(String title, int x, Color idle) {
        JFrame window = new JFrame(title);
        JTextField field = new JTextField(title);
        field.setPreferredSize(new Dimension(260, 130));
        field.setBackground(idle);
        window.setDefaultCloseOperation(JFrame.EXIT_ON_CLOSE);
        field.addFocusListener(new FocusAdapter() {
            private void report(boolean focused) {
                System.out.println("TWO_WINDOWS_FOCUS " + title + " " + focused);
            }
            @Override public void focusGained(FocusEvent e) { report(true); }
            @Override public void focusLost(FocusEvent e) { report(false); }
        });
        field.addKeyListener(new KeyAdapter() {
            @Override public void keyPressed(KeyEvent e) {
                if (e.getKeyCode() != KeyEvent.VK_RIGHT) return;
                field.setBackground(title.equals("BETA") ? new Color(222, 154, 34) : Color.RED);
                System.out.println("TWO_WINDOWS_ARROW " + title);
            }
        });
        window.setContentPane(field);
        window.pack();
        window.setLocation(x, 95);
        window.setVisible(true);
    }

    public static void main(String[] args) {
        SwingUtilities.invokeLater(() -> {
            show("ALPHA", 45, new Color(32, 100, 188));
            show("BETA", 365, new Color(34, 176, 108));
            System.out.println("TWO_WINDOWS_CREATED");
        });
    }
}
