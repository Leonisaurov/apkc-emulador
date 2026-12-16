import java.awt.Color;
import java.awt.Component;
import java.awt.Container;
import java.awt.Window;
import java.nio.file.Files;
import java.nio.file.Path;
import java.nio.file.StandardOpenOption;
import java.util.Vector;
import javax.swing.JPanel;
import javax.swing.JWindow;
import javax.swing.SwingUtilities;
import javax.swing.Timer;
import jplot.DataArray;
import jplot.Graph;
import jplot.JPlot;

public final class JPlotRender {
    public static void main(String[] args) throws Exception {
        // The existing guest starts all admitted JARs in its private tmpfs.
        final Path dir=Path.of("").toAbsolutePath();
        if(!dir.equals(Path.of("/tmp/apkc-user"))) throw new IllegalStateException("expected private guest directory");
        final Path data=dir.resolve("curve-verify.dat");
        Files.writeString(data,"0 0\n1 1\n2 4\n3 9\n4 16\n5 25\n",StandardOpenOption.CREATE_NEW);
        JPlot.main(new String[]{"-s",data.toString()});
        SwingUtilities.invokeLater(()->{
            Timer t=new Timer(1500,e->witness());
            t.setRepeats(false);t.start();
        });
    }
    private static Graph findGraph(Component root) {
        if(root instanceof Graph g && g.getClass().getName().equals("jplot.Graph_2D")) return g;
        if(root instanceof Container parent)for(Component item:parent.getComponents()){
            Graph g=findGraph(item); if(g!=null)return g;
        }
        return null;
    }
    private static void witness() {
        boolean correct=false;
        for(Window w:Window.getWindows()) {
            Graph graph=findGraph(w);
            if(graph==null || !graph.isShowing()) continue;
            try {
                var data=Graph.class.getDeclaredField("data");data.setAccessible(true);
                var arrays=(Vector<?>)data.get(graph);
                if(arrays.size()!=1 || !(arrays.get(0) instanceof DataArray set) || set.size()!=6)continue;
                correct=true;
                for(int i=0;i<6;i++){
                    var point=set.getPoint(i);
                    correct &= point.getX()==i && point.getY()==i*i;
                }
                if(correct)break;
            } catch(ReflectiveOperationException e) {throw new IllegalStateException(e);}
        }
        JWindow receipt=new JWindow();
        receipt.setFocusableWindowState(false);
        JPanel badge=new JPanel();
        badge.setBackground(correct ? new Color(27,174,111) : new Color(193,38,71));
        receipt.setContentPane(badge);
        receipt.setBounds(748,8,42,24);
        receipt.setVisible(true);
    }
}
