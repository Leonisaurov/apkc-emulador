import javax.swing.JFrame;
import javax.swing.JComboBox;
import java.awt.event.ActionEvent;
public final class JavaPreviewComboRollback {
    public static void main(String[] args) {
        JFrame frame=new JFrame("Rollback");
        JComboBox<String> combo=new JComboBox<>();
        combo.addItem("A");combo.addItem("B");
        combo.setSelectedIndex(1);
        combo.addActionListener(JavaPreviewComboRollback::changed);
        frame.add(combo);frame.pack();frame.setVisible(true);
    }
    static void changed(ActionEvent e) {
        JComboBox<?> combo=(JComboBox<?>)e.getSource();
        combo.setSelectedIndex(1);
        combo.setEnabled(false); // outside bounded profile
    }
}
