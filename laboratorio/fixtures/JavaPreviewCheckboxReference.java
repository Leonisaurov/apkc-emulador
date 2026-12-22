import javax.swing.JCheckBox;
import javax.swing.SwingUtilities;

// Known local oracle: actual OpenJDK Swing control; no window or Robot.
public final class JavaPreviewCheckboxReference {
    public static void main(String[] args) throws Exception {
        SwingUtilities.invokeAndWait(()->{
            JCheckBox box=new JCheckBox("Activado",true);
            box.addActionListener(JavaPreviewCheckbox::change);
            for(int i=0;i<3;i++){
                System.out.println(box.isSelected()+":"+box.getText());
                box.doClick(0);
            }
            JCheckBox plain=new JCheckBox("Opcion");
            plain.setSelected(true);
            if(!plain.isSelected())throw new AssertionError();
            plain.doClick(0);
            if(plain.isSelected())throw new AssertionError();
            System.out.println("JAVA_CHECKBOX_OPENJDK_REAL_SELECTION_AND_CALLBACK_ORDER_OK");
        });
    }
}
