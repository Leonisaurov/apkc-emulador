import java.awt.Color;
import java.awt.Dimension;
import java.awt.Point;
import java.lang.management.ManagementFactory;
import java.nio.file.Path;
import java.util.List;
import javax.swing.JPanel;
import javax.swing.JWindow;
import javax.swing.SwingUtilities;
import javax.swing.Timer;
import javax.swing.event.DocumentEvent;
import javax.swing.event.DocumentListener;

/** Guest-only instrumentation for one authored selection test. */
public final class CharMapPick {
    private static final String JAVA="/usr/lib/jvm/java-17-openjdk-i386/bin/java";
    private static final String INPUT="/mnt/apkc-input/app.jar";
    private static final int GLYPH=0xe9; // é

    public static void main(String[] args) throws Exception {
        if(!Path.of("").toAbsolutePath().equals(Path.of("/tmp/apkc-user")) ||
            !System.getProperty("java.home").equals("/usr/lib/jvm/java-17-openjdk-i386") ||
            !":81".equals(System.getenv("DISPLAY")) || args.length!=0)
            throw new IllegalStateException("expected fixed guest invocation");
        ProcessBuilder local=new ProcessBuilder(List.of(JAVA,"-Xmixed","-XX:TieredStopAtLevel=1",
            "-XX:ActiveProcessorCount=1","-Xmx96m","-Djava.awt.headless=false","-cp",INPUT,
            "CharMapPick$Trial")).inheritIO();
        local.environment().remove("JAVA_TOOL_OPTIONS");
        local.environment().remove("JDK_JAVA_OPTIONS");
        local.environment().remove("_JAVA_OPTIONS");
        System.exit(local.start().waitFor());
    }

    public static final class Trial {
        public static void main(String[] args) {
            var info=ManagementFactory.getRuntimeMXBean();
            if(ManagementFactory.getCompilationMXBean()==null ||
                !info.getInputArguments().contains("-XX:TieredStopAtLevel=1"))
                throw new IllegalStateException("expected guest C1");
            CharMap4.main(new String[]{"-s12"});
            SwingUtilities.invokeLater(()->{
                Timer timer=new Timer(700,e->{
                    if(register())((Timer)e.getSource()).stop();
                });
                timer.start();
            });
        }

        private static boolean register() {
            CharMap4Grid grid=CharMap4.gridPanel;
            if(grid==null||!grid.isShowing()||grid.panelColumns<=0||grid.panelRows<=0||grid.cellChar==null)return false;
            int index=-1, last=Math.min(grid.cellChar.length,grid.cornerIndex+grid.panelRows*grid.panelColumns);
            for(int i=grid.cornerIndex;i<last;i++)if(grid.cellChar[i]==GLYPH){index=i-grid.cornerIndex;break;}
            if(index<0)return false;
            int cx=CharMap4Grid.PANEL_MARGIN+(index%grid.panelColumns)*grid.horizStep+grid.horizStep/2;
            int cy=CharMap4Grid.PANEL_MARGIN+(index/grid.panelColumns)*grid.vertiStep+grid.vertiStep/2;
            Point hit=SwingUtilities.convertPoint(grid,cx,cy,CharMap4.mainFrame);
            hit.translate(CharMap4.mainFrame.getX(),CharMap4.mainFrame.getY());
            if(hit.x<50||hit.x>=735||hit.y<80||hit.y>=500)throw new IllegalStateException("unexpected hit");
            JWindow window=new JWindow();
            window.setFocusableWindowState(false);
            JPanel panel=new JPanel(null);
            panel.setPreferredSize(new Dimension(28,84));
            JPanel ready=new JPanel();
            ready.setBounds(0,0,28,24);ready.setBackground(new Color(15,141,123));
            JPanel coordinates=new JPanel();
            coordinates.setBounds(0,28,28,24);
            coordinates.setBackground(new Color(hit.x>>2,hit.y>>2,(hit.x&3)*4+(hit.y&3)));
            JPanel selection=new JPanel();
            selection.setBounds(0,56,28,24);selection.setBackground(new Color(67,70,96));
            panel.add(ready);panel.add(coordinates);panel.add(selection);
            window.setContentPane(panel);window.pack();window.setLocation(760,15);window.setVisible(true);
            CharMap4.sampleDialog.getDocument().addDocumentListener(new DocumentListener(){
                private void observe() {
                    String text=CharMap4.sampleDialog.getText();
                    selection.setBackground(text.equals("é")?new Color(21,170,91):
                        text.isEmpty()?new Color(67,70,96):new Color(186,28,49));
                }
                public void insertUpdate(DocumentEvent e){observe();}
                public void removeUpdate(DocumentEvent e){observe();}
                public void changedUpdate(DocumentEvent e){observe();}
            });
            return true;
        }
    }
}
