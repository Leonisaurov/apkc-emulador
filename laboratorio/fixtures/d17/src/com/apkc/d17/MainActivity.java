package com.apkc.d17;
import android.app.Activity;
import android.animation.ObjectAnimator;
import android.animation.StateListAnimator;
import android.database.DataSetObservable;
import android.database.DataSetObserver;
import android.content.res.XmlResourceParser;
import android.util.Xml;
import android.os.Bundle;
import android.content.Context;
import android.content.res.TypedArray;
import android.content.res.Resources;
import android.graphics.drawable.Drawable;
import android.graphics.drawable.VectorDrawable;
import android.util.AttributeSet;
import android.util.DisplayMetrics;
import android.util.TypedValue;
import android.view.*;
import android.widget.*;
public class MainActivity extends Activity {
 int changes=0, phase=0, notifications=0;
 TextView paint,result;
 String check(String n,boolean b){return n+(b?"=PASS":"=FAIL");}
 @Override public void onWindowAttributesChanged(WindowManager.LayoutParams p){changes++;}
 @Override public void onCreate(Bundle b){super.onCreate(b);setContentView(R.layout.main);
 TextView report=(TextView)findViewById(R.id.report);paint=(TextView)findViewById(R.id.paint);result=(TextView)findViewById(R.id.result);
 Window w=getWindow();w.setCallback(this);WindowManager.LayoutParams p=w.getAttributes();p.layoutInDisplayCutoutMode=1;w.setAttributes(p);w.addFlags(128);w.setFlags(8,8);w.clearFlags(128);w.setLayout(123,456);
 DisplayMetrics dm=new DisplayMetrics();getWindowManager().getDefaultDisplay().getMetrics(dm);
 String r=check("WINDOW",p==w.getAttributes()&&p.flags==8&&p.width==123&&p.height==456&&p.layoutInDisplayCutoutMode==1&&changes==5&&dm.widthPixels==getResources().getDisplayMetrics().widthPixels&&getSystemService(Context.WINDOW_SERVICE)==getWindowManager())+"\n";
 LayoutInflater i=getLayoutInflater();LinearLayout parent=new LinearLayout(this);ProbeLayout a=(ProbeLayout)i.inflate(R.layout.hierarchy,parent,false);ProbeLayout c=(ProbeLayout)i.inflate(R.layout.hierarchy,parent,false);
 r+=check("CONSTRUCT",a!=c&&ProbeLayout.constructed==2&&ProbeLayout.finished==2&&a.childCountOnFinish==4&&a.getChildCount()==4&&a.getParent()==null)+"\n";
 r+=check("INCLUDE",a.getChildAt(0).getId()==View.NO_ID&&a.findViewById(R.id.replaced)==a.getChildAt(1)&&a.findViewById(R.id.original)==null&&a.findViewById(R.id.merged_a)==a.getChildAt(2)&&a.findViewById(R.id.merged_b)==a.getChildAt(3)&&a.getChildAt(1).getParent()==a&&a.findViewById(R.id.replaced)!=c.findViewById(R.id.replaced))+"\n";
 View attached=i.inflate(R.layout.hierarchy,parent,true);boolean mergeFailure=false;try{i.inflate(R.layout.merged,null,false);}catch(InflateException e){mergeFailure=true;}boolean attach=attached==parent&&parent.getChildCount()==1&&parent.getChildAt(0).getParent()==parent;parent.removeView(parent.getChildAt(0));r+=check("ATTACH",attach&&parent.getChildCount()==0&&mergeFailure)+"\n";
 LayoutInflater f=i.cloneInContext(this);f.setFactory2(new LayoutInflater.Factory2(){public View onCreateView(String name,Context ctx,AttributeSet attrs){return null;}public View onCreateView(View par,String name,Context ctx,AttributeSet attrs){if(name.equals("TextView"))return new TextView(ctx);return null;}});
 View child=f.inflate(R.layout.child,null,false);r+=check("FACTORY",f.getFactory2()!=null&&f!=i&&child instanceof TextView&&child.getId()==R.id.original)+"\n";
 TypedArray ta=obtainStyledAttributes(R.style.ProbeStyle,new int[]{R.attr.iconProbe,R.attr.sizeProbe});Drawable d=ta.getDrawable(0);TypedValue tv=new TypedValue();getResources().getValue(R.drawable.probe,tv,true);r+=check("RESOURCES",ta.getResourceId(0,-1)==R.drawable.probe&&ta.getDimensionPixelSize(1,-1)==24&&d instanceof VectorDrawable&&d.getIntrinsicWidth()==18&&d.getIntrinsicHeight()==24&&tv.type==TypedValue.TYPE_STRING&&getResources().getBoolean(R.bool.probeBoolean))+"\n";ta.recycle();
 boolean missing=false;try{Class.forName("com.apkc.d17.MissingClass");}catch(ClassNotFoundException e){missing=true;}r+=check("CLASS",missing&&new ContextThemeWrapper(this,R.style.TestTheme).getResources()!=null)+"\n";
 r+=check("LAYOUT_PARAMS",a.getChildAt(0).getLayoutParams() instanceof LinearLayout.LayoutParams&&a.getChildAt(0).getLayoutParams().width==-1&&a.getChildAt(0).getLayoutParams().height==-2)+"\n";
 boolean xml=false;try{XmlResourceParser xp=getResources().getLayout(R.layout.child);xml=xp.getEventType()==0&&xp.next()==2&&xp.getName().equals("TextView")&&xp.getDepth()==1&&Xml.asAttributeSet(xp)==xp&&xp.getAttributeResourceValue("http://schemas.android.com/apk/res/android","id",0)==R.id.original&&xp.next()==3&&xp.next()==1;xp.close();}catch(Exception e){}r+=check("XML_PARSER",xml)+"\n";
 DataSetObservable obs=new DataSetObservable();DataSetObserver o=new DataSetObserver(){public void onChanged(){notifications++;}public void onInvalidated(){notifications+=10;}};obs.registerObserver(o);boolean dup=false;try{obs.registerObserver(o);}catch(IllegalStateException e){dup=true;}obs.notifyChanged();obs.notifyInvalidated();obs.unregisterObserver(o);obs.notifyChanged();r+=check("OBSERVERS",dup&&notifications==11)+"\n";
 View v=new View(this);ObjectAnimator animator=ObjectAnimator.ofFloat(v,"elevation",0,10);animator.setDuration(0);animator.start();r+=check("ANIMATOR",v.getElevation()==10&&!animator.isRunning())+"\n";
 r+=check("XML_COLOR",paint.getCurrentTextColor()==0xff336699);report.setText(r);paint.setTextColor(getColorStateList(R.color.states));result.setText("DEFAULT");
 findViewById(R.id.toggle).setOnClickListener(new View.OnClickListener(){public void onClick(View v){phase=(phase+1)%3;paint.setEnabled(phase!=2);paint.setSelected(phase==1);int expected=phase==1?0xffbb8800:phase==2?0xff770000:0xff336699;result.setText(check("STATE",paint.getCurrentTextColor()==expected)+" "+(phase==1?"SELECTED":phase==2?"DISABLED":"DEFAULT"));}});
 }
}
