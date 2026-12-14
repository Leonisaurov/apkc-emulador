import GameLogic.Board;
import Run.Core;
import java.awt.*;
import java.awt.event.*;
import javax.swing.*;

public final class XiangqiUart {
    private static final int X=206,Y_FROM=457,Y_TO=390;
    private static int depthClicks,labels,exactHits,presses,releases,allClicks;
    private static Component from,to;
    private static Object soldier;
    private static void later(int ms,Runnable run) {
        Timer t=new Timer(ms,e->run.run());t.setRepeats(false);t.start();
    }
    private static JButton findStart(Component c) {
        if(c instanceof JButton b && "Start New Game".equals(b.getText())) return b;
        if(c instanceof Container k) for(Component child:k.getComponents()){
            JButton result=findStart(child);if(result!=null)return result;
        }
        return null;
    }
    private static int square(Component c) {
        return c instanceof JLabel && c.getClass().getName().equals("GUI.BoardPanel$Icons")
               && c.getMouseListeners().length>0 ? 1:0;
    }
    private static boolean moved(Board b) {
        return b.getPoint(2,6).getPiece()==null && b.getPoint(2,5).getPiece()==soldier;
    }
    private static void result(int... flags) {
        JFrame w=new JFrame("Xiangqi hit-test receipt");
        JPanel p=new JPanel(null);p.setPreferredSize(new Dimension(720,55));
        for(int i=0;i<flags.length;i++){
            JPanel cell=new JPanel();
            cell.setBackground(flags[i]==1 ? new Color(17,169,88): new Color(185,36,51));
            cell.setBounds(22+55*i,10,44,35);p.add(cell);
        }
        JPanel sentinel=new JPanel();sentinel.setBackground(new Color(29,69,205));
        sentinel.setBounds(22+55*flags.length,10,44,35);p.add(sentinel);
        w.setContentPane(p);w.pack();w.setLocation(0,0);w.setAlwaysOnTop(true);w.setVisible(true);
    }
    private static void start() {
        Core core=new Core();
        for(Frame frame:Frame.getFrames()) {
            JButton b=findStart(frame);
            if(b!=null){b.doClick();break;}
        }
        later(3500,()->probe(core));
    }
    private static void probe(Core core) {
        final JPanel panel=core.getBoardPanel();
        final Board board=core.getBoard();
        soldier=board.getPoint(2,6).getPiece();
        final boolean initial=soldier!=null && board.getPoint(2,5).getPiece()==null;
        final Point corner=SwingUtilities.convertPoint(panel,0,0,core.getBoardFrame());
        from=SwingUtilities.getDeepestComponentAt(panel,X-corner.x,Y_FROM-corner.y);
        to=SwingUtilities.getDeepestComponentAt(panel,X-corner.x,Y_TO-corner.y);
        final int hitFrom=square(from),hitTo=square(to);
        Runnable report=()->result(initial?1:0,hitFrom,hitTo,depthClicks==2?1:0,
            labels==2?1:0,moved(board)?1:0,exactHits==2?1:0,presses>0?1:0,releases>0?1:0,allClicks>0?1:0,exactPointer());
        Timer watchdog=new Timer(180000,e->report.run());
        watchdog.setRepeats(false);
        Toolkit.getDefaultToolkit().addAWTEventListener(evt->{
           if(evt instanceof MouseEvent m){
               if(m.getID()==MouseEvent.MOUSE_PRESSED)presses++;
               if(m.getID()==MouseEvent.MOUSE_RELEASED)releases++;
               if(m.getID()==MouseEvent.MOUSE_CLICKED)allClicks++;
               if(m.getID()!=MouseEvent.MOUSE_CLICKED || !SwingUtilities.isDescendingFrom(m.getComponent(),panel))return;
               int step=depthClicks++;
               if(square(m.getComponent())==1)labels++;
               if((step==0 && m.getComponent()==from)||(step==1&&m.getComponent()==to))exactHits++;
               if(depthClicks==2){watchdog.stop();later(850,report);}
           }
        }, AWTEvent.MOUSE_EVENT_MASK);
        watchdog.start();
    }
    private static int exactPointer() {
        PointerInfo pointer = MouseInfo.getPointerInfo();
        return pointer != null && pointer.getLocation().equals(new Point(X,Y_TO)) ? 1 : 0;
    }
    public static void main(String[] args){SwingUtilities.invokeLater(XiangqiUart::start);}
}
