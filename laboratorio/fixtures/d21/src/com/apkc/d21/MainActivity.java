package com.apkc.d21;
import android.app.Activity;
import android.os.Bundle;
import android.view.View;
import android.widget.ImageView;
import android.widget.TextView;
public class MainActivity extends Activity {
 private int step=0;
 @Override public void onCreate(Bundle state){
  super.onCreate(state); IdentityProbe.verify(); setContentView(R.layout.main);
  final ImageView groups=(ImageView)findViewById(R.id.groups), tinted=(ImageView)findViewById(R.id.tinted);
  groups.setImageResource(R.drawable.groups); tinted.setImageResource(R.drawable.tinted);
  ((ImageView)findViewById(R.id.gradients)).setImageResource(R.drawable.gradients);
  findViewById(R.id.stateButton).setOnClickListener(new View.OnClickListener(){public void onClick(View v){
    int n=(step++)%5;
    groups.setImageResource(R.drawable.stateful); tinted.setImageResource(R.drawable.stateful_tint);
    boolean enabled=n!=3,selected=n==1||n==2,pressed=n==2;
    groups.setEnabled(enabled);groups.setSelected(selected);groups.setPressed(pressed);
    tinted.setEnabled(enabled);tinted.setSelected(selected);tinted.setPressed(pressed);
    ((TextView)v).setText(n==0?"STATE DEFAULT":n==1?"STATE SELECTED":n==2?"STATE BOTH":n==3?"STATE DISABLED":"STATE RESTORED");
  }});
 }
}
