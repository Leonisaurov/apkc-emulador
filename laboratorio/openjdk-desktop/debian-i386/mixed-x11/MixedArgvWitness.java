import java.awt.Color;
import java.awt.Dimension;
import java.util.Arrays;
import javax.swing.JFrame;
import javax.swing.JPanel;
import javax.swing.SwingUtilities;

public final class MixedArgvWitness {
    public static void main(String[] args) throws Exception {
        String[] expected = {"--open", " dos palabras ", "México🙂", "@archivo", "-Xmx2m", "", "final"};
        if (System.console() == null) throw new IllegalStateException("falta PTY");
        if (!Arrays.equals(expected, args))
            throw new IllegalStateException("argumentos alterados: " + Arrays.toString(args)
                + " (native.encoding=" + System.getProperty("native.encoding") + ")");
        long pid = ProcessHandle.current().pid();
        System.out.println("APKC_ARGV_PTY_PID=" + pid);
        if (!"mostrar".equals(System.console().readLine())) throw new IllegalStateException();
        SwingUtilities.invokeAndWait(() -> {
            JFrame frame = new JFrame("Argumentos y consola");
            JPanel surface = new JPanel();
            surface.setPreferredSize(new Dimension(240, 130));
            surface.setBackground(new Color(45, 202, 107));
            frame.setContentPane(surface);
            frame.pack();
            frame.setLocation(100, 100);
            frame.setVisible(true);
        });
        System.out.println("APKC_ARGV_GUI_PID=" + pid);
        if (!"cerrar".equals(System.console().readLine())) throw new IllegalStateException();
        System.out.println("APKC_ARGV_EXIT_PID=" + pid);
        System.exit(0);
    }
}
