package com.apkc.rvprobe;
import android.app.Activity;
import android.os.Bundle;
import android.view.View;
import android.widget.*;
public final class MainActivity extends Activity {
 public void onCreate(Bundle state){super.onCreate(state); Probe.run(this);
 FrameLayout root=new FrameLayout(this);
 root.addView(Probe.rv,new FrameLayout.LayoutParams(200,240));
 Button down=new Button(this);down.setText("Scroll +120");root.addView(down,new FrameLayout.LayoutParams(200,48));down.layout(0,260,200,308);down.setOnClickListener(new View.OnClickListener(){public void onClick(View v){Probe.scroll();}});
 Button up=new Button(this);up.setText("Scroll -120");root.addView(up,new FrameLayout.LayoutParams(200,48));up.layout(0,320,200,368);up.setOnClickListener(new View.OnClickListener(){public void onClick(View v){Probe.back();}});
 Button change=new Button(this);change.setText("Update row 2");root.addView(change,new FrameLayout.LayoutParams(200,48));change.layout(0,380,200,428);change.setOnClickListener(new View.OnClickListener(){public void onClick(View v){Probe.change();}});
 setContentView(root);
 }
}
