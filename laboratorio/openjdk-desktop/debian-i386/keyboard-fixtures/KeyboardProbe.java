import java.awt.*;
import java.awt.event.*;
import javax.swing.*;

/** Standalone authored X11 probe: emits the actual Swing event trace via its window. */
public final class KeyboardProbe {
    public static void main(String[] args) {
        SwingUtilities.invokeLater(() -> {
            JFrame frame = new JFrame("Keyboard event probe");
            JPanel panel = new JPanel(new BorderLayout());
            JTextField field = new JTextField();
            JTextArea trace = new JTextArea();
            trace.setFont(new Font(Font.MONOSPACED, Font.PLAIN, 16));
            trace.setEditable(false);
            field.setFont(new Font(Font.MONOSPACED, Font.PLAIN, 24));
            StringBuilder pressed = new StringBuilder(), released = new StringBuilder(), typed = new StringBuilder();
            StringBuilder order = new StringBuilder();
            field.addKeyListener(new KeyAdapter() {
                private void record(char kind, KeyEvent event, StringBuilder output) {
                    if (output.length() < 256) output.append(event.getKeyChar());
                    if (order.length() < 768) order.append(kind);
                    trace.setText("P: " + pressed + "\nT: " + typed + "\nR: " + released + "\nO: " + order);
                    // Read again after default Swing text handling; never signal success from our own input state.
                    SwingUtilities.invokeLater(() -> trace.setBackground(
                        "apkcproof".contentEquals(pressed) && "apkcproof".contentEquals(typed)
                        && "apkcproof".contentEquals(released) && "PTR".repeat(9).contentEquals(order)
                        && field.getText().equals("apkcproof") ? Color.GREEN : Color.WHITE));
                }
                public void keyPressed(KeyEvent e) { record('P', e, pressed); }
                public void keyTyped(KeyEvent e) { record('T', e, typed); }
                public void keyReleased(KeyEvent e) { record('R', e, released); }
            });
            panel.add(field, BorderLayout.NORTH);
            panel.add(trace, BorderLayout.CENTER);
            frame.setUndecorated(true);
            frame.setContentPane(panel);
            frame.setSize(470, 300);
            frame.setLocation(20, 30);
            frame.setDefaultCloseOperation(JFrame.EXIT_ON_CLOSE);
            frame.setVisible(true);
        });
    }
}
