package proof.controls;
import java.awt.GridLayout;
import java.awt.Color;
import javax.swing.*;
public final class GaugePad {
    public static void main(String[] args) {
        SwingUtilities.invokeLater(() -> {
            JFrame window = new JFrame("Independent application: Gauge");
            JPanel body = new JPanel(new GridLayout(3,1));
            JPanel meter = new JPanel();
            meter.setBackground(new Color(182,72,22));
            JLabel caption = new JLabel("Gauge at zero");
            JSlider slider = new JSlider(0,100,0);
            slider.addChangeListener(e -> {
                caption.setText("Gauge at "+slider.getValue());
                if (slider.getValue() > 0) meter.setBackground(new Color(22,182,72));
            });
            body.add(caption);
            body.add(meter);
            body.add(slider);
            window.add(body);
            window.setBounds(80,70,420,330);
            window.setVisible(true);
        });
    }
}
