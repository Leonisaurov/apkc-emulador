import java.awt.BorderLayout;
import java.awt.Dialog;
import java.awt.FlowLayout;
import java.awt.GraphicsEnvironment;
import java.awt.Point;
import java.awt.Robot;
import java.awt.Toolkit;
import java.awt.event.InputEvent;
import java.awt.event.KeyEvent;
import javax.swing.JButton;
import javax.swing.JDialog;
import javax.swing.JFrame;
import javax.swing.JLabel;
import javax.swing.JPanel;
import javax.swing.JScrollPane;
import javax.swing.JTabbedPane;
import javax.swing.JTable;
import javax.swing.JTextField;
import javax.swing.SwingUtilities;
import javax.swing.UIManager;
import javax.swing.WindowConstants;
import javax.swing.table.DefaultTableModel;

/**
 * Ordinary, self-contained Swing desktop application. No APKC classes.
 * In --robot-proof mode, real X11 mouse/keyboard inputs exercise its own UI.
 */
public final class OpenJdkSwingDesktop {
    private JFrame frame;
    private JButton add;
    private JDialog dialogue;
    private JTextField name;
    private JTabbedPane tabs;
    private JTable table;
    private JLabel status;
    private final DefaultTableModel records = new DefaultTableModel(
            new Object[] {"Name", "Order"}, 0);

    public static void main(String[] args) throws Exception {
        if (GraphicsEnvironment.isHeadless()) {
            throw new IllegalStateException("This fixture requires a real graphical AWT toolkit");
        }
        boolean verify = args.length == 1 && args[0].equals("--robot-proof");
        OpenJdkSwingDesktop app = new OpenJdkSwingDesktop();
        SwingUtilities.invokeAndWait(app::show);
        if (verify) {
            try {
                app.verify();
            } finally {
                SwingUtilities.invokeAndWait(() -> {
                    if (app.dialogue != null) app.dialogue.dispose();
                    app.frame.dispose();
                });
            }
        }
    }

    private void show() {
        try {
            UIManager.setLookAndFeel("javax.swing.plaf.nimbus.NimbusLookAndFeel");
        } catch (Exception e) {
            throw new IllegalStateException("Nimbus is not available", e);
        }
        frame = new JFrame("APKC • Java SE desktop fixture");
        frame.setDefaultCloseOperation(WindowConstants.DISPOSE_ON_CLOSE);
        add = new JButton("Add record…");
        add.addActionListener(e -> showDialogue());
        status = new JLabel("No records");
        table = new JTable(records);
        table.setAutoCreateRowSorter(true);
        tabs = new JTabbedPane();
        tabs.addTab("Table", new JScrollPane(table));
        tabs.addTab("Details", new JLabel("Standard Swing layout", JLabel.CENTER));
        JPanel actions = new JPanel(new FlowLayout(FlowLayout.LEADING));
        actions.add(add);
        actions.add(status);
        frame.add(actions, BorderLayout.PAGE_START);
        frame.add(tabs, BorderLayout.CENTER);
        frame.setSize(520, 350);
        frame.setLocation(90, 60);
        frame.setVisible(true);
        System.out.println("OPENJDK_SWING_READY " + Toolkit.getDefaultToolkit().getClass().getName());
    }

    private void showDialogue() {
        dialogue = new JDialog(frame, "New record", Dialog.ModalityType.APPLICATION_MODAL);
        name = new JTextField(22);
        JLabel label = new JLabel("Name");
        label.setLabelFor(name);
        JButton cancel = new JButton("Cancel");
        JButton confirm = new JButton("Save");
        cancel.addActionListener(e -> dialogue.dispose());
        confirm.addActionListener(e -> {
            String text = name.getText().strip();
            if (text.isEmpty()) return;
            int order = records.getRowCount() + 1;
            records.addRow(new Object[] {text, order});
            status.setText("Saved: " + text);
            System.out.println("OPENJDK_SWING_RECORD " + order + " " + text);
            dialogue.dispose();
        });
        JPanel input = new JPanel(new FlowLayout(FlowLayout.LEADING));
        input.add(label);
        input.add(name);
        JPanel buttons = new JPanel(new FlowLayout(FlowLayout.TRAILING));
        buttons.add(cancel);
        buttons.add(confirm);
        dialogue.add(input, BorderLayout.CENTER);
        dialogue.add(buttons, BorderLayout.PAGE_END);
        dialogue.getRootPane().setDefaultButton(confirm);
        dialogue.pack();
        dialogue.setLocationRelativeTo(frame);
        SwingUtilities.invokeLater(name::requestFocusInWindow);
        dialogue.setVisible(true);
    }

    private void verify() throws Exception {
        Robot robot = new Robot();
        robot.setAutoDelay(30);
        robot.waitForIdle();
        Point[] coords = new Point[1];
        SwingUtilities.invokeAndWait(() -> {
            if (!frame.isShowing() || !UIManager.getLookAndFeel().getName().equals("Nimbus")) {
                throw new AssertionError("Missing graphical window or real Nimbus LAF");
            }
            if (!"java.desktop".equals(JFrame.class.getModule().getName()) ||
                    !"java.desktop".equals(JTable.class.getModule().getName())) {
                throw new AssertionError("Expected widgets from the real java.desktop module");
            }
        });
        // Follow native input through a real modal JDialog using the normal event path.
        SwingUtilities.invokeAndWait(() -> coords[0] = center(add));
        click(robot, coords[0]);
        boolean ready = false;
        for (int i = 0; i < 100 && !ready; i++) {
            final boolean[] shown = {false};
            SwingUtilities.invokeAndWait(() -> shown[0] = dialogue != null && dialogue.isShowing() && name.isShowing());
            ready = shown[0];
            if (!ready) Thread.sleep(30);
        }
        if (!ready) throw new AssertionError("Modal dialog never opened after pointer input");
        SwingUtilities.invokeAndWait(() -> coords[0] = center(name));
        click(robot, coords[0]);
        for (char c : "swing42".toCharArray()) {
            key(robot, KeyEvent.getExtendedKeyCodeForChar(c));
        }
        robot.waitForIdle();
        SwingUtilities.invokeAndWait(() -> {
            if (!name.getText().equals("swing42") || !dialogue.isModal() || records.getRowCount() != 0) {
                throw new AssertionError("Real input did not reach the modal field");
            }
        });
        key(robot, KeyEvent.VK_ENTER);
        robot.waitForIdle();
        SwingUtilities.invokeAndWait(() -> {
            if (dialogue.isShowing() || records.getRowCount() != 1 ||
                    !records.getValueAt(0,0).equals("swing42") || !records.getValueAt(0,1).equals(1) ||
                    !status.getText().equals("Saved: swing42")) {
                throw new AssertionError("Default-button Enter did not commit the table and label");
            }
            Point origin = tabs.getLocationOnScreen();
            java.awt.Rectangle tab = tabs.getBoundsAt(1);
            coords[0] = new Point(origin.x + tab.x + tab.width / 2, origin.y + tab.y + tab.height / 2);
        });
        click(robot, coords[0]);
        robot.waitForIdle();
        SwingUtilities.invokeAndWait(() -> {
            if (tabs.getSelectedIndex() != 1 || tabs.getComponentAt(1).getWidth() < 400) {
                throw new AssertionError("Pointer input or BorderLayout did not activate Details");
            }
        });
        System.out.println("OPENJDK_DESKTOP_JAVA_SWING_X11_INPUT_LAYOUT_OK");
    }

    private static Point center(java.awt.Component component) {
        Point p = component.getLocationOnScreen();
        p.translate(component.getWidth() / 2, component.getHeight() / 2);
        return p;
    }

    private static void click(Robot robot, Point p) {
        robot.mouseMove(p.x, p.y);
        robot.mousePress(InputEvent.BUTTON1_DOWN_MASK);
        robot.mouseRelease(InputEvent.BUTTON1_DOWN_MASK);
    }

    private static void key(Robot robot, int key) {
        robot.keyPress(key);
        robot.keyRelease(key);
    }
}
