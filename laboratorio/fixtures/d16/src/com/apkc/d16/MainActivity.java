package com.apkc.d16;
import android.app.Activity;
import android.os.*;
import android.content.res.ColorStateList;
import android.widget.*;
import android.view.View;
import android.content.res.Resources;
import java.lang.reflect.*;
public class MainActivity extends Activity {
  String events=""; boolean initial=false;
  Handler sync, async;
  TextView out, result;
  static String check(String name, boolean ok){return name+(ok?"=PASS":"=FAIL");}
  void record(String value){events=events+value;out.setText(events);}
  @Override public void onCreate(Bundle saved){
    super.onCreate(saved);setContentView(R.layout.main);
    result=(TextView)findViewById(R.id.result);out=(TextView)findViewById(R.id.events);
    String report="";
    ColorStateList a=getColorStateList(R.color.alias);
    report+=check("PLAIN",getColor(android.R.color.background_dark)==0xff000000&&getColor(android.R.color.white)==0xffffffff&&a.getDefaultColor()==0xff336699&&!a.isStateful()&&a.isOpaque()&&getResources().getColor(R.color.alias,getTheme())==0xff336699)+"\n";
    ColorStateList c=getResources().getColorStateList(R.color.states,getTheme());
    int e=android.R.attr.state_enabled,p=android.R.attr.state_pressed,s=android.R.attr.state_selected;
    report+=check("SELECTOR",c.getDefaultColor()==0xff336699&&c.isStateful()&&!c.isOpaque()&&c.getColorForState(new int[]{e},0)==0xff336699)+"\n";
    report+=check("PRIORITY",c.getColorForState(new int[]{p,s},0)==0xff770000&&c.getColorForState(new int[]{e,p,s},0)==0x8000aa00&&c.getColorForState(new int[]{e,s},0)==0xffbb8800)+"\n";
    ColorStateList one=getColorStateList(R.color.only_pressed);
    report+=check("FALLBACK",one.getDefaultColor()==0xff123456&&one.getColorForState(new int[]{e},0xffabcdef)==0xffabcdef&&ColorStateList.valueOf(0xff001122).getDefaultColor()==0xff001122)+"\n";
    boolean missing=false;try{getColorStateList(0x7f0fffff);}catch(Resources.NotFoundException expected){missing=true;}
    boolean missingColor=false;try{getResources().getColor(0x7f0fffff);}catch(Resources.NotFoundException expected){missingColor=true;}
    report+=check("NOTFOUND",missing&&missingColor)+"\n";
    Looper loop=Looper.getMainLooper();sync=new Handler(loop,new Handler.Callback(){public boolean handleMessage(Message m){record(m.isAsynchronous()?"X":"S");return true;}});
    boolean reflected=false,bad=false,wrapped=false;
    try{
      Method m=Handler.class.getMethod("createAsync",Looper.class,Handler.Callback.class);
      async=(Handler)m.invoke(null,loop,new Handler.Callback(){public boolean handleMessage(Message msg){record(msg.isAsynchronous()?"A":"X");return true;}});
      Method direct=Handler.class.getDeclaredMethod("createAsync",Looper.class);
      Handler h=(Handler)direct.invoke(null,loop);
      reflected=async.getLooper()==loop&&h.getLooper()==loop&&Handler.createAsync(loop).getLooper()==loop&&m.getParameterTypes()[0]==Looper.class&&m.getReturnType()==Handler.class&&Modifier.isStatic(m.getModifiers());
      try{Handler.class.getMethod("createAsync",String.class);}catch(NoSuchMethodException expected){bad=true;}
      try{direct.invoke(null,new Object[]{null});}catch(InvocationTargetException expected){wrapped=expected.getCause() instanceof NullPointerException;}
    }catch(Exception ex){report+="REFLECT-ERROR\n";}
    report+=check("REFLECTION",reflected)+"\n"+check("EXCEPTION",bad&&wrapped);
    result.setText(report);
    findViewById(R.id.check).setOnClickListener(new View.OnClickListener(){public void onClick(View v){
      events="";out.setText("PENDING");
      Runnable r=new Runnable(){public void run(){record("R");}};
      async.postDelayed(r,20);sync.postDelayed(r,20);async.removeCallbacks(r);
      Message a=Message.obtain();Message b=Message.obtain();a.what=1;b.what=2;
      async.sendMessageDelayed(a,10);sync.sendMessage(b);
      Message cancelled=Message.obtain();cancelled.what=3;async.sendMessageDelayed(cancelled,15);async.removeMessages(3);
      initial=events.equals("")&&a.isAsynchronous()&&!b.isAsynchronous();
      async.postDelayed(new Runnable(){public void run(){out.setText(check("QUEUE",initial&&events.equals("SAR"))+"\n"+events);}},30);
    }});
  }
}
