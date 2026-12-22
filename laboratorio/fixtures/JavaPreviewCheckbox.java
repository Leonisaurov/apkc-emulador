import java.awt.event.ActionEvent;
import javax.swing.JCheckBox;
import javax.swing.JFrame;
import javax.swing.SwingUtilities;

// Java 8 API only; callback observes the selected state after activation.
public final class JavaPreviewCheckbox {
    public static void main(String[] args) {
        SwingUtilities.invokeLater(JavaPreviewCheckbox::show);
    }
    static void show() {
        JFrame window = new JFrame("Checkbox en APKC");
        JCheckBox box = new JCheckBox("Activado", true);
        box.addActionListener(JavaPreviewCheckbox::change);
        window.add(box);
        window.pack();
        window.setVisible(true);
    }
    static void change(ActionEvent e) {
        JCheckBox box = (JCheckBox)e.getSource();
        if (box.isSelected()) box.setText("Activado");
        else box.setText("Desactivado");
    }
}
