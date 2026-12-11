package com.apkc.d19;
import android.app.Activity;
import android.os.Bundle;
import android.graphics.Bitmap;
import android.graphics.Canvas;
import android.graphics.Paint;
import android.view.*;
import android.widget.*;
public class MainActivity extends Activity {
 String check(String n,boolean b){return n+(b?"=PASS":"=FAIL")+"\n";}
 @Override public void onCreate(Bundle state){super.onCreate(state);
 setContentView(R.layout.main);
 View first=findViewById(R.id.root); View holder=findViewById(android.R.id.content);
 setContentView(R.layout.main);
 View root=findViewById(R.id.root);
 TextView report=(TextView)findViewById(R.id.report);final ImageView picture=(ImageView)findViewById(R.id.picture);final TextView result=(TextView)findViewById(R.id.result);
 String r=check("INFLATE",first!=root&&first.getParent()==null&&root.getParent()==holder&&holder==findViewById(android.R.id.content)&&getWindow().findViewById(R.id.report)==report&&findViewById(0x7f00ffff)==null);
 Bitmap src=Bitmap.createBitmap(64,64,Bitmap.Config.ARGB_8888);src.eraseColor(0xff176b91);
 final Bitmap dest=src.copy(Bitmap.Config.ARGB_8888,true);dest.setPixel(0,0,0xffd6464e);r+=check("COPY",src.getPixel(0,0)==0xff176b91&&dest.getPixel(0,0)==0xffd6464e&&dest!=src&&dest.isMutable()&&dest.getConfig()==Bitmap.Config.ARGB_8888);
 int[] pixels={0xff0000ff,0xff00ff00,0xffff0000,0xff123456};dest.setPixels(pixels,2,-2,1,1,2,2);int[] out=new int[4];dest.getPixels(out,0,2,1,1,2,2);r+=check("PIXELS",out[0]==pixels[2]&&out[1]==pixels[3]&&out[2]==pixels[0]&&out[3]==pixels[1]);
 Canvas c=new Canvas(dest);Paint p=new Paint();p.setColor(0xffd6464e);c.drawRect(8,8,56,56,p);p.setColor(0xfff2ac32);c.drawCircle(32,32,16,p);p.setAlpha(128);c.drawRect(8,8,16,16,p);r+=check("CANVAS",dest.getPixel(32,32)==0xfff2ac32&&dest.getPixel(55,55)==0xffd6464e&&dest.getPixel(63,63)==0xff176b91&&dest.getPixel(10,10)!=0xffd6464e&&c.getWidth()==64);
 Bitmap immutable=dest.copy(Bitmap.Config.ARGB_8888,false);boolean bad=false;try{immutable.setPixel(0,0,0);}catch(IllegalStateException e){bad=true;}immutable.recycle();boolean recycled=false;try{immutable.getPixel(0,0);}catch(IllegalStateException e){recycled=true;}r+=check("MUTABILITY",bad&&recycled&&immutable.isRecycled());
 View v=new View(this);int spec=View.MeasureSpec.makeMeasureSpec(40,View.MeasureSpec.EXACTLY);v.measure(spec,spec);v.layout(3,5,43,45);v.offsetTopAndBottom(7);v.scrollTo(2,5);v.scrollBy(3,4);r+=check("GEOMETRY",View.MeasureSpec.getSize(spec)==40&&View.MeasureSpec.getMode(spec)==View.MeasureSpec.EXACTLY&&v.getMeasuredWidth()==40&&v.getWidth()==40&&v.getTop()==12&&v.getBottom()==52&&v.getScrollX()==5&&v.getScrollY()==9);
 report.setText(r);picture.setImageResource(R.drawable.probe);result.setText("ARCO");findViewById(R.id.toggle).setOnClickListener(new View.OnClickListener(){boolean changed;public void onClick(View v){changed=!changed;if(changed){picture.setImageBitmap(dest);result.setText("CANVAS BITMAP");}else{picture.setImageResource(R.drawable.probe);result.setText("ARCO");}}});
 }
}
