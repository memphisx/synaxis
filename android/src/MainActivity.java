package io.github.memphisx.synaxis;

import android.app.Activity;
import android.app.AlertDialog;
import android.content.Intent;
import android.hardware.biometrics.BiometricManager;
import android.hardware.biometrics.BiometricPrompt;
import android.os.CancellationSignal;
import android.view.WindowManager;
import android.graphics.Color;
import android.graphics.Insets;
import android.net.Uri;
import android.provider.MediaStore;
import android.content.ContentValues;
import android.os.Bundle;
import android.text.InputType;
import android.view.Gravity;
import android.view.View;
import android.view.WindowInsets;
import android.view.inputmethod.EditorInfo;
import android.view.inputmethod.InputMethodManager;
import android.webkit.*;
import android.widget.*;

public final class MainActivity extends Activity {
    private NearbyServers nearby;
    private DashboardAlerts alerts;
    private ChatDownloads downloads;
    private boolean multiple;
    private Uri shared, capture;
    private AppLock lock;
    private CancellationSignal challenge;
    private Button unlock, lockSetting;
    private LinearLayout root;
    private WebView dashboard;
    private ValueCallback<Uri[]> selection;
    private int pickerRequest = 1000;
    private boolean selectingImage, selectingProjectFile;
    private AlertDialog browserPrompt;
    private static final int NAVY = 0xff172634;

    private int dp(int size) {
        return Math.round(size * getResources().getDisplayMetrics().density);
    }

    @Override public void onCreate(Bundle state) {
        super.onCreate(state);
        alerts = new DashboardAlerts(this);
        downloads = new ChatDownloads(this);
        receiveShare(getIntent());
        getWindow().setDecorFitsSystemWindows(false);
        root = new LinearLayout(this);
        root.setOrientation(LinearLayout.VERTICAL);
        root.setBackgroundColor(NAVY);
        root.setOnApplyWindowInsetsListener((view, window) -> {
            Insets insets = window.getInsets(WindowInsets.Type.systemBars()
                    | WindowInsets.Type.displayCutout() | WindowInsets.Type.ime());
            view.setPadding(insets.left, insets.top, insets.right, insets.bottom);
            return WindowInsets.CONSUMED;
        });
        lock = new AppLock(getPreferences(MODE_PRIVATE).getBoolean("appLock", false));
        FrameLayout content = new FrameLayout(this);
        content.setBackgroundColor(NAVY);
        content.addView(root);
        unlock = action("Unlock Synaxis", v -> verify(true));
        content.addView(unlock, new FrameLayout.LayoutParams(-2, -2, Gravity.CENTER));
        setContentView(content);
        displayLock();
        picker();
    }

    private TextView label(String text, int size) {
        TextView v = new TextView(this);
        v.setText(text);
        v.setTextSize(size);
        v.setTextColor(Color.WHITE);
        v.setPadding(0, dp(10), 0, dp(10));
        return v;
    }

    private Button action(String title, View.OnClickListener listener) {
        Button button = new Button(this);
        button.setText(title);
        button.setAllCaps(false);
        button.setOnClickListener(listener);
        return button;
    }

    private void picker() {
        clearDashboard();
        ScrollView scroll = new ScrollView(this);
        LinearLayout form = new LinearLayout(this);
        form.setOrientation(LinearLayout.VERTICAL);
        form.setPadding(dp(24), dp(40), dp(24), dp(24));
        scroll.addView(form);
        root.addView(scroll);
        ImageView icon = new ImageView(this);
        icon.setImageDrawable(getApplicationInfo().loadIcon(getPackageManager()));
        form.addView(icon, dp(72), dp(72));
        form.addView(label("Synaxis", 32));
        form.addView(label("Enter your control plane address.", 16));
        EditText address = new EditText(this);
        address.setHint("http://server.local:8080");
        address.setContentDescription("Control plane URL");
        address.setSingleLine(true);
        address.setInputType(InputType.TYPE_CLASS_TEXT | InputType.TYPE_TEXT_VARIATION_URI);
        address.setImeOptions(EditorInfo.IME_ACTION_GO);
        address.setText(getPreferences(MODE_PRIVATE).getString("server", ""));
        form.addView(address);
        LinearLayout matches = new LinearLayout(this);
        matches.setOrientation(LinearLayout.VERTICAL);
        TextView discovery = label("", 14);
        discovery.setVisibility(View.GONE);
        form.addView(action("Find nearby servers", v -> {
            stopDiscovery();
            matches.removeAllViews();
            discovery.setVisibility(View.VISIBLE);
            discovery.setText("Looking for Synaxis servers on this network…");
            nearby = new NearbyServers(this, candidate -> matches.addView(action(candidate, choice -> {
                stopDiscovery();
                address.setText(candidate);
                discovery.setText("Check the address against your control plane before opening it.");
            })), discovery::setText);
            nearby.start();
        }));
        form.addView(discovery);
        form.addView(matches);
        CheckBox browser = new CheckBox(this);
        browser.setText("Use browser sign-in");
        browser.setTextColor(Color.WHITE);
        browser.setChecked(getPreferences(MODE_PRIVATE).getBoolean("browser", false));
        form.addView(browser);
        form.addView(label("Choose this if another sign-in page appears before Synaxis. The dashboard stays in the browser tab.", 14));
        Button open = action("Open dashboard", v -> {
            String origin = ServerAddress.origin(address.getText().toString());
            if (origin == null) {
                address.setError("Use an HTTP or HTTPS address without a path or credentials.");
                return;
            }
            getSystemService(InputMethodManager.class).hideSoftInputFromWindow(address.getWindowToken(), 0);
            if (browser.isChecked() && !openBrowser(origin)) return;
            remember(origin, browser.isChecked());
            if (!browser.isChecked()) show(origin);
        });
        address.setOnEditorActionListener((v, id, event) -> id == EditorInfo.IME_ACTION_GO && open.performClick());
        open.setBackgroundColor(0xff70cbff);
        open.setTextColor(NAVY);
        form.addView(open);
        CheckBox notify = new CheckBox(this);
        notify.setText("Allow Android notifications");
        notify.setTextColor(Color.WHITE);
        notify.setChecked(getPreferences(MODE_PRIVATE).getBoolean("alerts", false));
        notify.setOnCheckedChangeListener((button, enabled) -> {
            getPreferences(MODE_PRIVATE).edit().putBoolean("alerts", enabled).apply();
            if (enabled) alerts.request();
            else AlertJob.stop(this);
        });
        form.addView(notify);
        form.addView(label("Choose events in Settings → Background notifications after opening the dashboard.", 14));
        lockSetting = action("", v -> verify(!lock.enabled()));
        form.addView(lockSetting);
        displayLock();
        form.addView(action("Forget address", v -> {
            getPreferences(MODE_PRIVATE).edit().remove("server").remove("browser").apply();
            browser.setChecked(false);
            address.setText("");
        }));
        form.addView(label("Use HTTP only on a trusted network. This device remembers the last server address.", 14));
    }

    private void remember(String origin, boolean browser) {
        if (browser || !origin.equals(getPreferences(MODE_PRIVATE).getString("server", ""))) AlertJob.stop(this);
        getPreferences(MODE_PRIVATE).edit().putString("server", origin)
                .putBoolean("browser", browser).apply();
    }

    // Start at the configured origin. The browser owns the entire authentication
    // flow and the dashboard, including any subsequent session renewals.
    private boolean openBrowser(String origin) {
        Intent intent = new Intent(Intent.ACTION_VIEW, Uri.parse(origin + "/"));
        intent.addCategory(Intent.CATEGORY_BROWSABLE);
        // Request a Custom Tab without a bound session. Browsers without
        // Custom Tabs support handle this as an ordinary web link.
        Bundle extras = new Bundle();
        extras.putBinder("android.support.customtabs.extra.SESSION", null);
        intent.putExtras(extras);
        try {
            startActivity(intent);
            return true;
        } catch (android.content.ActivityNotFoundException e) {
            Toast.makeText(this, "No browser available", Toast.LENGTH_SHORT).show();
            return false;
        }
    }

    private void offerBrowser(String origin) {
        if (lock.locked() || browserPrompt != null || isFinishing() || isDestroyed()) return;
        browserPrompt = new AlertDialog.Builder(this)
                .setTitle("Continue in your browser?")
                .setMessage("This server redirected to another site. If you expected a sign-in page, open " +
                        origin + " in your browser. Synaxis will remember this choice.")
                .setPositiveButton("Open in browser", (dialog, which) -> {
                    if (openBrowser(origin)) {
                        remember(origin, true);
                        picker();
                    }
                })
                .setNegativeButton("Cancel", null)
                .setOnDismissListener(dialog -> browserPrompt = null)
                .show();
    }

    private void stopDiscovery() {
        if (nearby != null) nearby.stop();
        nearby = null;
    }

    private void show(String origin) {
        stopDiscovery();
        root.removeAllViews();
        LinearLayout bar = new LinearLayout(this);
        bar.setGravity(Gravity.CENTER_VERTICAL);
        bar.addView(action("Servers", v -> picker()));
        TextView url = label(origin, 13);
        url.setSingleLine(true);
        bar.addView(url, new LinearLayout.LayoutParams(0, -2, 1));
        bar.addView(action("Browser", v -> openBrowser(origin)));
        root.addView(bar);
        WebView web = new WebView(this);
        dashboard = web;
        WebSettings settings = web.getSettings();
        settings.setAllowFileAccess(false);
        settings.setAllowContentAccess(false);
        settings.setDomStorageEnabled(true);
        settings.setJavaScriptEnabled(true);
        web.setImportantForAutofill(View.IMPORTANT_FOR_AUTOFILL_NO_EXCLUDE_DESCENDANTS);
        web.setWebChromeClient(new WebChromeClient() {
            @Override public boolean onShowFileChooser(WebView view, ValueCallback<Uri[]> callback,
                                                       FileChooserParams params) {
                if (view != dashboard || selection != null || (params.getMode() != FileChooserParams.MODE_OPEN
                        && params.getMode() != FileChooserParams.MODE_OPEN_MULTIPLE))
                    return false;
                Uri current = Uri.parse(view.getUrl() == null ? "" : view.getUrl());
                if (!origin.equals(ServerAddress.origin(current.getScheme() + "://" + current.getEncodedAuthority())))
                    return false;
                multiple = params.getMode() == FileChooserParams.MODE_OPEN_MULTIPLE;
                selectingImage = false;
                selectingProjectFile = false;
                for (String type : params.getAcceptTypes()) {
                    if (type.startsWith("image/")) selectingImage = true;
                    if ("*/*".equals(type)) selectingProjectFile = true;
                }
                if (multiple && !selectingImage) selectingProjectFile = true;
                Intent intent = new Intent(Intent.ACTION_OPEN_DOCUMENT).addCategory(Intent.CATEGORY_OPENABLE)
                    .setType(selectingImage ? "image/*" : selectingProjectFile ? "*/*" : "text/*");
                intent.putExtra(Intent.EXTRA_ALLOW_MULTIPLE, multiple);
                if (selectingImage)
                    intent.putExtra(Intent.EXTRA_MIME_TYPES, new String[]{"image/png", "image/jpeg"});
                selection = callback;
                if (multiple && shared != null) {
                    Uri incoming = shared;
                    shared = null;
                    new AlertDialog.Builder(MainActivity.this)
                            .setTitle("Attach shared file?")
                            .setMessage("Allow " + origin + " to read the shared file? Review the attachment before sending.")
                            .setPositiveButton("Attach", (d, w) -> {
                                if (selection == callback) finishSelection(incoming);
                            })
                            .setNegativeButton("Cancel", (d, w) -> {
                                if (selection == callback) finishSelection(null);
                            })
                            .setOnCancelListener(d -> { if (selection == callback) finishSelection(null); })
                            .show();
                    return true;
                }
                try {
                    if (params.isCaptureEnabled() && selectingImage && !multiple) {
                        ContentValues values = new ContentValues();
                        values.put(MediaStore.Images.Media.DISPLAY_NAME, "Synaxis-" + System.currentTimeMillis() + ".jpg");
                        values.put(MediaStore.Images.Media.MIME_TYPE, "image/jpeg");
                        values.put(MediaStore.Images.Media.IS_PENDING, 1);
                        capture = getContentResolver().insert(MediaStore.Images.Media.EXTERNAL_CONTENT_URI, values);
                        if (capture == null) throw new IllegalStateException();
                        intent = new Intent(MediaStore.ACTION_IMAGE_CAPTURE)
                                .putExtra(MediaStore.EXTRA_OUTPUT, capture)
                                .addFlags(Intent.FLAG_GRANT_WRITE_URI_PERMISSION);
                    }
                    startActivityForResult(intent, ++pickerRequest);
                } catch (RuntimeException e) {
                    finishSelection(null);
                    Toast.makeText(MainActivity.this, "No file picker available.", Toast.LENGTH_SHORT).show();
                }
                return true;
            }
        });
        web.setWebViewClient(new WebViewClient() {
            @Override public void onPageStarted(WebView view, String url, android.graphics.Bitmap icon) {
                if (view == dashboard) {
                    alerts.close();
                    downloads.close();
                    finishSelection(null);
                }
            }
            @Override public void onPageFinished(WebView view, String url) {
                if (view != dashboard) return;
                Uri current = Uri.parse(url);
                if (origin.equals(ServerAddress.origin(current.getScheme() + "://" + current.getEncodedAuthority())))
                {
                    downloads.connect(view, origin, lock);
                    if (getPreferences(MODE_PRIVATE).getBoolean("alerts", false)) alerts.connect(view, origin);
                }
            }

            @Override public boolean shouldOverrideUrlLoading(WebView view, WebResourceRequest request) {
                Uri url = request.getUrl();
                String target = ServerAddress.origin(url.getScheme() + "://" + url.getEncodedAuthority());
                if (origin.equals(target)) return false;
                if (dashboard == view && ServerAddress.offerBrowser(target, request.isForMainFrame(), request.isRedirect()))
                    offerBrowser(origin);
                return true;
            }
            @Override public void onReceivedError(WebView view, WebResourceRequest request, WebResourceError error) {
                if (request.isForMainFrame() && dashboard == view)
                    Toast.makeText(MainActivity.this, "Check the address and network, then reopen from Servers.", Toast.LENGTH_LONG).show();
            }
        });
        root.addView(web, new LinearLayout.LayoutParams(-1, 0, 1));
        web.loadUrl(origin + "/");
    }

    private void finishSelection(Uri uri) {
        Uri temp = capture;
        capture = null;
        if (temp != null) {
            // Give the WebView time to finish its local JPEG conversion.
            root.postDelayed(() -> {
                try { getContentResolver().delete(temp, null, null); }
                catch (RuntimeException ignored) { /* Pending media expires automatically. */ }
            }, uri == null ? 0 : 120000);
        }
        ValueCallback<Uri[]> callback = selection;
        selection = null;
        if (callback != null) callback.onReceiveValue(uri == null ? null : new Uri[]{uri});
    }

    @Override protected void onActivityResult(int request, int result, Intent data) {
        super.onActivityResult(request, result, data);
        if (downloads.result(request, result, data)) return;
        if (request != pickerRequest || selection == null) return;
        if (capture != null) {
            finishSelection(result == RESULT_OK ? capture : null);
            return;
        }
        if (multiple && result == RESULT_OK && data != null && data.getClipData() != null) {
            android.content.ClipData clip = data.getClipData();
            if (clip.getItemCount() > 8) {
                Toast.makeText(this, "Choose up to eight files.", Toast.LENGTH_SHORT).show();
                finishSelection(null);
                return;
            }
            Uri[] files = new Uri[clip.getItemCount()];
            for (int i = 0; i < files.length; i++) {
                files[i] = clip.getItemAt(i).getUri();
                if (files[i] == null || !"content".equals(files[i].getScheme())) {
                    finishSelection(null);
                    return;
                }
            }
            ValueCallback<Uri[]> callback = selection;
            selection = null;
            callback.onReceiveValue(files);
            return;
        }
        Uri uri = result == RESULT_OK && data != null ? data.getData() : null;
        if (uri != null && "content".equals(uri.getScheme())) {
            try {
                String type = getContentResolver().getType(uri);
                if (selectingImage ? "image/jpeg".equals(type) || "image/png".equals(type)
                                   : selectingProjectFile || type != null && type.startsWith("text/")) {
                    finishSelection(uri);
                    return;
                }
            } catch (SecurityException ignored) {
                // The document provider withdrew access.
            }
        }
        finishSelection(null);
    }

    private void receiveShare(Intent intent) {
        if (intent == null || !Intent.ACTION_SEND.equals(intent.getAction())) return;
        Object extra = intent.getParcelableExtra(Intent.EXTRA_STREAM);
        if (!(extra instanceof Uri)) return;
        Uri file = (Uri) extra;
        if (!"content".equals(file.getScheme()) ||
                (intent.getFlags() & Intent.FLAG_GRANT_READ_URI_PERMISSION) == 0) return;
        shared = file;
        Toast.makeText(this, "Open a chat and tap Attach files to review the shared file.", Toast.LENGTH_LONG).show();
    }

    @Override protected void onNewIntent(Intent intent) {
        super.onNewIntent(intent);
        receiveShare(intent);
        alerts.navigate(intent, dashboard);
    }

    private void clearDashboard() {
        alerts.close();
        downloads.close();
        stopDiscovery();
        finishSelection(null);
        if (browserPrompt != null) browserPrompt.dismiss();
        root.removeAllViews();
        if (dashboard != null) {
            dashboard.stopLoading();
            dashboard.destroy();
            dashboard = null;
        }
    }

    private void displayLock() {
        if (lock.enabled()) getWindow().addFlags(WindowManager.LayoutParams.FLAG_SECURE);
        else getWindow().clearFlags(WindowManager.LayoutParams.FLAG_SECURE);
        root.setVisibility(lock.locked() ? View.INVISIBLE : View.VISIBLE);
        unlock.setVisibility(lock.locked() ? View.VISIBLE : View.GONE);
        if (lockSetting != null)
            lockSetting.setText(lock.enabled() ? "Disable app lock" : "Enable app lock");
    }

    private void verify(boolean enable) {
        if (challenge != null) return;
        int methods = BiometricManager.Authenticators.BIOMETRIC_STRONG
                | BiometricManager.Authenticators.DEVICE_CREDENTIAL;
        if (getSystemService(BiometricManager.class).canAuthenticate(methods)
                != BiometricManager.BIOMETRIC_SUCCESS) {
            Toast.makeText(this, "Set up a screen lock in Android settings first.", Toast.LENGTH_LONG).show();
            return;
        }
        long attempt = lock.begin();
        CancellationSignal token = new CancellationSignal();
        challenge = token;
        new BiometricPrompt.Builder(this)
                .setTitle(lock.locked() ? "Unlock Synaxis" : enable ? "Enable app lock" : "Disable app lock")
                .setAllowedAuthenticators(methods).build()
                .authenticate(token, getMainExecutor(), new BiometricPrompt.AuthenticationCallback() {
            @Override public void onAuthenticationSucceeded(BiometricPrompt.AuthenticationResult result) {
                if (challenge != token) return;
                challenge = null;
                if (!lock.verified(attempt, enable)) return;
                getPreferences(MODE_PRIVATE).edit().putBoolean("appLock", enable).apply();
                displayLock();
            }
            @Override public void onAuthenticationError(int code, CharSequence reason) {
                if (challenge != token) return;
                challenge = null;
                Toast.makeText(MainActivity.this, reason, Toast.LENGTH_SHORT).show();
            }
        });
    }

    @Override protected void onStart() {
        super.onStart();
        lock.enter();
        displayLock();
    }

    @Override protected void onStop() {
        stopDiscovery();
        lock.leave();
        CancellationSignal pending = challenge;
        challenge = null;
        if (pending != null) pending.cancel();
        if (lock.locked() && browserPrompt != null) browserPrompt.dismiss();
        displayLock();
        super.onStop();
    }

    @Override public void onBackPressed() {
        if (lock.locked() || dashboard == null) super.onBackPressed();
        else if (dashboard.canGoBack()) dashboard.goBack();
        else picker();
    }

    @Override protected void onDestroy() {
        clearDashboard();
        super.onDestroy();
    }
}
