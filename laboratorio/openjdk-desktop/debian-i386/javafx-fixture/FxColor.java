import javafx.application.Application;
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
        @Override public void start(Stage stage) {
            Pane root = new Pane();
            root.setStyle("-fx-background-color: white;");
            Rectangle state = new Rectangle(180, 200, 280, 120);
            state.setFill(Color.rgb(21, 71, 181));
            Button button = new Button("JavaFX: change color");
            button.relocate(210, 85);
            button.setPrefSize(220, 64);
            button.setOnAction(event -> {
                state.setFill(Color.rgb(71, 181, 21));
                button.setText("JavaFX: green");
            });
            Slider level = new Slider(0, 2, 0);
            level.setMajorTickUnit(1);
            level.setMinorTickCount(0);
            level.setSnapToTicks(true);
            level.setAccessibleText("Color level");
            level.relocate(180, 350);
            level.setPrefSize(280, 40);
            level.valueProperty().addListener((property, oldValue, newValue) -> {
                int step = (int)Math.round(newValue.doubleValue());
                Color color = step == 2 ? Color.rgb(132, 63, 178)
                        : step == 1 ? Color.rgb(213, 104, 27)
                        : Color.rgb(21, 71, 181);
                state.setFill(color);
            });
            root.getChildren().addAll(state, button, level);
            stage.initStyle(StageStyle.UNDECORATED);
            stage.setScene(new Scene(root, 640, 480));
            stage.setX(0);
            stage.setY(0);
            stage.show();
        }
    }
}
