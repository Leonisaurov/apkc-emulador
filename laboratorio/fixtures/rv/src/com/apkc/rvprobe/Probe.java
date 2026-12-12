package com.apkc.rvprobe;
import android.content.Context;
import android.view.*;
import android.widget.TextView;
import androidx.recyclerview.widget.RecyclerView;
import androidx.recyclerview.widget.LinearLayoutManager;
public final class Probe {
 public static class Holder extends RecyclerView.ViewHolder { final TextView text; Holder(TextView v){super(v);text=v;} }
 public static class Rows extends RecyclerView.Adapter<Holder>{
  public int created, bound; public boolean changed;
  public int getItemCount(){return 20;}
  public Holder onCreateViewHolder(ViewGroup p,int type){created++;TextView t=new TextView(p.getContext());t.setLayoutParams(new RecyclerView.LayoutParams(-1,40));return new Holder(t);}
  public void onBindViewHolder(Holder h,int i){bound++;h.text.setText("Row "+i+((changed && i==2)?" updated":""));}
 }
 public static RecyclerView rv; public static Rows rows;
 public static int scroll(){rv.scrollBy(0,120);return rv.getChildCount();}
 public static int back(){rv.scrollBy(0,-120);return rv.getChildCount();}
 public static void change(){rv.setItemAnimator(null);rows.changed=true;rows.notifyItemChanged(2);rv.measure(View.MeasureSpec.makeMeasureSpec(200,View.MeasureSpec.EXACTLY),View.MeasureSpec.makeMeasureSpec(240,View.MeasureSpec.EXACTLY));rv.layout(0,0,200,240);}
 public static int run(Context ctx){
  rv=new RecyclerView(ctx);rv.setLayoutManager(new LinearLayoutManager(ctx));rows=new Rows();rv.setAdapter(rows);
  rv.measure(View.MeasureSpec.makeMeasureSpec(200,View.MeasureSpec.EXACTLY),View.MeasureSpec.makeMeasureSpec(240,View.MeasureSpec.EXACTLY));
  rv.layout(0,0,200,240);return rv.getChildCount();
 }
}
