import java.awt.Frame;
import javax.swing.JButton;
import javax.swing.JFrame;
import javax.swing.SwingUtilities;

// With a display, execute the exact in-JAR startup path on OpenJDK and read
// back button text through Swing's real event loop. Headless verifies the
// same action method, but does not claim to verify JFrame display.
public final class JavaPreviewSwingEdtReference {
    public static void main(String[] args) throws Exception {
        if (java.awt.GraphicsEnvironment.isHeadless()) {
            SwingUtilities.invokeAndWait(() -> {
                JButton button = new JButton("En EDT");
                button.addActionListener(JavaPreviewSwingEdt::advance);
                clicks(button);
            });
            return;
        }
        JavaPreviewSwingEdt.main(args);
        SwingUtilities.invokeAndWait(() -> {
            for (Frame item : Frame.getFrames()) {
                if (item instanceof JFrame && item.isVisible() && item.getTitle().equals("Swing invokeLater")) {
                    JFrame frame = (JFrame) item;
                    try {
                        clicks((JButton) frame.getContentPane().getComponent(0));
                    } finally {
                        frame.dispose();
                    }
                    return;
                }
            }
            throw new AssertionError("No se encontró la ventana iniciada en EDT");
        });
    }

    private static void clicks(JButton button) {
        System.out.println(button.getText());
        button.doClick(0);
        System.out.println(button.getText());
        button.doClick(0);
        System.out.println(button.getText());
    }
}
