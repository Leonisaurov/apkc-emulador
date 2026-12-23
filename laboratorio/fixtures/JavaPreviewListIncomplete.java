import javax.swing.*;
public class JavaPreviewListIncomplete {
 public static void main(String[] args) {
  JFrame frame=new JFrame("Incomplete");
  JList<String> list=new JList<>(new String[2]);
  list.setSelectionMode(ListSelectionModel.SINGLE_SELECTION);
  frame.add(list);frame.pack();frame.setVisible(true);
 }
}
