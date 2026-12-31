package io.github.memphisx.synaxis;

import android.app.Activity;
import android.net.nsd.NsdManager;
import android.net.nsd.NsdServiceInfo;
import android.os.Handler;
import android.os.Looper;
import java.nio.charset.StandardCharsets;
import java.util.ArrayDeque;
import java.util.HashSet;
import java.util.function.Consumer;

// Resolve only Synaxis service records, serially for older Android releases.
// Never navigate to a discovered address without the user's explicit choice.
final class NearbyServers implements NsdManager.DiscoveryListener {
    private final NsdManager manager;
    private final Handler main = new Handler(Looper.getMainLooper());
    private final ArrayDeque<NsdServiceInfo> pending = new ArrayDeque<>();
    private final HashSet<String> found = new HashSet<>();
    private final Consumer<String> result, status;
    private boolean stopped, resolving;
    private int received;

    NearbyServers(Activity activity, Consumer<String> result, Consumer<String> status) {
        this.manager = activity.getSystemService(NsdManager.class);
        this.result = result;
        this.status = status;
    }

    void start() {
        try {
            manager.discoverServices("_synaxis._tcp.", NsdManager.PROTOCOL_DNS_SD, this);
            main.postDelayed(() -> finish(false), 10000);
        } catch (RuntimeException e) {
            finish(true);
        }
    }

    void stop() {
        if (stopped) return;
        stopped = true;
        status.accept("Discovery stopped. Select Find nearby servers to try again.");
        main.removeCallbacksAndMessages(null);
        pending.clear();
        try { manager.stopServiceDiscovery(this); } catch (RuntimeException ignored) {}
    }

    private void finish(boolean failed) {
        if (stopped) return;
        stop();
        status.accept(failed ? "Discovery unavailable. Enter the address manually."
                : found.isEmpty() ? "No servers found. Check Wi-Fi and server discovery."
                : "Verify the address before signing in.");
    }

    @Override public void onServiceFound(NsdServiceInfo info) {
        main.post(() -> {
            if (stopped || received >= 24) return;
            received++;
            pending.add(info);
            resolveNext();
        });
    }

    private void resolveNext() {
        if (stopped || resolving || pending.isEmpty()) return;
        resolving = true;
        try {
            manager.resolveService(pending.remove(), new NsdManager.ResolveListener() {
                @Override public void onResolveFailed(NsdServiceInfo info, int error) {
                    main.post(() -> resolved(null));
                }
                @Override public void onServiceResolved(NsdServiceInfo info) {
                    main.post(() -> resolved(info));
                }
            });
        } catch (RuntimeException e) {
            resolved(null);
        }
    }

    private void resolved(NsdServiceInfo info) {
        if (stopped) return;
        resolving = false;
        if (info != null) {
            byte[] raw = info.getAttributes().get("origin");
            if (raw != null && raw.length <= 240) {
                String origin = ServerAddress.discovered(new String(raw, StandardCharsets.US_ASCII), info.getPort());
                if (origin != null && found.add(origin)) result.accept(origin);
            }
        }
        resolveNext();
    }

    @Override public void onServiceLost(NsdServiceInfo info) {}
    @Override public void onDiscoveryStarted(String type) {}
    @Override public void onDiscoveryStopped(String type) { main.post(() -> finish(false)); }
    @Override public void onStartDiscoveryFailed(String type, int error) { main.post(() -> finish(true)); }
    @Override public void onStopDiscoveryFailed(String type, int error) { main.post(() -> finish(true)); }
}
