import org.eclipse.swt.SWT;
import org.eclipse.swt.graphics.Point;
import org.eclipse.swt.layout.GridData;
import org.eclipse.swt.layout.GridLayout;
import org.eclipse.swt.widgets.Button;
import org.eclipse.swt.widgets.Canvas;
import org.eclipse.swt.widgets.Display;
import org.eclipse.swt.widgets.Shell;
import org.eclipse.swt.widgets.Text;

/** Private, pinned fixture: test the ordinary SWT text/default-selection and modal APIs. */
public final class SwtProbe {
    private static String point(org.eclipse.swt.widgets.Control control) {
        Point at=control.toDisplay(control.getSize().x/2,control.getSize().y/2);
        return at.x+","+at.y;
    }

    public static void main(String[] args) {
        Display display=new Display();
        try {
            Shell parent=new Shell(display);
            parent.setText("APKC SWT native modal");
            parent.setLocation(32,32);
            parent.setLayout(new GridLayout());
            Text text=new Text(parent,SWT.BORDER|SWT.SINGLE);
            text.setLayoutData(new GridData(SWT.FILL,SWT.CENTER,true,false));
            Button spare=new Button(parent,SWT.PUSH);
            spare.setText("Siguiente campo");
            text.addListener(SWT.FocusIn,event->System.out.println("APKC_SWT_DIAG SPECIAL_FIELD_FOCUS"));
            spare.addListener(SWT.FocusIn,event->System.out.println("APKC_SWT_DIAG SPECIAL_BUTTON_FOCUS"));
            parent.setTabList(new org.eclipse.swt.widgets.Control[]{text,spare});
            Canvas state=new Canvas(parent,SWT.DOUBLE_BUFFERED);
            GridData stateSize=new GridData(SWT.FILL,SWT.FILL,true,true);
            stateSize.widthHint=210; stateSize.heightHint=90;
            state.setLayoutData(stateSize);
            int[] result={SWT.COLOR_BLUE};
            boolean[] opened={false};
            state.addPaintListener(event->{
                event.gc.setBackground(display.getSystemColor(result[0]));
                event.gc.fillRectangle(state.getClientArea());
            });
            text.addModifyListener(event->{
                if ("apkc42".equals(text.getText())) System.out.println("APKC_SWT_DIAG MODAL_TEXT_EXACT");
            });
            text.addListener(SWT.DefaultSelection,event->{
                if(opened[0]||!"apkc42".equals(text.getText())) return;
                opened[0]=true;
                Shell modal=new Shell(parent,SWT.DIALOG_TRIM|SWT.APPLICATION_MODAL);
                modal.setText("Confirmar muestra");
                modal.setLocation(310,175);
                modal.setLayout(new GridLayout());
                Canvas witness=new Canvas(modal,SWT.DOUBLE_BUFFERED);
                GridData witnessSize=new GridData(SWT.FILL,SWT.FILL,true,true);
                witnessSize.widthHint=160; witnessSize.heightHint=64;
                witness.setLayoutData(witnessSize);
                witness.addPaintListener(paint->{
                    paint.gc.setBackground(display.getSystemColor(SWT.COLOR_RED));
                    paint.gc.fillRectangle(witness.getClientArea());
                });
                Button confirm=new Button(modal,SWT.PUSH);
                confirm.setText("Aceptar");
                confirm.addListener(SWT.Selection,selection->{
                    modal.dispose();
                    result[0]=SWT.COLOR_GREEN;
                    state.redraw();
                    System.out.println("APKC_SWT_DIAG MODAL_ACCEPTED");
                });
                modal.addTraverseListener(key->{
                    if(key.detail!=SWT.TRAVERSE_ESCAPE)return;
                    key.doit=false;
                    modal.dispose();
                    result[0]=SWT.COLOR_GREEN;
                    state.redraw();
                    System.out.println("APKC_SWT_DIAG SPECIAL_ESCAPE_DISMISSED");
                });
                modal.pack();
                modal.open();
                System.out.println("APKC_SWT_DIAG MODAL_OPEN confirm="+point(confirm));
            });
            parent.pack();
            parent.open();
            text.setFocus();
            System.out.println("APKC_SWT_DIAG MODAL_FIELD "+point(text));
            System.out.println("APKC_SWT_GTK_OPEN version="+SWT.getVersion());
            while(!parent.isDisposed()){
                if(!display.readAndDispatch())display.sleep();
            }
        } finally {
            if(!display.isDisposed())display.dispose();
        }
    }
}
