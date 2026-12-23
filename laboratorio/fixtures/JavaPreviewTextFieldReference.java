import javax.swing.JTextField;
import javax.swing.SwingUtilities;
public final class JavaPreviewTextFieldReference {
    public static void main(String[] args) throws Exception {
        SwingUtilities.invokeAndWait(()->{
            JTextField field=new JTextField("inicio",12);
            field.addActionListener(JavaPreviewTextField::submit);
            int[] count={0};
            field.addActionListener(e->count[0]++);
            field.setText("edición");
            if(count[0]!=0 || !field.getText().equals("edición"))
                throw new AssertionError(field.getText());
            field.postActionEvent();
            if(count[0]!=1 || !field.getText().equals("enviado:edición:mutado"))
                throw new AssertionError(field.getText());
            System.out.println(field.getText()+":"+count[0]);
            field.setText("");
            field.postActionEvent();
            if(count[0]!=2 || !field.getText().equals("enviado::mutado"))
                throw new AssertionError(field.getText());
            System.out.println(field.getText()+":"+count[0]);
            field.setText("edición🙂");
            field.postActionEvent();
            if(count[0]!=3 || !field.getText().equals("enviado:edición🙂:mutado"))
                throw new AssertionError(field.getText());
            System.out.println(field.getText()+":"+count[0]);
            JTextField plain=new JTextField(8);
            plain.setText("hola");plain.setText("mundo");
            if(plain.getColumns()!=8 || !plain.getText().equals("mundo"))
                throw new AssertionError();
            plain.setText("日本語🙂");
            if(!plain.getText().equals("日本語🙂")) throw new AssertionError();
            if(!new JTextField().getText().isEmpty() || new JTextField("a").getColumns()!=0)
                throw new AssertionError();
            System.out.println("JAVA_JTEXTFIELD_JDK_ORACLE_OK");
        });
    }
}
