import javax.swing.JFrame;
import javax.swing.JTextField;
import java.awt.event.ActionEvent;
public final class JavaPreviewTextFieldRollback {
    public static void main(String[] args) {
        JFrame frame=new JFrame("Rollback");
        JTextField field=new JTextField("original");
        field.addActionListener(JavaPreviewTextFieldRollback::submit);
        frame.add(field);
        frame.pack();
        frame.setVisible(true);
    }
    static void submit(ActionEvent e) {
        JTextField field=(JTextField)e.getSource();
        field.setText("parcial");
        field.setEnabled(false); // deliberately outside the bounded profile
    }
}
