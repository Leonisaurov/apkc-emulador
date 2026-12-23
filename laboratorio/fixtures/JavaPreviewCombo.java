import javax.swing.JFrame;
import javax.swing.JComboBox;
import javax.swing.SwingUtilities;
import java.awt.event.ActionEvent;

public final class JavaPreviewCombo {
    public static void main(String[] args) { SwingUtilities.invokeLater(JavaPreviewCombo::show); }
    static void show() {
        JFrame frame=new JFrame("Opciones");
        JComboBox<String> combo=new JComboBox<>();
        combo.addItem("Uno");
        combo.addItem("Dos");
        combo.addItem("Tres");
        combo.addActionListener(JavaPreviewCombo::changed);
        frame.add(combo);
        frame.pack();
        frame.setVisible(true);
    }
    static void changed(ActionEvent event) {
        JComboBox<?> combo=(JComboBox<?>)event.getSource();
        if (!SwingUtilities.isEventDispatchThread()) unsupported();
        if (combo.getItemCount()!=3) unsupported();
        if (!"Dos".equals((String)combo.getItemAt(1))) unsupported();
        if (!"comboBoxChanged".equals(event.getActionCommand())) unsupported();
        if (combo.getSelectedIndex()==0 && !"Uno".equals((String)combo.getSelectedItem())) unsupported();
        if (combo.getSelectedIndex()==1 && !"Dos".equals((String)combo.getSelectedItem())) unsupported();
        if (combo.getSelectedIndex()==2 && !"Tres".equals((String)combo.getSelectedItem())) unsupported();
        if (combo.getSelectedIndex()==2) { combo.setSelectedIndex(0); return; }
        if (combo.getSelectedIndex()==0) combo.setSelectedIndex(1);
    }
    static void unsupported(){throw new AssertionError();}
}
