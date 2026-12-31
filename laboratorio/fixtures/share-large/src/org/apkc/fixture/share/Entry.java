package org.apkc.fixture.share;

import android.app.Activity;
import android.content.Intent;
import android.net.Uri;
import android.os.Bundle;
import android.support.v4.content.FileProvider;
import android.view.View;
import java.io.File;
import java.io.FileOutputStream;
import java.io.IOException;

/** Independently authored, deterministic fixture. It contains no customer data. */
public final class Entry extends Activity {
    private static final String AUTHORITY = "org.apkc.fixture.share.fixtureprovider";

    @Override protected void onCreate(Bundle saved) {
        super.onCreate(saved);
        setContentView(R.layout.main);
    }

    private void offer(boolean chooser, boolean grant, boolean large) {
        String name = "bridge-fixture.txt";
        if (large) name = "bridge-fixture-large.bin";
        File file = new File(getExternalFilesDir(null), name);
        try {
            FileOutputStream output = new FileOutputStream(file);
            // ASCII "APKC bridge\n", without depending on Android's default charset.
            if (large) {
                final byte[] chunk = new byte[256 * 1024];
                for (int i = 0; i < 64; i++) {
                    chunk[0] = (byte) (i + 1);
                    output.write(chunk);
                }
            } else {
                output.write(new byte[]{65, 80, 75, 67, 32, 98, 114, 105, 100, 103, 101, 10});
            }
            output.close();
            Uri uri = FileProvider.getUriForFile(this, AUTHORITY, file);
            Intent send = new Intent(Intent.ACTION_SEND);
            String mime = "text/plain";
            if (large) mime = "application/octet-stream";
            send.setType(mime);
            send.putExtra(Intent.EXTRA_STREAM, uri);
            if (grant) send.addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION);
            if (chooser) startActivity(Intent.createChooser(send, "Synthetic file"));
            else startActivity(send);
        } catch (IOException | IllegalArgumentException | android.content.ActivityNotFoundException failure) {
            android.util.Log.w("ShareFixture", "Offer not available");
        }
    }

    public void offerChooser(View ignored) { offer(true, true, false); }
    public void offerDirect(View ignored) { offer(false, true, false); }
    public void offerLarge(View ignored) { offer(false, true, true); }
    public void offerWithoutGrant(View ignored) { offer(false, false, false); }
}
