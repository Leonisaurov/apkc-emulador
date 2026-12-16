import java.io.ByteArrayInputStream;
import java.io.IOException;
import java.nio.ByteBuffer;
import java.nio.channels.SeekableByteChannel;
import java.nio.file.Files;
import java.nio.file.LinkOption;
import java.nio.file.Path;
import java.nio.file.StandardOpenOption;
import java.util.Set;
import javax.imageio.ImageIO;
import javax.imageio.stream.MemoryCacheImageInputStream;

/** Reads only the fixed test output in the guest UID's disposable home. */
public final class GifWitness {
    private static final Path GIF = Path.of("/tmp/apkc-user/movie.gif");
    private static final int MAX_SIZE = 262144;

    public static void main(String[] args) throws Exception {
        if (Files.exists(GIF, LinkOption.NOFOLLOW_LINKS)) throw new IOException("stale witness input");
        System.out.println("APKC_PALENQUE_PRIVATE_TARGET_ABSENT_AT_START");
        for (int attempt = 0; attempt < 390; attempt++) {
            try {
                byte[] gif = read();
                if (gif != null && verify(gif)) return;
            } catch (IOException ignored) {
                // The exporter may be between blocks. Never report incomplete frames.
            }
            Thread.sleep(1000);
        }
        throw new IOException("no verified GIF");
    }

    private static byte[] read() throws IOException {
        if (!Files.isRegularFile(GIF, LinkOption.NOFOLLOW_LINKS)) return null;
        try (SeekableByteChannel c = Files.newByteChannel(GIF, Set.of(StandardOpenOption.READ, LinkOption.NOFOLLOW_LINKS))) {
            long size = c.size();
            if (size < 13 || size > MAX_SIZE) return null;
            byte[] content = new byte[(int)size];
            ByteBuffer b = ByteBuffer.wrap(content);
            while (b.hasRemaining()) if (c.read(b) < 0) return null;
            return c.size() == size ? content : null;
        }
    }

    private static boolean verify(byte[] gif) throws IOException {
        if (gif[0]!='G'||gif[1]!='I'||gif[2]!='F'||gif[3]!='8'||gif[4]!='9'||gif[5]!='a'||gif[gif.length-1]!=0x3b)
            return false;
        int w=(gif[6]&255)|((gif[7]&255)<<8),h=(gif[8]&255)|((gif[9]&255)<<8);
        if (w!=128||h!=128) return false;
        var readers = ImageIO.getImageReadersByFormatName("gif");
        var reader = readers.next();
        try(var source = new MemoryCacheImageInputStream(new ByteArrayInputStream(gif))){
            reader.setInput(source);
            int frames = reader.getNumImages(true);
            if(frames<2||frames>16)return false;
            int[] first = null;
            boolean distinct = false;
            for(int i=0;i<frames;i++){
                if(reader.getWidth(i)!=w||reader.getHeight(i)!=h)return false;
                int[] rgb = reader.read(i).getRGB(0,0,w,h,null,0,w);
                if(i==0)first=rgb;
                else distinct|=!java.util.Arrays.equals(first,rgb);
            }
            if(!distinct)return false;
            System.out.println("APKC_PALENQUE_GUEST_PRIVATE_GIF89A_OK "+w+" "+h+" "+frames+" "+gif.length);
            return true;
        }finally{reader.dispose();}
    }
}
