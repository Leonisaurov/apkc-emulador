package com.apkc.tasksnapshot;

import android.app.Activity;
import android.os.Bundle;
import android.os.Handler;

public final class QueueActivity extends Activity {
    private final Handler handler = new Handler();
    private final Handler firstHandler = new Handler();
    private final Handler secondHandler = new Handler();
    private final Runnable shared = new Runnable() {
        @Override public void run() { System.out.println("shared:ran"); }
    };
    private final Runnable cancelled = new Runnable() {
        @Override public void run() { System.out.println("cancelled:ran"); }
    };

    @Override protected void onCreate(Bundle state) {
        super.onCreate(state);
        setContentView(com.apkc.tasksnapshot.R.layout.main);
        handler.postDelayed(new Runnable() {
            @Override public void run() { System.out.println("slow:ran"); }
        }, 200);
        handler.postDelayed(new Runnable() {
            @Override public void run() { System.out.println("fast-a:ran"); }
        }, 100);
        handler.postDelayed(new Runnable() {
            @Override public void run() { System.out.println("fast-b:ran"); }
        }, 100);
        handler.postDelayed(cancelled, 150);
        handler.removeCallbacks(cancelled);
        firstHandler.postDelayed(shared, 300);
        secondHandler.postDelayed(shared, 300);
        firstHandler.removeCallbacks(shared);
        new QueueThread().start();
    }

    private static final class QueueThread extends Thread {
        @Override public void run() { System.out.println("thread:ran"); }
    }
}
