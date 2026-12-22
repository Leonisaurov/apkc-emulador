import javax.swing.JCheckBox;
import javax.swing.JFrame;

public final class JavaPreviewCheckboxPlain {
    public static void main(String[] args) {
        JFrame window = new JFrame("Casilla simple");
        JCheckBox box = new JCheckBox("Opcion");
        box.setSelected(true);
        window.add(box);
        window.pack();
        window.setVisible(true);
    }
}
