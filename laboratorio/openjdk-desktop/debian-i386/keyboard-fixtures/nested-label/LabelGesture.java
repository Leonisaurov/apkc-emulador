import java.awt.Color;
import java.awt.Dimension;
import java.awt.Point;
import java.awt.Robot;
import java.awt.event.InputEvent;
import java.awt.event.MouseAdapter;
import java.awt.event.MouseEvent;
import javax.swing.JFrame;
import javax.swing.JLabel;
import javax.swing.JPanel;
import javax.swing.SwingUtilities;
import javax.swing.Timer;

public final class LabelGesture {
    public static void main(String[] args) {
        SwingUtilities.invokeLater(() -> {
            JFrame frame = new JFrame("Nested Swing label");
            frame.setDefaultCloseOperation(JFrame.EXIT_ON_CLOSE);
            JPanel root = new JPanel(null);
            root.setPreferredSize(new Dimension(500, 375));
            JPanel nested = new JPanel(null);
            nested.setBounds(60, 60, 290, 240);
            JLabel cell = new JLabel("Nested mouse target");
            cell.setOpaque(true);
            cell.setBackground(new Color(31, 64, 194));
            cell.setBounds(70, 55, 180, 140);
            Color[] clicked = {new Color(21, 162, 83), new Color(173, 61, 179), new Color(217, 99, 24)};
            final JPanel[][] receipt = new JPanel[3][3];
            for (int row=0; row<3; row++) for (int step=0; step<3; step++) {
                JPanel light = new JPanel();
                light.setBounds(390 + step * 28, 72 + row * 35, 18, 18);
                light.setBackground(new Color(89,89,89));
                root.add(light);
                receipt[row][step] = light;
            }
            cell.addMouseListener(new MouseAdapter() {
                int round = 1, progress;
                private void note(String event, int step, MouseEvent e) {
                    if (round<=3) {
                        final int x = e.getX(), y = e.getY(), button = e.getButton(), count = e.getClickCount();
                        final boolean bounded = x>=0 && x<180 && y>=0 && y<140 &&
                            button>=0 && button<=9 && count>=0 && count<=9 && progress++==step;
                        receipt[round-1][step].setBackground(bounded ?
                            new Color(x,y,button+16*count) : new Color(255,255,255));
                    }
                    System.out.println("APKC_NESTED_LABEL_" + round + " " + event + " " +
                        e.getX() + " " + e.getY() + " " + e.getButton() + " " + e.getClickCount());
                }
                @Override public void mousePressed(MouseEvent e) { note("P", 0, e); }
                @Override public void mouseReleased(MouseEvent e) { note("R", 1, e); }
                @Override public void mouseClicked(MouseEvent e) {
                    note("C", 2, e);
                    if (round <= clicked.length) cell.setBackground(clicked[round - 1]);
                    round++; progress=0;
                }
            });
            nested.add(cell);
            root.add(nested);
            frame.setContentPane(root);
            frame.pack();
            frame.setLocation(8, 12);
            frame.setVisible(true);
            Timer nativeControl = new Timer(3000, ev -> {
                try {
                    Point p = cell.getLocationOnScreen();
                    int x = p.x + cell.getWidth() / 2, y = p.y + cell.getHeight() / 2;
                    System.out.println("APKC_NESTED_LABEL_ROBOT_TARGET " + x + " " + y);
                    Robot robot = new Robot();
                    robot.setAutoDelay(20);
                    robot.mouseMove(x, y);
                    robot.mousePress(InputEvent.BUTTON1_DOWN_MASK);
                    robot.mouseRelease(InputEvent.BUTTON1_DOWN_MASK);
                } catch (Exception e) { throw new IllegalStateException(e); }
            });
            nativeControl.setRepeats(false);
            nativeControl.start();
        });
    }
}
