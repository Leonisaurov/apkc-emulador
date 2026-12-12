public final class TerminalCursorKeys {
    private static final String ESC = "\033";

    private static void phase(int number, String mode, String expected) throws Exception {
        System.out.print(ESC + "[2J" + ESC + "[H" + mode + "CURSOR-PHASE-" + number);
        System.out.flush();
        for (int i = 0; i < expected.length(); i++) {
            int value = System.in.read();
            if (value != expected.charAt(i)) {
                System.out.print("\r\nCURSOR-BYTE-MISMATCH:" + number + ":" + i + ":" + value);
                System.out.flush();
                System.exit(7);
            }
        }
    }

    public static void main(String[] args) throws Exception {
        phase(1, ESC + "[?1h", ESC + "OA" + ESC + "OD" + ESC + "OH\n");
        phase(2, ESC + "[?1l", ESC + "[B" + ESC + "[C" + ESC + "[F\n");
        phase(3, ESC + "[?1h" + ESC + "c", ESC + "[A\n");
        System.out.print("\r\nCURSOR-EXACT-BYTES-OK");
        System.out.flush();
    }
}
