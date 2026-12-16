import java.awt.EventQueue;
import java.io.IOException;
import java.net.UnixDomainSocketAddress;
import java.nio.*;
import java.nio.channels.SocketChannel;
import java.nio.charset.StandardCharsets;
import java.nio.file.*;
import java.util.Arrays;
import java.util.concurrent.atomic.AtomicInteger;
import java.util.concurrent.atomic.AtomicReference;
import java.util.concurrent.atomic.AtomicLong;

/** Fixture-only probe; reports categories, never names, stack frames or file contents. */
public final class AwtHeartbeat {
    private static final int[] COLORS={0x2c3caf,0x16a06e,0xe87521,0x964ac7,0xb8223c,0x559ca6};
    private static final AtomicReference<Thread> edt=new AtomicReference<>();
    private static final AtomicLong acknowledged=new AtomicLong();
    private static final AtomicInteger pending=new AtomicInteger();
    private static volatile boolean calibrated;

    public static void main(String[] args) throws Exception {
        // Positive control on the same Swing queue, before opening the app.
        EventQueue.invokeAndWait(()->{
            acknowledge();
            calibrated=EventQueue.isDispatchThread();
        });
        if(!calibrated)throw new IllegalStateException("missing Swing calibration");
        Thread watch=new Thread(AwtHeartbeat::watch,"fixture-awt-watch");
        watch.setDaemon(true);
        watch.start();
        CharMap4.main(new String[0]);
    }

    private static void acknowledge(){
        edt.set(Thread.currentThread());
        acknowledged.set(System.nanoTime());
        pending.set(0);
    }

    private static Thread reacquire(){
        Thread registered=edt.get();
        if(registered!=null&&registered.isAlive())return registered;
        if(registered!=null&&edt.compareAndSet(registered,null)){
            pending.set(0);
            acknowledged.set(0);
        }
        // If the queue was recreated, the next acknowledgement pins its exact
        // Thread. The bounded fallback can classify an already busy queue.
        Thread[] group=new Thread[128];
        int count=Thread.enumerate(group);
        for(int i=0;i<count;i++){
            Thread t=group[i];
            if(t.isAlive()&&t.getName().startsWith("AWT-EventQueue-"))return t;
        }
        return null;
    }

    private static int category(Thread thread,boolean recent){
        if(thread==null||!thread.isAlive())return 0;
        if(recent)return 1;
        boolean font=false,paint=false;
        for(StackTraceElement frame:thread.getStackTrace()){
            String c=frame.getClassName();
            font |= c.startsWith("sun.font.") || c.equals("java.awt.Font");
            paint |= frame.getMethodName().equals("paintComponent") || c.equals("javax.swing.RepaintManager");
        }
        if(thread.getState()==Thread.State.RUNNABLE && paint)return font?2:3;
        return thread.getState()==Thread.State.BLOCKED || thread.getState()==Thread.State.WAITING ||
            thread.getState()==Thread.State.TIMED_WAITING ? 4:5;
    }

    private static void watch(){
        try(Badge status=new Badge(15);Badge check=new Badge(43)){
            check.color(0x16a06e);
            int shown=-1;
            for(int i=0;i<180;i++){
                Thread.sleep(1000);
                Thread t=reacquire();
                if(pending.compareAndSet(0,1))EventQueue.invokeLater(AwtHeartbeat::acknowledge);
                long tick=acknowledged.get();
                int next=category(t,calibrated&&tick!=0&&System.nanoTime()-tick<2_500_000_000L);
                if(next!=shown){status.color(COLORS[next]);shown=next;}
            }
        } catch (Exception e) {
            // App stdout remains private, and this failure does not change application behavior.
            System.err.println("AWT fixture heartbeat unavailable: "+e.getClass().getSimpleName());
        }
    }

    /** Writes one tiny independent window on the same existing guest Xvfb. */
    private static final class Badge implements AutoCloseable {
        private final SocketChannel ch;
        private final int root,id,y;
        private boolean mapped;
        private static final Path SOCKET=Path.of("/tmp/.X11-unix/X81");
        private static final Path AUTH=Path.of("/tmp/apkc-user/.Xauthority");

        Badge(int y) throws IOException {
            this.y=y;
            if(!":81".equals(System.getenv("DISPLAY"))||!AUTH.toString().equals(System.getenv("XAUTHORITY"))||
                Files.size(AUTH)>8192)throw new IOException("unexpected private display");
            byte[] mime="MIT-MAGIC-COOKIE-1".getBytes(StandardCharsets.US_ASCII);
            ByteBuffer data=ByteBuffer.wrap(Files.readAllBytes(AUTH));
            byte[] cookie=null;
            while(data.remaining()>=2){
                data.getShort();field(data);byte[] display=field(data),name=field(data),bytes=field(data);
                if(Arrays.equals(display,new byte[]{'8','1'})&&Arrays.equals(name,mime)&&bytes.length==16){
                    cookie=bytes;break;
                }
            }
            if(cookie==null)throw new IOException("private display unavailable");
            ch=SocketChannel.open(UnixDomainSocketAddress.of(SOCKET));
            try {
                put(little(48).put((byte)'l').put((byte)0).putShort((short)11).putShort((short)0)
                    .putShort((short)mime.length).putShort((short)cookie.length)
                    .putShort((short)0).put(mime).putShort((short)0).put(cookie));
                ByteBuffer prefix=get(8);
                int bytes=Short.toUnsignedInt(prefix.getShort(6))*4;
                if(prefix.get(0)!=1||bytes>65536||bytes<36)throw new IOException("unexpected setup");
                ByteBuffer setup=get(bytes);
                int vendor=Short.toUnsignedInt(setup.getShort(16));
                int where=32+((vendor+3)&~3)+8*Byte.toUnsignedInt(setup.get(21));
                if(setup.get(20)!=1||where+40>bytes)throw new IOException("unexpected screen");
                root=setup.getInt(where);
                id=setup.getInt(4);
                if(Short.toUnsignedInt(setup.getShort(where+20))!=800 ||
                    Short.toUnsignedInt(setup.getShort(where+22))!=600)throw new IOException("expected 800 x 600");
            } catch(IOException|RuntimeException e) { ch.close(); throw e; }
        }

        private static byte[] field(ByteBuffer data) throws IOException {
            if(data.remaining()<2)throw new IOException("short auth field");
            int n=Short.toUnsignedInt(data.getShort());
            if(n>data.remaining())throw new IOException("truncated auth field");
            byte[] out=new byte[n];data.get(out);return out;
        }
        private static ByteBuffer little(int n){return ByteBuffer.allocate(n).order(ByteOrder.LITTLE_ENDIAN);}
        private void put(ByteBuffer b) throws IOException {b.flip();while(b.hasRemaining())ch.write(b);}
        private ByteBuffer get(int n) throws IOException {
            ByteBuffer b=little(n);while(b.hasRemaining())if(ch.read(b)<0)throw new IOException("closed display");return b.flip();
        }
        void color(int rgb) throws IOException {
            if(!mapped){
                put(little(36).put((byte)1).put((byte)0).putShort((short)9).putInt(id).putInt(root)
                    .putShort((short)760).putShort((short)y).putShort((short)28).putShort((short)24)
                    .putShort((short)0).putShort((short)1).putInt(0).putInt(2).putInt(rgb));
                put(little(8).put((byte)8).put((byte)0).putShort((short)2).putInt(id));
                mapped=true;
            } else {
                put(little(16).put((byte)2).put((byte)0).putShort((short)4).putInt(id).putInt(2).putInt(rgb));
                put(little(16).put((byte)61).put((byte)0).putShort((short)4).putInt(id).putLong(0));
            }
        }
        public void close() throws IOException {ch.close();}
    }
}
