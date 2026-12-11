package com.apkc.semantic;
import android.app.Activity;
import android.os.Bundle;
import android.widget.TextView;
import android.view.LayoutInflater;
import android.view.View;
public class MainActivity extends Activity {
  @Override public void onCreate(Bundle state){
    super.onCreate(state);setContentView(R.layout.main);
    LayoutInflater inflater=LayoutInflater.from(this);
    View a=inflater.inflate(R.layout.panel_root,null), b=inflater.inflate(R.layout.panel_root,null);
    Panel p=(Panel)a.findViewById(R.id.panel), q=(Panel)b.findViewById(R.id.panel);
    boolean first=p.valid() && q.valid() && p!=q && p==a.findViewById(R.id.panel);
    p.change(); boolean second=!p.valid() && q.valid();
    ((TextView)findViewById(R.id.resultado)).setText(Casos.run()+"\n"+(first&&second?"INCLUDE=PASS":"INCLUDE=FAIL"));
  }
}
