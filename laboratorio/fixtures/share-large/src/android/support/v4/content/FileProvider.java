package android.support.v4.content;
import android.content.Context;
import android.net.Uri;
import java.io.File;
// Emulator-only compile fixture. The emulator intercepts this API. Not an Android provider.
public class FileProvider {
    public static Uri getUriForFile(Context context, String authority, File file) {
        throw new UnsupportedOperationException("Only the emulator's FileProvider bridge is under test");
    }
}
