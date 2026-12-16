import java.awt.image.BufferedImage;
import java.io.ByteArrayOutputStream;
import java.util.Base64;
import java.util.Random;
import javax.imageio.ImageIO;

/** Gives reproducible byte limits, not guest timing, for the full-root converter. */
public class SwingGuestCaptureBudgetHarness {
    private static int bytes(String sample) {
        return Base64.getDecoder().decode(sample.substring(sample.lastIndexOf(' ')+1)).length;
    }
    public static void main(String[] args) throws Exception {
        for (int[] size : new int[][] {{640,480},{800,600},{1024,768}}) {
            int w=size[0],h=size[1];
            var capture=new SwingGuestSerialDisplay.ReusableCapture(w,h);
            var frame=new BufferedImage(w,h,BufferedImage.TYPE_INT_RGB);
            int plain=bytes(capture.sample(frame,0));
            if(!capture.sample(frame,1).equals("SWING_FRAME_SAME 1"))throw new AssertionError("flat reuse");
            var random=new Random(12);
            // Same noisy area on every screen; mostly plain background.
            for(int y=0;y<220;y++)for(int x=0;x<220;x++)frame.setRGB(x,y,random.nextInt(0x1000000));
            var png=new ByteArrayOutputStream();
            if(!ImageIO.write(frame,"png",png)||png.size()<=140_000)throw new AssertionError("dense fixture size");
            try {
                capture.sample(frame,1);
                throw new AssertionError("over-budget frame unexpectedly escaped");
            }catch(IllegalArgumentException expected) {
                if(!"invalid screenshot".equals(expected.getMessage()))throw expected;
            }
            // Encoder failure must not advance cache IDs or replace safe bytes.
            var prior=new BufferedImage(w,h,BufferedImage.TYPE_INT_RGB);
            if(!capture.sample(prior,1).equals("SWING_FRAME_SAME 1"))throw new AssertionError("previous frame lost");
            System.out.printf("%dx%d plain=%d dense-220x220=%d bytes cap=140000%n",w,h,plain,png.size());
        }
    }
}
