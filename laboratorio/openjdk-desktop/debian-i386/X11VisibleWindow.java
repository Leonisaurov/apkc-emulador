import java.io.IOException;
import java.net.UnixDomainSocketAddress;
import java.nio.ByteBuffer;
import java.nio.ByteOrder;
import java.nio.channels.SocketChannel;
import java.nio.channels.ByteChannel;
import java.nio.file.Files;
import java.nio.file.Path;
import java.nio.charset.StandardCharsets;

/** Private guest Xvfb presentation probe and guarded opt-in focus. */
final class X11VisibleWindow implements AutoCloseable {
    private final ByteChannel socket;
    private final int root, screenWidth, screenHeight, resourceBase, resourceMask;

    private X11VisibleWindow(ByteChannel channel, int root, int screenWidth, int screenHeight, int resourceBase, int resourceMask) {
        this.socket = channel;
        this.root = root;
        this.screenWidth = screenWidth;
        this.screenHeight = screenHeight;
        this.resourceBase=resourceBase;
        this.resourceMask=resourceMask;
    }

    static X11VisibleWindow open(Path authority, Path display, int width, int height) throws IOException {
        byte[] name = "MIT-MAGIC-COOKIE-1".getBytes(StandardCharsets.US_ASCII);
        if (Files.size(authority) > 8192) throw new IOException("oversized Xauthority");
        ByteBuffer records = ByteBuffer.wrap(Files.readAllBytes(authority));
        byte[] cookie = null;
        String number = display.getFileName().toString().substring(1);
        while (records.remaining() >= 2) {
            records.getShort();
            field(records); // host on this private X socket
            byte[] displayNumber = field(records);
            byte[] kind = field(records);
            byte[] value = field(records);
            if (number.equals(new String(displayNumber, StandardCharsets.US_ASCII)) &&
                    java.util.Arrays.equals(kind, name) && value.length == 16) {
                cookie = value;
                break;
            }
        }
        if (cookie == null) throw new IOException("missing guest Xauthority cookie");
        SocketChannel ch = SocketChannel.open(UnixDomainSocketAddress.of(display));
        try {
            return handshake(ch, name, cookie, width, height);
        } catch (IOException | RuntimeException e) {
            ch.close();
            throw e;
        }
    }

    static X11VisibleWindow handshake(ByteChannel ch, byte[] name, byte[] cookie, int width, int height) throws IOException {
        ByteBuffer hello = little(48);
        hello.put((byte) 'l').put((byte) 0).putShort((short) 11).putShort((short) 0)
             .putShort((short) name.length).putShort((short) cookie.length).putShort((short) 0)
             .put(name).putShort((short) 0).put(cookie);
        write(ch, hello.flip());
        ByteBuffer prefix = read(ch, 8);
        if (prefix.get(0) != 1) throw new IOException("guest X11 authentication failed");
        ByteBuffer setup = read(ch, Short.toUnsignedInt(prefix.getShort(6)) * 4);
        if (setup.capacity() < 36 || setup.get(20) != 1) throw new IOException("unsupported Xvfb setup");
        int vendor = Short.toUnsignedInt(setup.getShort(16));
        int screenOffset = 32 + ((vendor + 3) & ~3) + 8 * Byte.toUnsignedInt(setup.get(21));
        // The fixed profile and authenticated Xvfb root must agree.
        // Setup roots contain a fixed 40-byte header; dimensions are CARD16.
        if (screenOffset + 40 > setup.capacity()) throw new IOException("truncated X11 screen");
        int rootWidth = Short.toUnsignedInt(setup.getShort(screenOffset + 20));
        int rootHeight = Short.toUnsignedInt(setup.getShort(screenOffset + 22));
        if (rootWidth != width || rootHeight != height)
            throw new IOException("unexpected X11 screen dimensions");
        return new X11VisibleWindow(ch,setup.getInt(screenOffset),rootWidth,rootHeight,setup.getInt(4),setup.getInt(8));
    }

    private static byte[] field(ByteBuffer in) throws IOException {
        if (in.remaining() < 2) throw new IOException("truncated Xauthority");
        int length = Short.toUnsignedInt(in.getShort());
        if (length > in.remaining()) throw new IOException("truncated Xauthority field");
        byte[] value = new byte[length];
        in.get(value);
        return value;
    }

    boolean hasMappedWindow(String pinnedTitle) throws IOException {
        return hasMappedWindow(root, pinnedTitle, pinnedTitle != null ? 3 : 0, new int[]{pinnedTitle != null ? 72 : 512}, 0, 0);
    }

    private boolean hasMappedWindow(int window, String pinnedTitle, int depth, int[] budget,
                                    int parentX, int parentY) throws IOException {
        request(15, window); // QueryTree
        ByteBuffer tree = read(socket, 32);
        if (tree.get(0) != 1) return false;
        int count = Short.toUnsignedInt(tree.getShort(16));
        if (count != tree.getInt(4) || count > 512) throw new IOException("unsupported X11 child count");
        ByteBuffer children = read(socket, count * 4);
        // JARs have no WM and still use direct root children. For the
        // pinned native fixture, walk bounded twm reparenting frames.
        while (children.hasRemaining()) {
            if (budget[0]-- <= 0) return false;
            int child = children.getInt();
            request(3, child); // GetWindowAttributes
            ByteBuffer attrs = read(socket, 32);
            if (attrs.get(0) == 0) continue; // child destroyed between requests
            if (attrs.get(0) != 1 || attrs.getInt(4) != 3) throw new IOException("bad X11 attributes");
            read(socket, 12);
            if (attrs.getShort(12) != 1 || attrs.get(26) != 2) continue; // InputOutput, IsViewable
            request(14, child); // GetGeometry relative to the parent
            ByteBuffer bounds = read(socket, 32);
            if (bounds.get(0) != 1 || bounds.getInt(4) != 0) continue;
            int x = parentX + bounds.getShort(12), y = parentY + bounds.getShort(14);
            int border = Short.toUnsignedInt(bounds.getShort(20));
            int width = Short.toUnsignedInt(bounds.getShort(16));
            int height = Short.toUnsignedInt(bounds.getShort(18));
            // Do not mistake toolkit focus/clipboard helper windows or a
            // fully off-screen mapped window for actual presentation.
            if (width <= 1 || height <= 1 || x >= screenWidth || y >= screenHeight || x + width <= 0 || y + height <= 0)
                continue;
            if (pinnedTitle == null || isPinnedMain(child, pinnedTitle)) return true;
            if (depth > 0 && budget[0] > 0 && hasMappedWindow(child, pinnedTitle, depth - 1, budget,
                    x + border, y + border)) return true;
        }
        return false;
    }

    private boolean isPinnedMain(int window, String title) throws IOException {
        // Core X11 GetProperty(WM_NAME=39, STRING=31). A twm decoration
        // isn't the client's window even if it is visible already.
        write(socket, little(24).put((byte) 20).put((byte) 0).putShort((short) 6)
              .putInt(window).putInt(39).putInt(31).putInt(0).putInt(16).flip());
        ByteBuffer reply = read(socket, 32);
        if (reply.get(0) == 0) return false;
        int words = reply.getInt(4);
        if (reply.get(0) != 1 || words < 0 || words > 16) throw new IOException("bad window name");
        ByteBuffer raw = read(socket, words * 4);
        byte[] expected = title.getBytes(StandardCharsets.US_ASCII);
        if (reply.get(1) != 8 || reply.getInt(8) != 31 || reply.getInt(12) != 0
                || reply.getInt(16) != expected.length || raw.remaining() < expected.length) return false;
        for (byte value : expected) if (raw.get() != value) return false;
        return true;
    }

    static final int FOCUS_REFUSED=0, FOCUS_ALREADY_OWNED=1, FOCUS_ACCEPTED=2;

    // The opt-in key is the only caller, on a dedicated private connection.
    // ICCCM clients (including OpenJDK) choose their own focus child/proxy.
    int prepareExplicitKey() throws IOException {
        if (!unowned(inputFocus())) return FOCUS_ALREADY_OWNED;
        int target;
        request(36); // GrabServer: no other client can change ownership/eligibility before the offer.
        try {
            if (!unowned(inputFocus())) return FOCUS_REFUSED;
            target=singleFocusCandidate();
            if(target==0)return FOCUS_REFUSED;
            int protocols=atom("WM_PROTOCOLS"), takeFocus=atom("WM_TAKE_FOCUS");
            if(protocols==0 || takeFocus==0 || !advertisesTakeFocus(target,protocols,takeFocus))
                return FOCUS_REFUSED;
            int time=serverTime();
            if(time==0)return FOCUS_REFUSED;
            sendTakeFocus(target,protocols,takeFocus,time);
        } finally {
            request(37); // The app needs its own connection to accept the focus offer.
        }
        final long end=System.nanoTime()+400_000_000L;
        do {
            int focus=inputFocus();
            if(!unowned(focus))return within(focus,target)?FOCUS_ACCEPTED:FOCUS_REFUSED;
            try{Thread.sleep(20);}catch(InterruptedException stop){
                Thread.currentThread().interrupt();
                return FOCUS_REFUSED;
            }
        } while(System.nanoTime()<end);
        return FOCUS_REFUSED;
    }

    private boolean advertisesTakeFocus(int target,int protocols,int takeFocus)throws IOException {
        ByteBuffer property=property(target,protocols,16);
        int items=property.getInt(16);
        if(property.getInt(8)!=4 || property.get(1)!=32 || property.getInt(12)!=0 ||
           items<1 || items>16 || property.getInt(4)!=items)return false;
        ByteBuffer data=read(socket,items*4);
        while(data.hasRemaining())if(data.getInt()==takeFocus)return true;
        return false;
    }

    private int serverTime() throws IOException {
        // An unmapped, disposable InputOnly window owned by this connection gives
        // the server's actual clock via PropertyNotify without mutating the app.
        if(resourceBase==0 || resourceMask==0 || (resourceBase&resourceMask)!=0)
            throw new IOException("invalid private X11 resource range");
        int helper=resourceBase|Integer.lowestOneBit(resourceMask);
        write(socket,little(36).put((byte)1).put((byte)0).putShort((short)9).putInt(helper)
                .putInt(root).putShort((short)0).putShort((short)0).putShort((short)1).putShort((short)1)
                .putShort((short)0).putShort((short)2).putInt(0)
                .putInt(1<<11).putInt(1<<22).flip());
        write(socket,little(28).put((byte)18).put((byte)0).putShort((short)7).putInt(helper)
                .putInt(31).putInt(31).put((byte)8).put((byte)0).putShort((short)0)
                .putInt(1).putInt(0).flip());  // one-byte STRING property with padding
        ByteBuffer event=read(socket,32);
        if(event.get(0)!=28 || event.getInt(4)!=helper || event.getInt(8)!=31 || event.get(16)!=0)
            throw new IOException("bad private X11 clock event");
        // Leave this single helper to the dedicated connection's close. Explicit
        // destruction may queue a PropertyNotify(Delete) ahead of a focus reply.
        return event.getInt(12);
    }

    private void sendTakeFocus(int window,int protocols,int takeFocus,int time)throws IOException {
        write(socket,little(44).put((byte)25).put((byte)0).putShort((short)11)
                .putInt(window).putInt(0)  // SendEvent directly to window's owner, no propagation.
                .put((byte)33).put((byte)32).putShort((short)0).putInt(window).putInt(protocols)
                .putInt(takeFocus).putInt(time).putInt(0).putInt(0).putInt(0).flip());
    }

    private boolean within(int focus,int target)throws IOException {
        for(int limit=0;limit<8 && !unowned(focus) && focus!=root;limit++){
            if(focus==target)return true;
            request(15,focus);
            ByteBuffer tree=read(socket,32);
            int count=Short.toUnsignedInt(tree.getShort(16));
            if(tree.get(0)!=1 || tree.getInt(8)!=root || count!=tree.getInt(4) || count>64)return false;
            read(socket,count*4);
            int parent=tree.getInt(12);
            if(parent==focus)return false;
            focus=parent;
        }
        return focus==target;
    }

    private static boolean unowned(int focus) {return focus == 0 || focus == 1;}

    private int inputFocus() throws IOException {
        request(43); // GetInputFocus
        return fixedReply().getInt(8);
    }

    private int singleFocusCandidate() throws IOException {
        request(15, root);
        ByteBuffer tree=read(socket,32);
        if (tree.get(0)!=1) throw new IOException("bad focus QueryTree");
        int count=Short.toUnsignedInt(tree.getShort(16));
        if (count!=tree.getInt(4) || count>16) return 0; // bound the server grab
        ByteBuffer children=read(socket,count*4);
        int possible=0;
        boolean override=false, inside=false;
        while(children.hasRemaining()){
            int child=children.getInt();
            request(3,child);
            ByteBuffer attrs=read(socket,32);
            if (attrs.get(0)!=1 || attrs.getInt(4)!=3) throw new IOException("bad focus window attributes");
            read(socket,12);
            if(attrs.getShort(12)!=1 || attrs.get(26)!=2)continue;
            request(14,child);
            ByteBuffer bounds=fixedReply();
            int x=bounds.getShort(12), y=bounds.getShort(14);
            int w=Short.toUnsignedInt(bounds.getShort(16)), h=Short.toUnsignedInt(bounds.getShort(18));
            if(w<=1 || h<=1)continue; // Toolkit focus and clipboard helpers.
            if(possible!=0)return 0;  // Also count off-screen or override-redirect windows as ambiguity.
            possible=child;
            override=attrs.get(27)!=0;
            inside=x<screenWidth && y<screenHeight && x+w>0 && y+h>0;
        }
        if(possible==0 || override || !inside)return 0;
        if(property(possible,68,0).getInt(8)!=0)return 0; // WM_TRANSIENT_FOR (e.g. dialogs)
        int wmType=atom("_NET_WM_WINDOW_TYPE");
        if(wmType==0)return possible;
        ByteBuffer type=property(possible,wmType,1);
        if(type.getInt(8)==0)return possible; // Conventional top-level with no EWMH type.
        if(type.getInt(8)!=4 || type.get(1)!=32 || type.getInt(12)!=0 ||
           type.getInt(16)!=1 || type.getInt(4)!=1)return 0;
        int declared=read(socket,4).getInt(0);
        return declared!=0 && declared==atom("_NET_WM_WINDOW_TYPE_NORMAL")?possible:0;
    }

    private int atom(String atom) throws IOException {
        byte[] name=atom.getBytes(StandardCharsets.US_ASCII);
        write(socket,little(8+((name.length+3)&~3)).put((byte)16).put((byte)1)
             .putShort((short)(2+(name.length+3)/4)).putShort((short)name.length)
             .putShort((short)0).put(name).rewind()); // InternAtom, only if already present.
        return fixedReply().getInt(8);
    }

    private ByteBuffer property(int window,int property,int words) throws IOException {
        write(socket,little(24).put((byte)20).put((byte)0).putShort((short)6)
             .putInt(window).putInt(property).putInt(0).putInt(0).putInt(words).flip());
        ByteBuffer reply=read(socket,32);
        if(reply.get(0)!=1 || reply.getInt(4)<0 || reply.getInt(4)>words)
            throw new IOException("bad focus property");
        return reply;
    }

    private ByteBuffer fixedReply() throws IOException {
        ByteBuffer reply=read(socket,32);
        if(reply.get(0)!=1 || reply.getInt(4)!=0)throw new IOException("bad fixed X11 reply");
        return reply;
    }

    private void request(int op) throws IOException {
        write(socket,little(4).put((byte)op).put((byte)0).putShort((short)1).flip());
    }

    private void request(int op, int id) throws IOException {
        write(socket, little(8).put((byte) op).put((byte) 0).putShort((short) 2).putInt(id).flip());
    }
    private static ByteBuffer little(int n) { return ByteBuffer.allocate(n).order(ByteOrder.LITTLE_ENDIAN); }
    private static ByteBuffer read(ByteChannel ch, int n) throws IOException {
        ByteBuffer out = little(n);
        while (out.hasRemaining()) if (ch.read(out) < 0) throw new IOException("closed X11 socket");
        return out.flip();
    }
    private static void write(ByteChannel ch, ByteBuffer b) throws IOException {
        while (b.hasRemaining()) ch.write(b);
    }
    @Override public void close() throws IOException { socket.close(); }
}
