package apkc.terminal.proof;

/** Selects the CLI entrypoint from the unchanged official BeanShell library. */
public final class BeanShellCli {
    private BeanShellCli() {}
    public static void main(String[] args) throws Exception {
        if (args.length != 0) throw new IllegalArgumentException("This receipt accepts no arguments");
        bsh.Interpreter.main(args);
    }
}
