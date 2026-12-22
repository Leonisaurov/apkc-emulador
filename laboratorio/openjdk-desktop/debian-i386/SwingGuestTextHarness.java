import java.awt.event.KeyEvent;
import java.util.ArrayList;
import java.util.List;

/** Exact key transitions; no host input, guest or display. */
public class SwingGuestTextHarness {
    private static void check(boolean ok) {
        if (!ok) throw new AssertionError("unexpected key transition or admitted text");
    }

    public static void main(String[] args) {
        var keys = new ArrayList<Integer>();
        var press = (java.util.function.IntConsumer) keys::add;
        var release = (java.util.function.IntConsumer) key -> keys.add(-key);
        int shift = KeyEvent.VK_SHIFT, a = KeyEvent.VK_A, b = KeyEvent.VK_B, z = KeyEvent.VK_Z;
        int slash = KeyEvent.VK_SLASH, dash = KeyEvent.VK_MINUS, dot = KeyEvent.VK_PERIOD, n = KeyEvent.VK_9;
        SwingGuestSerialDisplay.typeText("A/b-Z.9", true, true, press, release);
        check(keys.equals(List.of(shift,a,-a,-shift,slash,-slash,b,-b,dash,-dash,
                shift,z,-z,-shift,dot,-dot,n,-n)));
        keys.clear();
        SwingGuestSerialDisplay.typeText("b9", false, false, press, release);
        check(keys.equals(List.of(b,-b,n,-n)));
        for (String invalid : new String[]{"", "a B", "Aé", "X\n", "a\rb", "a/b", "a".repeat(13)}) {
            keys.clear();
            try {
                SwingGuestSerialDisplay.typeText(invalid, false, true, press, release);
                throw new AssertionError("accepted invalid text");
            } catch (IllegalArgumentException expected) {}
            check(keys.isEmpty());
        }
        try {
            SwingGuestSerialDisplay.typeText("A", false, false, press, release);
            throw new AssertionError("legacy accepted uppercase");
        } catch (IllegalArgumentException expected) {}
        check(keys.isEmpty());
        try {
            SwingGuestSerialDisplay.typeText("A", false, true, key -> {
                if (key == a) throw new IllegalStateException("simulated keyboard error");
                press.accept(key);
            }, release);
            throw new AssertionError("error not propagated");
        } catch (IllegalStateException expected) {}
        check(keys.equals(List.of(shift,-shift)));
        check(SwingGuestSerialDisplay.editingCode("D backspace")==KeyEvent.VK_BACK_SPACE);
        check(SwingGuestSerialDisplay.editingCode("D delete")==KeyEvent.VK_DELETE);
        check(SwingGuestSerialDisplay.editingCode("D home")==KeyEvent.VK_HOME);
        check(SwingGuestSerialDisplay.editingCode("D end")==KeyEvent.VK_END);
        check(SwingGuestSerialDisplay.editingCode("D pageup")==KeyEvent.VK_PAGE_UP);
        check(SwingGuestSerialDisplay.editingCode("D pagedown")==KeyEvent.VK_PAGE_DOWN);
        for (String bad : new String[]{"D", "D enter", "D Backspace", "D  delete", "D delete ", "D delete x", "D page", "D pageup 2", "D PageDown", "D pagedown "}) {
            try {
                SwingGuestSerialDisplay.editingCode(bad);
                throw new AssertionError("accepted an unrecognized editing command");
            } catch (IllegalArgumentException expected) {}
        }
        System.out.println("X11_EDIT_KEYS_EXACT_AND_NEGATIVE_FRAMING_OK");
        System.out.println("X11_CASE_TEXT_EXACT_KEY_SEQUENCE_AND_MODIFIER_RELEASE_OK");
    }
}
