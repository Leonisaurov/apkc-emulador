package com.apkc.d21;
import android.app.Activity;
import android.os.Bundle;
import android.widget.ImageView;
public class MainActivity extends Activity {
 @Override public void onCreate(Bundle state){ super.onCreate(state); setContentView(R.layout.main); ((ImageView)findViewById(R.id.groups)).setImageResource(R.drawable.groups); ((ImageView)findViewById(R.id.tinted)).setImageResource(R.drawable.tinted); ((ImageView)findViewById(R.id.gradients)).setImageResource(R.drawable.gradients); }
}
