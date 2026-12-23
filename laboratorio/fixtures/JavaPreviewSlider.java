import javax.swing.JFrame;
import javax.swing.JSlider;
import javax.swing.SwingUtilities;
import javax.swing.event.ChangeEvent;

public final class JavaPreviewSlider {
    public static void main(String[] args) {
        SwingUtilities.invokeLater(JavaPreviewSlider::show);
    }
    static void show() {
        JFrame frame=new JFrame("Deslizador");
        JSlider slider=new JSlider(0,100,20);
        slider.addChangeListener(JavaPreviewSlider::change);
        frame.add(slider);
        frame.pack();
        frame.setVisible(true);
    }
    static void change(ChangeEvent e) {
        JSlider slider=(JSlider)e.getSource();
        if (!SwingUtilities.isEventDispatchThread()) throwUnsupported();
        if (slider.getValueIsAdjusting()) throwUnsupported();
        if (slider.getMinimum()!=0 || slider.getMaximum()!=100) throwUnsupported();
        if (slider.getValue()>80) slider.setValue(80);
        if (slider.getValue()<10) slider.setValue(10);
    }
    // Inline unsupported operation kept out of valid execution; call is not
    // interpreted in preview and therefore rejects any broken model state.
    static void throwUnsupported() { throw new AssertionError(); }
}
