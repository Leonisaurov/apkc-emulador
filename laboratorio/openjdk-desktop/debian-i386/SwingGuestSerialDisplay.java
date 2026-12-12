import java.awt.GraphicsEnvironment;
import java.awt.Rectangle;
import java.awt.Robot;
import java.awt.event.InputEvent;
import java.awt.event.KeyEvent;
import java.io.ByteArrayOutputStream;
import java.io.InputStream;
import java.util.Base64;
import javax.imageio.ImageIO;

/** Isolated browser-guest acceptance fixture: real Java2D pixels plus XTEST input.
 *  No host connections, command execution, file path input or network. */
public final class SwingGuestSerialDisplay {
    private static final int WIDTH = 640;
    private static final int HEIGHT = 480;

    private static String command(InputStream in) throws Exception {
        StringBuilder line = new StringBuilder(16);
        for (;;) {
            int b = in.read();
            if (b < 0) return null;
            if (b == '\n') return line.toString();
            if (line.length() >= 32 || (b < 32 || b > 126)) {
                throw new IllegalArgumentException("invalid command");
            }
            line.append((char) b);
        }
    }

    private static void frame(Robot robot) throws Exception {
        robot.waitForIdle();
        Thread.sleep(120);
        ByteArrayOutputStream png = new ByteArrayOutputStream();
        if (!ImageIO.write(robot.createScreenCapture(new Rectangle(0, 0, WIDTH, HEIGHT)), "png", png)
                || png.size() > 140_000) {
            throw new IllegalArgumentException("invalid screenshot");
        }
        System.out.println("SWING_FRAME_PNG " + Base64.getEncoder().encodeToString(png.toByteArray()));
    }

    public static void main(String[] args) throws Exception {
        if (args.length == 0) OpenJdkSwingDesktop.main(new String[0]);
        else if (args.length != 1 || !args[0].equals("--external")) throw new IllegalArgumentException();
        if (GraphicsEnvironment.isHeadless()) throw new IllegalStateException("expected X11");
        Robot robot = new Robot();
        robot.setAutoDelay(20);
        frame(robot);
        for (String line; (line = command(System.in)) != null;) {
            String[] words = line.split(" ");
            switch (words[0]) {
                case "C":
                    if (words.length != 3) throw new IllegalArgumentException("invalid click");
                    int x = Integer.parseInt(words[1]);
                    int y = Integer.parseInt(words[2]);
                    if (x < 0 || y < 0 || x >= WIDTH || y >= HEIGHT) throw new IllegalArgumentException("off screen");
                    robot.mouseMove(x, y);
                    robot.mousePress(InputEvent.BUTTON1_DOWN_MASK);
                    robot.mouseRelease(InputEvent.BUTTON1_DOWN_MASK);
                    break;
                case "T":
                    if (words.length != 2 || !words[1].matches("[a-z0-9]{1,12}")) {
                        throw new IllegalArgumentException("invalid text");
                    }
                    for (char c : words[1].toCharArray()) key(robot, KeyEvent.getExtendedKeyCodeForChar(c));
                    break;
                case "E":
                    if (words.length != 1) throw new IllegalArgumentException("invalid enter");
                    key(robot, KeyEvent.VK_ENTER);
                    break;
                case "S":
                    if (words.length != 1) throw new IllegalArgumentException("invalid refresh");
                    break;
                default:
                    throw new IllegalArgumentException("unknown fixture event");
            }
            frame(robot);
        }
    }

    private static void key(Robot robot, int code) {
        robot.keyPress(code);
        robot.keyRelease(code);
    }
}
