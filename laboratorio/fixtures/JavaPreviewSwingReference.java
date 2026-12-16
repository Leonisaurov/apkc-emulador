import javax.swing.JButton;
import javax.swing.SwingUtilities;

// Native OpenJDK action oracle, with a real Swing button on the EDT but no
// display requirement. Compare with the browser fixture's three clicks.
public final class JavaPreviewSwingReference {
    public static void main(String[] args) throws Exception {
        SwingUtilities.invokeAndWait(() -> {
            JButton button = new JButton("Pulsa");
            button.addActionListener(JavaPreviewSwing::advance);
            for (int i = 0; i < 3; i++) {
                button.doClick(0);
                System.out.println(button.getText());
            }
        });
    }
}
