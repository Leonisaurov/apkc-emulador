import java.awt.Color;
import javax.swing.*;

public final class TallProbe {
    public static void main(String[] args) {
        SwingUtilities.invokeLater(() -> {
            JFrame window = new JFrame("APKC X11 taller screen");
            window.setDefaultCloseOperation(WindowConstants.EXIT_ON_CLOSE);
            JPanel layout = new JPanel(null);
            layout.setBackground(new Color(235, 235, 235));
            JPanel proof = new JPanel();
            proof.setBounds(32, 32, 168, 82);
            proof.setBackground(new Color(34, 71, 193));
            JButton lower = new JButton("Finish taller X11 test");
            lower.setBounds(625, 485, 155, 48);
            lower.addActionListener(event -> proof.setBackground(new Color(37, 164, 79)));
            layout.add(proof);
            layout.add(lower);
            window.setContentPane(layout);
            window.setBounds(9, 18, 786, 558);
            window.setVisible(true);
        });
    }
}
