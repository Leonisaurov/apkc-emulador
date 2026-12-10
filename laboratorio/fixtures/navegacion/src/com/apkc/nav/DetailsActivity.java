package com.apkc.nav;
import android.app.Activity;
import android.os.Bundle;
import android.view.View;
import android.widget.TextView;
public class DetailsActivity extends Activity {
 @Override public void onCreate(Bundle state){super.onCreate(state);setContentView(R.layout.details);((TextView)findViewById(R.id.recibido)).setText("Recibido: "+getIntent().getStringExtra("dato"));findViewById(R.id.volver).setOnClickListener(new View.OnClickListener(){public void onClick(View v){finish();}});}
}
