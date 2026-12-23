import javax.swing.JFrame;
import javax.swing.JTextField;
import javax.swing.SwingUtilities;
import java.awt.event.ActionEvent;

public final class JavaPreviewTextField {
    public static void main(String[] args) {
        SwingUtilities.invokeLater(JavaPreviewTextField::show);
    }
    static void show() {
        JFrame frame = new JFrame("Campo");
        JTextField field = new JTextField("inicio", 12);
        field.addActionListener(JavaPreviewTextField::submit);
        frame.add(field);
        frame.pack();
        frame.setVisible(true);
    }
    static void submit(ActionEvent e) {
        JTextField field=(JTextField)e.getSource();
        if (!SwingUtilities.isEventDispatchThread()) unsupported();
        if (field.getColumns()!=12) unsupported();
        field.setText("mutado");
        field.setText("enviado:" + e.getActionCommand() + ":" + field.getText());
    }
    static void unsupported() { throw new AssertionError(); }
}
