import javax.swing.JComboBox;
import javax.swing.SwingUtilities;

public final class JavaPreviewComboReference {
    public static void main(String[] args) throws Exception {
        SwingUtilities.invokeAndWait(()->{
            JComboBox<String> combo=new JComboBox<>();
            if(combo.getSelectedIndex()!=-1) throw new AssertionError("empty");
            combo.addItem("Uno");combo.addItem("Dos");combo.addItem("Tres");
            if(combo.getSelectedIndex()!=0 || !combo.getSelectedItem().equals("Uno"))
                throw new AssertionError("initial");
            int[] count={0};
            combo.addActionListener(e->{if(!e.getActionCommand().equals("comboBoxChanged"))throw new AssertionError(e.getActionCommand());count[0]++;JavaPreviewCombo.changed(e);});
            int[] requested={1,2,0,1,-1};
            String[] expected={"1:1","0:2","1:3","1:4","-1:5"};
            for(int i=0;i<requested.length;i++){
                combo.setSelectedIndex(requested[i]);
                String got=combo.getSelectedIndex()+":"+count[0];
                System.out.println(got);
                if(!got.equals(expected[i]))throw new AssertionError("expected "+expected[i]+" got "+got);
            }
            boolean rejected=false;
            try {combo.setSelectedIndex(3);} catch(IllegalArgumentException e){rejected=true;}
            if(!rejected)throw new AssertionError("invalid index");
            JComboBox<String> repeated=new JComboBox<>();
            repeated.addItem("Árbol");repeated.addItem("日本語🙂");repeated.addItem("Árbol");
            int[] duplicateCount={0};repeated.addActionListener(e->duplicateCount[0]++);
            repeated.setSelectedIndex(2);
            if(repeated.getSelectedIndex()!=0 || duplicateCount[0]!=1)throw new AssertionError("duplicate index");
            repeated.setSelectedIndex(1);
            repeated.setSelectedIndex(2);
            if(repeated.getSelectedIndex()!=0 || !"Árbol".equals(repeated.getSelectedItem()) || !"日本語🙂".equals(repeated.getItemAt(1)) || duplicateCount[0]!=3)throw new AssertionError("duplicate selection");
            System.out.println("duplicate canonical index="+repeated.getSelectedIndex()+":"+duplicateCount[0]);
            System.out.println("JAVA_JCOMBOBOX_JDK_ORACLE_OK");
        });
    }
}
