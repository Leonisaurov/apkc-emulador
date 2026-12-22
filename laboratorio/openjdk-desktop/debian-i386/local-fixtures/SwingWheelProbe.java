import java.awt.BorderLayout;
import java.awt.Dimension;
import javax.swing.JFrame;
import javax.swing.JLabel;
import javax.swing.JList;
import javax.swing.JScrollPane;
import javax.swing.SwingUtilities;

/** Own guest-only witness for a rebuilt X11 bridge. No files or network. */
public final class SwingWheelProbe {
    public static void main(String[] args) {
        SwingUtilities.invokeLater(SwingWheelProbe::show);
    }
    private static void show() {
        String[] entries = new String[120];
        for (int i = 0; i < entries.length; i++) entries[i] = String.format("Fila %03d",i);
        JList<String> list = new JList<>(entries);
        list.setFixedCellHeight(22);
        JScrollPane scroll = new JScrollPane(list);
        scroll.setPreferredSize(new Dimension(300,240));
        JLabel first = new JLabel("Primera fila: 000");
        scroll.getViewport().addChangeListener(e -> {
            int index=list.getFirstVisibleIndex();
            if (index>=0) first.setText(String.format("Primera fila: %03d",index));
        });
        JFrame frame = new JFrame("APKC Swing wheel witness");
        frame.add(first,BorderLayout.NORTH);
        frame.add(scroll,BorderLayout.CENTER);
        frame.pack();
        frame.setLocation(40,40);
        frame.setDefaultCloseOperation(JFrame.DISPOSE_ON_CLOSE);
        frame.setVisible(true);
    }
}
