import javax.swing.*;
import javax.swing.event.*;
public class JavaPreviewList {
 public static void main(String[] args) {
  JFrame frame = new JFrame("JList");
  JList<String> list = new JList<>(new String[]{"Alpha","Beta","Alpha"});
  list.setSelectionMode(ListSelectionModel.SINGLE_SELECTION);
  list.addListSelectionListener(event -> {
    JList source=(JList)event.getSource();
    if (!event.getValueIsAdjusting() && source.getSelectedIndex()==2) source.setSelectedIndex(1);
  });
  frame.add(list);
  frame.setDefaultCloseOperation(JFrame.EXIT_ON_CLOSE);
  frame.pack();
  frame.setVisible(true);
 }
}
