import javax.swing.JFrame;
import javax.swing.JComboBox;
public final class JavaPreviewComboPlain {
    public static void main(String[] args) {
        JFrame frame=new JFrame("Lista simple");
        JComboBox<String> combo=new JComboBox<>();
        combo.addItem("A");combo.addItem("B");combo.addItem("A");
        combo.setSelectedIndex(-1);
        frame.add(combo);frame.pack();frame.setVisible(true);
    }
}
