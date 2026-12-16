import GameLogic.Board;
import Run.Core;
import java.awt.*;
import java.awt.event.*;
import javax.swing.*;

public final class XiangqiLayout {
    private static final int X=206,Y_FROM=457,Y_TO=390;
    private static int depthClicks,labels;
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
    private static void realClick(int x,int y) {
        try {
            Robot r=new Robot();r.setAutoDelay(20);
            r.mouseMove(x,y);r.mousePress(InputEvent.BUTTON1_DOWN_MASK);
            r.mouseRelease(InputEvent.BUTTON1_DOWN_MASK);
        } catch(AWTException e) {throw new IllegalStateException(e);}
    }
    private static void swingClick(Component c) {
        c.dispatchEvent(new MouseEvent(c,MouseEvent.MOUSE_CLICKED,System.currentTimeMillis(),
            0,c.getWidth()/2,c.getHeight()/2,1,false,MouseEvent.BUTTON1));
    }
    private static boolean moved(Board b) {
        return b.getPoint(2,6).getPiece()==null && b.getPoint(2,5).getPiece()==soldier;
    }
    private static void result(int... flags) {
        JFrame w=new JFrame("Xiangqi hit-test receipt");
        JPanel p=new JPanel(null);p.setPreferredSize(new Dimension(600,55));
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
        Toolkit.getDefaultToolkit().addAWTEventListener(evt->{
           if(evt instanceof MouseEvent m && m.getID()==MouseEvent.MOUSE_CLICKED &&
               SwingUtilities.isDescendingFrom(m.getComponent(),panel)){
               depthClicks++;
               if(square(m.getComponent())==1)labels++;
           }
        }, AWTEvent.MOUSE_EVENT_MASK);
        realClick(X,Y_FROM);
        later(900,()->{
            realClick(X,Y_TO);
            later(1800,()->{
                int robot=moved(board)?1:0, direct=0;
                int realClicks=depthClicks, realLabelClicks=labels;
                if(robot==0 && initial && hitFrom==1 && hitTo==1 && board.getPoint(2,6).getPiece()==soldier){
                    swingClick(from);swingClick(to);
                    direct=moved(board)?1:0;
                }
                result(initial?1:0,hitFrom,hitTo,realClicks==2?1:0,realLabelClicks==2?1:0,robot,direct);
            });
        });
    }
    public static void main(String[] args){SwingUtilities.invokeLater(XiangqiLayout::start);}
}
