import java.awt.Color;
import javax.swing.*;
import javax.swing.event.*;
public final class CaseProbe {
 public static void main(String[] args){
  SwingUtilities.invokeLater(()->{
   JFrame f=new JFrame("APKC case-sensitive text");
   f.setUndecorated(true);
   f.setDefaultCloseOperation(JFrame.EXIT_ON_CLOSE);
   JPanel p=new JPanel(null);p.setBackground(new Color(15,22,31));
   JTextField t=new JTextField(); t.setBounds(38,30,220,34); p.add(t);
   JPanel mark=new JPanel();mark.setBounds(36,90,80,55);mark.setBackground(new Color(38,73,186));p.add(mark);
   t.getDocument().addDocumentListener(new DocumentListener(){
    void update(){
     String s=t.getText();
     if(s.equals("Ab9"))mark.setBackground(new Color(42,165,76));
     else if(s.equals("Ab9A/b-Z.txt"))mark.setBackground(new Color(214,127,33));
     else if(s.equals("Ab9A/b-Z.txtQk"))mark.setBackground(new Color(191,45,166));
     else if(s.equals("Ab"))mark.setBackground(new Color(235,91,45));
     else if(s.equals("b"))mark.setBackground(new Color(52,195,231));
     else if(s.equals("xAb9"))mark.setBackground(new Color(245,203,47));
     else if(s.equals("xAb9y"))mark.setBackground(new Color(114,89,224));
    }
    public void insertUpdate(DocumentEvent e){update();}
    public void removeUpdate(DocumentEvent e){update();}
    public void changedUpdate(DocumentEvent e){update();}
   });
   f.setContentPane(p); f.setBounds(0,0,300,170);f.setVisible(true);t.requestFocusInWindow();
  });
 }
}
