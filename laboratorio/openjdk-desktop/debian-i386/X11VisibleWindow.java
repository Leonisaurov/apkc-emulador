import java.io.IOException;
import java.net.UnixDomainSocketAddress;
import java.nio.ByteBuffer;
import java.nio.ByteOrder;
import java.nio.channels.SocketChannel;
import java.nio.channels.ByteChannel;
import java.nio.file.Files;
import java.nio.file.Path;
import java.nio.charset.StandardCharsets;

/** Minimal read-only probe of mapped input/output windows on the private guest Xvfb. */
final class X11VisibleWindow implements AutoCloseable {
    private final ByteChannel socket;
    private final int root, screenWidth, screenHeight;

    private X11VisibleWindow(ByteChannel channel, int root, int screenWidth, int screenHeight) {
        this.socket = channel;
        this.root = root;
        this.screenWidth = screenWidth;
        this.screenHeight = screenHeight;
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
        return new X11VisibleWindow(ch, setup.getInt(screenOffset), rootWidth, rootHeight);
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
