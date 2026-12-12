import org.eclipse.swt.SWT;
import org.eclipse.swt.events.SelectionAdapter;
import org.eclipse.swt.events.SelectionEvent;
import org.eclipse.swt.layout.GridData;
import org.eclipse.swt.layout.GridLayout;
import org.eclipse.swt.widgets.Button;
import org.eclipse.swt.widgets.Canvas;
import org.eclipse.swt.widgets.Display;
import org.eclipse.swt.widgets.Shell;
import org.eclipse.swt.widgets.Text;

public final class SwtProbe {
    public static void main(String[] args) {
        final Display display = new Display();
        try {
            final Shell shell = new Shell(display);
            shell.setLocation(32, 32);
            shell.setText("APKC SWT / GTK");
            shell.setLayout(new GridLayout(1, false));
            final Text input = new Text(shell, SWT.BORDER);
            input.setLayoutData(new GridData(SWT.FILL, SWT.CENTER, true, false));
            final Button apply = new Button(shell, SWT.PUSH);
            apply.setText("Apply");
            final GridData data = new GridData(SWT.FILL, SWT.FILL, true, true);
            data.widthHint = 210;
            data.heightHint = 90;
            final Canvas status = new Canvas(shell, SWT.DOUBLE_BUFFERED);
            status.setLayoutData(data);
            final boolean[] ready = {false};
            status.addPaintListener(event -> {
                event.gc.setBackground(display.getSystemColor(ready[0] ? SWT.COLOR_GREEN : SWT.COLOR_BLUE));
                event.gc.fillRectangle(status.getClientArea());
            });
            apply.addSelectionListener(new SelectionAdapter() {
                @Override public void widgetSelected(SelectionEvent event) {
                    ready[0] = "apkc".equals(input.getText());
                    status.redraw();
                    if (ready[0]) System.out.println("APKC_SWT_GTK_INPUT_OK");
                }
            });
            shell.pack();
            shell.open();
            input.setFocus();
            System.out.println("APKC_SWT_GTK_OPEN version=" + SWT.getVersion());
            while (!shell.isDisposed()) {
                if (!display.readAndDispatch()) display.sleep();
            }
        } finally {
            if (!display.isDisposed()) display.dispose();
        }
    }
}
