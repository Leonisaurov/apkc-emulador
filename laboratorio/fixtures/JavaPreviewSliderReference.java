import javax.swing.JSlider;
import javax.swing.SwingUtilities;
public final class JavaPreviewSliderReference {
    public static void main(String[] args) throws Exception {
        SwingUtilities.invokeAndWait(()->{
            JSlider slider=new JSlider(0,100,20);
            int[] count={0};
            slider.addChangeListener(e->{ count[0]++; JavaPreviewSlider.change(e); });
            int[] requested={30,100,80,79,0,10};
            String[] expected={"30:1","80:3","80:3","79:4","10:6","10:6"};
            for(int i=0;i<requested.length;i++){
                slider.setValue(requested[i]);
                String result=slider.getValue()+":"+count[0];
                if(!result.equals(expected[i])) throw new AssertionError(result);
                System.out.println(result);
            }
            if(new JSlider(-10,-5).getValue()!=-7) throw new AssertionError("negative midpoint");
            System.out.println("JAVA_JSLIDER_JDK_ORACLE_OK");
        });
    }
}
