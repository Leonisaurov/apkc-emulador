import java.awt.image.BufferedImage;
import java.io.ByteArrayInputStream;
import java.util.Base64;
import javax.imageio.ImageIO;

/** Host-only positive and negative controls; no X11 and no external JAR execution. */
public class SwingGuestCaptureHarness {
    private static void check(boolean condition) {
        if (!condition) throw new AssertionError("capture protocol mismatch");
    }
    private static void full(String line, int id, int color) throws Exception {
        String prefix = "SWING_FRAME_PNG_V2 " + id + " ";
        check(line.startsWith(prefix));
        byte[] bytes = Base64.getDecoder().decode(line.substring(prefix.length()));
        check(bytes.length <= 140_000);
        BufferedImage restored = ImageIO.read(new ByteArrayInputStream(bytes));
        check(restored.getWidth() == 640 && restored.getHeight() == 480);
        check(restored.getRGB(19, 33) == color);
    }
    public static void main(String[] args) throws Exception {
        check(SwingGuestSerialDisplay.clickReceipt("C2 1 206 457")==1);
        check(SwingGuestSerialDisplay.clickReceipt("C2 2147483647 0 599")==Integer.MAX_VALUE);
        for (String invalid : new String[]{"C2 0 0 0","C2 2147483648 0 0","C2 1  0 0","C2 2 0 -1","C2 3 0 0 tail"}) {
            try { SwingGuestSerialDisplay.clickReceipt(invalid); throw new AssertionError("bad click accepted"); }
            catch (IllegalArgumentException expected) {}
        }
        check(java.util.Arrays.equals(SwingGuestSerialDisplay.refreshReceipt("S3 2147483647 0"),
                new int[]{Integer.MAX_VALUE,0}));
        for (String invalid : new String[]{"S3 0 0","S3 1 00","S3 1 +1","S3 1 2147483648","S3 1 9 tail"}) {
            try { SwingGuestSerialDisplay.refreshReceipt(invalid); throw new AssertionError("bad refresh accepted"); }
            catch (IllegalArgumentException expected) {}
        }
        check(SwingGuestSerialDisplay.navigationCode("N up")==java.awt.event.KeyEvent.VK_UP);
        check(SwingGuestSerialDisplay.navigationCode("N down")==java.awt.event.KeyEvent.VK_DOWN);
        check(SwingGuestSerialDisplay.navigationCode("N left")==java.awt.event.KeyEvent.VK_LEFT);
        check(SwingGuestSerialDisplay.navigationCode("N right")==java.awt.event.KeyEvent.VK_RIGHT);
        for (String invalid : new String[]{"N", "N a", "N return", "N Up", "N  up", "N up ", "N up left"}) {
            try { SwingGuestSerialDisplay.navigationCode(invalid); throw new AssertionError("bad navigation accepted"); }
            catch (IllegalArgumentException expected) {}
        }
        BufferedImage shot = new BufferedImage(640, 480, BufferedImage.TYPE_INT_RGB);
        var first = new SwingGuestSerialDisplay.ReusableCapture();
        String sample = first.sample(shot, 0);
        full(sample, 1, 0xff000000);
        check(SwingGuestSerialDisplay.correlateSample(42,sample).equals("SWING_FRAME_REFRESH_PNG 42 " +
                sample.substring("SWING_FRAME_PNG_V2 ".length())));
        check(SwingGuestSerialDisplay.correlateSample(43,first.sample(shot, 1)).equals("SWING_FRAME_REFRESH_SAME 43 1"));
        for (int i = 0; i < 100; i++) check("SWING_FRAME_SAME 1".equals(first.sample(shot, 1)));
        full(first.sample(shot, 0), 2, 0xff000000);
        check("SWING_FRAME_SAME 1".equals(first.sample(shot, 1)));
        shot.setRGB(19, 33, 0xff1234ab);
        full(first.sample(shot, 1), 3, 0xff1234ab);
        check("SWING_FRAME_SAME 3".equals(first.sample(shot, 3)));
        full(first.sample(shot, 1), 4, 0xff1234ab); // expired id
        check("SWING_FRAME_SAME 3".equals(first.sample(shot, 3)));
        var otherSession = new SwingGuestSerialDisplay.ReusableCapture();
        full(otherSession.sample(shot, 4), 1, 0xff1234ab);
        var tall = new SwingGuestSerialDisplay.ReusableCapture(true);
        try { tall.sample(shot, 0); throw new AssertionError("legacy image admitted by tall capture"); }
        catch (IllegalArgumentException expected) {}
        BufferedImage tallShot = new BufferedImage(800, 600, BufferedImage.TYPE_INT_RGB);
        tallShot.setRGB(799, 599, 0xff3412ee);
        String full = tall.sample(tallShot, 0), prefix = "SWING_FRAME_PNG_V2 1 ";
        check(full.startsWith(prefix));
        BufferedImage restored = ImageIO.read(new ByteArrayInputStream(Base64.getDecoder()
                .decode(full.substring(prefix.length()))));
        check(restored.getWidth() == 800 && restored.getHeight() == 600);
        check(restored.getRGB(799, 599) == 0xff3412ee);
        check("SWING_FRAME_SAME 1".equals(tall.sample(tallShot, 1)));
        tallShot.setRGB(799, 599, 0xff1234ee);
        check(tall.sample(tallShot, 1).startsWith("SWING_FRAME_PNG_V2 2 "));
        var wide = new SwingGuestSerialDisplay.ReusableCapture(1024, 768);
        try { wide.sample(tallShot, 0); throw new AssertionError("800×600 admitted by wide capture"); }
        catch (IllegalArgumentException expected) {}
        BufferedImage wideShot = new BufferedImage(1024, 768, BufferedImage.TYPE_INT_RGB);
        wideShot.setRGB(1023, 767, 0xff7788aa);
        String wideFirst = wide.sample(wideShot, 0);
        check(wideFirst.startsWith(prefix));
        BufferedImage wideDecoded = ImageIO.read(new ByteArrayInputStream(Base64.getDecoder()
                .decode(wideFirst.substring(prefix.length()))));
        check(wideDecoded.getWidth() == 1024 && wideDecoded.getHeight() == 768);
        check(wideDecoded.getRGB(1023, 767) == 0xff7788aa);
        check("SWING_FRAME_SAME 1".equals(wide.sample(wideShot, 1)));
        BufferedImage dense = new BufferedImage(1024, 768, BufferedImage.TYPE_INT_RGB);
        var random = new java.util.Random(12);
        for (int y=0;y<220;y++) for (int x=0;x<220;x++) dense.setRGB(x,y,random.nextInt(0x1000000));
        check(SwingGuestSerialDisplay.refreshResponse(wide, 42, 1, dense)
                .equals("SWING_FRAME_REFRESH_TOO_LARGE 42\nSWING_FRAME_REFRESH_DONE 42"));
        check(SwingGuestSerialDisplay.refreshResponse(wide, 43, 1, wideShot)
                .equals("SWING_FRAME_REFRESH_SAME 43 1\nSWING_FRAME_REFRESH_DONE 43"));
        var wire = new java.util.ArrayList<String>();
        // A valid R on an external app can produce a dense untagged frame
        // before the next S3 command. It must emit neither pixels nor a receipt.
        SwingGuestSerialDisplay.untaggedFrame(dense, true, wire::add);
        check(wire.isEmpty());
        wideShot.setRGB(19, 33, 0xff11cc33);
        int[] next = SwingGuestSerialDisplay.refreshReceipt("S3 44 1");
        var response = SwingGuestSerialDisplay.refreshResponse(wide, next[0], next[1], wideShot).split("\n");
        String recoveredPrefix = "SWING_FRAME_REFRESH_PNG 44 2 ";
        check(response.length == 2 && response[0].startsWith(recoveredPrefix)
                && response[1].equals("SWING_FRAME_REFRESH_DONE 44"));
        var recoveredImage = ImageIO.read(new ByteArrayInputStream(Base64.getDecoder()
                .decode(response[0].substring(recoveredPrefix.length()))));
        check(recoveredImage.getRGB(19, 33) == 0xff11cc33);
        SwingGuestSerialDisplay.untaggedFrame(wideShot, true, wire::add);
        check(wire.size()==1 && wire.get(0).equals("SWING_FRAME_PNG " +
                response[0].substring(recoveredPrefix.length())));
        try {
            SwingGuestSerialDisplay.untaggedFrame(dense, false, wire::add);
            throw new AssertionError("bundled demo guard unexpectedly relaxed");
        } catch (IllegalArgumentException expected) {
            check("invalid screenshot".equals(expected.getMessage()) && wire.size()==1);
        }
        System.out.println("X11_CAPTURE_EXTERNAL_OVERSIZE_UNTAGGED_THEN_TAGGED_RECOVERS_OK");
        System.out.println("X11_CAPTURE_BUDGET_RECEIPT_EXACT_CACHE_REUSE_OK");
        System.out.println("X11_CAPTURE_WIDE_FIRST_FRAME_EXACT_CORNER_OK");
        System.out.println("X11_CAPTURE_TALL_REUSE_INCLUDES_LAST_ROW_AND_COLUMN_OK");
        System.out.println("X11_CAPTURE_REUSE_EXACT_RGB_STALE_AND_RESTART_OK");
    }
}
