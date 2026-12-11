package com.apkc.d17;
import android.content.Context;
import android.util.AttributeSet;
import android.widget.LinearLayout;
public class ProbeLayout extends LinearLayout {
 public static int constructed, finished;
 public int childCountOnFinish=-1;
 public ProbeLayout(Context c, AttributeSet a){super(c,a);constructed++;}
 @Override protected void onFinishInflate(){super.onFinishInflate();finished++;childCountOnFinish=getChildCount();}
}
