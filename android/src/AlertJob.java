package io.github.memphisx.synaxis;

import android.app.job.JobInfo;
import android.app.job.JobParameters;
import android.app.job.JobScheduler;
import android.app.job.JobService;
import android.content.ComponentName;
import android.content.Context;
import android.content.SharedPreferences;
import android.os.Handler;
import android.os.Looper;
import java.io.ByteArrayOutputStream;
import java.io.InputStream;
import java.net.URL;
import javax.net.ssl.HttpsURLConnection;
import org.json.JSONObject;

// Keep only the restricted feed key. Android can defer periodic work in Doze.
public final class AlertJob extends JobService {
    private static final int ID = 4911;
    private JobParameters current;
    private static SharedPreferences settings(Context c) {
        return c.getSharedPreferences("background-alerts", MODE_PRIVATE);
    }
    static boolean enabled(Context c, String origin) {
        return origin.equals(settings(c).getString("origin", "")) &&
            c.getSystemService(JobScheduler.class).getPendingJob(ID) != null;
    }
    static void stop(Context c) {
        settings(c).edit().clear().apply();
        c.getSystemService(JobScheduler.class).cancel(ID);
    }
    static boolean start(Context c, String origin, String data) {
        if (!origin.startsWith("https://") || !origin.equals(ServerAddress.origin(origin))) return false;
        try {
            JSONObject json = new JSONObject(data);
            String key = json.getString("key");
            long since = json.getLong("since");
            if (!key.matches("mobile_[a-zA-Z0-9_-]{43}") || since <= 0) return false;
            stop(c);
            settings(c).edit().putString("origin", origin).putString("key", key)
                .putLong("history", since).putLong("inbox", since).apply();
            JobInfo job = new JobInfo.Builder(ID, new ComponentName(c, AlertJob.class))
                .setRequiredNetworkType(JobInfo.NETWORK_TYPE_ANY).setPeriodic(15 * 60_000L).build();
            if (c.getSystemService(JobScheduler.class).schedule(job) == JobScheduler.RESULT_SUCCESS) return true;
        } catch (Exception ignored) {}
        stop(c);
        return false;
    }
    @Override public boolean onStartJob(JobParameters params) {
        current = params;
        SharedPreferences state = settings(this);
        String key = state.getString("key", "");
        String origin = state.getString("origin", "");
        new Thread(() -> {
            JSONObject events = null;
            boolean expired = false;
            HttpsURLConnection conn = null;
            try {
                conn = (HttpsURLConnection)new URL(origin + "/mobile-alerts").openConnection();
                conn.setInstanceFollowRedirects(false);
                conn.setUseCaches(false);
                conn.setConnectTimeout(8000);
                conn.setReadTimeout(8000);
                conn.setRequestProperty("Authorization", "Bearer " + key);
                int status = conn.getResponseCode();
                expired = status == 401 || status == 403 || status / 100 == 3;
                if (status == 200 && "application/json".equals(conn.getContentType())) {
                    try (InputStream in = conn.getInputStream()) {
                        ByteArrayOutputStream bytes = new ByteArrayOutputStream();
                        int b;
                        while (bytes.size() < 512 && (b = in.read()) != -1) bytes.write(b);
                        if (bytes.size() < 512) events = new JSONObject(bytes.toString("UTF-8"));
                    }
                } else if (status == 200) expired = true;
            } catch (Exception ignored) {
                // Network loss is transient. Keep the cursor for the next scheduled run.
            } finally {
                if (conn != null) conn.disconnect();
            }
            final JSONObject result = events;
            final boolean ended = expired;
            new Handler(Looper.getMainLooper()).post(() -> {
                if (current != params || !key.equals(state.getString("key", null))) return;
                current = null;
                if (ended) {
                    DashboardAlerts.show(this, "settings");
                    jobFinished(params, false);
                    stop(this);
                    return;
                }
                if (result != null) {
                    for (String page : new String[]{"history", "inbox"}) {
                        long at = result.optLong(page, 0);
                        if (at > state.getLong(page, Long.MAX_VALUE)) {
                            DashboardAlerts.show(this, page);
                            state.edit().putLong(page, at).apply();
                        }
                    }
                }
                jobFinished(params, false);
            });
        }, "synaxis-alerts").start();
        return true;
    }
    @Override public boolean onStopJob(JobParameters params) {
        if (current == params) current = null;
        return false;
    }
}
