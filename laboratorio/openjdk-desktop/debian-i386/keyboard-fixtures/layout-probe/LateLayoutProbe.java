import java.awt.Color;
import javax.swing.JFrame;
import javax.swing.JPanel;
import javax.swing.SwingUtilities;
import javax.swing.Timer;

public class LateLayoutProbe {
    private static JFrame window(String title,int x) {
        JFrame f=new JFrame(title);
        f.setBounds(x,20,230,150);
        f.setDefaultCloseOperation(JFrame.EXIT_ON_CLOSE);
        return f;
    }
    private static JPanel panel(int rgb) {
        JPanel p=new JPanel();
        p.setBackground(new Color(rgb));
        return p;
    }
    public static void main(String[] args) {
        SwingUtilities.invokeLater(()->{
            JFrame early=window("APKC Early AWT",20);
            early.add(panel(0x12b46d));
            early.setVisible(true);
            JFrame late=window("APKC Late AWT",280);
            late.setVisible(true);
            Timer delay=new Timer(1000,e->late.add(panel(0x1c73e4)));
            delay.setRepeats(false);
            delay.start();
        });
    }
}
