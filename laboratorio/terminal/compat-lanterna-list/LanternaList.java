import com.googlecode.lanterna.TerminalFacade;
import com.googlecode.lanterna.gui.GUIScreen;
import com.googlecode.lanterna.gui.Window;
import com.googlecode.lanterna.gui.component.ActionListBox;
import com.googlecode.lanterna.gui.component.Button;
import com.googlecode.lanterna.gui.component.Label;
import com.googlecode.lanterna.screen.Screen;
import com.googlecode.lanterna.terminal.TerminalSize;
import java.nio.charset.StandardCharsets;

/** Original fixture; the separately selected dependency supplies unmodified Lanterna widgets. */
public final class LanternaList {
    public static void main(String[] args) {
        if (System.console() == null) throw new IllegalStateException("Controlling terminal required");
        Screen screen = TerminalFacade.createScreen(TerminalFacade.createUnixTerminal(StandardCharsets.UTF_8));
        GUIScreen gui = TerminalFacade.createGUIScreen(screen);
        Window menu = new Window("ARCHIVO-VIVO");
        ActionListBox list = new ActionListBox(new TerminalSize(25, 3));
        String[] stops = {"01-ALFA", "02-BRAVO", "03-CHARLIE", "04-DELTA",
                "05-ECO", "06-LIMA", "07-MIKE", "08-NOVEMBER"};
        String[] confirmed = {null};
        for (String stop : stops) {
            list.addAction(stop, () -> {
                Window dialog = new Window("DETALLE-" + stop);
                dialog.addComponent(new Label("Confirma el destino"));
                dialog.addComponent(new Button("CONFIRMAR", () -> {
                    confirmed[0] = stop;
                    dialog.close();
                    menu.close();
                }));
                gui.showWindow(dialog, GUIScreen.Position.CENTER);
            });
        }
        menu.addComponent(list);
        screen.startScreen();
        try {
            gui.showWindow(menu, GUIScreen.Position.CENTER);
        } finally {
            screen.stopScreen();
        }
        if (confirmed[0] == null) throw new IllegalStateException("No selection was confirmed");
        System.out.println("DESTINO-CONFIRMADO:" + confirmed[0]);
    }
}
