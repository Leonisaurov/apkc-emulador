package com.apkc.lab;
import android.app.Activity;
import android.os.Bundle;
import android.view.View;
import android.widget.TextView;
import android.widget.EditText;
public class MainActivity extends Activity {
  private int n=0;
  @Override public void onCreate(Bundle state){super.onCreate(state);setContentView(R.layout.main);
    final TextView counter=(TextView)findViewById(R.id.contador);
    final EditText input=(EditText)findViewById(R.id.entrada);
    final TextView output=(TextView)findViewById(R.id.salida);
    findViewById(R.id.sumar).setOnClickListener(new View.OnClickListener(){public void onClick(View v){n++; counter.setText(String.valueOf(n));}});
    findViewById(R.id.copiar).setOnClickListener(new View.OnClickListener(){public void onClick(View v){output.setText(input.getText().toString());}});
  }
}
