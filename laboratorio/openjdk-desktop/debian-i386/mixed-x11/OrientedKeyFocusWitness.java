import java.awt.Color;
import java.awt.Dimension;
import java.awt.KeyboardFocusManager;
import java.awt.event.KeyEvent;
import java.nio.ByteBuffer;
import java.nio.ByteOrder;
import java.nio.channels.ByteChannel;
import java.nio.file.Path;
import javax.swing.JFrame;
import javax.swing.JPanel;
import javax.swing.SwingUtilities;

public final class OrientedKeyFocusWitness {
    public static void main(String[] args) throws Exception {
        SwingUtilities.invokeAndWait(() -> {
            JFrame frame = new JFrame("Explicit key focus witness");
            frame.setLocation(70,75);
            JPanel body = new JPanel();
            body.setFocusable(true);
            body.setPreferredSize(new Dimension(180,100));
            body.setBackground(new Color(33,67,171));
            frame.setContentPane(body);
            frame.pack();
            KeyboardFocusManager.getCurrentKeyboardFocusManager().addKeyEventDispatcher(key -> {
                if(key.getID()!=KeyEvent.KEY_PRESSED)return false;
                System.out.println("APKC_AWT_EXPLICIT_FOCUS_KEY " + key.getKeyCode());
                if(key.getKeyCode()==KeyEvent.VK_UP){
                    try {
                        int owner=fixtureFocus(false);
                        if(Integer.compareUnsigned(owner,1)<=0)throw new IllegalStateException("no X11 focus owner");
                        System.out.println("APKC_AWT_EXPLICIT_FOCUS_NATIVE_OWNER "+Integer.toUnsignedString(owner));
                        body.setBackground(new Color(47,210,114));
                    } catch (Exception problem) {
                        throw new IllegalStateException("focus query failed",problem);
                    }
                }
                return false;
            });
            frame.addWindowFocusListener(new java.awt.event.WindowAdapter() {
                @Override public void windowGainedFocus(java.awt.event.WindowEvent event) {
                    System.out.println("APKC_AWT_EXPLICIT_WINDOW_GAINED_FOCUS");
                }
            });
            frame.setVisible(true);
            System.out.println("APKC_AWT_EXPLICIT_FOCUS_READY");
        });
        Thread.sleep(750);
        if(fixtureFocus(true)!=0)throw new IllegalStateException("focus reset unconfirmed");
        System.out.println("APKC_AWT_EXPLICIT_FIXTURE_CONFIRMED_NONE");
    }

    // This control runs only in the disposable authored app, not the bridge
    // or an original third-party JAR. Leave the opt-in test with known X11 None.
    private static int fixtureFocus(boolean reset) throws Exception {
        if (!":81".equals(System.getenv("DISPLAY")) ||
            !"/tmp/apkc-user/.Xauthority".equals(System.getenv("XAUTHORITY")))
            throw new IllegalStateException("not the local private fixture display");
        try (var x11=X11VisibleWindow.open(Path.of("/tmp/apkc-user/.Xauthority"),
                Path.of("/tmp/.X11-unix/X81"),640,480)) {
            var field=X11VisibleWindow.class.getDeclaredField("socket");
            field.setAccessible(true); // Own test archive, no JDK platform internals.
            var channel=(ByteChannel)field.get(x11);
            var commands=ByteBuffer.allocate(16).order(ByteOrder.LITTLE_ENDIAN);
            if(reset)commands.put((byte)42).put((byte)0).putShort((short)3).putInt(0).putInt(0);
            commands.put((byte)43).put((byte)0).putShort((short)1).flip();
            while(commands.hasRemaining())channel.write(commands);
            var reply=ByteBuffer.allocate(32).order(ByteOrder.LITTLE_ENDIAN);
            while(reply.hasRemaining())if(channel.read(reply)<0)throw new IllegalStateException("X11 EOF");
            if(reply.get(0)!=1)throw new IllegalStateException("focus reply invalid");
            return reply.getInt(8);
        }
    }
}
