package com.apkc.d19;
import android.app.Activity;
import android.content.Context;
import android.os.Bundle;
import android.graphics.Bitmap;
import android.graphics.Canvas;
import android.graphics.Paint;
import android.view.*;
import android.widget.*;
public class MainActivity extends Activity {
 static class Probe extends ViewGroup {
  final View child;
  Probe(Context c){super(c);child=new View(c);MarginLayoutParams lp=new MarginLayoutParams(LayoutParams.MATCH_PARENT,LayoutParams.WRAP_CONTENT);lp.setMargins(3,4,7,6);addView(child,lp);setPadding(10,5,20,15);}
  @Override protected void onMeasure(int w,int h){measureChildWithMargins(child,w,10,h,5);setMeasuredDimension(resolveSizeAndState(200,w,0),resolveSizeAndState(120,h,0));}
  @Override protected void onLayout(boolean changed,int l,int t,int r,int b){child.layout(13,9,13+child.getMeasuredWidth(),9+child.getMeasuredHeight());}
 }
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
 int exact=View.MeasureSpec.makeMeasureSpec(200,View.MeasureSpec.EXACTLY),atMost=View.MeasureSpec.makeMeasureSpec(100,View.MeasureSpec.AT_MOST);
 int childSpec=ViewGroup.getChildMeasureSpec(exact,30,ViewGroup.LayoutParams.WRAP_CONTENT);
 r+=check("MEASURE_SPEC",View.MeasureSpec.getSize(childSpec)==170&&View.MeasureSpec.getMode(childSpec)==View.MeasureSpec.AT_MOST&&View.resolveSizeAndState(120,atMost,0)==(100|View.MEASURED_STATE_TOO_SMALL));
 Probe probe=new Probe(this);probe.measure(exact,atMost);probe.layout(0,0,200,100);
 r+=check("MEASURE_GROUP",probe.getMeasuredWidth()==200&&probe.getMeasuredHeight()==100&&probe.getMeasuredState()==(View.MEASURED_STATE_TOO_SMALL>>View.MEASURED_HEIGHT_STATE_SHIFT)&&probe.child.getMeasuredWidth()==150&&probe.child.getMeasuredHeight()==65&&probe.child.getLeft()==13&&probe.child.getTop()==9&&probe.getPaddingRight()==20);
 boolean laid=probe.isLaidOut()&&probe.child.isLaidOut()&&!probe.isLayoutRequested();probe.child.forceLayout();boolean local=probe.child.isLayoutRequested()&&!probe.isLayoutRequested();probe.child.requestLayout();r+=check("LAYOUT_REQUEST",laid&&local&&probe.isLayoutRequested());
 report.setText(r);picture.setImageResource(R.drawable.probe);result.setText("ARCO");findViewById(R.id.toggle).setOnClickListener(new View.OnClickListener(){boolean changed;public void onClick(View v){changed=!changed;if(changed){picture.setImageBitmap(dest);result.setText("CANVAS BITMAP");}else{picture.setImageResource(R.drawable.probe);result.setText("ARCO");}}});
 }
}
