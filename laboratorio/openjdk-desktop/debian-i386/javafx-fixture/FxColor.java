import javafx.application.Application;
import javafx.fxml.FXMLLoader;
import javafx.scene.Scene;
import javafx.scene.control.Button;
import javafx.scene.control.Slider;
import javafx.scene.layout.Pane;
import javafx.scene.shape.Rectangle;
import javafx.scene.paint.Color;
import javafx.stage.Stage;
import javafx.stage.StageStyle;

public final class FxColor {
    public static void main(String[] args) {
        Application.launch(Window.class, args);
    }

    public static final class Window extends Application {
        @Override public void start(Stage stage) throws java.io.IOException {
            // Only this owned classpath document is loaded by the exact,
            // disk-pinned demo. No user-created markup or URL is used.
            FXMLLoader layout = new FXMLLoader(FxColor.class.getResource("/FxColor.fxml"));
            Pane root = layout.load();
            Rectangle state = (Rectangle) layout.getNamespace().get("state");
            Button button = (Button) layout.getNamespace().get("button");
            Slider level = (Slider) layout.getNamespace().get("level");
            button.setOnAction(event -> {
                state.setFill(Color.rgb(71, 181, 21));
                button.setText("JavaFX: green");
            });
            level.valueProperty().addListener((property, oldValue, newValue) -> {
                int step = (int)Math.round(newValue.doubleValue());
                Color color = step == 2 ? Color.rgb(132, 63, 178)
                        : step == 1 ? Color.rgb(213, 104, 27)
                        : Color.rgb(21, 71, 181);
                state.setFill(color);
            });
            stage.initStyle(StageStyle.UNDECORATED);
            stage.setScene(new Scene(root, 640, 480));
            stage.setX(0);
            stage.setY(0);
            stage.show();
        }
    }
}
