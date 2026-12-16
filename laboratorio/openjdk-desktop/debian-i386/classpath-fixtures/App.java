package example.app;
import java.awt.BorderLayout;
import java.awt.Color;
import javax.swing.*;
import example.palette.Palette;
public final class App {
    public static void main(String[] args) {
        SwingUtilities.invokeLater(() -> {
            JFrame window = new JFrame("Classpath fixture");
            JPanel panel = new JPanel();
            panel.setBackground(new Color(Palette.initial()));
            JButton button = new JButton("Read dependency");
            button.addActionListener(e -> panel.setBackground(new Color(Palette.changed())));
            window.add(button, BorderLayout.NORTH);
            window.add(panel, BorderLayout.CENTER);
            window.setBounds(70,60,410,300);
            window.setVisible(true);
        });
    }
}
