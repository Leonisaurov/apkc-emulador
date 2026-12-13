public final class TerminalInsertMode {
    private static final String ESC = "\033";
    private static void phase(int n, String test) throws Exception {
        System.out.print(ESC + "c" + ESC + "[2J" + ESC + "[H" + test + ESC + "[3;1H" + "IRM-PHASE-" + n);
        System.out.flush();
        if (System.in.read() != '\n') throw new IllegalStateException("expected one explicit Enter");
    }
    public static void main(String[] args) throws Exception {
        if (System.console() == null) throw new IllegalStateException("expected real terminal");
        phase(1, "abcdef" + ESC + "[1;3H" + ESC + "[4hXY");
        phase(2, "abcdef" + ESC + "[1;3H" + ESC + "[4hXY" + ESC + "[4lZ");
        phase(3, ESC + "[4h" + ESC + "c" + "abcdef" + ESC + "[1;3HXY");
        System.out.println("\r\nIRM-LIVE-DONE");
    }
}
