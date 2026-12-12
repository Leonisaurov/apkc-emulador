import java.awt.image.BufferedImage;

public class JavaPreviewImage {
    public static void main(String[] args) {
        BufferedImage frame = new BufferedImage(7, 5, BufferedImage.TYPE_INT_RGB);
        for (int y = 1; y < 4; y++) {
            for (int x = 2; x < 6; x++) {
                frame.setRGB(x, y, 0x143856 + x * 0x110000 + y * 0x1700);
            }
        }
        frame.setRGB(5, 3, 0x80abcdef);
        for (int y = 0; y < 5; y++) {
            for (int x = 0; x < 7; x++) {
                System.out.println(frame.getRGB(x, y));
            }
        }
    }
}
