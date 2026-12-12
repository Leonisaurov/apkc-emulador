import java.awt.event.ActionEvent;
import javax.swing.JButton;
import javax.swing.JFrame;

// The window may open but the action must fail before publishing a change.
// The preview must not consult host properties, even after an in-guest edit.
public final class JavaPreviewSwingReject {
    public static void main(String[] args) {
        JFrame frame = new JFrame("No publicar cambios parciales");
        JButton button = new JButton("Pulsa");
        button.addActionListener(JavaPreviewSwingReject::advance);
        frame.add(button);
        frame.pack();
        frame.setVisible(true);
    }

    private static void advance(ActionEvent event) {
        JButton button = (JButton) event.getSource();
        button.setText("Cambio no confirmado");
        System.getProperty("user.home");
    }
}
