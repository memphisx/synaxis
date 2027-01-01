package io.github.memphisx.synaxis;

import android.app.Activity;
import android.content.Intent;
import android.net.Uri;
import android.webkit.WebMessage;
import android.webkit.WebMessagePort;
import android.webkit.WebView;
import android.widget.Toast;
import java.io.OutputStream;
import java.nio.charset.StandardCharsets;
import org.json.JSONObject;

// Deliver only to the configured top-level origin. The system document
// picker chooses every destination. Web content cannot supply a path or URI.
final class ChatDownloads {
    private static final int REQUEST = 872;
    private final Activity activity;
    private WebMessagePort active;
    private String pending;

    ChatDownloads(Activity activity) { this.activity = activity; }

    void close() {
        if (active != null) active.close();
        active = null;
        pending = null;
    }

    void connect(WebView web, String origin, AppLock lock) {
        close();
        WebMessagePort[] ports = web.createWebMessageChannel();
        active = ports[0];
        active.setWebMessageCallback(new WebMessagePort.WebMessageCallback() {
            @Override public void onMessage(WebMessagePort port, WebMessage message) {
                if (port != active || pending != null || lock.locked() || !web.hasWindowFocus()) return;
                String data = message.getData();
                if (data == null || data.length() > 1048576) return;
                try {
                    JSONObject item = new JSONObject(data);
                    String name = item.getString("name").replaceAll("[^a-zA-Z0-9 _.-]", "_");
                    if (name.isEmpty() || name.startsWith(".") || name.length() > 200) name = "synaxis.txt";
                    pending = item.getString("text");
                    activity.startActivityForResult(new Intent(Intent.ACTION_CREATE_DOCUMENT)
                            .addCategory(Intent.CATEGORY_OPENABLE).setType("text/plain")
                            .putExtra(Intent.EXTRA_TITLE, name), REQUEST);
                } catch (Exception unavailable) {
                    pending = null;
                    failed();
                }
            }
        });
        web.postWebMessage(new WebMessage("synaxis-chat-downloads", new WebMessagePort[]{ports[1]}), Uri.parse(origin));
    }

    private void failed() {
        Toast.makeText(activity, "Unable to save this file.", Toast.LENGTH_LONG).show();
    }

    boolean result(int request, int result, Intent data) {
        if (request != REQUEST) return false;
        String text = pending;
        pending = null;
        if (text == null || result != Activity.RESULT_OK || data == null) return true;
        Uri uri = data.getData();
        if (uri == null || !"content".equals(uri.getScheme())) return true;
        new Thread(() -> {
            try (OutputStream stream = activity.getContentResolver().openOutputStream(uri, "wt")) {
                stream.write(text.getBytes(StandardCharsets.UTF_8));
            } catch (Exception error) {
                activity.runOnUiThread(this::failed);
            }
        }).start();
        return true;
    }
}
