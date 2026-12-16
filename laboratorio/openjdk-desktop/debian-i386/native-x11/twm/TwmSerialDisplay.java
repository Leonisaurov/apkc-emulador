import java.awt.GraphicsEnvironment;
import java.awt.Rectangle;
import java.awt.Robot;
import java.awt.event.InputEvent;
import java.awt.event.KeyEvent;
import java.io.ByteArrayOutputStream;
import java.io.InputStream;
import java.util.Base64;
import java.util.concurrent.TimeUnit;
import javax.imageio.ImageIO;

/** X11-only browser guest: capture the real Xvfb root and feed XTEST input.
 *  No host connections, guest command input, file path input or network. */
public final class TwmSerialDisplay {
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

    private static void geometry() throws Exception {
        for (String label : new String[]{"Guest Xmessage", "Guest Xev"}) {
            System.out.println("WM_GEOMETRY " + label);
            // Fixed guest-only measurement. Browser input cannot select paths or commands.
            Process p = new ProcessBuilder("/usr/bin/xwininfo", "-name", label).redirectErrorStream(true).start();
            if (!p.waitFor(4, TimeUnit.SECONDS) || p.exitValue() != 0) {
                p.destroyForcibly();
                throw new IllegalStateException("window geometry unavailable");
            }
            for (String line : new String(p.getInputStream().readNBytes(4096),
                                         java.nio.charset.StandardCharsets.UTF_8).split("\n")) {
                if (line.contains("Absolute upper-left") || line.contains("Width:") ||
                    line.contains("Height:") || line.contains("Map State:")) {
                    System.out.println(line);
                }
            }
        }
    }

    private static int[] pointer(String[] words, int first) {
        int x = Integer.parseInt(words[first]);
        int y = Integer.parseInt(words[first + 1]);
        if (x < 0 || y < 0 || x >= WIDTH || y >= HEIGHT)
            throw new IllegalArgumentException("off screen");
        return new int[]{x, y};
    }

    public static void main(String[] args) throws Exception {
        if (GraphicsEnvironment.isHeadless()) throw new IllegalStateException("expected X11");
        Robot robot = new Robot();
        robot.setAutoDelay(20);
        boolean dialog = args.length == 1 && args[0].equals("--dialog");
        if (args.length != 0 && !dialog) throw new IllegalArgumentException();
        if (!dialog) geometry();
        frame(robot);
        int held = 0;
        for (String line; (line = command(System.in)) != null;) {
            String[] words = line.split(" ");
            switch (words[0]) {
                case "P":
                    if (held != 0 || words.length != 4 || !words[1].matches("[13]"))
                        throw new IllegalArgumentException("invalid press");
                    int[] press = pointer(words, 2);
                    held = Integer.parseInt(words[1]);
                    robot.mouseMove(press[0], press[1]);
                    robot.mousePress(InputEvent.getMaskForButton(held));
                    System.out.println("WM_INPUT_DOWN " + held + " " + words[2] + " " + words[3]);
                    continue;
                case "M":
                    if (held == 0 || words.length != 3) throw new IllegalArgumentException("invalid motion");
                    int[] move = pointer(words, 1);
                    robot.mouseMove(move[0], move[1]);
                    System.out.println("WM_INPUT_MOVE " + words[1] + " " + words[2]);
                    continue;
                case "R":
                    if (words.length != 4 || held == 0 || !words[1].equals(Integer.toString(held)))
                        throw new IllegalArgumentException("invalid release");
                    int[] release = pointer(words, 2);
                    robot.mouseMove(release[0], release[1]);
                    robot.mouseRelease(InputEvent.getMaskForButton(held));
                    System.out.println("WM_INPUT_UP " + held + " " + words[2] + " " + words[3]);
                    held = 0;
                    robot.waitForIdle();
                    Thread.sleep(160);
                    if (!dialog) geometry();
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
                    if (!dialog || words.length != 1) throw new IllegalArgumentException("invalid refresh");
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
