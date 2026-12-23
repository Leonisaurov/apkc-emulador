import javax.swing.*;
public class JavaPreviewListClear {
 public static void main(String[] args) {
  SwingUtilities.invokeLater(()-> {
   JFrame frame = new JFrame("Clear");
   JList<String> list = new JList<>(new String[]{"Alpha","Beta","Alpha"});
   list.setSelectionMode(ListSelectionModel.SINGLE_SELECTION);
   list.setSelectedIndex(1);
   list.addListSelectionListener(event -> {
    JList source=(JList)event.getSource();
    if (SwingUtilities.isEventDispatchThread() && event.getFirstIndex()==1 && event.getLastIndex()==2 && source.getSelectedIndex()==2 && "Alpha".equals((String)source.getSelectedValue())) source.clearSelection();
   });
   frame.add(list);frame.pack();frame.setVisible(true);
  });
 }
}
