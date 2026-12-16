import java.awt.event.ActionEvent;
import javax.swing.JButton;
import javax.swing.JFrame;
import javax.swing.SwingUtilities;

public final class JavaPreviewSwingEdt {
    public static void main(String[] args) {
        if (SwingUtilities.isEventDispatchThread()) return;
        SwingUtilities.invokeLater(JavaPreviewSwingEdt::show);
    }

    private static void show() {
        if (!SwingUtilities.isEventDispatchThread()) return;
        JFrame frame = new JFrame("Swing invokeLater");
        JButton button = new JButton("En EDT");
        button.addActionListener(JavaPreviewSwingEdt::advance);
        frame.add(button);
        frame.pack();
        frame.setDefaultCloseOperation(JFrame.DISPOSE_ON_CLOSE);
        frame.setVisible(true);
    }

    static void advance(ActionEvent event) {
        JButton button = (JButton) event.getSource();
        if (SwingUtilities.isEventDispatchThread()) {
            button.setText(button.getText() + "!");
        } else {
            button.setText("Fuera de EDT");
        }
    }
}
