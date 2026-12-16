import java.util.zip.ZipFile;
import java.awt.image.BufferedImage;
import java.io.ByteArrayOutputStream;
import javax.imageio.ImageIO;
public class EstimateBackgroundCap {
    public static void main(String[] arguments) throws Exception {
        try(var jar=new ZipFile(arguments[0])) {
            var row=jar.getEntry("assets/background.png");
            if(row==null||row.getSize()<1||row.getSize()>1_048_576)throw new IllegalArgumentException();
            try(var bytes=jar.getInputStream(row)) {
                var bg=ImageIO.read(bytes);
                if(bg==null||bg.getWidth()>4096||bg.getHeight()>4096)throw new IllegalArgumentException();
                var canvas=new BufferedImage(640,480,BufferedImage.TYPE_INT_RGB);
                var g=canvas.createGraphics();
                g.drawImage(bg,-30,-60,700,600,null);g.dispose();
                var out=new ByteArrayOutputStream();ImageIO.write(canvas,"png",out);
                System.out.printf("HOST_APPROX_BACKGROUND asset=%dx%d capture=640x480 png=%d cap=140000%n",
                bg.getWidth(),bg.getHeight(),out.size());
            }
        }
    }
}
