import javax.swing.JButton;
import javax.swing.JFrame;
import javax.swing.SwingUtilities;

public final class JavaPreviewSwingEdtReject {
    public static void main(String[] args) {
        int variant = 1;
        SwingUtilities.invokeLater(() -> {
            JFrame frame = new JFrame("Captura no admitida " + variant);
            frame.add(new JButton("No publicar"));
            frame.pack();
            frame.setVisible(true);
        });
    }
}
