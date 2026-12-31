package io.github.memphisx.synaxis;

import android.app.Activity;
import android.app.Notification;
import android.app.NotificationChannel;
import android.app.NotificationManager;
import android.app.PendingIntent;
import android.content.Intent;
import android.net.Uri;
import android.os.Build;
import android.webkit.WebMessage;
import android.webkit.WebMessagePort;
import android.webkit.WebView;
import java.util.HashMap;
import java.util.Map;

// The dashboard gets an origin-specific capability to select a fixed
// category. No URL, terminal output or notification text comes from the page.
final class DashboardAlerts {
    private static final String CHANNEL = "dashboard";
    private static final Map<String, String> MESSAGES = new HashMap<>();
    static {
        MESSAGES.put("clients", "Review resource usage in Clients.");
        MESSAGES.put("overview", "Check machine connectivity in Overview.");
        MESSAGES.put("history", "A watched session ended. Check History.");
        MESSAGES.put("approvals", "A tool request is waiting in Approvals.");
        MESSAGES.put("projects", "Review a spending warning in Projects.");
        MESSAGES.put("settings", "Background checks paused. Open Synaxis to sign in and enable them again.");
        MESSAGES.put("inbox", "New activity is waiting in Inbox.");
    }
    private final Activity activity;
    private final NotificationManager manager;
    private WebMessagePort active;

    DashboardAlerts(Activity activity) {
        this.activity = activity;
        manager = activity.getSystemService(NotificationManager.class);
    }

    void request() {
        manager.createNotificationChannel(new NotificationChannel(CHANNEL, "Dashboard activity",
                NotificationManager.IMPORTANCE_DEFAULT));
        if (Build.VERSION.SDK_INT >= 33 && !manager.areNotificationsEnabled())
            activity.requestPermissions(new String[]{android.Manifest.permission.POST_NOTIFICATIONS}, 83);
    }

    void close() {
        if (active != null) {
            active.close();
            for (String page : MESSAGES.keySet()) manager.cancel(CHANNEL, page.hashCode());
        }
        active = null;
    }

    void connect(WebView web, String origin) {
        close();
        if (!manager.areNotificationsEnabled()) return;
        NotificationChannel channel = manager.getNotificationChannel(CHANNEL);
        if (channel == null || channel.getImportance() == NotificationManager.IMPORTANCE_NONE) return;
        WebMessagePort[] ports = web.createWebMessageChannel();
        active = ports[0];
        active.setWebMessageCallback(new WebMessagePort.WebMessageCallback() {
            @Override public void onMessage(WebMessagePort port, WebMessage message) {
                if (port != active || message.getData() == null) return;
                String page = message.getData();
                if (origin.startsWith("https://") && page.startsWith("poll:")) {
                    boolean ok = true;
                    if (page.equals("poll:stop")) AlertJob.stop(activity);
                    else if (!page.equals("poll:status")) ok = AlertJob.start(activity, origin, page.substring(5));
                    port.postMessage(new WebMessage(!ok ? "poll:error" :
                        AlertJob.enabled(activity, origin) ? "poll:on" : "poll:off"));
                    return;
                }
                show(activity, page);
            }
        });
        web.postWebMessage(new WebMessage("synaxis-notifications", new WebMessagePort[]{ports[1]}),
                Uri.parse(origin));
    }

    static void show(android.content.Context activity, String page) {
        NotificationManager manager = activity.getSystemService(NotificationManager.class);
        if (!MESSAGES.containsKey(page) || !manager.areNotificationsEnabled()) return;
        Intent open = new Intent(activity, MainActivity.class)
                .addFlags(Intent.FLAG_ACTIVITY_CLEAR_TOP | Intent.FLAG_ACTIVITY_SINGLE_TOP)
                .putExtra("page", page);
        PendingIntent action = PendingIntent.getActivity(activity, page.hashCode(), open,
                PendingIntent.FLAG_IMMUTABLE | PendingIntent.FLAG_UPDATE_CURRENT);
        Notification notification = new Notification.Builder(activity, CHANNEL)
                .setSmallIcon(android.R.drawable.ic_dialog_info)
                .setContentTitle("Synaxis")
                .setContentText(MESSAGES.get(page))
                .setVisibility(Notification.VISIBILITY_PRIVATE)
                .setOnlyAlertOnce(true)
                .setAutoCancel(true).setContentIntent(action).build();
        manager.notify(CHANNEL, page.hashCode(), notification);
    }

    void navigate(Intent intent, WebView dashboard) {
        String page = intent.getStringExtra("page");
        if (active != null && dashboard != null && page != null && MESSAGES.containsKey(page))
            active.postMessage(new WebMessage(page));
    }
}
