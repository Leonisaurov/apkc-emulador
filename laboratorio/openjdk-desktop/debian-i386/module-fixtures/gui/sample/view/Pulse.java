package sample.view;
import java.awt.BorderLayout;
import java.awt.Color;
import javax.swing.*;
public final class Pulse {
    public static void main(String[] args) {
        if (!Pulse.class.getModule().isNamed() ||
                ModuleLayer.boot().findModule("example.desktoppulse").orElseThrow() != Pulse.class.getModule())
            throw new IllegalStateException("must use the boot module layer");
        SwingUtilities.invokeLater(()-> {
            var window = new JFrame("Named module");
            var area = new JPanel();
            area.setBackground(new Color(19,82,176));
            var trigger = new JButton("Cambiar");
            trigger.addActionListener(e->area.setBackground(new Color(152,50,114)));
            window.add(trigger,BorderLayout.NORTH);
            window.add(area);
            window.setBounds(70,60,410,300);
            window.setVisible(true);
        });
    }
}
