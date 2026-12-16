import java.awt.event.ActionEvent;
import javax.swing.JButton;
import javax.swing.JFrame;

// Compile against the real Java 8 desktop API. No preview-specific API.
public final class JavaPreviewSwing {
    public static void main(String[] args) {
        JFrame frame = new JFrame("Swing en APKC");
        JButton button = new JButton("Pulsa");
        button.addActionListener(JavaPreviewSwing::advance);
        frame.add(button);
        frame.setDefaultCloseOperation(JFrame.DISPOSE_ON_CLOSE);
        frame.pack();
        frame.setVisible(true);
    }

    static void advance(ActionEvent event) {
        JButton button = (JButton) event.getSource();
        button.setText(button.getText() + "!");
    }
}
