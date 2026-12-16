import java.awt.Color;
import java.awt.Graphics;
import java.awt.Graphics2D;
import java.awt.image.BufferedImage;

public class JavaPreviewRect {
    public static void main(String[] args) {
        BufferedImage frame = new BufferedImage(9, 7, BufferedImage.TYPE_INT_RGB);
        Graphics2D g = frame.createGraphics();
        Graphics inherited = g;
        g.setColor(new Color(0x1234ab));
        inherited.fillRect(-3, -2, 8, 6);
        inherited.setColor(new Color(0x80af22e5));
        g.fillRect(4, 2, 9, 9);
        Color blue = new Color(0x0041ff);
        g.setColor(blue);
        g.fillRect(-32768, 0, 32767, 32767);
        g.fillRect(1, -32765, 1, 32767);
        g.fillRect(8, 0, 2, 1);
        g.fillRect(3, 3, -3, 1);
        g.fillRect(0, 0, 4, 0);
        g.fillRect(8, 6, 2, 2);
        inherited.dispose();
        for (int y = 0; y < 7; y++) {
            for (int x = 0; x < 9; x++) {
                System.out.println(frame.getRGB(x, y));
            }
        }
    }
}
