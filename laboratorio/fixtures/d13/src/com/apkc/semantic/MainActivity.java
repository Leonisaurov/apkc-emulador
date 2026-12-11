package com.apkc.semantic;
import android.app.Activity;
import android.os.Bundle;
import android.widget.TextView;
public class MainActivity extends Activity {
  @Override public void onCreate(Bundle state){super.onCreate(state);setContentView(R.layout.main);((TextView)findViewById(R.id.resultado)).setText(Casos.run());}
}
