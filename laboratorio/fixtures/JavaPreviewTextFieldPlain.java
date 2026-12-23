import javax.swing.JFrame;
import javax.swing.JTextField;
public final class JavaPreviewTextFieldPlain {
    public static void main(String[] args) {
        JFrame frame=new JFrame("Campo simple");
        JTextField field=new JTextField(8);
        field.setText("hola");
        frame.add(field);
        frame.pack();
        frame.setVisible(true);
    }
}
