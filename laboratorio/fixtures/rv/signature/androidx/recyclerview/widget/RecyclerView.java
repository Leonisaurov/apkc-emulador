package androidx.recyclerview.widget;
import android.content.Context;
import android.view.*;
// COMPILE-TIME SIGNATURES ONLY. This file must never be packaged into executable DEX.
public class RecyclerView extends ViewGroup {
 public RecyclerView(Context c){super(c);}
 protected void onLayout(boolean c,int l,int t,int r,int b){}
 public void setLayoutManager(LayoutManager l){}
 public void setAdapter(Adapter a){} public void setItemAnimator(ItemAnimator a){} public static abstract class ItemAnimator {}
 public static abstract class LayoutManager {}
 public static class LayoutParams extends ViewGroup.MarginLayoutParams { public LayoutParams(int w,int h){super(w,h);} }
 public static abstract class ViewHolder{public ViewHolder(View v){} }
 public static abstract class Adapter<V extends ViewHolder>{public abstract V onCreateViewHolder(ViewGroup p,int t); public abstract void onBindViewHolder(V holder,int pos);public abstract int getItemCount(); public final void notifyItemChanged(int i){}}
}
