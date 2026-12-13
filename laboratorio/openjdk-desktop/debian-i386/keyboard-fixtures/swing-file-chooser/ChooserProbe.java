import java.awt.*;
import java.io.IOException;
import java.nio.charset.StandardCharsets;
import java.nio.file.*;
import java.util.Arrays;
import javax.swing.*;

public final class ChooserProbe {
    private static final byte[] CONTENT = "APKC X11 local chooser\n".getBytes(StandardCharsets.US_ASCII);
    private JFrame window;
    private JPanel witness;
    private Path fixture;
    private int reads;
    public static void main(String[] args) {
        SwingUtilities.invokeLater(() -> {
            try { new ChooserProbe().open(); }
            catch (Exception e) { throw new IllegalStateException(e); }
        });
    }
    private void open() throws Exception {
        Path workspace = Files.createTempDirectory("apkc-file-chooser");
        Path subdirectory = Files.createDirectory(workspace.resolve("d"));
        fixture = Files.write(subdirectory.resolve("a-b.txt"), CONTENT);
        Files.write(workspace.resolve("other.txt"), new byte[]{12, 34});
        UIManager.setLookAndFeel(UIManager.getCrossPlatformLookAndFeelClassName());
        window = new JFrame("APKC Swing JFileChooser");
        window.setDefaultCloseOperation(WindowConstants.EXIT_ON_CLOSE);
        window.setBounds(30, 30, 580, 420);
        JPanel layout = new JPanel(null);
        layout.setBackground(new Color(238, 238, 238));
        JButton choose = new JButton("Choose guest file");
        choose.setBounds(36, 35, 165, 34);
        choose.addActionListener(event -> choose(workspace));
        layout.add(choose);
        witness = new JPanel();
        witness.setBounds(120, 315, 340, 60);
        witness.setBackground(new Color(34, 71, 193));
        layout.add(witness);
        window.setContentPane(layout);
        window.setVisible(true);
    }
    private void choose(Path workspace) {
        JFileChooser chooser = new JFileChooser(workspace.toFile());
        chooser.setDialogTitle("Choose a file in the guest");
        chooser.setFileSelectionMode(JFileChooser.FILES_ONLY);
        int result = chooser.showOpenDialog(window);
        if (result == JFileChooser.CANCEL_OPTION && reads == 0) {
            witness.setBackground(new Color(189, 107, 29));
            return;
        }
        try {
            if (result == JFileChooser.APPROVE_OPTION &&
                chooser.getSelectedFile().toPath().toRealPath().equals(fixture) && reads == 0 &&
                Files.size(fixture) == CONTENT.length &&
                Arrays.equals(Files.readAllBytes(fixture), CONTENT)) {
                reads++;
                witness.setBackground(new Color(37, 164, 79));
                return;
            }
        } catch (IOException | RuntimeException ignored) { /* witness remains failure */ }
        witness.setBackground(new Color(196, 35, 42));
    }
}
