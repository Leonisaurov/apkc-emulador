package proof.painter;
import java.awt.BorderLayout;
import java.awt.Color;
import javax.swing.*;
public final class PaintToggle {
    public static void main(String[] args) {
        SwingUtilities.invokeLater(() -> {
            JFrame frame = new JFrame("Independent application: Painter");
            JPanel paint = new JPanel();
            paint.setBackground(new Color(21,71,181));
            JButton change = new JButton("Switch paint");
            change.addActionListener(e -> paint.setBackground(new Color(71,181,21)));
            frame.add(change, BorderLayout.PAGE_START);
            frame.add(paint, BorderLayout.CENTER);
            frame.setBounds(70,60,410,300);
            frame.setVisible(true);
        });
    }
}
