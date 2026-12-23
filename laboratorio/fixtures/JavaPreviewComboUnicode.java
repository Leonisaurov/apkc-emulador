import javax.swing.JFrame;
import javax.swing.JComboBox;
public final class JavaPreviewComboUnicode {
    public static void main(String[] args) {
        JFrame frame=new JFrame("Lista simple");
        JComboBox<String> combo=new JComboBox<>();
        combo.addItem("Árbol");combo.addItem("日本語🙂");combo.addItem("Árbol");
        combo.setSelectedIndex(-1);
        frame.add(combo);frame.pack();frame.setVisible(true);
    }
}
