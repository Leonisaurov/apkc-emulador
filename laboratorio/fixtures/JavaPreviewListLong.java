import javax.swing.*;
public class JavaPreviewListLong {
 public static void main(String[] args) {
  JFrame frame=new JFrame("Long list");
  JList<String> list=new JList<>(new String[]{"Árbol","日本語🙂","A","B","C","D","E","F","G","H","I","J","K","L","M","Árbol"});
  list.setSelectionMode(ListSelectionModel.SINGLE_SELECTION);
  frame.add(list);frame.pack();frame.setVisible(true);
 }
}
