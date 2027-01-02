package com.apkc.tasksnapshot;

import android.app.Activity;
import android.os.Bundle;
import android.os.Handler;

public final class QueueActivity extends Activity {
    private final Handler handler = new Handler();
    private final Runnable cancelled = new Runnable() {
        @Override public void run() { System.out.println("cancelled:ran"); }
    };

    @Override protected void onCreate(Bundle state) {
        super.onCreate(state);
        setContentView(com.apkc.tasksnapshot.R.layout.main);
        handler.postDelayed(new Runnable() {
            @Override public void run() { System.out.println("handler:ran"); }
        }, 100);
        handler.postDelayed(cancelled, 200);
        handler.removeCallbacks(cancelled);
        new QueueThread().start();
    }

    private static final class QueueThread extends Thread {
        @Override public void run() { System.out.println("thread:ran"); }
    }
}
