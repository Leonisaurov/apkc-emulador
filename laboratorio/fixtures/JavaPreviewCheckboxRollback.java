import java.awt.event.ActionEvent;
import javax.swing.JCheckBox;
import javax.swing.JFrame;

public final class JavaPreviewCheckboxRollback {
    public static void main(String[] args) {
        JFrame window = new JFrame("Casilla con rechazo");
        JCheckBox box = new JCheckBox("Sin cambios", true);
        box.addActionListener(JavaPreviewCheckboxRollback::change);
        window.add(box);
        window.pack();
        window.setVisible(true);
    }
    static void change(ActionEvent e) {
        JCheckBox box = (JCheckBox)e.getSource();
        box.setText("Cambio no confirmado");
        box.setSelected(false);
        // This unsupported operation must fail; no host property is read.
        System.getProperty("user.home");
    }
}
