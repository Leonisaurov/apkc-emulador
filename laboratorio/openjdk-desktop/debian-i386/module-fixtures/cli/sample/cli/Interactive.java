package sample.cli;
public final class Interactive {
    public static void main(String[] args) {
        var module = Interactive.class.getModule();
        if (!module.isNamed() || ModuleLayer.boot().findModule("example.commandline").orElseThrow() != module)
            System.exit(3);
        var console = System.console();
        if (console == null) System.exit(4);
        String value = console.readLine("JPMS> ");
        if (value == null) System.exit(5);
        System.out.println("example.commandline  "+value);
    }
}
