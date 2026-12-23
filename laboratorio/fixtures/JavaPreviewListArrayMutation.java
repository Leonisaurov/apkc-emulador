import javax.swing.*;
public class JavaPreviewListArrayMutation {
 public static void main(String[] args) {
  JFrame frame=new JFrame("Array mutation");
  String[] rows=new String[]{"A"};
  JList<String> list=new JList<>(rows);
  rows[0]="B";
  list.setSelectionMode(ListSelectionModel.SINGLE_SELECTION);
  frame.add(list);frame.pack();frame.setVisible(true);
 }
}
