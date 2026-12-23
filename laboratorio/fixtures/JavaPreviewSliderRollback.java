import javax.swing.JFrame;
import javax.swing.JSlider;
import javax.swing.event.ChangeEvent;
public final class JavaPreviewSliderRollback {
    public static void main(String[] args) {
        JFrame frame=new JFrame("Rollback");
        JSlider slider=new JSlider();
        slider.addChangeListener(JavaPreviewSliderRollback::change);
        frame.add(slider);
        frame.pack();
        frame.setVisible(true);
    }
    static void change(ChangeEvent e) {
        JSlider slider=(JSlider)e.getSource();
        if(slider.getValue()==60) slider.setValue(61);
        else slider.setValue(60);
    }
}
