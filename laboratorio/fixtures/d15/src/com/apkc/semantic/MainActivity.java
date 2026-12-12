package com.apkc.semantic;
import android.app.Activity;
import android.os.Bundle;
import android.widget.TextView;
import android.view.LayoutInflater;
import android.view.View;
import android.view.ViewGroup;
import android.view.Window;
public class MainActivity extends Activity {
  @Override public void onCreate(Bundle state){
    super.onCreate(state);setContentView(R.layout.main);
    LayoutInflater inflater=LayoutInflater.from(this);
    View a=inflater.inflate(R.layout.panel_root,null), b=inflater.inflate(R.layout.panel_root,null);
    Panel p=(Panel)a.findViewById(R.id.panel), q=(Panel)b.findViewById(R.id.panel);
    boolean first=p.valid() && q.valid() && p!=q && p==a.findViewById(R.id.panel);
    p.change(); boolean second=!p.valid() && q.valid();
    Window w=getWindow();
    ViewGroup main=(ViewGroup)inflater.inflate(R.layout.main,null);
    w.setContentView(main);
    ViewGroup host=(ViewGroup)main.findViewById(R.id.host);
    View ret=inflater.inflate(R.layout.panel_root,host);
    Panel attached=(Panel)w.findViewById(R.id.panel);
    View detached=inflater.inflate(R.layout.panel_root,host,false);
    Panel other=(Panel)detached.findViewById(R.id.panel);
    boolean attachedOK=ret==host && attached!=null && attached.valid() && other.valid() && attached!=other && attached==w.findViewById(R.id.panel);
    attached.change();
    boolean isolated=!attached.valid() && other.valid();
    host.removeAllViews();
    View ret2=inflater.inflate(R.layout.panel_root,host,true);
    Panel newest=(Panel)w.findViewById(R.id.panel);
    boolean windowOK=attachedOK&&isolated&&ret2==host&&newest!=null&&newest!=attached&&newest.valid();
    ((TextView)findViewById(R.id.resultado)).setText(Casos.run()+"\n"+(first&&second?"INCLUDE=PASS":"INCLUDE=FAIL")+"\n"+(windowOK?"WINDOW=PASS":"WINDOW=FAIL"));
  }
}
