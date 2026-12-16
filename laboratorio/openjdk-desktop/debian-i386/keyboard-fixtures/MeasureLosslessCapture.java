import java.awt.image.BufferedImage;
import java.io.ByteArrayInputStream;
import java.io.ByteArrayOutputStream;
import java.io.File;
import java.lang.management.ManagementFactory;
import java.util.Arrays;
import javax.imageio.IIOImage;
import javax.imageio.ImageIO;
import javax.imageio.ImageWriteParam;
import javax.imageio.ImageWriter;
import javax.imageio.stream.MemoryCacheImageOutputStream;

/** Host-only comparison of PNG writer settings, using captures already obtained from the guest. */
public final class MeasureLosslessCapture {
    private static final int CAP = 140_000;
    private static final int RUNS = 7;
    private static byte[] png(BufferedImage input, float quality) throws Exception {
        ByteArrayOutputStream bytes = new ByteArrayOutputStream();
        if (quality < 0) {
            if (!ImageIO.write(input, "png", bytes)) throw new IllegalStateException("no PNG writer");
        } else {
            ImageWriter writer = ImageIO.getImageWritersByFormatName("png").next();
            try (MemoryCacheImageOutputStream out = new MemoryCacheImageOutputStream(bytes)) {
                writer.setOutput(out);
                ImageWriteParam params = writer.getDefaultWriteParam();
                params.setCompressionMode(ImageWriteParam.MODE_EXPLICIT);
                params.setCompressionType("Deflate");
                params.setCompressionQuality(quality);
                writer.write(null, new IIOImage(input, null, null), params);
            } finally {
                writer.dispose();
            }
        }
        return bytes.toByteArray();
    }
    public static void main(String[] args) throws Exception {
        var clock = ManagementFactory.getThreadMXBean();
        if (!clock.isCurrentThreadCpuTimeSupported()) throw new IllegalStateException("no monotonic CPU measurement");
        if (!clock.isThreadCpuTimeEnabled()) clock.setThreadCpuTimeEnabled(true);
        ImageIO.setUseCache(false);
        for (String file : args) {
            BufferedImage image = ImageIO.read(new File(file));
            if (image == null || image.getWidth() != 640 || (image.getHeight() != 480 && image.getHeight() != 481))
                throw new IllegalArgumentException("expected real 640×480 capture");
            // Browser screenshots round the element outline to 481 rows.
            // Restrict this host proxy to its first 480 rows, without scaling.
            // The guest itself already produces opaque 640×480 Robot frames.
            BufferedImage input = new BufferedImage(640, 480, BufferedImage.TYPE_INT_RGB);
            var canvas = input.createGraphics();
            try {
                if (!canvas.drawImage(image, 0, 0, null)) throw new IllegalStateException("incomplete decode");
            } finally {
                canvas.dispose();
            }
            int[] sample = input.getRGB(0, 0, 640, 480, null, 0, 640);
            for (float q : new float[]{-1f, 0.25f, 0.5f, 0.75f, 0.9f, 1f}) {
                png(input, q);
                long[] times = new long[RUNS];
                byte[] bytes = null;
                for (int i = 0; i < RUNS; i++) {
                    long started = clock.getCurrentThreadCpuTime();
                    bytes = png(input, q);
                    times[i] = clock.getCurrentThreadCpuTime() - started;
                }
                BufferedImage parsed = ImageIO.read(new ByteArrayInputStream(bytes));
                if (!Arrays.equals(sample, parsed.getRGB(0, 0, 640, 480, null, 0, 640)))
                    throw new AssertionError("pixel fidelity");
                Arrays.sort(times);
                System.out.printf("%s q=%s bytes=%d uartBase64=%d withinCap=%b cpuMedianMs=%.3f%n",
                        new File(file).getName(), q < 0 ? "default" : Float.toString(q), bytes.length,
                        4*((bytes.length+2)/3), bytes.length <= CAP, times[RUNS/2]/1_000_000.0);
            }
        }
    }
}
