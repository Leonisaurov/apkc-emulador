import javax.swing.*;
public class JavaPreviewListArrayBounds {
 public static void main(String[] args) {
  JFrame frame=new JFrame("Array bounds");
  String[] rows=new String[1];
  rows[1]="A";
  JList<String> list=new JList<>(rows);
  list.setSelectionMode(ListSelectionModel.SINGLE_SELECTION);
  frame.add(list);frame.pack();frame.setVisible(true);
 }
}
