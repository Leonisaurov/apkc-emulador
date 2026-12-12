package com.apkc.d18;
import android.app.Activity;
import android.os.Bundle;
import android.graphics.Bitmap;
import android.graphics.BitmapFactory;
import android.view.*;
import android.widget.*;
import android.preference.PreferenceManager;
import android.content.SharedPreferences;
public class MainActivity extends Activity {
 String check(String n,boolean b){return n+(b?"=PASS":"=FAIL")+"\n";}
 @Override public void onCreate(Bundle b){super.onCreate(b);
 final View root=getLayoutInflater().inflate(R.layout.main,null,false);setContentView(root);
 TextView report=(TextView)findViewById(R.id.report);final ImageView picture=(ImageView)findViewById(R.id.picture);final TextView result=(TextView)findViewById(R.id.result);
 String r=check("IDENTITY",findViewById(R.id.root)==root&&root.findViewById(R.id.report)==report&&getWindow().findViewById(R.id.report)==report&&findViewById(0x7f00ffff)==null);
 r+=check("GRAVITY",Gravity.getAbsoluteGravity(Gravity.START|Gravity.BOTTOM,View.LAYOUT_DIRECTION_RTL)==(Gravity.RIGHT|Gravity.BOTTOM)&&Gravity.getAbsoluteGravity(Gravity.END,View.LAYOUT_DIRECTION_LTR)==Gravity.RIGHT);
 LinearLayout p=new LinearLayout(this);View a=new View(this),c=new View(this);p.setLayoutDirection(View.LAYOUT_DIRECTION_RTL);p.addView(a,0);p.addView(c,0);boolean duplicate=false;try{p.addView(a,0);}catch(IllegalStateException e){duplicate=true;}boolean order=p.getChildAt(0)==c&&p.indexOfChild(a)==1&&p.getChildCount()==2&&a.getLayoutDirection()==View.LAYOUT_DIRECTION_RTL; p.removeViewAt(0);p.addView(c,0);r+=check("CHILDREN",duplicate&&order&&p.getChildAt(0)==c&&c.getParent()==p);
 SharedPreferences prefs=PreferenceManager.getDefaultSharedPreferences(this);prefs.edit().putInt("d18",17).apply();r+=check("PREFS",getSharedPreferences(getPackageName()+"_preferences",0).getInt("d18",-1)==17);
 Bitmap source=BitmapFactory.decodeResource(getResources(),R.drawable.raster);final Bitmap crop=Bitmap.createBitmap(source,32,0,32,64);r+=check("BITMAP",source.getWidth()==64&&source.getHeight()==64&&source.getPixel(0,0)==0xff1ba46e&&crop.getWidth()==32&&crop.getHeight()==64&&crop.getPixel(0,0)==0xffd6464e);
 boolean bad=false;try{Bitmap.createBitmap(source,63,0,2,1);}catch(IllegalArgumentException e){bad=true;}r+=check("CROP_BOUNDS",bad);report.setText(r);picture.setImageResource(R.drawable.probe);result.setText("VECTOR");findViewById(R.id.toggle).setOnClickListener(new View.OnClickListener(){boolean changed=false;public void onClick(View v){changed=!changed;if(changed){picture.setImageBitmap(crop);result.setText("BITMAP");}else{picture.setImageResource(R.drawable.probe);result.setText("VECTOR");}}});
 }
}
