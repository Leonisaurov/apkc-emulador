import java.awt.Color;
import java.io.IOException;
import java.awt.Dimension;
import java.awt.KeyboardFocusManager;
import java.awt.event.KeyEvent;
import java.lang.reflect.Method;
import java.nio.ByteBuffer;
import java.nio.ByteOrder;
import java.nio.channels.ByteChannel;
import java.nio.file.Path;
import javax.swing.JFrame;
import javax.swing.JPanel;
import javax.swing.SwingUtilities;

/** Authored local Xvfb fixture: two separately focused top-level peers. */
public final class TwoWindowFocusWitness {
    private static final String A="APKC test window A", B="APKC test window B";
    private static final JPanel[] panels=new JPanel[2];

    public static void main(String[] args) throws Exception {
        if (!":81".equals(System.getenv("DISPLAY")) ||
                !"/tmp/apkc-user/.Xauthority".equals(System.getenv("XAUTHORITY")))
            throw new IllegalStateException("not the isolated fixture display");
        SwingUtilities.invokeAndWait(() -> {
            show(A,0,70,75,new Color(32,58,143));
            show(B,1,350,95,new Color(150,55,37));
            KeyboardFocusManager.getCurrentKeyboardFocusManager().addKeyEventDispatcher(key -> {
                if(key.getID()!=KeyEvent.KEY_PRESSED)return false;
                try(var x=open()){
                    int owner=(int)call(x,"inputFocus",new Class<?>[0]);
                    String receiver=owner!=0&&within(x,owner,find(x,A))?"A":
                            owner!=0&&within(x,owner,find(x,B))?"B":"?";
                    String awt=SwingUtilities.getWindowAncestor(key.getComponent()) instanceof JFrame frame?
                            frame.getTitle():"?";
                    System.out.println("APKC_TWO_KEY "+receiver+" "+key.getKeyCode()+" "+owner+" "+awt);
                    if(receiver.equals("A")&&awt.equals(A)&&key.getKeyCode()==KeyEvent.VK_UP)
                        panels[0].setBackground(new Color(41,210,107));
                    if(receiver.equals("B")&&awt.equals(B)&&key.getKeyCode()==KeyEvent.VK_RIGHT)
                        panels[1].setBackground(new Color(191,39,154));
                }catch(Exception problem){problem.printStackTrace();}
                return false;
            });
        });
        try(var x=open()){
            int a=find(x,A), b=find(x,B);
            if(a==b)throw new IllegalStateException("overlapping native ids");
            var channel=socket(x);
            var clear=ByteBuffer.allocate(12).order(ByteOrder.LITTLE_ENDIAN)
                    .put((byte)42).put((byte)0).putShort((short)3).putInt(0).putInt(0).flip();
            while(clear.hasRemaining())channel.write(clear);
            if((int)call(x,"inputFocus",new Class<?>[0])!=0)throw new IllegalStateException("focus not None");
            System.out.println("APKC_TWO_NONE "+a+" "+b);
        }
    }

    private static void show(String title,int index,int x,int y,Color color){
        var frame=new JFrame(title);
        frame.setLocation(x,y);
        var panel=new JPanel();
        panels[index]=panel;
        panel.setPreferredSize(new Dimension(160,100));
        panel.setBackground(color);
        panel.setFocusable(true);
        panel.addMouseListener(new java.awt.event.MouseAdapter(){
            @Override public void mouseClicked(java.awt.event.MouseEvent e){
                new Thread(() -> {
                    try(var display=open()){
                        int target=find(display,title);
                        var text=new Class<?>[]{String.class};
                        int protocols=(int)call(display,"atom",text,"WM_PROTOCOLS");
                        int take=(int)call(display,"atom",text,"WM_TAKE_FOCUS");
                        int time=(int)call(display,"serverTime",new Class<?>[0]);
                        var three=new Class<?>[]{int.class,int.class,int.class};
                        if(time==0 || !(boolean)call(display,"advertisesTakeFocus",three,target,protocols,take))
                            throw new IllegalStateException("missing WM_TAKE_FOCUS capability");
                        call(display,"sendTakeFocus",
                                new Class<?>[]{int.class,int.class,int.class,int.class},target,protocols,take,time);
                        for(int i=0;i<40;i++){
                            int owner=(int)call(display,"inputFocus",new Class<?>[0]);
                            if(within(display,owner,target)){
                                System.out.println("APKC_TWO_SELECTED "+(index==0?"A":"B")+" "+owner);
                                return;
                            }
                            Thread.sleep(20);
                        }
                        throw new IllegalStateException("focus offer unconfirmed");
                    }catch(Exception problem){problem.printStackTrace();}
                },"fixture-select-window").start();
            }
        });
        frame.setContentPane(panel);
        frame.pack();
        frame.setVisible(true);
    }

    private static X11VisibleWindow open() throws Exception {
        return X11VisibleWindow.open(Path.of("/tmp/apkc-user/.Xauthority"),
                Path.of("/tmp/.X11-unix/X81"),640,480);
    }
    private static ByteChannel socket(X11VisibleWindow x) throws Exception {
        var field=X11VisibleWindow.class.getDeclaredField("socket");
        field.setAccessible(true);
        return (ByteChannel)field.get(x);
    }
    private static Object call(X11VisibleWindow x,String name,Class<?>[] types,Object... values) throws Exception {
        Method method=X11VisibleWindow.class.getDeclaredMethod(name,types);
        method.setAccessible(true); // Only the local, bundled fixture's own class.
        return method.invoke(x,values);
    }
    private static boolean within(X11VisibleWindow x,int owner,int target) throws Exception {
        return (boolean)call(x,"within",new Class<?>[]{int.class,int.class},owner,target);
    }
    private static int find(X11VisibleWindow x,String title) throws Exception {
        var rf=X11VisibleWindow.class.getDeclaredField("root");
        rf.setAccessible(true);
        call(x,"request",new Class<?>[]{int.class,int.class},15,rf.getInt(x));
        var channel=socket(x);
        ByteBuffer head=read(channel,32);
        int total=Short.toUnsignedInt(head.getShort(16));
        if(head.get(0)!=1||total!=head.getInt(4)||total>16)throw new IOException("invalid fixture root");
        var ids=read(channel,total*4);
        int hit=0;
        while(ids.hasRemaining()){
            int id=ids.getInt();
            if((boolean)call(x,"isPinnedMain",new Class<?>[]{int.class,String.class},id,title)){
                if(hit!=0)throw new IOException("ambiguous owned window");
                hit=id;
            }
        }
        if(hit==0)throw new IOException("fixture window not found");
        return hit;
    }
    private static ByteBuffer read(ByteChannel channel,int size) throws Exception {
        var bytes=ByteBuffer.allocate(size).order(ByteOrder.LITTLE_ENDIAN);
        while(bytes.hasRemaining())if(channel.read(bytes)<0)throw new IOException("X11 EOF");
        return bytes.flip();
    }
}
