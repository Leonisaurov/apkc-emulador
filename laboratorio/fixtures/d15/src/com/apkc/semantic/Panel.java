package com.apkc.semantic;
import android.content.Context;
import android.util.AttributeSet;
import android.widget.FrameLayout;
import android.graphics.Rect;
public class Panel extends FrameLayout {
    private final Rect rect;
    private final String tagFromXML;
    public Panel(Context ctx, AttributeSet attrs) {
        super(ctx, attrs);
        rect=new Rect(); rect.set(2,3,12,23);
        tagFromXML=attrs.getAttributeValue("http://schemas.android.com/apk/res/android", "tag");
    }
    public boolean valid(){return rect.left==2 && rect.top==3 && rect.right==12 && rect.bottom==23 && "xml-value".equals(tagFromXML);}
    public void change(){rect.set(0,0,0,0);}
}
