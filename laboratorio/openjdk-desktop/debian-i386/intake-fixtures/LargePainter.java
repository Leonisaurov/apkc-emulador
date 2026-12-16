package proof.intake;

import java.awt.BorderLayout;
import java.awt.Color;
import java.io.InputStream;
import java.nio.charset.StandardCharsets;
import javax.swing.JButton;
import javax.swing.JFrame;
import javax.swing.JPanel;
import javax.swing.SwingUtilities;

public final class LargePainter {
    private static boolean sawFarReceipt() {
        try (InputStream receipt = LargePainter.class.getResourceAsStream("/far-receipt.txt")) {
            if (receipt == null) return false;
            byte[] bytes = new byte[128];
            int n = 0, value;
            while (n < bytes.length && (value = receipt.read()) != -1) bytes[n++] = (byte)value;
            return "apkc-owned-resource-after-the-padding".equals(
                new String(bytes, 0, n, StandardCharsets.US_ASCII));
        } catch (Exception e) {
            return false;
        }
    }

    public static void main(String[] args) {
        SwingUtilities.invokeLater(() -> {
            JFrame frame = new JFrame("APKC local JAR intake painter");
            JPanel paint = new JPanel();
            paint.setBackground(new Color(21, 71, 181));
            JButton change = new JButton("Read resource and switch paint");
            change.addActionListener(e -> paint.setBackground(
                sawFarReceipt() ? new Color(71, 181, 21) : Color.RED));
            frame.add(change, BorderLayout.PAGE_START);
            frame.add(paint, BorderLayout.CENTER);
            frame.setBounds(70, 60, 410, 300);
            frame.setVisible(true);
        });
    }
}
