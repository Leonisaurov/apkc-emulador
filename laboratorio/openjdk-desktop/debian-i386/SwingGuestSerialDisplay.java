import java.awt.GraphicsEnvironment;
import java.awt.Rectangle;
import java.awt.Robot;
import java.awt.event.InputEvent;
import java.awt.event.KeyEvent;
import java.awt.image.BufferedImage;
import java.io.ByteArrayOutputStream;
import java.io.InputStream;
import java.nio.file.Path;
import java.util.Arrays;
import java.util.Base64;
import java.util.function.Consumer;
import javax.imageio.ImageIO;

/** Isolated browser-guest acceptance fixture: real Java2D pixels plus XTEST input.
 *  No host connections, command execution, file path input or network. */
public final class SwingGuestSerialDisplay {
    private static final int WIDTH = 640;
    private static final int HEIGHT = 480;

    static String command(InputStream in) throws Exception {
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

    private static BufferedImage capture(Robot robot, int width, int height) throws Exception {
        robot.waitForIdle();
        Thread.sleep(120);
        return robot.createScreenCapture(new Rectangle(0, 0, width, height));
    }

    private static final class ScreenshotTooLarge extends IllegalArgumentException {
        ScreenshotTooLarge() { super("invalid screenshot"); }
    }

    private static String png(BufferedImage image) throws Exception {
        ByteArrayOutputStream png = new ByteArrayOutputStream();
        if (!ImageIO.write(image, "png", png)) throw new IllegalArgumentException("invalid screenshot");
        if (png.size() > 140_000) throw new ScreenshotTooLarge();
        return Base64.getEncoder().encodeToString(png.toByteArray());
    }

    private static void frame(Robot robot, int width, int height) throws Exception {
        System.out.println("SWING_FRAME_PNG " + png(capture(robot, width, height)));
    }

    // Cache only screenshots produced by the explicit negotiated capture
    // request. Input-driven frames retain the original wire protocol.
    static final class ReusableCapture {
        private int[] previous;
        private int[] older;
        private int version;
        private final int width, height;
        private final int[] current;

        ReusableCapture() { this(false); }
        ReusableCapture(boolean tall) { this(tall ? 800 : WIDTH, tall ? 600 : HEIGHT); }
        ReusableCapture(int width, int height) {
            this.width = width;
            this.height = height;
            current = new int[width * height];
        }
        String sample(BufferedImage image, int displayed) throws Exception {
            if (image.getWidth() != width || image.getHeight() != height)
                throw new IllegalArgumentException("unexpected screenshot dimensions");
            image.getRGB(0, 0, width, height, current, 0, width);
            if ((displayed == version && previous != null && Arrays.equals(previous, current))
                    || (displayed == version - 1 && older != null && Arrays.equals(older, current)))
                return "SWING_FRAME_SAME " + displayed;
            final String data = png(image);
            version = Math.incrementExact(version);
            // The most recently sent frame can still be travelling over the
            // virtual UART. Keep exactly one earlier version (not a hash).
            int[] replace = older;
            older = previous;
            previous = replace == null ? new int[current.length] : replace;
            System.arraycopy(current, 0, previous, 0, current.length);
            return "SWING_FRAME_PNG_V2 " + version + " " + data;
        }
    }

    public static void main(String[] args) throws Exception {
        if (args.length == 0) OpenJdkSwingDesktop.main(new String[0]);
        else if (args.length != 1 || !(args[0].equals("--external") || args[0].equals("--external-tall") || args[0].equals("--external-wide") || args[0].equals("--external-native") || args[0].equals("--external-xcalc")))
            throw new IllegalArgumentException();
        if (GraphicsEnvironment.isHeadless()) throw new IllegalStateException("expected X11");
        Robot robot = new Robot();
        robot.setAutoDelay(20);
        if (args.length == 0) {
            frames(robot, null, null, WIDTH, HEIGHT);
        } else {
            int width = args[0].equals("--external-wide") ? 1024 : args[0].equals("--external-tall") ? 800 : WIDTH;
            int height = args[0].equals("--external-wide") ? 768 : args[0].equals("--external-tall") ? 600 : HEIGHT;
            try (X11VisibleWindow x11 = X11VisibleWindow.open(
                    Path.of("/tmp/xauth"), Path.of("/tmp/.X11-unix/X81"), width, height)) {
                frames(robot, x11, switch (args[0]) {
                    case "--external-native" -> "APKC Native Main";
                    case "--external-xcalc" -> "Calculator";
                    default -> null;
                }, width, height);
            } catch (Exception error) {
                System.out.println("APKC_LOCAL_JAR_DISPLAY_FAILED");
                throw error;
            }
        }
    }

    interface PointerDevice {
        void move(int x, int y);
        void press();
        void release();
        void scroll(int steps);
    }

    /** Bounded, console-only diagnostic. No input or application output is read by it. */
    static final class ClickTrace implements PointerDevice {
        private final PointerDevice delegate;
        private final Consumer<String> log;
        private int count, active;

        ClickTrace(PointerDevice delegate, Consumer<String> log) {
            this.delegate = delegate;
            this.log = log;
        }

        boolean apply(Pointer pointer, String[] words) {
            boolean candidate = words.length == 3 && words[0].equals("C")
                && words[1].matches("[0-9]{1,3}") && words[2].matches("[0-9]{1,3}")
                && count < 4;
            if (candidate) {
                active = ++count;
                mark("RX " + words[1] + " " + words[2]);
            }
            try {
                return pointer.apply(words);
            } finally {
                active = 0;
            }
        }

        private void mark(String phase) {
            if (active != 0) log.accept("APKC_POINTER_C " + active + " " + phase);
        }

        public void move(int x, int y) {
            delegate.move(x, y);
            mark("MOVE_RETURNED");
        }

        public void press() {
            delegate.press();
            mark("PRESS_RETURNED");
        }

        public void release() {
            delegate.release();
            mark("RELEASE_RETURNED");
        }

        public void scroll(int steps) { delegate.scroll(steps); }
    }

    /** One guest-local button; finally always drains an outstanding hold. */
    static final class Pointer implements AutoCloseable {
        private final PointerDevice device;
        private boolean held;
        private final int width, height;

        Pointer(PointerDevice device) { this(device, false); }
        Pointer(PointerDevice device, boolean tall) { this(device, tall ? 800 : WIDTH, tall ? 600 : HEIGHT); }
        Pointer(PointerDevice device, int width, int height) {
            this.device = device;
            this.width = width;
            this.height = height;
        }

        private void move(String[] words, int at) {
            int x = Integer.parseInt(words[at]), y = Integer.parseInt(words[at + 1]);
            if (x < 0 || y < 0 || x >= width || y >= height) throw new IllegalArgumentException("off screen");
            device.move(x, y);
        }

        boolean apply(String[] words) {
            switch (words[0]) {
                case "C":
                    if (held || words.length != 3) throw new IllegalArgumentException("invalid click");
                    move(words, 1);
                    down();
                    close();
                    return true;
                case "P":
                    if (held || words.length != 4 || !words[1].equals("1"))
                        throw new IllegalArgumentException("invalid press");
                    move(words, 2);
                    down();
                    return false;
                case "M":
                    if (!held || words.length != 3) throw new IllegalArgumentException("invalid motion");
                    move(words, 1);
                    return false;
                case "R":
                    if (!held || words.length != 4 || !words[1].equals("1"))
                        throw new IllegalArgumentException("invalid release");
                    move(words, 2);
                    close();
                    return true;
                case "X":
                    if (words.length != 1) throw new IllegalArgumentException("invalid cancellation");
                    close();
                    return true;
                default:
                    throw new IllegalArgumentException("unknown pointer event");
            }
        }

        private void down() {
            // Even if onscreen injection reports an error, unwind the guest button on exit.
            held = true;
            device.press();
        }

        void wheel(String[] words) {
            // W2 id x y steps is local X11 pointer input; validate every
            // field before moving the Robot or generating a wheel event.
            requireIdle();
            if (words.length != 5 || !words[0].equals("W2") || !words[1].matches("[1-9][0-9]{0,9}")
                    || !words[2].matches("0|[1-9][0-9]{0,3}")
                    || !words[3].matches("0|[1-9][0-9]{0,3}")
                    || !words[4].matches("-?[1-3]"))
                throw new IllegalArgumentException("invalid wheel");
            Integer.parseInt(words[1]);
            int steps = Integer.parseInt(words[4]);
            move(words, 2);
            device.scroll(steps);
        }

        void requireIdle() {
            if (held) throw new IllegalArgumentException("keyboard during pointer hold");
        }

        @Override public void close() {
            if (!held) return;
            device.release();
            held = false;
        }
    }

    static int clickReceipt(String line) {
        if (!line.matches("C2 [1-9][0-9]{0,9} [0-9]{1,3} [0-9]{1,3}"))
            throw new IllegalArgumentException("invalid negotiated click");
        return Integer.parseInt(line.split(" ")[1]);
    }

    static int[] refreshReceipt(String line) {
        if (!line.matches("S3 [1-9][0-9]{0,9} (0|[1-9][0-9]{0,9})"))
            throw new IllegalArgumentException("invalid refresh receipt");
        String[] fields = line.split(" ");
        return new int[]{Integer.parseInt(fields[1]), Integer.parseInt(fields[2])};
    }

    static String correlateSample(int ticket, String sample) {
        int split = sample.indexOf(' ');
        String tag = sample.substring(0, split);
        if (!tag.equals("SWING_FRAME_SAME") && !tag.equals("SWING_FRAME_PNG_V2"))
            throw new IllegalArgumentException("invalid cached frame");
        return ("SWING_FRAME_" + (tag.equals("SWING_FRAME_SAME") ? "REFRESH_SAME " : "REFRESH_PNG "))
                + ticket + sample.substring(split);
    }

    static String refreshResponse(ReusableCapture cache, int ticket, int displayed, BufferedImage image) throws Exception {
        String result;
        try {
            result = correlateSample(ticket, cache.sample(image, displayed));
        } catch (ScreenshotTooLarge ex) {
            result = "SWING_FRAME_REFRESH_TOO_LARGE " + ticket;
        }
        // Existing browsers continue to retire the request using the original receipt.
        return result + "\nSWING_FRAME_REFRESH_DONE " + ticket;
    }

    static int navigationCode(String line) {
        return switch (line) {
            case "N up" -> KeyEvent.VK_UP;
            case "N down" -> KeyEvent.VK_DOWN;
            case "N left" -> KeyEvent.VK_LEFT;
            case "N right" -> KeyEvent.VK_RIGHT;
            default -> throw new IllegalArgumentException("invalid navigation key");
        };
    }

    static int editingCode(String line) {
        return switch (line) {
            case "D backspace" -> KeyEvent.VK_BACK_SPACE;
            case "D delete" -> KeyEvent.VK_DELETE;
            case "D home" -> KeyEvent.VK_HOME;
            case "D end" -> KeyEvent.VK_END;
            case "D pageup" -> KeyEvent.VK_PAGE_UP;
            case "D pagedown" -> KeyEvent.VK_PAGE_DOWN;
            default -> throw new IllegalArgumentException("invalid editing key");
        };
    }

    static int explicitFocusCode(String line) {
        if (line.equals("F E")) return KeyEvent.VK_ENTER;
        if (line.startsWith("F N ")) return navigationCode(line.substring(2));
        throw new IllegalArgumentException("invalid explicit focus key");
    }

    private static void frames(Robot robot, X11VisibleWindow x11, String pinnedTitle, int width, int height) throws Exception {
        if (width != WIDTH && !GraphicsEnvironment.getLocalGraphicsEnvironment().getDefaultScreenDevice()
                .getDefaultConfiguration().getBounds().equals(new Rectangle(0, 0, width, height)))
            throw new IllegalArgumentException("screen geometry mismatch");
        boolean mapped = false;
        ReusableCapture cached = null;
        if (x11 == null) frame(robot, width, height);
        else System.out.println("APKC_LOCAL_JAR_REFRESH_RECEIPT_V1");
        int lastRefreshReceipt = 0;
        PointerDevice device = new PointerDevice() {
            public void move(int x, int y) { robot.mouseMove(x, y); }
            public void press() { robot.mousePress(InputEvent.BUTTON1_DOWN_MASK); }
            public void release() { robot.mouseRelease(InputEvent.BUTTON1_DOWN_MASK); }
            public void scroll(int steps) { robot.mouseWheel(steps); }
        };
        ClickTrace trace = x11 != null && Boolean.getBoolean("apkc.fixture.pointerTrace")
            ? new ClickTrace(device, System.out::println) : null;
        try (Pointer pointer = new Pointer(trace == null ? device : trace, width, height)) {
            for (String line; (line = command(System.in)) != null;) {
                String[] words = line.split(" ");
                int[] refresh = null;
                if (words[0].equals("S3")) {
                    if (x11 == null) throw new IllegalArgumentException("unexpected refresh receipt");
                    refresh = refreshReceipt(line);
                    if (refresh[0] <= lastRefreshReceipt) continue;
                    lastRefreshReceipt = refresh[0];
                }
                if (x11 != null && !mapped) {
                    if (refresh == null && !line.equals("S")) continue;
                    if (!x11.hasMappedWindow(pinnedTitle)) {
                        if (refresh != null) System.out.println("SWING_FRAME_REFRESH_DONE " + refresh[0]);
                        continue;
                    }
                    mapped = true;
                    System.out.println("APKC_LOCAL_JAR_WINDOW_MAPPED");
                    if (width != WIDTH) System.out.println("APKC_LOCAL_JAR_SCREEN_" + width + "_" + height + "_V1");
                    System.out.println("APKC_LOCAL_JAR_POINTER_V1");
                    System.out.println("APKC_LOCAL_JAR_CLICK_RECEIPT_V1");
                    System.out.println("APKC_LOCAL_JAR_WHEEL_V1");
                    System.out.println("APKC_LOCAL_JAR_FRAME_REUSE_V1");
                    System.out.println("APKC_LOCAL_JAR_CTRL_V1");
                    System.out.println("APKC_LOCAL_JAR_SPECIAL_KEYS_V1");
                    System.out.println("APKC_LOCAL_JAR_EDIT_KEYS_V1");
                    System.out.println("APKC_LOCAL_JAR_LINE_EDGE_KEYS_V1");
                    System.out.println("APKC_LOCAL_JAR_PAGE_KEYS_V1");
                    System.out.println("APKC_LOCAL_JAR_NAVIGATION_KEYS_V1");
                    if (pinnedTitle == null) System.out.println("APKC_LOCAL_JAR_EXPLICIT_KEY_FOCUS_V1");
                    System.out.println("APKC_LOCAL_JAR_PATH_TEXT_V1");
                    System.out.println("APKC_LOCAL_JAR_CASE_TEXT_V1");
                }
                if (refresh != null) {
                    if (cached == null) cached = new ReusableCapture(width, height);
                    System.out.println(refreshResponse(cached, refresh[0], refresh[1], capture(robot, width, height)));
                    continue;
                }
                switch (words[0]) {
                    case "C2": {
                        if (x11 == null) throw new IllegalArgumentException("unexpected negotiated click");
                        int receipt = clickReceipt(line);
                        String[] click = {"C", words[2], words[3]};
                        if (trace == null) pointer.apply(click);
                        else trace.apply(pointer, click);
                        System.out.println("SWING_FRAME_CLICK " + receipt + " " + png(capture(robot, width, height)));
                        continue;
                    }
                    case "W2": {
                        if (x11 == null || !line.equals(String.join(" ",words)))
                            throw new IllegalArgumentException("unexpected wheel");
                        pointer.wheel(words);
                        // Use the existing correlated input-frame receipt.
                        System.out.println("SWING_FRAME_CLICK " + words[1] + " " + png(capture(robot, width, height)));
                        continue;
                    }
                    case "C":
                    case "P":
                    case "M":
                    case "R":
                    case "X":
                        if (!(trace == null ? pointer.apply(words) : trace.apply(pointer, words))) continue;
                        break;
                    case "T":
                        pointer.requireIdle();
                        if (words.length != 2 || !line.equals("T " + words[1]))
                            throw new IllegalArgumentException("invalid text");
                        typeText(words[1], false, x11 != null, robot::keyPress, robot::keyRelease);
                        break;
                    case "T2":
                        pointer.requireIdle();
                        // Bounded X11 keyboard input only, not a filesystem API or shell.
                        if (x11 == null || words.length != 2 || !line.equals("T2 " + words[1]))
                            throw new IllegalArgumentException("invalid path text");
                        typeText(words[1], true, true, robot::keyPress, robot::keyRelease);
                        break;
                    case "E":
                        pointer.requireIdle();
                        if (words.length != 1) throw new IllegalArgumentException("invalid enter");
                        key(robot, KeyEvent.VK_ENTER);
                        break;
                    case "K":
                        // Opt-in desktop bridge; only one ASCII Ctrl+letter chord per command.
                        if (x11 == null || words.length != 2 || !words[1].matches("[a-z]"))
                            throw new IllegalArgumentException("invalid chord");
                        pointer.requireIdle();
                        robot.keyPress(KeyEvent.VK_CONTROL);
                        try {
                            key(robot, KeyEvent.VK_A + words[1].charAt(0) - 'a');
                        } finally {
                            robot.keyRelease(KeyEvent.VK_CONTROL);
                        }
                        break;
                    case "I":
                        if (x11 == null || words.length != 2)
                            throw new IllegalArgumentException("invalid special key");
                        pointer.requireIdle();
                        switch (words[1]) {
                            case "tab": key(robot, KeyEvent.VK_TAB); break;
                            case "backtab":
                                robot.keyPress(KeyEvent.VK_SHIFT);
                                try { key(robot, KeyEvent.VK_TAB); }
                                finally { robot.keyRelease(KeyEvent.VK_SHIFT); }
                                break;
                            case "escape": key(robot, KeyEvent.VK_ESCAPE); break;
                            default: throw new IllegalArgumentException("invalid special key");
                        }
                        break;
                    case "D": {
                        if (x11 == null) throw new IllegalArgumentException("unexpected editing key");
                        pointer.requireIdle();
                        key(robot, editingCode(line));
                        break;
                    }
                    case "F": {
                        if (x11 == null || pinnedTitle != null)
                            throw new IllegalArgumentException("unexpected explicit focus key");
                        pointer.requireIdle();
                        int code = explicitFocusCode(line);
                        // A private, short-lived connection keeps optional focus failure
                        // from interfering with capture/visibility on the read-only connection.
                        int decision=X11VisibleWindow.FOCUS_REFUSED;
                        try (var focus = X11VisibleWindow.open(Path.of("/tmp/xauth"),
                                Path.of("/tmp/.X11-unix/X81"), width, height)) {
                            decision=focus.prepareExplicitKey();
                        } catch (java.io.IOException ignored) {
                            // An unconfirmed owner must not receive a speculative opted-in key.
                        }
                        if(decision==X11VisibleWindow.FOCUS_ACCEPTED)
                            System.out.println("APKC_LOCAL_JAR_EXPLICIT_KEY_FOCUS_APPLIED");
                        if(decision!=X11VisibleWindow.FOCUS_REFUSED)key(robot,code);
                        break;
                    }
                    case "N":
                        if (x11 == null) throw new IllegalArgumentException("unexpected navigation key");
                        pointer.requireIdle();
                        key(robot, navigationCode(line));
                        break;
                    case "S2":
                        if (x11 == null || words.length != 2 || !words[1].matches("0|[1-9][0-9]{0,9}"))
                            throw new IllegalArgumentException("invalid negotiated refresh");
                        int displayed = Integer.parseInt(words[1]);
                        if (cached == null) cached = new ReusableCapture(width, height);
                        System.out.println(cached.sample(capture(robot, width, height), displayed));
                        continue;
                    case "S":
                        if (words.length != 1) throw new IllegalArgumentException("invalid refresh");
                        break;
                    default:
                        throw new IllegalArgumentException("unknown fixture event");
                }
                frame(robot, width, height);
            }
        }
    }

    static void typeText(String text, boolean path, boolean preserveCase,
                         java.util.function.IntConsumer press, java.util.function.IntConsumer release) {
        String letters = preserveCase ? "a-zA-Z" : "a-z";
        if (!text.matches("[" + letters + (path ? "0-9./-" : "0-9") + "]{1,12}"))
            throw new IllegalArgumentException("invalid typed text");
        for (char c : text.toCharArray()) {
            boolean upper = c >= 'A' && c <= 'Z';
            int code = KeyEvent.getExtendedKeyCodeForChar(c);
            if (upper) press.accept(KeyEvent.VK_SHIFT);
            try {
                press.accept(code);
                release.accept(code);
            } finally {
                if (upper) release.accept(KeyEvent.VK_SHIFT);
            }
        }
    }

    private static void key(Robot robot, int code) {
        robot.keyPress(code);
        robot.keyRelease(code);
    }
}
