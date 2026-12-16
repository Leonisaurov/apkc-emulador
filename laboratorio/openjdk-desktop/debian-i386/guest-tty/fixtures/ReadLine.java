import java.nio.charset.StandardCharsets;
public final class ReadLine {
    public static void main(String[] args) {
        var console = System.console();
        if (console == null) System.exit(10);
        System.out.println("READY-CONSOLA");
        String name = console.readLine("Nombre: ");
        if (name == null) System.exit(12);
        System.out.writeBytes(("Hola, "+name+"\n").getBytes(StandardCharsets.UTF_8));
    }
}
