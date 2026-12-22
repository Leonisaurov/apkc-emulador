import java.io.ByteArrayInputStream;
import java.nio.charset.StandardCharsets;
import java.util.ArrayList;
import java.util.List;

/** Exercises the exact guest serial pointer admission without generating host input. */
public final class SwingGuestPointerHarness {
    private static final class Fake implements SwingGuestSerialDisplay.PointerDevice {
        final List<String> calls = new ArrayList<>();
        boolean failPress;
        public void move(int x, int y) { calls.add("m" + x + "," + y); }
        public void press() { calls.add("p"); if (failPress) throw new IllegalArgumentException("test injection error"); }
        public void release() { calls.add("r"); }
        public void scroll(int steps) { calls.add("w" + steps); }
    }

    private static boolean send(SwingGuestSerialDisplay.Pointer p, String line) { return p.apply(line.split(" ")); }

    private static void check(boolean ok) { if (!ok) throw new AssertionError(); }

    private static void rejects(Runnable attempt) {
        try { attempt.run(); } catch (IllegalArgumentException expected) { return; }
        throw new AssertionError("invalid pointer command was accepted");
    }

    private static SwingGuestSerialDisplay.Pointer newPointer(Fake fake) {
        return new SwingGuestSerialDisplay.Pointer(fake);
    }

    private static ByteArrayInputStream input(String text) {
        return new ByteArrayInputStream(text.getBytes(StandardCharsets.US_ASCII));
    }

    private static void serialTrace() throws Exception {
        Fake fake = new Fake();
        List<String> log = new ArrayList<>();
        var device = new SwingGuestSerialDisplay.ClickTrace(fake, log::add);
        try (var p = new SwingGuestSerialDisplay.Pointer(device, true)) {
            var wire = input("S\nS2 1\nC 206 457\nS2 2\nC 206 390\nC 800 390\nC 3 4\nC 9 10\nC 4 5");
            for (String line; (line = SwingGuestSerialDisplay.command(wire)) != null;) {
                String[] words = line.split(" ");
                if (words[0].equals("C")) {
                    if (line.equals("C 800 390")) rejects(() -> device.apply(p, words));
                    else check(device.apply(p, words));
                }
            }
            p.requireIdle();
        }
        check(fake.calls.equals(List.of("m206,457","p","r","m206,390","p","r","m3,4","p","r","m9,10","p","r")));
        check(log.equals(List.of(
            "APKC_POINTER_C 1 RX 206 457", "APKC_POINTER_C 1 MOVE_RETURNED",
            "APKC_POINTER_C 1 PRESS_RETURNED", "APKC_POINTER_C 1 RELEASE_RETURNED",
            "APKC_POINTER_C 2 RX 206 390", "APKC_POINTER_C 2 MOVE_RETURNED",
            "APKC_POINTER_C 2 PRESS_RETURNED", "APKC_POINTER_C 2 RELEASE_RETURNED",
            "APKC_POINTER_C 3 RX 800 390",
            "APKC_POINTER_C 4 RX 3 4", "APKC_POINTER_C 4 MOVE_RETURNED",
            "APKC_POINTER_C 4 PRESS_RETURNED", "APKC_POINTER_C 4 RELEASE_RETURNED"
        )));
        check(SwingGuestSerialDisplay.command(input("C 200 100")) == null);
        rejects(() -> commandUnchecked(input("C 20\r 10\n")));
        rejects(() -> commandUnchecked(input("C " + "0".repeat(32) + "\n")));

        Fake fails = new Fake();
        fails.failPress = true;
        log.clear();
        var failing = new SwingGuestSerialDisplay.ClickTrace(fails, log::add);
        rejects(() -> {
            try (var p = new SwingGuestSerialDisplay.Pointer(failing, true)) {
                failing.apply(p, new String[]{"C", "206", "457"});
            }
        });
        check(fails.calls.equals(List.of("m206,457","p","r")));
        check(log.equals(List.of("APKC_POINTER_C 1 RX 206 457", "APKC_POINTER_C 1 MOVE_RETURNED")));
        System.out.println("SWING_GUEST_UART_C_TRACE_EXACT_NO_INPUT_ON_REJECT_OK");
    }

    private static void commandUnchecked(ByteArrayInputStream input) {
        try { SwingGuestSerialDisplay.command(input); }
        catch (RuntimeException e) { throw e; }
        catch (Exception e) { throw new AssertionError(e); }
    }

    public static void main(String[] args) throws Exception {
        Fake valid = new Fake();
        try (var p = newPointer(valid)) {
            check(!send(p, "P 1 20 30"));
            check(!send(p, "M 35 40"));
            check(!send(p, "M 50 60"));
            check(send(p, "R 1 55 61"));
            p.requireIdle();
            check(send(p, "C 10 15"));
        }
        check(valid.calls.equals(List.of("m20,30","p","m35,40","m50,60","m55,61","r","m10,15","p","r")));

        Fake canceled = new Fake();
        try (var p = newPointer(canceled)) {
            send(p, "P 1 0 0");
            send(p, "M 639 479");
            check(send(p, "X") && send(p, "X"));
            p.requireIdle();
            rejects(() -> send(p, "R 1 5 6"));
            rejects(() -> send(p, "M 4 5"));
        }
        check(canceled.calls.equals(List.of("m0,0","p","m639,479","r")));

        Fake hostile = new Fake();
        try (var p = newPointer(hostile)) {
            rejects(() -> send(p, "P 3 0 0"));
            rejects(() -> send(p, "P 1 -1 0"));
            rejects(() -> send(p, "P 1 0 480"));
            rejects(() -> send(p, "P 1 garbage 0"));
            send(p, "P 1 7 8");
            rejects(() -> send(p, "P 1 6 7"));
            rejects(() -> send(p, "M 640 0"));
            rejects(() -> send(p, "R 2 8 9"));
            rejects(() -> send(p, "R 1 8"));
            rejects(() -> send(p, "C 5 5"));
            rejects(p::requireIdle);
            rejects(() -> send(p, "X 5"));
            // Mirrors the frame loop's EOF/error exit while a button is held.
        }
        check(hostile.calls.equals(List.of("m7,8","p","r")));

        Fake failed = new Fake();
        failed.failPress = true;
        rejects(() -> {
            try (var p = newPointer(failed)) { send(p, "P 1 0 0"); }
        });
        check(failed.calls.equals(List.of("m0,0","p","r")));
        Fake tall = new Fake();
        try (var p = new SwingGuestSerialDisplay.Pointer(tall, true)) {
            check(send(p, "C 799 599"));
            rejects(() -> send(p, "C 800 599"));
            rejects(() -> send(p, "C 799 600"));
            rejects(() -> send(p, "C 0 -1"));
        }
        check(tall.calls.equals(List.of("m799,599","p","r")));
        Fake wide = new Fake();
        try (var p = new SwingGuestSerialDisplay.Pointer(wide, 1024, 768)) {
            check(send(p, "C 1023 767"));
            rejects(() -> send(p, "C 1024 767"));
            rejects(() -> send(p, "C 1023 768"));
        }
        check(wide.calls.equals(List.of("m1023,767","p","r")));
        System.out.println("SWING_GUEST_WIDE_POINTER_EXACT_BOUNDARY_OK");
        Fake wheel = new Fake();
        try (var p = new SwingGuestSerialDisplay.Pointer(wheel,1024,768)) {
            p.wheel("W2 1 1023 767 3".split(" "));
            p.wheel("W2 2 0 0 -1".split(" "));
            for (String invalid : List.of("W2 0 0 0 1","W2 2147483648 0 0 1","W2 3 1024 0 1",
                         "W2 3 0 768 1","W2 3 0 0 0","W2 3 0 0 -4","W2 3 0 0 +1","W2 3 00 0 1",
                         "W2 3 0 0 1 extra"))
                rejects(() -> p.wheel(invalid.split(" ")));
            send(p,"P 1 3 4");
            rejects(() -> p.wheel("W2 4 0 0 1".split(" ")));
        }
        check(wheel.calls.equals(List.of("m1023,767","w3","m0,0","w-1","m3,4","p","r")));
        System.out.println("SWING_GUEST_WHEEL_BOUNDED_POINTER_AND_NO_INPUT_ON_REJECT_OK");
        serialTrace();
        System.out.println("SWING_GUEST_TALL_POINTER_EXACT_BOUNDARY_OK");
        System.out.println("SWING_GUEST_POINTER_HOLD_RELEASE_CANCEL_OK");
    }
}
