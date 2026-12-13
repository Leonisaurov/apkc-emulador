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

    public static void main(String[] args) {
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
        System.out.println("SWING_GUEST_TALL_POINTER_EXACT_BOUNDARY_OK");
        System.out.println("SWING_GUEST_POINTER_HOLD_RELEASE_CANCEL_OK");
    }
}
