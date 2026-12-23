import javax.swing.*;
import javax.swing.event.*;
import java.util.*;
public class JavaPreviewListReference {
 public static void main(String[] args) throws Exception {
  SwingUtilities.invokeAndWait(()->{
   JList<String> list=new JList<>(new String[]{"Alpha","Beta","Alpha"});
   list.setSelectionMode(ListSelectionModel.SINGLE_SELECTION);
   System.out.println("initial:"+list.getSelectedIndex()+":"+list.getSelectedValue());
   list.addListSelectionListener(e->System.out.println(e.getFirstIndex()+":"+e.getLastIndex()+":"+e.getValueIsAdjusting()+":"+list.getSelectedIndex()+":"+list.getSelectedValue()+":"+(e.getSource()==list)));
   for(int n:new int[]{1,1,2,0,-1,2,99,0}) {System.out.println("set:"+n);list.setSelectedIndex(n);}
   System.out.println("clear");list.clearSelection();
   JList<String> nested=new JList<>(new String[]{"Alpha","Beta","Alpha"});
   nested.setSelectionMode(ListSelectionModel.SINGLE_SELECTION);
   nested.addListSelectionListener(e->{if(!e.getValueIsAdjusting()&&nested.getSelectedIndex()==2)nested.setSelectedIndex(1);});
   nested.setSelectedIndex(2);
   if(nested.getSelectedIndex()!=1)throw new AssertionError("nested");
   JList<String> clear=new JList<>(new String[]{"Alpha","Beta","Alpha"});
   clear.setSelectionMode(ListSelectionModel.SINGLE_SELECTION);clear.setSelectedIndex(1);
   clear.addListSelectionListener(e->{if(SwingUtilities.isEventDispatchThread()&&e.getFirstIndex()==1&&e.getLastIndex()==2&&clear.getSelectedIndex()==2&&"Alpha".equals(clear.getSelectedValue()))clear.clearSelection();});
   clear.setSelectedIndex(2);
   if(clear.getSelectedIndex()!=-1)throw new AssertionError("clear");
   System.out.println("JLIST_NESTED_AND_CLEAR_ORACLE_OK");
   JList<String> longList=new JList<>(new String[]{"Árbol","日本語🙂","A","B","C","D","E","F","G","H","I","J","K","L","M","Árbol"});
   longList.setSelectionMode(ListSelectionModel.SINGLE_SELECTION);
   longList.setSelectedIndex(15);
   if(longList.getModel().getSize()!=16||longList.getSelectedIndex()!=15||!"Árbol".equals(longList.getSelectedValue()))throw new AssertionError("long duplicate");
   System.out.println("JLIST_LONG_UNICODE_DUPLICATE_ORACLE_OK");
  });
 }
}
