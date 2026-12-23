import javax.swing.*;
public class JavaPreviewListRollback {
 public static void main(String[] args) {
  JFrame frame = new JFrame("Rollback");
  JList<String> list = new JList<>(new String[]{"Alpha","Beta"});
  list.setSelectionMode(ListSelectionModel.SINGLE_SELECTION);
  list.setSelectedIndex(0);
  list.addListSelectionListener(event -> {
   JList source=(JList)event.getSource();
   source.clearSelection();
   source.getSelectedValue(); // null outside supported reference profile
  });
  frame.add(list);frame.pack();frame.setVisible(true);
 }
}
